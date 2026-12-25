// The Flatpak build runs without network and installs npm packages and Go
// modules only from node-sources.json and go-sources.json. A dependency update
// that leaves them behind passes every other job and fails the release build,
// so this holds them to web/package-lock.json and desktop/go.mod.
//
// Every package in the lock file needs its tarball, under the same URL and
// hash. For Go, every module the Linux build loads a package from needs its
// .mod and .zip, which go list names for both architectures, and a module
// the build fetches at one version has to be there at the version
// desktop/go.mod requires.
//
// Run by CI and by hand, with Go on the PATH: `node flatpak/check-sources.mjs`.

import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = dirname(here)
const read = (path) => readFileSync(join(root, path), 'utf8')
const problems = []

const node = JSON.parse(read('flatpak/node-sources.json'))
const tarballs = new Map(node.filter((s) => s.type === 'file').map((s) => [s.url, s]))
const lock = JSON.parse(read('web/package-lock.json'))
for (const [name, pkg] of Object.entries(lock.packages)) {
  if (!pkg.resolved) continue
  const source = tarballs.get(pkg.resolved)
  if (!source) {
    problems.push(`web/package-lock.json: ${name} ${pkg.version} has no tarball in node-sources.json`)
    continue
  }
  for (const integrity of pkg.integrity?.split(/\s+/) ?? []) {
    const at = integrity.indexOf('-')
    const algorithm = integrity.slice(0, at)
    if (source[algorithm] !== Buffer.from(integrity.slice(at + 1), 'base64').toString('hex')) {
      problems.push(`web/package-lock.json: ${name} ${pkg.version} has another ${algorithm} in node-sources.json`)
    }
  }
}

// flatpak-node-generator run on Windows writes its paths and commands with
// backslashes, which the Linux build reads as part of a file name.
for (const [file, sources] of [['node-sources.json', node], ['go-sources.json', JSON.parse(read('flatpak/go-sources.json'))]]) {
  for (const source of sources) {
    for (const value of [source.dest, source['dest-filename'], ...(source.commands ?? [])]) {
      if (value?.includes('\\')) problems.push(`flatpak/${file}: a Windows path: ${value}`)
    }
  }
}

// The proxy writes an upper-case letter in a module path or version as '!'
// and its lower-case form.
const escape = (path) => path.replace(/[A-Z]/g, (c) => `!${c.toLowerCase()}`)
const proxy = 'https://proxy.golang.org/'
const fetched = new Map()
for (const { url, dest, 'dest-filename': name } of JSON.parse(read('flatpak/go-sources.json'))) {
  const m = url.startsWith(proxy) && url.slice(proxy.length).match(/^(.+)\/@v\/(.+)\.(mod|zip)$/)
  if (!m) continue
  // go looks for the file under the path the proxy serves it at.
  if (`${dest}/${name}` !== `gomod/${url.slice(proxy.length)}`) {
    problems.push(`flatpak/go-sources.json: ${url} is saved as ${dest}/${name}`)
  }
  const [, path, version, kind] = m
  if (!fetched.has(path)) fetched.set(path, { mod: new Set(), zip: new Set() })
  fetched.get(path)[kind].add(version)
}

const gomod = read('desktop/go.mod').replace(/\/\/.*$/gm, '')
const replaced = new Map()
for (const [, from, to, version] of gomod.matchAll(/^replace\s+(\S+)\s+=>\s+(\S+)(?:\s+(\S+))?\s*$/gm)) {
  replaced.set(from, version ? { path: to, version } : null)
}
const required = []
for (const [, block] of gomod.matchAll(/^require\s*\(([^)]*)\)/gm)) {
  for (const line of block.split('\n')) {
    const [path, version] = line.trim().split(/\s+/)
    if (version) required.push({ path, version })
  }
}
for (const [, path, version] of gomod.matchAll(/^require\s+([^\s(]+)\s+(\S+)/gm)) required.push({ path, version })

for (const req of required) {
  if (replaced.has(req.path) && !replaced.get(req.path)) continue
  const { path, version } = replaced.get(req.path) ?? req
  const have = fetched.get(escape(path))
  if (!have) continue
  for (const kind of ['mod', 'zip']) {
    if (have[kind].size && !have[kind].has(escape(version))) {
      problems.push(`desktop/go.mod: ${path} ${version} has no .${kind} in go-sources.json`)
    }
  }
}

// The modules the Flatpak build loads packages from, as update-sources.mjs
// asks for them. One replaced by a local folder has no version and is never
// fetched.
const loaded = new Map()
const format = '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{with .Replace}} {{.Path}} {{.Version}}{{end}}{{end}}{{end}}'
for (const arch of ['amd64', 'arm64']) {
  const res = spawnSync('go', ['list', '-deps', '-tags', 'production,gtk3', '-f', format, './...'], {
    cwd: join(root, 'desktop'),
    encoding: 'utf8',
    env: { ...process.env, GOOS: 'linux', GOARCH: arch, CGO_ENABLED: '1' },
  })
  if (res.error || res.status !== 0) {
    console.error(`check-sources: go list for linux/${arch} failed: ${res.error?.message ?? res.stderr}`)
    process.exit(1)
  }
  for (const line of res.stdout.split(/\r?\n/)) {
    const fields = line.trim().split(/\s+/)
    if (fields.length !== 2 && fields.length !== 4) continue
    const [path, version] = fields.slice(-2)
    loaded.set(`${path} ${version}`, { path, version })
  }
}
for (const { path, version } of loaded.values()) {
  const have = fetched.get(escape(path))
  for (const kind of ['mod', 'zip']) {
    if (!have?.[kind].has(escape(version))) {
      problems.push(`desktop: the Linux build loads ${path} ${version}, which has no .${kind} in go-sources.json`)
    }
  }
}

if (problems.length) {
  console.error(`check-sources: ${problems.length} problem(s). Run \`node flatpak/update-sources.mjs\` on Linux and commit both JSON files.`)
  for (const p of problems) console.error(`  ${p}`)
  process.exit(1)
}
console.log('ok: the Flatpak sources hold every npm package in the lock file and every Go module version the desktop build fetches')

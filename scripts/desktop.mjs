// Builds the desktop app for the system it runs on, the way CI does.
//
//     node scripts/desktop.mjs [--arch amd64|arm64] [--installer] [--appimage] [--updatetest]
//
// Windows gets KnightLoader.exe, macOS KnightLoader.app holding one binary for
// both architectures, and Linux the bare binary, all in desktop/build/bin.
// With --installer, Windows and Linux also get their installer in
// desktop/build/installer. With --appimage, Linux gets an AppImage in
// desktop/build/bin in place of the bare binary.
//
// The version is the tag on a tag build and KL_VERSION when it is set. Any
// other build is "dev", which never updates itself.
//
// RARLAB's UnRAR comes with the program where RARLAB builds one for the target,
// pinned with its checksum in desktop/unrar.json: Windows, Linux on x86-64 and
// macOS on Apple silicon, in the installer beside the program and in the macOS
// bundle in Contents/MacOS. Elsewhere RAR sets go to the built-in reader. Its
// licence allows it inside other software and travels with it. The zips of
// Windows and Linux stay the program alone, since every installed copy updates
// itself from them (internal/update) and refuses one that holds anything else.
// Such a copy brings the UnRAR beside it up to the pin itself
// (desktop/unrarpin.go).
// The AppImage goes without UnRAR too, as the Linux zip does.
//
// yt-dlp, ffmpeg and Deno are fetched into the data folder, by the installer
// on Windows and Linux and by the first start everywhere else, so that the app
// keeps each of them current itself.
//
// --updatetest builds with the updatetest tag (desktop/updatetest.go). Its
// installer puts "KnightLoader Test" beside a real installation, so the
// updates can be tried against a local stand-in for GitHub.
//
// The interface is not built here: web/dist is committed and embedded through
// the server module, as in the container build. Wails' generated files
// (manifest, version resource, Info.plist, the installer's helper macros, the
// icons) are written into desktop/build on every run and ignored by git.
//
// The Mac icon is an Icon Composer document that only Xcode 26 or later can
// compile, so the macOS build needs the whole of Xcode rather than its command
// line tools.

import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { chmodSync, cpSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { basename, dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = dirname(dirname(fileURLToPath(import.meta.url)))
const desktop = join(root, 'desktop')
const bin = join(desktop, 'build', 'bin')

const args = process.argv.slice(2)
const option = (name) => {
  const at = args.indexOf(name)
  return at >= 0 ? args[at + 1] : undefined
}
const hostArch = process.arch === 'arm64' ? 'arm64' : 'amd64'
const arch = option('--arch') ?? hostArch
const installer = args.includes('--installer')
const appimage = args.includes('--appimage')
const updatetest = args.includes('--updatetest')
const tags = (extra = '') => (updatetest ? 'production,updatetest' : 'production') + extra

const tagged = process.env.GITHUB_REF?.startsWith('refs/tags/v') ? process.env.GITHUB_REF_NAME : ''
const version = tagged || process.env.KL_VERSION || 'dev'
// NSIS, the version resource and Info.plist take numbers only, so a dev
// build gets 0.0.0.
const numbers = /^v?(\d+\.\d+\.\d+)$/.exec(version)?.[1] ?? '0.0.0'

// The DLC service key comes from the KL_DLC_KEY and KL_DLC_IV secrets in a
// release build and is absent everywhere else (docs/decisions.md).
const dlcKey = process.env.KL_DLC_KEY?.trim() ?? ''
const dlcIV = process.env.KL_DLC_IV?.trim() ?? ''
if ((dlcKey || dlcIV) && (dlcKey.length !== 16 || dlcIV.length !== 16)) {
  console.error('the DLC key and IV must be 16 characters each')
  process.exit(1)
}
const dlcFlags = dlcKey && dlcIV
  ? `-X github.com/junkerderprovinz/knightloader/internal/container.dlcKey=${dlcKey} -X github.com/junkerderprovinz/knightloader/internal/container.dlcIV=${dlcIV}`
  : ''

function redact(text) {
  for (const secret of [dlcKey, dlcIV]) {
    if (secret) text = text.split(secret).join('***')
  }
  return text
}

function run(command, commandArgs, { cwd = desktop, env = {} } = {}) {
  const res = spawnSync(command, commandArgs, { cwd, stdio: 'inherit', env: { ...process.env, ...env } })
  if (res.status !== 0) {
    console.error(redact(`failed: ${command} ${commandArgs.join(' ')}`))
    process.exit(res.status ?? 1)
  }
}

async function download(url) {
  const res = await fetch(url)
  if (!res.ok) {
    console.error(`${url}: ${res.status} ${res.statusText}`)
    process.exit(1)
  }
  return Buffer.from(await res.arrayBuffer())
}

// downloadPinned fetches pin.url and stops the build unless it is the file
// whose checksum the pin in file names.
async function downloadPinned(pin, file) {
  const data = await download(pin.url)
  const sum = createHash('sha256').update(data).digest('hex')
  if (sum !== pin.sha256) {
    console.error(`${pin.url} has checksum ${sum}, ${file} says ${pin.sha256}`)
    process.exit(1)
  }
  return data
}

const unrarPins = JSON.parse(readFileSync(join(desktop, 'unrar.json'), 'utf8'))
const unrarName = process.platform === 'win32' ? 'UnRAR.exe' : 'unrar'

// fetchUnrar returns the verified program and its licence for the target, or
// null where RARLAB builds none. Windows' UnRAR is taken from the WinRAR
// package of the same version, the one with a fixed address, which 7-Zip
// opens; the others are tarballs.
async function fetchUnrar() {
  const key = process.platform === 'win32' ? 'windows' : `${process.platform}-${arch}`
  const pin = unrarPins[key]
  if (!pin) return null
  const dir = join(desktop, 'build', 'unrar', key, pin.sha256.slice(0, 12))
  const program = join(dir, pin.program)
  const licence = join(dir, pin.licence)
  if (existsSync(program) && existsSync(licence)) return { program, licence }
  const data = await downloadPinned(pin, 'desktop/unrar.json')
  rmSync(dir, { recursive: true, force: true })
  mkdirSync(dir, { recursive: true })
  const packed = join(dir, basename(new URL(pin.url).pathname))
  writeFileSync(packed, data)
  if (process.platform === 'win32') run('7z', ['x', '-y', `-o${dir}`, packed])
  else run('tar', ['-xzf', packed, '-C', dir])
  rmSync(packed)
  return { program, licence }
}

// placeUnrar puts the program in dir and its licence in licenceDir, which in
// the macOS bundle is Resources: code signing wants nothing but code in MacOS.
function placeUnrar(unrar, dir, licenceDir = dir) {
  if (!unrar) return
  cpSync(unrar.program, join(dir, unrarName))
  chmodSync(join(dir, unrarName), 0o755)
  cpSync(unrar.licence, join(licenceDir, 'UnRAR-license.txt'))
}

// checkUnrar starts the UnRAR in dir where this machine can run it, and wants
// its banner back.
function checkUnrar(unrar, dir) {
  if (!unrar || arch !== hostArch) return
  const res = spawnSync(join(dir, unrarName), [], { encoding: 'utf8' })
  if (!/UNRAR \d/.test(res.stdout ?? '')) {
    console.error(`${join(dir, unrarName)} printed ${JSON.stringify(res.stdout?.slice(0, 80))}`)
    console.error(res.error ?? res.stderr)
    process.exit(1)
  }
}

// The PommelPorter the installer is built against, which the Components card
// lists; the program itself does not link it.
const pommelporter = readFileSync(join(desktop, 'installer', 'go.mod'), 'utf8').match(
  /^\s*github\.com\/junkerderprovinz\/pommelporter (v\S+)/m,
)?.[1]
if (!pommelporter) {
  console.error('desktop/installer/go.mod names no PommelPorter version')
  process.exit(1)
}

function goBuild(out, { goos, goarch, cgo, tags, ldflags = '', env = {} }) {
  const info = 'github.com/junkerderprovinz/knightloader/internal/buildinfo'
  run('go', [
    'build', '-tags', tags, '-trimpath', '-buildvcs=false',
    '-ldflags', `-s -w ${ldflags} ${dlcFlags} -X ${info}.Version=${version} -X ${info}.Installer=${pommelporter}`,
    '-o', out, '.',
  ], { env: { GOOS: goos, GOARCH: goarch, CGO_ENABLED: cgo, ...env } })
}

// buildInstaller builds desktop/installer around the program at exe and
// UnRAR, into desktop/build/installer so the zips of desktop/build/bin stay the
// program alone. An updatetest installer installs as "KnightLoader Test".
function buildInstaller(exe, unrar, name, { goos, cgo, tags, ldflags = '' }) {
  const payload = join(desktop, 'installer', 'payload')
  rmSync(payload, { recursive: true, force: true })
  mkdirSync(payload, { recursive: true })
  cpSync(exe, join(payload, basename(exe)))
  placeUnrar(unrar, payload)
  checkUnrar(unrar, payload)
  // The installer fetches qBittorrent from the release of the version it
  // installs, which it learns from buildinfo as the program does.
  const vars = [`-X main.version=${numbers}`, `-X github.com/junkerderprovinz/knightloader/internal/buildinfo.Version=${version}`]
  if (updatetest) vars.push("-X 'main.name=KnightLoader Test'", '-X main.id=com.junkerderprovinz.knightloader.test')
  try {
    run('go', [
      'build', '-tags', tags, '-trimpath', '-buildvcs=false',
      '-ldflags', `-s -w ${ldflags} ${vars.join(' ')}`,
      '-o', join(desktop, 'build', 'installer', name), '.',
    ], { cwd: join(desktop, 'installer'), env: { GOOS: goos, GOARCH: arch, CGO_ENABLED: cgo } })
  } finally {
    rmSync(payload, { recursive: true, force: true })
  }
}

// buildAppImage packs the program at exe with the GTK and WebKitGTK it links
// against into desktop/build/bin, through Wails and linuxdeploy, and removes the
// bare program so the artifact holds the AppImage alone. Both of them would
// fetch the newest build of what they need, so the pinned ones are put where
// they look first.
async function buildAppImage(exe) {
  const dir = join(desktop, 'build', 'appimage')
  rmSync(dir, { recursive: true, force: true })
  mkdirSync(dir, { recursive: true })
  const icon = join(dir, 'KnightLoader.png')
  cpSync(join(desktop, 'build', 'appicon.png'), icon)
  const entry = join(dir, 'com.junkerderprovinz.knightloader.desktop')
  writeFileSync(entry, [
    '[Desktop Entry]',
    'Type=Application',
    'Name=KnightLoader',
    'GenericName=Download Manager',
    'Comment=Download from hosters, debrid services, Usenet and torrents in one queue',
    'Exec=KnightLoader',
    'Icon=KnightLoader',
    'Terminal=false',
    'Categories=Network;FileTransfer;',
    'Keywords=download;downloader;debrid;usenet;torrent;hoster;',
    'StartupNotify=true',
    'StartupWMClass=KnightLoader',
    'SingleMainWindow=true',
    '',
  ].join('\n'))
  const pins = JSON.parse(readFileSync(join(desktop, 'appimage.json'), 'utf8'))[arch]
  const build = join(dir, 'build')
  const runtime = join(dir, 'runtime')
  mkdirSync(build)
  writeFileSync(join(build, basename(new URL(pins.linuxdeploy.url).pathname)), await downloadPinned(pins.linuxdeploy, 'desktop/appimage.json'))
  writeFileSync(runtime, await downloadPinned(pins.runtime, 'desktop/appimage.json'))
  run('wails3', [
    'generate', 'appimage', '-binary', exe, '-icon', icon, '-desktopfile', entry,
    '-outputdir', bin, '-builddir', build,
  ], { env: { LDAI_RUNTIME_FILE: runtime } })
  rmSync(exe)
  rmSync(dir, { recursive: true, force: true })
}

// Wails writes its version resource under language 0000, which Windows does
// not read, and the properties dialog would show every string blank.
function writeWindowsVersion() {
  const info = {
    fixed: { file_version: `${numbers}.0`, product_version: `${numbers}.0` },
    info: {
      '0409': {
        ProductVersion: version,
        CompanyName: 'junkerderprovinz',
        FileDescription: 'KnightLoader',
        LegalCopyright: '',
        ProductName: 'KnightLoader',
        Comments: 'Self-hosted, cross-platform download manager',
        InternalName: version,
      },
    },
  }
  writeFileSync(join(desktop, 'build', 'windows', 'info.json'), JSON.stringify(info, null, '\t') + '\n')
}

// Xcode draws the Mac icon from desktop/build/appicon.icon: the layers in
// Assets.car for macOS 26 and later, and flat renderings of them for the
// systems before it, there and in the .icns that Info.plist names.
function compileMacIcon(resources, minimumSystem) {
  run('xcrun', [
    'actool', 'build/appicon.icon', '--compile', resources, '--app-icon', 'appicon',
    '--platform', 'macosx', '--target-device', 'mac', '--minimum-deployment-target', minimumSystem,
    '--output-partial-info-plist', join(desktop, 'build', 'darwin', 'icon.plist'),
    '--output-format', 'human-readable-text', '--warnings', '--errors',
  ])
  // An Xcode that does not know the format can leave files out and still
  // report success.
  for (const file of ['Assets.car', 'appicon.icns']) {
    if (!existsSync(join(resources, file))) {
      console.error(`actool wrote no ${file}; the Mac icon needs Xcode 26 or later`)
      process.exit(1)
    }
  }
  renameSync(join(resources, 'appicon.icns'), join(resources, 'icons.icns'))
}

console.log(`building KnightLoader ${version}, ${dlcFlags ? 'with' : 'without'} the DLC key`)
const unrar = await fetchUnrar()

rmSync(bin, { recursive: true, force: true })
rmSync(join(desktop, 'build', 'installer'), { recursive: true, force: true })
mkdirSync(bin, { recursive: true })

run('wails3', [
  'update', 'build-assets', '-silent',
  '-name', 'KnightLoader', '-binaryname', 'KnightLoader',
  '-config', 'build/config.yml', '-dir', 'build',
  '-productversion', numbers,
])
run('wails3', [
  'generate', 'icons', '-input', 'build/appicon.png',
  '-windowsfilename', 'build/windows/icon.ico', '-macfilename', '',
])
// Wails scales every frame of its .ico down from the one large PNG. The
// committed one has each size drawn for itself, the logo the full height of
// the frame; see .github/assets/gen-appicon.mjs.
cpSync(join(desktop, 'build', 'appicon.ico'), join(desktop, 'build', 'windows', 'icon.ico'))

if (process.platform === 'win32') {
  writeWindowsVersion()
  const syso = join(desktop, `wails_windows_${arch}.syso`)
  run('wails3', [
    'generate', 'syso', '-arch', arch, '-icon', 'build/windows/icon.ico',
    '-manifest', 'build/windows/wails.exe.manifest', '-info', 'build/windows/info.json', '-out', syso,
  ])
  const exe = join(bin, 'KnightLoader.exe')
  try {
    // WebView2 needs no cgo, so the ARM64 build is cross-compiled on an x64
    // runner without an ARM64 C compiler.
    goBuild(exe, { goos: 'windows', goarch: arch, cgo: '0', tags: tags(), ldflags: '-H windowsgui' })
  } finally {
    // Go links every .syso in the package, and one left behind would end up in
    // the next build for the other architecture.
    rmSync(syso, { force: true })
  }

  if (installer) {
    const syso = join(desktop, 'installer', `installer_windows_${arch}.syso`)
    run('wails3', [
      'generate', 'syso', '-arch', arch, '-icon', 'build/windows/icon.ico',
      '-manifest', 'installer/installer.manifest', '-info', 'build/windows/info.json', '-out', syso,
    ])
    try {
      buildInstaller(exe, unrar, `KnightLoader-${arch}-installer.exe`, { goos: 'windows', cgo: '0', tags: '', ldflags: '-H windowsgui' })
    } finally {
      rmSync(syso, { force: true })
    }
  }
} else if (process.platform === 'darwin') {
  // Both architectures in one binary, so one download serves every Mac. The
  // deployment target matches what Wails' own template builds for.
  const minimumSystem = '12.0'
  const minimumFlag = `-mmacosx-version-min=${minimumSystem}`
  const mac = { MACOSX_DEPLOYMENT_TARGET: minimumSystem, CGO_CFLAGS: minimumFlag, CGO_LDFLAGS: minimumFlag }
  for (const a of ['amd64', 'arm64']) {
    goBuild(join(bin, `KnightLoader-${a}`), { goos: 'darwin', goarch: a, cgo: '1', tags: tags(), env: mac })
  }
  const app = join(bin, 'KnightLoader.app', 'Contents')
  mkdirSync(join(app, 'MacOS'), { recursive: true })
  mkdirSync(join(app, 'Resources'), { recursive: true })
  run('lipo', ['-create', '-output', join(app, 'MacOS', 'KnightLoader'), join(bin, 'KnightLoader-amd64'), join(bin, 'KnightLoader-arm64')])
  rmSync(join(bin, 'KnightLoader-amd64'))
  rmSync(join(bin, 'KnightLoader-arm64'))
  compileMacIcon(join(app, 'Resources'), minimumSystem)
  cpSync(join(desktop, 'build', 'darwin', 'Info.plist'), join(app, 'Info.plist'))
  placeUnrar(unrar, join(app, 'MacOS'), join(app, 'Resources'))
  // An ad-hoc signature over the whole bundle, as Wails' own template does:
  // Apple Silicon refuses to start code that carries none. UnRAR is signed
  // with it, and runs once afterwards to show it still starts.
  run('codesign', ['--force', '--deep', '--sign', '-', join(bin, 'KnightLoader.app')])
  checkUnrar(unrar, join(app, 'MacOS'))
} else {
  // GTK 3 and WebKitGTK 4.1, which every current distribution ships and which
  // the Wails 2 builds already needed. Wails does not cross-compile to Linux,
  // so the ARM64 build runs on an ARM64 runner.
  goBuild(join(bin, 'KnightLoader'), { goos: 'linux', goarch: arch, cgo: '1', tags: tags(',gtk3') })
  if (installer) {
    buildInstaller(join(bin, 'KnightLoader'), unrar, `KnightLoader-${arch}-installer`, { goos: 'linux', cgo: '1', tags: 'gtk3' })
  }
  if (appimage) {
    await buildAppImage(join(bin, 'KnightLoader'))
  }
}

console.log(`done: ${version}`)

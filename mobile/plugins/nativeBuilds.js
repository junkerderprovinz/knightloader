const fs = require('fs');
const path = require('path');

const GRADLE_FILES = ['build.gradle', 'build.gradle.kts'];

function readJson(file) {
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}

function nameOf(dir) {
  const pkg = path.join(dir, 'package.json');
  return (fs.existsSync(pkg) && readJson(pkg).name) || path.basename(dir);
}

// Every package directory under node_modules, nested ones included, since
// Expo links modules from anywhere in the tree.
function* packagesIn(nodeModules) {
  if (!fs.existsSync(nodeModules)) return;
  for (const entry of fs.readdirSync(nodeModules)) {
    if (entry.startsWith('.')) continue;
    const dir = path.join(nodeModules, entry);
    const dirs = entry.startsWith('@') ? fs.readdirSync(dir).map((scoped) => path.join(dir, scoped)) : [dir];
    for (const pkg of dirs) {
      if (!fs.statSync(pkg).isDirectory()) continue;
      yield pkg;
      yield* packagesIn(path.join(pkg, 'node_modules'));
    }
  }
}

// The Android projects of an Expo module, where expo-module.config.json says
// they are.
function expoProjects(dir) {
  const config = path.join(dir, 'expo-module.config.json');
  if (!fs.existsSync(config)) return [];
  const { platforms = [], android = {} } = readJson(config);
  if (!platforms.includes('android')) return [];
  return [android.path ?? 'android', ...(android.projects ?? []).map((project) => project.path)];
}

/**
 * missingNativeBuilds lists the Android projects autolinking would leave out
 * without a word: those of the app's own dependencies and of every Expo
 * module, local ones in modules/ included, whose folder is there but holds
 * no Gradle file.
 */
function missingNativeBuilds(root) {
  const { dependencies = {}, devDependencies = {} } = readJson(path.join(root, 'package.json'));
  const candidates = [];
  for (const name of Object.keys({ ...dependencies, ...devDependencies })) {
    candidates.push({ dir: path.join(root, 'node_modules', name), project: 'android' });
  }
  const local = path.join(root, 'modules');
  const localModules = fs.existsSync(local) ? fs.readdirSync(local).map((entry) => path.join(local, entry)) : [];
  for (const dir of [...packagesIn(path.join(root, 'node_modules')), ...localModules]) {
    for (const project of expoProjects(dir)) candidates.push({ dir, project });
  }

  const seen = new Set();
  const missing = [];
  for (const { dir, project } of candidates) {
    const projectDir = path.join(dir, project);
    if (seen.has(projectDir)) continue;
    seen.add(projectDir);
    if (!fs.existsSync(projectDir) || GRADLE_FILES.some((file) => fs.existsSync(path.join(projectDir, file)))) continue;
    missing.push(`${nameOf(dir)} has an ${project} folder but no build.gradle, so its native code would be left out of the app.`);
  }
  return missing.sort();
}

module.exports = { missingNativeBuilds };

if (require.main === module) {
  const missing = missingNativeBuilds(path.join(__dirname, '..'));
  if (missing.length) {
    console.error(missing.join('\n'));
    process.exit(1);
  }
}

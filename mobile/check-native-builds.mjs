// A native module whose Gradle file is missing stops the Android build.
//
// Autolinking skips a package whose android folder has no build.gradle
// without a word, so Gradle builds an APK without that package's classes and
// libraries, and the app closes on start. F-Droid's scanner deletes Gradle
// files it does not trust after prebuild has run, so plugins/nativeBuilds.js
// looks at the tree from settings.gradle, where Gradle reads it before
// autolinking, and plugins/withNativeBuildCheck.js puts that call there.
//
// The check runs the plugin over the settings.gradle prebuild starts from,
// then runs the command it adds the way Gradle would, on a small tree with
// and without its Gradle files and on the installed node_modules.
//
// Run by hand and by CI, from mobile/: `node check-native-builds.mjs`
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);
const problems = [];
const fail = (why) => problems.push(why);

const app = JSON.parse(readFileSync(join(here, 'app.json'), 'utf8'));
const plugins = app.expo.plugins.map((p) => (Array.isArray(p) ? p[0] : p));
if (!plugins.includes('./plugins/withNativeBuildCheck')) fail('app.json does not run withNativeBuildCheck, so a module without its Gradle file is left out of the APK');

const { addNativeBuildCheck } = require('./plugins/withNativeBuildCheck.js');
const template = execFileSync('tar', ['xzOf', join('node_modules', 'expo', 'template.tgz'), 'package/android/settings.gradle'], { cwd: here, encoding: 'utf8' });
const settings = addNativeBuildCheck(template, '../plugins/nativeBuilds.js');
if (addNativeBuildCheck(settings, '../plugins/nativeBuilds.js') !== settings) fail('running prebuild twice adds the check twice');
const call = settings.indexOf('nativeBuilds.js');
for (const autolink of ['autolinkLibrariesFromCommand', 'useExpoModules()']) {
  if (call < 0 || call > settings.indexOf(autolink)) fail(`settings.gradle reaches ${autolink} before it looks for missing Gradle files`);
}
if (!/if \(\w+\.result\.get\(\)\.exitValue != 0\) \{\s*throw new GradleException\(/.test(settings)) fail('settings.gradle does not fail when the look finds a missing Gradle file');
const args = [...(settings.match(/commandLine\(([^)]*)\)\s*ignoreExitValue/)?.[1] ?? '').matchAll(/"([^"]*)"/g)].map((m) => m[1]);
if (args[0] !== 'node') fail(`settings.gradle runs ${JSON.stringify(args)} rather than node`);

// Runs the command settings.gradle runs, from android/ like Gradle does.
const gradleLook = (root) => {
  const run = spawnSync(args[0], args.slice(1), { cwd: join(root, 'android'), encoding: 'utf8' });
  return { status: run.status, said: run.stderr.trim() };
};

const put = (root, file, text = '') => {
  mkdirSync(dirname(join(root, file)), { recursive: true });
  writeFileSync(join(root, file), text);
};

const root = mkdtempSync(join(tmpdir(), 'native-builds-'));
try {
  put(root, 'plugins/.keep');
  copyFileSync(join(here, 'plugins', 'nativeBuilds.js'), join(root, 'plugins', 'nativeBuilds.js'));
  put(root, 'android/.keep');
  put(root, 'package.json', JSON.stringify({ dependencies: { 'react-native-svg': '1', '@scope/native': '1', 'plain-js': '1' }, devDependencies: { 'dev-native': '1' } }));
  put(root, 'node_modules/react-native-svg/package.json', JSON.stringify({ name: 'react-native-svg' }));
  put(root, 'node_modules/react-native-svg/android/build.gradle');
  put(root, 'node_modules/react-native-svg/android/src/main/AndroidManifest.xml');
  put(root, 'node_modules/@scope/native/package.json', JSON.stringify({ name: '@scope/native' }));
  put(root, 'node_modules/@scope/native/android/build.gradle.kts');
  put(root, 'node_modules/plain-js/package.json', JSON.stringify({ name: 'plain-js' }));
  put(root, 'node_modules/dev-native/package.json', JSON.stringify({ name: 'dev-native' }));
  put(root, 'node_modules/dev-native/android/build.gradle');
  put(root, 'node_modules/expo-deep/package.json', JSON.stringify({ name: 'expo-deep' }));
  put(root, 'node_modules/expo-deep/node_modules/expo-inner/package.json', JSON.stringify({ name: 'expo-inner' }));
  put(root, 'node_modules/expo-deep/node_modules/expo-inner/expo-module.config.json', JSON.stringify({ platforms: ['android'] }));
  put(root, 'node_modules/expo-deep/node_modules/expo-inner/android/build.gradle');
  put(root, 'node_modules/expo-split/package.json', JSON.stringify({ name: 'expo-split' }));
  put(root, 'node_modules/expo-split/expo-module.config.json', JSON.stringify({ platforms: ['android'], android: { projects: [{ name: 'expo-split-extra', path: 'android-extra' }] } }));
  put(root, 'node_modules/expo-split/android/build.gradle');
  put(root, 'node_modules/expo-split/android-extra/build.gradle');
  put(root, 'node_modules/expo-ios-only/package.json', JSON.stringify({ name: 'expo-ios-only' }));
  put(root, 'node_modules/expo-ios-only/expo-module.config.json', JSON.stringify({ platforms: ['ios'] }));
  put(root, 'node_modules/expo-ios-only/android/README.md');
  put(root, 'node_modules/js-with-android-folder/package.json', JSON.stringify({ name: 'js-with-android-folder' }));
  put(root, 'node_modules/js-with-android-folder/android/notes.txt');
  put(root, 'modules/local-thing/expo-module.config.json', JSON.stringify({ platforms: ['android'] }));
  put(root, 'modules/local-thing/android/build.gradle');

  const healthy = gradleLook(root);
  if (healthy.status !== 0) fail(`a tree with every Gradle file stops the build: ${healthy.said}`);

  for (const file of [
    'node_modules/react-native-svg/android/build.gradle',
    'node_modules/@scope/native/android/build.gradle.kts',
    'node_modules/dev-native/android/build.gradle',
    'node_modules/expo-deep/node_modules/expo-inner/android/build.gradle',
    'node_modules/expo-split/android-extra/build.gradle',
    'modules/local-thing/android/build.gradle',
  ]) {
    rmSync(join(root, file));
  }
  const broken = gradleLook(root);
  if (broken.status === 0) fail('a tree with missing Gradle files builds on');
  const want = [
    '@scope/native has an android folder but no build.gradle, so its native code would be left out of the app.',
    'dev-native has an android folder but no build.gradle, so its native code would be left out of the app.',
    'expo-inner has an android folder but no build.gradle, so its native code would be left out of the app.',
    'expo-split has an android-extra folder but no build.gradle, so its native code would be left out of the app.',
    'local-thing has an android folder but no build.gradle, so its native code would be left out of the app.',
    'react-native-svg has an android folder but no build.gradle, so its native code would be left out of the app.',
  ];
  const said = broken.said.split('\n');
  for (const line of want) if (!said.includes(line)) fail(`the build does not say: ${line}\nit said: ${broken.said}`);
  for (const name of ['plain-js', 'expo-ios-only', 'js-with-android-folder']) {
    if (broken.said.includes(name)) fail(`${name} has no Android project to link, yet the build names it`);
  }
} finally {
  rmSync(root, { recursive: true, force: true });
}

// The installed modules, run with the real script, so a new dependency that
// keeps its Gradle file elsewhere shows up here rather than on F-Droid.
const installed = spawnSync('node', [join(here, 'plugins', 'nativeBuilds.js')], { encoding: 'utf8' });
if (installed.status !== 0) fail(`the installed node_modules stop the build: ${installed.stderr.trim()}`);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: a native module without its Gradle file stops the Android build, and today\'s modules pass');

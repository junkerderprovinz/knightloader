const path = require('path');
const { withSettingsGradle } = require('expo/config-plugins');

const ANCHOR = 'extensions.configure(com.facebook.react.ReactSettingsExtension)';

/** addNativeBuildCheck makes settings.gradle run nativeBuilds.js before autolinking and stop the build when it names a package. */
function addNativeBuildCheck(src, script) {
  if (src.includes('nativeBuilds.js')) return src;
  if (!src.includes(ANCHOR)) {
    throw new Error('withNativeBuildCheck: settings.gradle does not configure autolinking where this plugin expects it');
  }
  return src.replace(
    ANCHOR,
    `def nativeBuilds = providers.exec {
  workingDir(rootDir)
  commandLine("node", "${script}")
  ignoreExitValue = true
}
if (nativeBuilds.result.get().exitValue != 0) {
  throw new GradleException(nativeBuilds.standardError.asText.get().trim())
}

${ANCHOR}`,
  );
}

// The look runs in Gradle rather than here because F-Droid's scanner deletes
// files after prebuild and before the build.
module.exports = function withNativeBuildCheck(config) {
  return withSettingsGradle(config, (cfg) => {
    if (cfg.modResults.language !== 'groovy') throw new Error('withNativeBuildCheck: settings.gradle is not Groovy');
    const script = path.relative(cfg.modRequest.platformProjectRoot, path.join(__dirname, 'nativeBuilds.js')).split(path.sep).join('/');
    cfg.modResults.contents = addNativeBuildCheck(cfg.modResults.contents, script);
    return cfg;
  });
};
module.exports.addNativeBuildCheck = addNativeBuildCheck;

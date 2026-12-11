// src/vendor/glimstone.js is the glimstone.js of GlimStone's plugin zip, the
// release GLIMSTONE_VERSION in src/appearance.js names, pinned by hash so the
// add-on stores review the file GlimStone published and nothing edited into it.
//
// Run by CI and by hand: `node extension/check-glimstone-vendor.mjs`.
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];

const RELEASES = {
  '5.0.9': '4d1a7a5c2c2de0ccf9654e7bf197915e046648261debeadda13ae26afeb9224b',
  '5.1.0': 'd476442a25129bc2838f5e86d3cf00490dbd52ce189a76e7285e391ecc3d8c8f',
  '5.1.1': '8a1a088265eb04e2121405335f7be566ed15e3f282aca4b743547cfe3626716d',
  '5.1.2': 'a066af9b5656cd091adfe2ab05e00c8357419c697fef7856bf5b48f4af3184a4',
};

const version = readFileSync(join(here, 'src', 'appearance.js'), 'utf8').match(/const GLIMSTONE_VERSION = '([^']+)'/)?.[1];
const bundle = readFileSync(join(here, 'src', 'vendor', 'glimstone.js'));
const got = createHash('sha256').update(bundle).digest('hex');
if (!version) problems.push('src/appearance.js: no GLIMSTONE_VERSION');
else if (!RELEASES[version]) problems.push(`check-glimstone-vendor.mjs: no hash for GlimStone ${version} - add the plugin zip's glimstone.js hash`);
else if (got !== RELEASES[version]) {
  problems.push(`src/vendor/glimstone.js: sha256 ${got} is not GlimStone ${version}'s glimstone.js - bundle the published file unmodified`);
}

if (problems.length) {
  for (const p of problems) console.error(p);
  process.exit(1);
}
console.log(`src/vendor/glimstone.js is GlimStone ${version}'s glimstone.js`);

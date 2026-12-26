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
  '5.2.0': 'f1c69a7f98318f0d26332e74b6fb1bbd57a08694f721a62fa57ee567bb75b750',
  '5.2.1': '37722483194b573750de0ec0cb0d2f65ac6579d5658d5e97a5d46f20da2fc871',
  '5.2.2': '6822ca59ed29a2876abe25d864676a8aa6c5d25348a4598be7bcdcfd47a72471',
  '5.2.3': 'd3bccbcbef3e44a2d9a62f1d74179a788ba5d7abb6415355c5ff23a6b8400b9b',
  '5.3.0': '410f3e771d9ac49176faf5cfa15ac058ab353d7e25f800841a1a52be1491f22e',
  '5.3.1': 'd53b1a2e9b73cbe8046969d78888f97cabc51c13070660c992f158938daf31cb',
  '5.3.2': 'd59ddec9fdbff3a160cf2cd09f8a072055af267f27c07d71fbcde1454d0898db',
  '5.3.3': '1bd590e606dc78e303b0382fb8a6b442dbb7661575c1e7187a8ebb3f6cbcbe84',
  '5.3.4': 'ec9b6a5ea18a3d55c85f3e5d89d17182b05cf9d0135b6e434341e1bcff191c2b',
  '5.3.5': 'd8abdcd1290bb5bde67dcfb45c73ade128a2c25e5e7bf9213b02935a739a6cc6',
  '5.3.6': '9a78272eefa48c05d8cc6bb3097a23d13396bacb2ddce79156707a27f8e8d08f',
  '5.4.0': 'e824d58c8c49e5f3ae5d1810f0730736317ce539c974f2a90a0347382ade336c',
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

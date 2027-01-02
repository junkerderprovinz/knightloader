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
  '5.4.1': '3a935008ada9410145de188ba42b09cf4b6fe57fa44abdf2de7bf81087c6ebd3',
  '5.4.2': '62f32fed99c3878aadd3e1000afc221f736c3240107a4d88023813556e2d1339',
  '5.4.3': 'fb8f543534741edd6c3b3763ceb9ffe003c257ebe31aa8f22013c22c36dd66f7',
  '5.4.4': 'b7e125e4935ffbf13b9dc0af3adfe6e4569904013f60cc8ed3460b25f975bb02',
  '5.4.5': 'dafc5bd1c42110500d8e9595bb289d278ffa099206c0a5058118cd893ac68d6c',
  '5.4.6': 'a8cca3d966b4c9a1ba2f6e898cbdb36121af778ae3ec4594edafbfdc4d653b06',
  '5.4.7': 'd267e03e86c8d76ed7af4ba5f1434b49992b3e6047a9550b4d1e22cc2cff2c17',
  '5.4.8': '41a7e7f1a179e0b502bdb8d26d0e3a64d86436e54e2bc052661c096b221a05ef',
  '5.4.9': '016e10cc1172b803b64e7d26bdab652203f05d0a679dbae7fd00987a46fe5d06',
  '5.4.10': '71e07f010aa9c3577e71216e79d65c8b9aa1f59b8d67a2cdd2ee63855965a998',
  '5.5.0': '8c89c2d8bd105bcbd2356c699e52c8142ac2810fc77642a6e5b7ba7ea8d6de9d',
  '5.5.1': '2595e9fb565845cb3e0ae5c6d51f9b4b437a0beff4b084c29090562b853098ac',
  '5.5.2': 'b5e5847dd9891eca94b160f8ffc1cec43afc781c128a197010d44e4fcf42edd3',
  '5.5.3': 'b253f61fded5a11d4077ed20bd2d40dc73347aae027b905f87dc9d4c005c66cc',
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

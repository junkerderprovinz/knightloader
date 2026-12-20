// Rebuilds public/hosters and the list of its logos in src/lib/hosterLogos.ts
// from a folder of logos named after their hoster's domain (1fichier.com.png),
// as collected from the sites themselves, and the marks kept by hand in
// src/assets/marks. The logos sit in public rather than being
// imported: every imported asset adds a URL expression to the main script,
// while the list adds only a name.
//
//   npm i --no-save sharp
//   node scripts/gen-hoster-logos.mjs <folder>
//   node scripts/gen-hoster-logos.mjs --update <folder>
//
// Each logo becomes a 64-pixel palette PNG, lifted off a square plate it was
// drawn on, with its colour, its ink and how it stands at rest in the list
// (src/lib/logoTile.ts), and beside it <domain>.lit.png where the lit tile
// needs a mask of its own. Subdomains that share one image are written once
// under the domain above them. The same image under unrelated domains is a
// hosting script's default rather than a logo, so those are left out and
// named. Look at the folder before running this: a logo of the wrong brand
// passes every check here.
//
// With --update the folder replaces or adds only the logos it holds and keeps
// every other one, for when a sharper logo turns up for a few hosters. A
// 16-pixel favicon blown up to 64 pixels stays blurred at the size the pickers
// show it, so a logo in the folder should be at least 64 pixels.
import { existsSync } from 'node:fs';
import { mkdir, readdir, readFile, rm, writeFile } from 'node:fs/promises';
import { dirname, extname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { inkOn } from '../src/lib/logoTile.ts';
import { balance, entry, litMask, prepare } from './logo-pipeline.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const out = join(here, '..', 'public', 'hosters');
const list = join(here, '..', 'src', 'lib', 'hosterLogos.ts');
const marks = join(here, '..', 'src', 'assets', 'marks');

// The captcha services, and the debrid services whose sites offer only a
// small favicon or another brand's, are kept by hand: each mark is the
// service's own, taken from its browser extension, its GitHub account or its
// site at 128 pixels where it has one. They win over a collected logo. Keyed
// by the service's own domain, which also covers the dashboard subdomain a
// catalogue entry links to (dash.capmonster.cloud).
const SERVICE_MARKS = {
  '2captcha.com': '2captcha.svg',
  'anti-captcha.com': 'anticaptcha.png',
  'capmonster.cloud': 'capmonster.svg',
  'capsolver.com': 'capsolver.png',
  '9kw.eu': '9kw.png',
  'deathbycaptcha.com': 'deathbycaptcha.png',
  'solvecha.com': 'solvecha.svg',
  'cocoleech.com': 'cocoleech.png',
  // The site's icon draws the cube on a white plate, and lifted off it the
  // paler faces come out translucent.
  'torbox.app': 'torbox.png',
  'zevera.com': 'zevera.png',
};

// Marks drawn as vectors where a site offers only a blurred or wrong icon.
// Each has the brand colour of its tile and beside it a <name>.lit.svg, the
// lit tile with the parts it cuts out drawn in that colour. A plate in one of
// these belongs to the mark, so nothing is lifted, and only a mark listed with
// rest 'ink' turns to the text's colour at rest. A wordmark is drawn wide and
// stands in the name's place, and one marked overCatalog stands in for the
// catalog's mark until GlimStone carries it. They win over a collected logo
// and are written under each domain listed, as a host is matched only against
// the domains above it.
const DRAWN_MARKS = {
  'drive.google.com': { mark: 'googledrive.svg', tile: '#4285f4' },
  'dropbox.com': { mark: 'dropbox.svg', tile: '#0061fe' },
  'onedrive.live.com': { mark: 'onedrive.svg', tile: '#1c91ff' },
  '1drv.ms': { mark: 'onedrive.svg', tile: '#1c91ff' },
  'wetransfer.com': { mark: 'wetransfer.svg', tile: '#17181a', rest: 'ink' },
  'we.tl': { mark: 'wetransfer.svg', tile: '#17181a', rest: 'ink' },
  'swisstransfer.com': { mark: 'swisstransfer.svg', tile: '#3bb471' },
  'proleech.link': { mark: 'proleech.svg', tile: '#7cb342' },
  'clicknupload.click': { mark: 'clicknupload.svg', tile: '#86c351' },
  'filespace.com': { mark: 'filespace.svg', tile: '#52aee0' },
  'dailyuploads.net': { mark: 'dailyuploads.svg', tile: '#e3000f' },
  'filedot.sc': { mark: 'filedot.svg', tile: '#2b2b2b', rest: 'deepen' },
  'filestore.me': { mark: 'filestoreme.svg', tile: '#00ffff' },
  'filextras.com': { mark: 'filextras.svg', tile: '#003399' },
  'isra.cloud': { mark: 'isracloud.svg', tile: '#f29a32' },
  'rapidrar.com': { mark: 'rapidrar.svg', tile: '#ff6600' },
  'ubiqfile.com': { mark: 'ubiqfile.svg', tile: '#0070bb' },
  'usersdrive.com': { mark: 'usersdrive.svg', tile: '#2196f3' },
  'ddownload.com': { mark: 'ddownload.svg', tile: '#153fa6', rest: 'ink', overCatalog: true },
  'ddl.to': { mark: 'ddownload.svg', tile: '#153fa6', rest: 'ink', overCatalog: true },
  'fileboom.me': { mark: 'fileboom.svg', tile: '#18b15c' },
  'fboom.me': { mark: 'fileboom.svg', tile: '#18b15c' },
  'keep2share.cc': { mark: 'keep2share.svg', tile: '#0092d6', overCatalog: true },
  'k2s.cc': { mark: 'keep2share.svg', tile: '#0092d6', overCatalog: true },
  'tezfiles.com': { mark: 'tezfiles.svg', tile: '#fc852e' },
  'uploadrar.com': { mark: 'uploadrar.svg', tile: '#10bbb8' },
  'alldebrid.com': { mark: 'alldebrid.svg', tile: '#fbc624', overCatalog: true },
  'bestdebrid.com': { mark: 'bestdebrid.svg', tile: '#1e90ff', rest: 'ink' },
  'debriditalia.com': { mark: 'debriditalia.svg', tile: '#18b5ed' },
  'linksnappy.com': { mark: 'linksnappy.svg', tile: '#178a79', rest: 'ink' },
  'mega-debrid.eu': { mark: 'megadebrid.svg', tile: '#239f85', overCatalog: true },
  'multiup.io': { mark: 'multiup.svg', tile: '#0088cc' },
  'neodebrid.com': { mark: 'neodebrid.svg', tile: '#1aa264' },
  'alfafile.net': { mark: 'alfafile.svg', tile: '#3479c7' },
  'datavaults.co': { mark: 'datavaults.svg', tile: '#2909ce' },
  'elitefile.net': { mark: 'elitefile.svg', tile: '#9030d0' },
  'elfile.net': { mark: 'elitefile.svg', tile: '#9030d0' },
  'ex-load.com': { mark: 'exload.svg', tile: '#0864e2' },
  'extmatrix.com': { mark: 'extmatrix.svg', tile: '#f1870d', rest: 'lift' },
  'fastbit.cc': { mark: 'fastbit.svg', tile: '#455a64' },
  'fastfile.cc': { mark: 'fastfile.svg', tile: '#10559e' },
  'filefactory.com': { mark: 'filefactory.svg', tile: '#d43739' },
  'classic.filefactory.com': { mark: 'filefactory.svg', tile: '#d43739' },
  'fileq.net': { mark: 'fileq.svg', tile: '#1149aa' },
  'gigapeta.com': { mark: 'gigapeta.svg', tile: '#39ac39' },
  'hexload.com': { mark: 'hexload.svg', tile: '#1e293b', rest: 'ink' },
  'hexupload.com': { mark: 'hexload.svg', tile: '#1e293b', rest: 'ink' },
  'hexupload.net': { mark: 'hexload.svg', tile: '#1e293b', rest: 'ink' },
  'hitfile.net': { mark: 'hitfile.svg', tile: '#dc2062' },
  'hil.to': { mark: 'hitfile.svg', tile: '#dc2062' },
  'hitf.cc': { mark: 'hitfile.svg', tile: '#dc2062' },
  'hitf.to': { mark: 'hitfile.svg', tile: '#dc2062' },
  'htfl.cc': { mark: 'hitfile.svg', tile: '#dc2062' },
  'htfl.net': { mark: 'hitfile.svg', tile: '#dc2062' },
  'htfl.to': { mark: 'hitfile.svg', tile: '#dc2062' },
  'hot4share.com': { mark: 'hot4share.svg', tile: '#ffd400' },
  'icerbox.com': { mark: 'icerbox.svg', tile: '#148aff' },
  'jumploads.com': { mark: 'jumploads.svg', tile: '#1ea4e7', wordmark: true },
  'goloady.com': { mark: 'jumploads.svg', tile: '#1ea4e7', wordmark: true },
  'kenfiles.com': { mark: 'kenfiles.svg', tile: '#2e7298' },
  'modsbase.com': { mark: 'modsbase.svg', tile: '#f25e3d' },
  'uploadfiles.eu': { mark: 'modsbase.svg', tile: '#f25e3d' },
  'sharemods.com': { mark: 'sharemods.svg', tile: '#fa6a50' },
  'subyshare.com': { mark: 'subyshare.svg', tile: '#0a92d0' },
  'turbobit.net': { mark: 'turbobit.svg', tile: '#f8641c' },
  'torbobit.net': { mark: 'turbobit.svg', tile: '#f8641c' },
  'tourbobit.net': { mark: 'turbobit.svg', tile: '#f8641c' },
  'trbbt.net': { mark: 'turbobit.svg', tile: '#f8641c' },
  'trbt.cc': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turb.cc': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turb.pw': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turb.to': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turbo.to': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turbobif.com': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turbobit.cc': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turbobita.net': { mark: 'turbobit.svg', tile: '#f8641c' },
  'turboget.net': { mark: 'turbobit.svg', tile: '#f8641c' },
  'wayupload.com': { mark: 'turbobit.svg', tile: '#f8641c' },
  'up-4ever.net': { mark: 'up4ever.svg', tile: '#8a49fd' },
  'up-4.net': { mark: 'up4ever.svg', tile: '#8a49fd' },
  'up-4ever.com': { mark: 'up4ever.svg', tile: '#8a49fd' },
  'up-4ever.org': { mark: 'up4ever.svg', tile: '#8a49fd' },
  'upload-4ever.com': { mark: 'up4ever.svg', tile: '#8a49fd' },
  'upload42.com': { mark: 'upload42.svg', tile: '#ef5b5b' },
  'uploady.io': { mark: 'uploady.svg', tile: '#2269ff' },
  'uploady.to': { mark: 'uploady.svg', tile: '#2269ff' },
  'upstore.net': { mark: 'upstore.svg', tile: '#4f831c' },
  'upsto.re': { mark: 'upstore.svg', tile: '#4f831c' },
  'vikingfile.com': { mark: 'vikingfile.svg', tile: '#ffac33' },
  'webshare.cz': { mark: 'webshare.svg', tile: '#0e8ac3' },
  'disk.yandex.net': { mark: 'yandexdisk.svg', tile: '#1884ff' },
  'disk.yandex.com': { mark: 'yandexdisk.svg', tile: '#1884ff' },
  'disk.yandex.ru': { mark: 'yandexdisk.svg', tile: '#1884ff' },
  'yadi.sk': { mark: 'yandexdisk.svg', tile: '#1884ff' },
  'gofile.io': { mark: 'gofile.svg', tile: '#e6ae1e', overCatalog: true },
  'gofile.net': { mark: 'gofile.svg', tile: '#e6ae1e', overCatalog: true },
  'premiumize.me': { mark: 'premiumize.svg', tile: '#ffcc00', overCatalog: true },
  'deepbrid.com': { mark: 'deepbrid.svg', tile: '#009c9c', overCatalog: true },
  'krakenfiles.com': { mark: 'krakenfiles.svg', tile: '#364a63', rest: 'ink', overCatalog: true },
  'fakirdebrid.net': { mark: 'fakirdebrid.svg', tile: '#12222d', rest: 'ink', overCatalog: true },
  'premium.rpnet.biz': { mark: 'rpnet.svg', tile: '#232838', rest: 'ink', overCatalog: true },
  'rpnet.biz': { mark: 'rpnet.svg', tile: '#232838', rest: 'ink', overCatalog: true },
  'asfile.al': { mark: 'asfile.svg', tile: '#e8c440', overCatalog: true },
  'boxbit.app': { mark: 'boxbit.svg', tile: '#0098f0', overCatalog: true },
  'comprarpremium.com': { mark: 'comprarpremium.svg', tile: '#ff534f', overCatalog: true },
  'dropx.to': { mark: 'dropx.svg', tile: '#2f6bff', overCatalog: true },
  'dupload.net': { mark: 'dupload.svg', tile: '#4b85eb', overCatalog: true },
  'esoubory.cz': { mark: 'esoubory.svg', tile: '#2888c8', overCatalog: true },
  'gb7.pl': { mark: 'gb7.svg', tile: '#e8a800', rest: 'ink', overCatalog: true },
  'get24.org': { mark: 'get24.svg', tile: '#2563eb', rest: 'ink', overCatalog: true },
  'high-way.me': { mark: 'highway.svg', tile: '#404040', rest: 'ink', overCatalog: true },
  'hxfile.co': { mark: 'hxfile.svg', tile: '#bc0a30', overCatalog: true },
  'linksvip.net': { mark: 'linksvip.svg', tile: '#107880', overCatalog: true },
  'nopremium.pl': { mark: 'nopremium.svg', tile: '#f06008', overCatalog: true },
  '1filesharing.com': { mark: 'onefilesharing.svg', tile: '#00c8f8', rest: 'ink', overCatalog: true },
  '1vid.xyz': { mark: 'onevid.svg', tile: '#9cba38', overCatalog: true },
  'abstream.to': { mark: 'abstream.svg', tile: '#8c4dfb', overCatalog: true },
  'anafast.org': { mark: 'anafast.svg', tile: '#9cba38', overCatalog: true },
  'anonfile.de': { mark: 'anonfile.svg', tile: '#3d6ef5', overCatalog: true },
  'apkadmin.com': { mark: 'apkadmin.svg', tile: '#209cee', overCatalog: true },
  'asdocs.net': { mark: 'asdocs.svg', tile: '#e44333', overCatalog: true },
  'asdfiles.com': { mark: 'asdocs.svg', tile: '#e44333', overCatalog: true },
  'bigwarp.pro': { mark: 'bigwarp.svg', tile: '#2a85d2', overCatalog: true },
  'bigwarp.art': { mark: 'bigwarp.svg', tile: '#2a85d2', overCatalog: true },
  'bigwarp.cc': { mark: 'bigwarp.svg', tile: '#2a85d2', overCatalog: true },
  'bigwarp.io': { mark: 'bigwarp.svg', tile: '#2a85d2', overCatalog: true },
  'bippupload.com': { mark: 'bippupload.svg', tile: '#1f95d6', overCatalog: true },
  'bowfile.com': { mark: 'bowfile.svg', tile: '#c96acd', overCatalog: true },
  'brupload.net': { mark: 'brupload.svg', tile: '#ee1111', overCatalog: true },
  'btafile.com': { mark: 'btafile.svg', tile: '#f8a800', overCatalog: true },
  'cdnplus.org': { mark: 'cdnplus.svg', tile: '#0568e1', overCatalog: true },
  'cdnplus.buzz': { mark: 'cdnplus.svg', tile: '#0568e1', overCatalog: true },
  'cloubix.com': { mark: 'cloubix.svg', tile: '#25c1bc', overCatalog: true },
  'cloudghost.net': { mark: 'cloudghost.svg', tile: '#801840', overCatalog: true },
  'cnubis.com': { mark: 'cnubis.svg', tile: '#21a9e1', overCatalog: true },
  'cosmobox.org': { mark: 'cosmobox.svg', tile: '#060e9f', overCatalog: true },
  'dailyleech.com': { mark: 'dailyleech.svg', tile: '#0098d8', overCatalog: true },
  'daofile.com': { mark: 'daofile.svg', tile: '#0a80b8', overCatalog: true },
  'dsht.link': { mark: 'daofile.svg', tile: '#0a80b8', overCatalog: true },
  'datanodes.to': { mark: 'datanodes.svg', tile: '#2563eb', overCatalog: true },
  'devdrive.cloud': { mark: 'devdrive.svg', tile: '#006bfd', overCatalog: true },
  'dl-file.com': { mark: 'dlfile.svg', tile: '#0d9be6', overCatalog: true },
  'dood.re': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'doodstream.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'all3do.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'd-s.io': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'd0000d.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'd000d.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'd0o0d.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'do0od.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'do7go.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.cx': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.la': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.li': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.one': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.pm': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.sh': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.so': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.tech': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.to': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.watch': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.wf': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.work': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.ws': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dood.yt': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'doodapi.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'doods.pro': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'doodstream.co': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dooodster.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dooood.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'doply.net': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'ds2play.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'ds2video.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dsvplay.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'my3cloud.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'myvidplay.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'playmogo.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'vide0.net': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'vidply.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'vvide0.com': { mark: 'doodstream.svg', tile: '#ff9900', overCatalog: true },
  'dosya.co': { mark: 'dosya.svg', tile: '#c81c94', overCatalog: true },
  'downloadani.me': { mark: 'downloadani.svg', tile: '#181ed9', overCatalog: true },
  'downloadwella.com': { mark: 'downloadwella.svg', tile: '#4692c3', wordmark: true, overCatalog: true },
  'downup.me': { mark: 'downup.svg', tile: '#4390cb', overCatalog: true },
  'downup.space': { mark: 'downup.svg', tile: '#4390cb', overCatalog: true },
  'dwp.la': { mark: 'downup.svg', tile: '#4390cb', overCatalog: true },
  'ezvn.net': { mark: 'ezvn.svg', tile: '#30519f', wordmark: true, overCatalog: true },
  'down.fast-down.com': { mark: 'fastdown.svg', tile: '#3080e8', overCatalog: true },
  'fastream.to': { mark: 'fastream.svg', tile: '#3586ff', overCatalog: true },
  'fhscript.com': { mark: 'fhscript.svg', tile: '#4994ed', wordmark: true, overCatalog: true },
  'fileblade.com': { mark: 'fileblade.svg', tile: '#510fa8', rest: 'ink', overCatalog: true },
  'filedd.com': { mark: 'filedd.svg', tile: '#4b95c5', rest: 'ink', wordmark: true, overCatalog: true },
  'filefox.cc': { mark: 'filefox.svg', tile: '#f86916', overCatalog: true },
  'filekeeper.net': { mark: 'filekeeper.svg', tile: '#2563eb', overCatalog: true },
  'fileknot.io': { mark: 'fileknot.svg', tile: '#89ca37', wordmark: true, overCatalog: true },
  'fileserve.com': { mark: 'fileserve.svg', tile: '#fbc900', overCatalog: true },
  'filezz.cloud': { mark: 'filezz.svg', tile: '#2d3748', rest: 'ink', overCatalog: true },
  'filoz.net': { mark: 'filoz.svg', tile: '#2f2fa2', overCatalog: true },
  'fireload.com': { mark: 'fireload.svg', tile: '#0072ff', overCatalog: true },
  'florenfile.com': { mark: 'florenfile.svg', tile: '#df3b4e', overCatalog: true },
  'lafile.com': { mark: 'florenfile.svg', tile: '#df3b4e', overCatalog: true },
  'forafile.com': { mark: 'forafile.svg', tile: '#008cff', overCatalog: true },
  'gfxfile.com': { mark: 'gfxfile.svg', tile: '#1a7bad', overCatalog: true },
  'hotlink.cc': { mark: 'hotlink.svg', tile: '#fa3c1a', overCatalog: true },
  'icloud.com': { mark: 'icloud.svg', tile: '#3693f3', overCatalog: true },
  'imagetwist.com': { mark: 'imagetwist.svg', tile: '#1479b8', overCatalog: true },
  'croea.com': { mark: 'imagetwist.svg', tile: '#1479b8', overCatalog: true },
  'imagenpic.com': { mark: 'imagetwist.svg', tile: '#1479b8', overCatalog: true },
  'imageshimage.com': { mark: 'imagetwist.svg', tile: '#1479b8', overCatalog: true },
  'imagexport.com': { mark: 'imagetwist.svg', tile: '#1479b8', overCatalog: true },
  'phun.imagetwist.com': { mark: 'imagetwist.svg', tile: '#1479b8', overCatalog: true },
  'imgporn.to': { mark: 'imgporn.svg', tile: '#c02942', overCatalog: true },
  'thotdrive.com': { mark: 'imgporn.svg', tile: '#c02942', overCatalog: true },
  'imgpv.com': { mark: 'imgpv.svg', tile: '#0eb27c', rest: 'ink', wordmark: true, overCatalog: true },
  'iosddl.net': { mark: 'iosddl.svg', tile: '#36c6f4', overCatalog: true },
  'iwara.zip': { mark: 'iwarazip.svg', tile: '#4a90e2', wordmark: true, overCatalog: true },
  'kvs-demo.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  '3movs.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  '4kporn.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'adultdeepfakes.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'ah-me.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'alotporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'analdin.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'analdin.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'anyporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'anysex.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'babestube.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'foxytube.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'moviesand.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'submityourflicks.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'baddiesonly.tv': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'bigwank.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'bootyexpo.net': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'boundhub.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'bravoporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'bravoteens.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'bravotube.net': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'camstreams.tv': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'camwhores.tv': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'camwhoresbay.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'cartoonporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'cartoontube.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'deviants.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'extreme.adult': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'faapy.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'fapality.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'fapnow.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'fetishshrine.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'footstockings.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'fpo.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'freepornvideos.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'fullpornxxx.net': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'fyxxr.to': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'gayporntube.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'hdtube.porn': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'hoes.tube': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'japan-whores.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'javbangers.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'justporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'katestube.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'lesbian8.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'love4porn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'maturetubehere.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'megatube.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'momvids.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'mylust.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'mypornhere.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'neporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'onlygayvideo.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pervclips.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pervertium.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pisshamster.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porndd.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pornditt.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porndos.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porndr.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porngem.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porngo.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porngrey.net': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pornicom.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pornid.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porntn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porntrex.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'porntry.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pornve.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pornwex.tv': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'pornwhite.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'punishbang.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'rule34gen.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'severeporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'sexvid.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'shameless.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'shemale6.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'sheshaft.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'shooshtime.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'sleazyneasy.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'tabootube.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'thepornbang.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'theyarehuge.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'tryboobs.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'thothub.org': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'thothub.to': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'tubewolf.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'uiporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'veryfreeporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'videocelebs.net': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'vikiporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'vr.pornhat.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'wankoz.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'watcherotic.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'watchporn.to': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'whoreshub.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'wowxxx.to': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'wow.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'x-fetish.tube': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'x-tg.tube': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'x-video.tube': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'x-x-x.tube': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xbabe.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xcafe.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xcum.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xerotica.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xfreehd.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xgroovy.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xhand.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xhand.net': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xmegadrive.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xozilla.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xozilla.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xtits.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xtits.xxx': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xxbrits.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'xxxshake.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'yeswegays.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'yourlust.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'zbporn.com': { mark: 'kvs.svg', tile: '#0062f8', overCatalog: true },
  'loadedfiles.net': { mark: 'loadedfiles.svg', tile: '#161e57', rest: 'ink', wordmark: true, overCatalog: true },
  'loadedfiles.org': { mark: 'loadedfiles.svg', tile: '#161e57', rest: 'ink', wordmark: true, overCatalog: true },
  'loadedfiles.st': { mark: 'loadedfiles.svg', tile: '#161e57', rest: 'ink', wordmark: true, overCatalog: true },
  'lulustream.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'lplaygo.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'lulu.st': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'lulu0.ovh': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'lulust.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'luluvdo.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'luluvdoo.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'luluvid.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'luluvido.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'luplaylu.com': { mark: 'lulustream.svg', tile: '#494ae7', overCatalog: true },
  'media.cm': { mark: 'mediacm.svg', tile: '#69c9c9', overCatalog: true },
  'cloudvideo.tv': { mark: 'mediacm.svg', tile: '#69c9c9', overCatalog: true },
  'mediafile.cc': { mark: 'mediafile.svg', tile: '#00b6eb', overCatalog: true },
  'mediafile.cloud': { mark: 'mediafile.svg', tile: '#00b6eb', overCatalog: true },
  'mediafiles.cc': { mark: 'mediafile.svg', tile: '#00b6eb', overCatalog: true },
  'mediafiles.club': { mark: 'mediafile.svg', tile: '#00b6eb', overCatalog: true },
  'mega4upload.net': { mark: 'mega4up.svg', tile: '#ff5a6e', overCatalog: true },
  'mega4up.org': { mark: 'mega4up.svg', tile: '#ff5a6e', overCatalog: true },
  'mega4upload.com': { mark: 'mega4up.svg', tile: '#ff5a6e', overCatalog: true },
  'megadb.net': { mark: 'megadb.svg', tile: '#4994ed', overCatalog: true },
  'megaup.net': { mark: 'megaup.svg', tile: '#ff0000', overCatalog: true },
  'mixdrop.ag': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'm1xdrop.bz': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'm1xdrop.click': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'm1xdrop.com': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'm1xdrop.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'md3b0j6hj.com': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mdbekjwqa.pw': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mdfx9dc8n.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mdy48tn97.com': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mdzsmutpcvykb.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'miiiixdrop.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'miiixdrop.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'miixdrop.com': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'miixdrop.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'miixdrop.top': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdroop.bz': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdroop.co': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.bz': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.cfd': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.ch': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.club': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.co': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.cv': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.gl': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.is': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.ms': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.my': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.ps': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.si': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.sn': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.sx': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.to': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.top': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.vc': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop.vip': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrop23.net': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrp.click': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrp.co': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mixdrp.to': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mxdrop.click': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mxdrop.sx': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mxdrop.to': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'mxdrop.top': { mark: 'mixdrop.svg', tile: '#068af0', overCatalog: true },
  'moondl.com': { mark: 'moondl.svg', tile: '#fdcb30', overCatalog: true },
  'mp4upload.com': { mark: 'mp4upload.svg', tile: '#7c5cff', overCatalog: true },
  'mundofile.com': { mark: 'mundofile.svg', tile: '#f17a28', wordmark: true, overCatalog: true },
  'novafile.org': { mark: 'novafile.svg', tile: '#5480bc', overCatalog: true },
  'novafile.com': { mark: 'novafile.svg', tile: '#5480bc', overCatalog: true },
  'nowplay.to': { mark: 'nowplay.svg', tile: '#8c52ff', overCatalog: true },
  'opdeb.com': { mark: 'opdeb.svg', tile: '#3087b3', overCatalog: true },
  'pliko.pl': { mark: 'pliko.svg', tile: '#0830a8', overCatalog: true },
  'prembox.com': { mark: 'prembox.svg', tile: '#1f4f8f', overCatalog: true },
  'premium.to': { mark: 'premiumto.svg', tile: '#f03820', overCatalog: true },
  'qtyfiles.com': { mark: 'qtyfiles.svg', tile: '#3399ff', overCatalog: true },
  'rapidb.it': { mark: 'rapidb.svg', tile: '#4058e8', overCatalog: true },
  'rapidcloud.cc': { mark: 'rapidcloud.svg', tile: '#277bc3', overCatalog: true },
  'rapideo.net': { mark: 'rapideo.svg', tile: '#005880', overCatalog: true },
  'rapids.pl': { mark: 'rapids.svg', tile: '#0098e0', overCatalog: true },
  'rarlink.com': { mark: 'rarlink.svg', tile: '#0780cc', overCatalog: true },
  'sakurafile.com': { mark: 'sakurafile.svg', tile: '#e0457b', overCatalog: true },
  'savefiles.com': { mark: 'savefiles.svg', tile: '#127eff', overCatalog: true },
  'sbupload.com': { mark: 'sbupload.svg', tile: '#0b4fb0', overCatalog: true },
  'usersdownload.com': { mark: 'sbupload.svg', tile: '#0b4fb0', overCatalog: true },
  'sendspace.com': { mark: 'sendspace.svg', tile: '#1f6fc8', overCatalog: true },
  'shareplace.org': { mark: 'shareplace.svg', tile: '#dd5418', overCatalog: true },
  'shareplace.com': { mark: 'shareplace.svg', tile: '#dd5418', overCatalog: true },
  'silkfile.com': { mark: 'silkfile.svg', tile: '#c14e31', overCatalog: true },
  'silkfiles.com': { mark: 'silkfile.svg', tile: '#c14e31', overCatalog: true },
  'simply-premium.com': { mark: 'simplypremium.svg', tile: '#184898', overCatalog: true },
  'sqzfile.com': { mark: 'sqzfile.svg', tile: '#1448cc', overCatalog: true },
  'storage-portal.com': { mark: 'storageportal.svg', tile: '#f08000', overCatalog: true },
  'streamruby.com': { mark: 'streamruby.svg', tile: '#0088d2', overCatalog: true },
  'streamtape.com': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'advtpe.com': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'shavetape.cash': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'strcloud.club': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'strcloud.in': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'strcloud.link': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamadblocker.xyz': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamta.pe': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamta.site': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamtape.cc': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamtape.net': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamtape.to': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamtape.xyz': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'strtape.cloud': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'strtape.tech': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'strtpe.link': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'tapeadvertisement.com': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'tpead.net': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'watchadsontape.com': { mark: 'streamtape.svg', tile: '#625af8', overCatalog: true },
  'streamwish.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'embedwish.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'audinifer.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'auvexiug.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'awish.pro': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'cloudwish.xyz': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'davioad.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'dumbalag.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'dwish.pro': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'gdplry.online': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'guxhag.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'habetar.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hailindihg.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hanerix.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'haxloppd.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hgcloud.to': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hglamioz.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hglink.to': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hgplaycdn.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hgplayer.sbs': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'hlsflex.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'huntrexus.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'jwplayerhls.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'kravaxxa.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'masukestin.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'medixiru.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'niramirus.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'playerwish.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'playnixes.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'rapidplayers.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'recordplay.biz': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'streamhg.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'streamwish.to': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'swiftplayers.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'tryzendm.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'ultpreplayer.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'vibuxer.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'vidcloud.top': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'wishembed.pro': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'wishonly.site': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'xenolyzb.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'yuguaab.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'zuvioeb.com': { mark: 'streamwish.svg', tile: '#0fa3ea', overCatalog: true },
  'syncs.online': { mark: 'syncsonline.svg', tile: '#141414', rest: 'ink', overCatalog: true },
  'tb7.pl': { mark: 'tb7.svg', tile: '#ff0000', rest: 'ink', overCatalog: true },
  'thefileslocker.com': { mark: 'thefileslocker.svg', tile: '#384348', overCatalog: true },
  'thefileslocker.net': { mark: 'thefileslocker.svg', tile: '#384348', overCatalog: true },
  'theuser.cloud': { mark: 'theuser.svg', tile: '#a3e635', overCatalog: true },
  'transfaze.com': { mark: 'transfaze.svg', tile: '#22b7ff', overCatalog: true },
  'tstorage.info': { mark: 'tstorage.svg', tile: '#6cc94a', overCatalog: true },
  'twojlimit.pl': { mark: 'twojlimit.svg', tile: '#1294ff', overCatalog: true },
  'udrop.com': { mark: 'udrop.svg', tile: '#4a90e2', overCatalog: true },
  'ultimbox.org': { mark: 'ultimbox.svg', tile: '#f59300', overCatalog: true },
  'ultimbox.com': { mark: 'ultimbox.svg', tile: '#f59300', overCatalog: true },
  'upbolt.to': { mark: 'upbolt.svg', tile: '#1fd3f9', overCatalog: true },
  'uploadao.com': { mark: 'uploadao.svg', tile: '#5249ec', overCatalog: true },
  'uploadcloud.pro': { mark: 'uploadcloud.svg', tile: '#00a1ab', overCatalog: true },
  'uploadedpremiumlink.net': { mark: 'uploadedpremiumlink.svg', tile: '#5f6b78', overCatalog: true },
  'uploadhive.com': { mark: 'uploadhive.svg', tile: '#1a1a1a', rest: 'ink', wordmark: true, overCatalog: true },
  'uplod.ir': { mark: 'uplodir.svg', tile: '#0890c8', overCatalog: true },
  'upzur.com': { mark: 'upzur.svg', tile: '#e81820', overCatalog: true },
  'uqload.vc': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.bz': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.cc': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.co': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.com': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.cx': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.io': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.is': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.net': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.to': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'uqload.ws': { mark: 'uqload.svg', tile: '#265083', wordmark: true, overCatalog: true },
  'vidhide.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'vidhideplus.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'alions.pro': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'callistanise.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'dhtpre.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'dingtezuni.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'dinisglows.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'dintezuvio.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'dlions.pro': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'filelions.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'filelions.online': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'filelions.site': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'filelions.to': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'javplaya.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'minochinos.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'mivalyo.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'moflix-stream.click': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'morencius.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'mycloudz.cc': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'niikaplayerr.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'nikaplayer.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'playrecord.biz': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'seraphinapl.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'taylorplayer.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'vidhidefast.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'vidhidehub.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'vidhidepre.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'vidhidepro.com': { mark: 'vidhide.svg', tile: '#10d68a', overCatalog: true },
  'vidmoly.me': { mark: 'vidmoly.svg', tile: '#c13a5c', overCatalog: true },
  'vidmoly.net': { mark: 'vidmoly.svg', tile: '#c13a5c', overCatalog: true },
  'vidmoly.biz': { mark: 'vidmoly.svg', tile: '#c13a5c', overCatalog: true },
  'vidmoly.to': { mark: 'vidmoly.svg', tile: '#c13a5c', overCatalog: true },
  'vidoba.org': { mark: 'vidoba.svg', tile: '#86a62e', overCatalog: true },
  'vidoba.net': { mark: 'vidoba.svg', tile: '#86a62e', overCatalog: true },
  'vidroba.com': { mark: 'vidoba.svg', tile: '#86a62e', overCatalog: true },
  'vidspeed.space': { mark: 'vidspeed.svg', tile: '#86a62e', overCatalog: true },
  'vidspeed.net': { mark: 'vidspeed.svg', tile: '#86a62e', overCatalog: true },
  'vidspeed.org': { mark: 'vidspeed.svg', tile: '#86a62e', overCatalog: true },
  'vidspeeds.com': { mark: 'vidspeed.svg', tile: '#86a62e', overCatalog: true },
  'vidspeeds.org': { mark: 'vidspeed.svg', tile: '#86a62e', overCatalog: true },
  'vipr.im': { mark: 'vipr.svg', tile: '#007bbb', wordmark: true, overCatalog: true },
  'voe.sx': { mark: 'voe.svg', tile: '#0069ff', overCatalog: true },
  'vtube.network': { mark: 'vtube.svg', tile: '#0158ae', overCatalog: true },
  'vtbe.to': { mark: 'vtube.svg', tile: '#0158ae', overCatalog: true },
  'vtplayer.net': { mark: 'vtube.svg', tile: '#0158ae', overCatalog: true },
  'vtube.to': { mark: 'vtube.svg', tile: '#0158ae', overCatalog: true },
  'wayshare.cc': { mark: 'wayshare.svg', tile: '#e8792e', overCatalog: true },
  'wetafiles.com': { mark: 'wetafiles.svg', tile: '#3586ff', wordmark: true, overCatalog: true },
  'xenupload.com': { mark: 'xenupload.svg', tile: '#169c5b', overCatalog: true },
  'xt7.pl': { mark: 'xt7.svg', tile: '#f9651e', rest: 'ink', overCatalog: true },
  'xubster.com': { mark: 'xubster.svg', tile: '#ff7f57', overCatalog: true },
  'zapisz.se': { mark: 'zapisz.svg', tile: '#118785', overCatalog: true },
  'boyztube.com': { mark: 'boyztube.png', tile: '#ed4c45', wordmark: true },
  'data.hu': { mark: 'datahu.png', tile: '#ebd950', rest: 'ink', wordmark: true },
  'fil.su': { mark: 'filsu.png', tile: '#f22702' },
  'fileris.com': { mark: 'fileris.png', tile: '#0072d3', rest: 'lift', wordmark: true },
  'mixcloud.com': { mark: 'mixcloud.svg', tile: '#5000ff', rest: 'ink', wordmark: true },
  'mulherespeladasvip.com': { mark: 'mulherespeladasvip.png', tile: '#9dda3d', wordmark: true },
  'otr-files.de': { mark: 'otrfiles.png', tile: '#f68508', wordmark: true },
  'rapidstone.com': { mark: 'rapidstone.png', tile: '#000000', rest: 'ink', wordmark: true },
  'shesfreaky.com': { mark: 'shesfreaky.png', tile: '#fa0e31', wordmark: true },
  'youtv.de': { mark: 'youtv.svg', tile: '#00a09a', wordmark: true },
  'biempire.com': { mark: 'biempire.png', tile: '#c84898', rest: 'lift', wordmark: true },
  'boyfriendtv.com': { mark: 'boyfriendtv.svg', tile: '#f5b400' },
  'brazzers.com': { mark: 'brazzers.svg', tile: '#fbcb29', rest: 'lift', wordmark: true },
  'brfiles.com': { mark: 'brfiles.svg', tile: '#fed000' },
  'chunkzer.com': { mark: 'chunkzer.svg', tile: '#000000', rest: 'lift' },
  'copycase.com': { mark: 'copycase.svg', tile: '#0451f9' },
  'czechav.com': { mark: 'czechav.svg', tile: '#da2616', rest: 'ink', wordmark: true },
  'dasan.co': { mark: 'dasan.png', tile: '#0878f8' },
  'devuploads.com': { mark: 'devuploads.svg', tile: '#16bae1' },
  'dropgalaxy.com': { mark: 'dropgalaxy.png', tile: '#3878d8' },
  'fakehub.com': { mark: 'fakehub.svg', tile: '#fec62d' },
  'naughtyamerica.com': { mark: 'naughtyamerica.svg', tile: '#072c6b' },
  'pornhub.com': { mark: 'pornhub.svg', tile: '#ff9000', rest: 'deepen', wordmark: true },
  'rylskyart.com': { mark: 'rylskyart.svg', tile: '#1f7dc6', rest: 'deepen', wordmark: true },
  'wicked.com': { mark: 'wicked.svg', tile: '#000000', rest: 'ink', wordmark: true },
  'xhamster.com': { mark: 'xhamster.svg', tile: '#000000' },
  'buzzheavier.com': { mark: 'buzzheavier.svg', tile: '#ff6600' },
  'bzzhr.co': { mark: 'buzzheavier.svg', tile: '#ff6600' },
  'bzzhr.to': { mark: 'buzzheavier.svg', tile: '#ff6600' },
  'filemail.com': { mark: 'filemail.svg', tile: '#1377c3' },
  'files.fm': { mark: 'filesfm.svg', tile: '#f23047' },
  'failiem.lv': { mark: 'filesfm.svg', tile: '#f23047' },
  'fuckingfast.co': { mark: 'fuckingfast.svg', tile: '#ff0000' },
  'moddb.com': { mark: 'moddb.svg', tile: '#cc0000' },
  'transfer.it': { mark: 'transferit.svg', tile: '#2c83ff' },
  'transfernow.net': { mark: 'transfernow.svg', tile: '#3f51b5' },
  'fromsmash.com': { mark: 'smash.svg', tile: '#ed525a' },
};

const update = process.argv[2] === '--update';
const source = process.argv[update ? 3 : 2];
if (!source) {
  console.error('usage: node scripts/gen-hoster-logos.mjs [--update] <folder of <domain>.png files>');
  process.exit(2);
}

let sharp;
try {
  sharp = (await import('sharp')).default;
} catch {
  console.error('sharp is missing: npm i --no-save sharp');
  process.exit(2);
}

// Second-level names under a country code that anyone registers below, as in
// co.uk or com.br. Two sites under one of them are not related.
const SHARED_SECOND_LEVEL = new Set(['ac', 'co', 'com', 'edu', 'gov', 'net', 'org']);

/** commonParent is the domain every name in the group is or lies under, or null. */
function commonParent(domains) {
  const split = domains.map((d) => d.split('.').reverse());
  const shared = [];
  for (let i = 0; split.every((labels) => i < labels.length && labels[i] === split[0][i]); i++) {
    shared.push(split[0][i]);
  }
  if (shared.length < 2 || (shared.length === 2 && SHARED_SECOND_LEVEL.has(shared[1]))) return null;
  return shared.reverse().join('.');
}

const files = (await readdir(source))
  .filter((f) => /\.(png|jpe?g|webp|gif|svg)$/i.test(f) && !f.endsWith('.lit.png'))
  .map((f) => ({ domain: f.slice(0, -extname(f).length).toLowerCase(), path: join(source, f) }))
  .filter((f) => !(f.domain in SERVICE_MARKS) && !(f.domain in DRAWN_MARKS));
files.push(...Object.entries(SERVICE_MARKS).map(([domain, file]) => ({ domain, path: join(marks, file) })));
files.sort((a, b) => a.domain.localeCompare(b.domain));

const byImage = new Map();
let lifted = 0;
for (const f of files) {
  const logo = await prepare(sharp, await readFile(f.path));
  if (logo.lifted) lifted++;
  byImage.set(logo.image, { ...logo, domains: [...(byImage.get(logo.image)?.domains ?? []), f.domain] });
}

// What an update keeps of the list, read from the list itself.
const kept = new Map();
if (update) {
  const { HOSTER_LOGOS } = await import(pathToFileURL(list).href);
  for (const [name, info] of HOSTER_LOGOS) kept.set(name, info);
} else {
  await rm(out, { recursive: true, force: true });
}
await mkdir(out, { recursive: true });
let written = 0;
let bytes = 0;
const generic = [];
for (const { png, lit, info, domains } of byImage.values()) {
  const name = domains.length === 1 ? domains[0] : commonParent(domains);
  if (!name) {
    generic.push(domains.join(', '));
    continue;
  }
  await writeFile(join(out, `${name}.png`), png);
  await rm(join(out, `${name}.lit.png`), { force: true });
  if (lit) await writeFile(join(out, `${name}.lit.png`), lit);
  kept.set(name, info);
  written++;
  bytes += png.length + (lit?.length ?? 0);
}
for (const [name, { mark, tile, rest, wordmark, overCatalog }] of Object.entries(DRAWN_MARKS)) {
  const path = join(marks, mark);
  const { png, info } = await prepare(sharp, await readFile(path), { lift: false, wordmark });
  const ink = inkOn(tile);
  // Only a vector mark has a drawing of its lit tile beside it.
  const litPath = path.endsWith('.svg') && path.replace(/\.svg$/, '.lit.svg');
  const lit = litPath && existsSync(litPath) ? await litMask(sharp, await readFile(litPath), tile, ink, wordmark) : null;
  await writeFile(join(out, `${name}.png`), png);
  await rm(join(out, `${name}.lit.png`), { force: true });
  if (lit) await writeFile(join(out, `${name}.lit.png`), lit);
  kept.set(name, { tile, ink, rest: rest ?? (info.rest === 'ink' ? undefined : info.rest), lit: Boolean(lit), wordmark, overCatalog });
  written++;
  bytes += png.length + (lit?.length ?? 0);
}
let balanced = 0;
for (const [name, info] of kept) {
  const path = join(out, `${name}.png`);
  if (!existsSync(path)) continue;
  const litPath = join(out, `${name}.lit.png`);
  const lit = existsSync(litPath) ? await readFile(litPath) : null;
  const fitted = await balance(sharp, await readFile(path), lit, info.wordmark);
  if (!fitted) continue;
  await writeFile(path, fitted.png);
  if (fitted.lit) await writeFile(litPath, fitted.lit);
  balanced++;
}
const names = [...kept.keys()].sort();
const entries = names.map((n) => `  ['${n}', ${entry(kept.get(n))}],\n`).join('');
await writeFile(
  list,
  `// Generated by scripts/gen-hoster-logos.mjs, do not edit by hand: the hosters
// and services with a logo in public/hosters, and its colours on a brand tile.
import type { LogoTile } from './logoTile';

export const HOSTER_LOGOS: ReadonlyMap<string, LogoTile> = new Map<string, LogoTile>([
${entries}]);
`,
);

console.log(
  `${written} logos from ${files.length + Object.keys(DRAWN_MARKS).length} files, ${(bytes / 1024).toFixed(0)} KiB, ${lifted} lifted off a plate, ${balanced} resized to match; ${names.length} in the list`,
);
for (const group of generic) console.log(`left out, one image under unrelated domains: ${group}`);

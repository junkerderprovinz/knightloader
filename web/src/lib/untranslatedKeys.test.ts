import { expect, it } from 'vitest';

import { AVAILABLE, load } from './locales';
import { en } from './locales/en';

// A key added in English and seeded into the other catalogues reads the same in
// all of them, and the ledger in untranslated.json then lists it as owed, which
// check-untranslated.mjs accepts. German is written by hand and never seeded, so
// such a key shows up as English in every catalogue but that one.

/** Keys that read the same in every language: names, codes and strings without words. */
const SAME_EVERYWHERE = new Set([
  'activity.usenet',
  'collector.filtered.origin.cnl',
  'health.part.ytdlp',
  'pairing.viaYggdrasil',
  'quickadd.manualPlaceholder',
  'relay.project',
  'settings.about.discord',
  'settings.about.github',
  'settings.about.paypal',
  'settings.browsertools.storeAndroid',
  'settings.categories.afterDownloadBadge',
  'settings.connections.importPlaceholder',
  'settings.dbmaint.settingsSize',
  'settings.diagnostics.check.deno',
  'settings.diagnostics.check.ffmpeg',
  'settings.diagnostics.check.ffprobe',
  'settings.diagnostics.check.java',
  'settings.diagnostics.check.ytdlp',
  'settings.feeds.mediathekQualityHd',
  'settings.feeds.sectionYtdlp',
  'settings.module.cnl',
  'settings.module.packagizer',
  'settings.oled',
  'settings.owner.umask',
  'settings.reconnect.method.upnp',
  'settings.resolvers.sponsorBlock',
  'settings.resolvers.toolsFrom.env',
  'settings.selftest.ytdlp',
  'settings.shortcuts.key.alt',
  // German keyboards print Strg; nearly every other one prints Ctrl.
  'settings.shortcuts.key.ctrl',
  'settings.system.restoreStaged',
  'settings.torrents.dht',
  'settings.vpn.route.usenet',
  'settings.vpn.title',
  'task.reason.drm',
  'task.retry.compact',
  'task.retry.compactNoMax',
  'task.tooltip.url',
]);

it('fails on a key still in English in every seeded language unless it reads the same everywhere', async () => {
  const seeded = await Promise.all(AVAILABLE.filter((c) => c !== 'en' && c !== 'de').map(load));
  const english = Object.entries(en)
    .filter(([key, text]) => !SAME_EVERYWHERE.has(key) && seeded.every((d) => d[key as keyof typeof en] === text))
    .map(([key]) => key);
  expect(english).toEqual([]);
}, 30_000);

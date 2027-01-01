// Before every other module, any of which may read a store as it loads.
import './lib/storageShim';
import React from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/ibm-plex-sans';
import '@fontsource-variable/noto-sans';
import '@fontsource-variable/noto-sans-arabic';
import '@fontsource-variable/noto-sans-hebrew';
import '@fontsource-variable/noto-sans-thai';
// The app's name on the sign-in page.
import '@fontsource/bree-serif/latin-400.css';
import './index.css';
// The flag sheet is left to the language menus, which load it after paint.
import { AppRouter } from './app/router';
import { applyStoredTheme } from './lib/theme';
import { applyStoredLanguage } from './lib/i18n';
import { keepReadableLanguages } from './lib/browserLanguages';
import { applyCachedAppearance, readCachedDisco } from './lib/appearance';
import { applyDisco } from './lib/disco';
import { applyCachedSpeedLines } from './lib/speedLines';
import { listenForPageHue } from './lib/pageHue';
import { sendApiCallsUnderBase, settleUnderBase, withBase } from './lib/basePath';
import { keepPageInHistory } from './lib/remoteHistory';
import { followWindowGround } from './lib/desktop';
import { takeOlderStyles } from './lib/olderStyles';
import { watchSystemAccent } from './lib/systemAccent';
import { setStoragePrefix } from '@glimstone/core';
import { setGlyphResolver } from '@glimstone/react/glyphs';
import { glyphFor } from './lib/glyphFor';
import { askBeforeStaleChanges } from './lib/signin/kit';

// GlimStone's own components keep their choices under kl- and pick their
// glyphs from KnightLoader's set.
setStoragePrefix('kl');
setGlyphResolver(glyphFor);

takeOlderStyles();

// Where the VPN stand-in for development keeps the logins it is given.
if (!import.meta.env.DEV) localStorage.removeItem('kl-vpn-mock');

// Before anything fetches or routes.
sendApiCallsUnderBase();
askBeforeStaleChanges();
settleUnderBase();
keepPageInHistory();

// Apply persisted preferences before first paint (no flash). Disco starts from
// the rainbow state, so it comes after it.
applyStoredTheme();
keepReadableLanguages();
applyStoredLanguage();
applyCachedAppearance();
watchSystemAccent();
applyCachedSpeedLines();
applyDisco(readCachedDisco());
listenForPageHue();
followWindowGround();

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <AppRouter />
  </React.StrictMode>,
);

// Registered after load so it does not compete with first paint. Service
// workers need a secure context, which a plain-HTTP LAN install is not, and
// an origin of their own, which a page opened through the fortress lacks:
// there even reading navigator.serviceWorker throws. Only installability and
// the share target depend on it.
if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    try {
      // Its scope is the folder it is served from, so under a base path it
      // covers the app and nothing else on the host.
      navigator.serviceWorker.register(withBase('/sw.js')).catch(() => {});
    } catch {
      // Left without one.
    }
  });
}

/// <reference types="vitest/config" />
import { createHash } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import { olderCss } from './olderCss.ts';

// The mobile app's version, read out of mobile/app.json at build time. Kept in
// one place so the phone card on the Apps page cannot offer a download beside
// a number somebody forgot to raise.
const mobileVersion = (
  JSON.parse(readFileSync(new URL('../mobile/app.json', import.meta.url), 'utf8')) as {
    expo: { version: string };
  }
).expo.version;

// The release notes of every release, which release.yml wants written before
// the tag. The window that opens after an update shows a card for each release
// it skipped and reads them out of the build, so it shows them without asking
// GitHub. A build between two releases carries the notes of the release behind it.
const notesDir = new URL('../.github/release-notes/', import.meta.url);
const releaseNotes = Object.fromEntries(
  readdirSync(notesDir).flatMap((name) => {
    const version = /^v(\d+\.\d+\.\d+)\.md$/.exec(name)?.[1];
    return version ? [[version, readFileSync(new URL(name, notesDir), 'utf8')]] : [];
  }),
);

// A digest of the bundled hoster logos. Their addresses carry it, because a
// browser keeps a decoded image under its address and shows a replaced logo
// from that store until the address changes.
const hostersDir = new URL('./public/hosters/', import.meta.url);
const hostersVersion = (() => {
  const hash = createHash('sha256');
  for (const name of readdirSync(hostersDir).sort()) hash.update(name).update(readFileSync(new URL(name, hostersDir)));
  return hash.digest('hex').slice(0, 12);
})();

// Puts x.older.css next to each x.css with layers, for lib/olderStyles.ts to load.
function olderStylesheet(): Plugin {
  return {
    name: 'knightloader-older-stylesheet',
    enforce: 'post',
    generateBundle(_, bundle) {
      for (const file of Object.values(bundle)) {
        if (file.type !== 'asset' || !file.fileName.endsWith('.css') || !String(file.source).includes('@layer')) continue;
        this.emitFile({ type: 'asset', fileName: file.fileName.replace(/css$/, 'older.css'), source: olderCss(String(file.source)) });
      }
    },
  };
}

// Builds the SPA into web/dist, which the Go binary embeds. Stable asset names
// keep the committed dist clean. Asset paths are relative, resolved against the
// <base> element the server puts into index.html, so one build serves at the
// root and under a reverse proxy's path prefix. In dev, /api (incl. WebSocket)
// is proxied to the Go backend on :8749.
export default defineConfig({
  plugins: [react(), olderStylesheet()],
  base: './',
  define: {
    __MOBILE_VERSION__: JSON.stringify(mobileVersion),
    __RELEASE_NOTES__: JSON.stringify(releaseNotes),
    __HOSTERS_VERSION__: JSON.stringify(hostersVersion),
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        entryFileNames: 'assets/app.js',
        chunkFileNames: 'assets/[name].js',
        assetFileNames: 'assets/[name][extname]',
      },
    },
  },
  server: {
    proxy: {
      '/api': { target: 'http://localhost:8749', ws: true, changeOrigin: true },
    },
  },
  test: {
    setupFiles: ['./src/testSetup.ts'],
  },
});

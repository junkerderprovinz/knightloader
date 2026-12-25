// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../../lib/i18n';
import { en } from '../../lib/locales/en';
import { ToastProvider } from '../../lib/toast';
import { SettingsProvider, type SettingsDraft } from './context';
import type { Feature } from './features';
import { ReconnectCards } from './Reconnect';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// jsdom has no ResizeObserver, which the method selector measures with.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 503 })));
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function titles(method: string, module: Partial<Feature> = {}) {
  const draft = {
    cfg: { reconnect: { method } },
    patch: () => {},
    fieldError: () => undefined,
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  const row: Feature = {
    id: 'reconnect',
    verdict: 'shipped',
    page: 'network',
    enabled: true,
    switch: 'parked',
    parked: false,
    ...module,
  };
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <SettingsProvider
              draft={draft}
              features={{ features: { modules: [row], pages: [] }, toggle: async () => {} }}
            >
              <ReconnectCards hue={0} />
            </SettingsProvider>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  return [...host.querySelectorAll('h2, h3')].map((h) => h.textContent ?? '');
}

const router = en['picture.reconnect.router'];

it('gives the router login a card for the methods that talk to the router', async () => {
  expect(await titles('http')).toContain(router);
  expect(await titles('upnp')).not.toContain(router);
});

it('folds the router card away with the module', async () => {
  expect(await titles('http', { enabled: false, parked: true })).not.toContain(router);
});

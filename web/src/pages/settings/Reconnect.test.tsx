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

async function mount(reconnect: object, module: Partial<Feature> = {}) {
  const draft = {
    cfg: { reconnect },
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
}

async function titles(method: string, module?: Partial<Feature>) {
  await mount({ method }, module);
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

const requests = [
  { method: 'GET', url: 'http://router/login' },
  { method: 'POST', url: 'http://router/reboot' },
];
const step = (n: number) => host.querySelector(`[data-glim-label="${en['settings.reconnect.requestStep'].replace('{n}', String(n))}"]`);

it('lists every request as a card of its own outside the card it belongs to', async () => {
  await mount({ method: 'http', requests });
  const cards = [1, 2].map((n) => step(n)!.closest('.glim-panel')!);
  expect(cards[0]).not.toBe(cards[1]);
  for (const card of cards) {
    expect(card.parentElement!.closest('.glim-card, .glim-panel')).toBeNull();
    expect(card.querySelector('.glim-section-badge')).toBeNull();
  }
});

it('folds the requests away with the module', async () => {
  await mount({ method: 'http', requests }, { enabled: false, parked: true });
  expect(step(1)).toBeNull();
});

it('draws one picture, the empty one until there is a request', async () => {
  await mount({ method: 'http' });
  expect(host.querySelectorAll('.glim-empty-art')).toHaveLength(1);
  expect(host.querySelector('[data-new="reconnect-scene"]')).toBeNull();

  await mount({ method: 'http', requests });
  expect(host.querySelector('.glim-empty-art')).toBeNull();
  expect(host.querySelector('[data-new="reconnect-scene"]')).not.toBeNull();
});

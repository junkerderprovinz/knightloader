// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../../../lib/i18n';
import { en } from '../../../lib/locales/en';
import { ToastProvider } from '../../../lib/toast';
import { SettingsProvider, type SettingsDraft } from '../context';
import { CollectorCard } from './Collector';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let patched: Record<string, unknown>[];

beforeEach(() => {
  patched = [];
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      const body = String(url).includes('/api/options')
        ? { confirmPolicies: ['include', 'exclude', 'exclude-and-remove', 'ask'] }
        : {};
      return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function mount(cfg: Record<string, unknown>) {
  const draft = {
    cfg,
    patch: (p: Record<string, unknown>) => patched.push(p),
    fieldError: () => undefined,
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  const features = { features: { modules: [], pages: [] }, toggle: async () => {} };
  await act(async () =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          <ToastProvider>
            <SettingsProvider draft={draft} features={features}>
              <CollectorCard hue={1} />
            </SettingsProvider>
          </ToastProvider>
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
}

const block = () => host.querySelector<HTMLElement>('[data-new="start-questions"]')!;
const tabs = (words: string) => [...block().querySelectorAll('button')].filter((b) => b.textContent === words);

it('words both start questions the same way the window does', async () => {
  await mount({ offlineOnStart: 'ask', dupesOnStart: 'ask' });

  expect(block().textContent).toContain(en['settings.downloads.offlineOnStart']);
  expect(block().textContent).toContain(en['settings.downloads.dupesOnStart']);
  for (const id of ['include', 'exclude', 'exclude-and-remove', 'ask'] as const) {
    expect(tabs(en[`settings.downloads.onStart.${id}`]), id).toHaveLength(2);
  }
});

it('keeps each chosen answer as its own setting', async () => {
  await mount({ offlineOnStart: 'ask', dupesOnStart: 'ask' });
  await act(async () => tabs(en['settings.downloads.onStart.include'])[0].click());
  await act(async () => tabs(en['settings.downloads.onStart.exclude'])[1].click());

  expect(patched).toContainEqual({ dupesOnStart: 'include' });
  expect(patched).toContainEqual({ offlineOnStart: 'exclude' });
});

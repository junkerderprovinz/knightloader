// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { OnboardingWizard } from './OnboardingWizard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const reply = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

let root: Root;
let host: HTMLDivElement;
let settingsUp: boolean;

beforeEach(() => {
  settingsUp = false;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/settings')
        return settingsUp ? reply({ downloadDir: '/downloads/media' }) : new Response('', { status: 500 });
      if (url.startsWith('/api/uistate')) return reply({});
      return reply([]);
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

const button = (text: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent === text)!;

it('offers to load the settings again on the folder step when they did not come', async () => {
  await act(async () =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          <OnboardingWizard />
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
  await act(async () => button('Next').click());
  const dialog = document.querySelector('[role="dialog"]')!;
  expect(dialog.textContent).toContain('Could not load this.');

  settingsUp = true;
  await act(async () => button('Try again').click());
  expect(dialog.querySelector('input')?.value).toBe('/downloads/media');
});

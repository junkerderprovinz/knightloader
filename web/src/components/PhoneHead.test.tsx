// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { rememberPlace } from '../lib/phonePlaces';
import { setHidden } from '../lib/sidebarPrefs';
import { ToastProvider } from '../lib/toast';
import { PhoneHead } from './PhoneHead';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

/** width answers every width query the way a window `px` wide does. */
function width(px: number): void {
  vi.stubGlobal('matchMedia', (query: string) => {
    const min = /min-width:\s*([\d.]+)(px|rem)/.exec(query);
    const max = /max-width:\s*([\d.]+)(px|rem)/.exec(query);
    const size = (m: RegExpExecArray) => parseFloat(m[1]) * (m[2] === 'rem' ? 16 : 1);
    return {
      matches: (min !== null || max !== null) && (!min || px >= size(min)) && (!max || px <= size(max)),
      addEventListener() {},
      removeEventListener() {},
    };
  });
}

beforeEach(() => {
  width(390);
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({})));
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  setHidden('accounts', false);
  setHidden('instances', false);
  setHidden('overview', false);
  vi.unstubAllGlobals();
});

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}

const show = (path: string) =>
  act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={[path]}>
            <PhoneHead />
            <Where />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );

const names = () => [...host.querySelectorAll('header :is(a, button)')].map((b) => b.getAttribute('aria-label'));
const press = (name: string) =>
  act(async () => host.querySelector<HTMLElement>(`header [aria-label="${name}"]`)!.click());
const where = () => host.querySelector('[data-testid="where"]')!.textContent;

it('names a page of the bar beside the logo, with the event list and the settings at its end', async () => {
  await show('/collector');
  expect(host.querySelector('h1')!.textContent).toBe('Link collector');
  expect(host.querySelector('.glim-page-head-mark svg')).not.toBeNull();
  expect(names()).toEqual(['Open the event list', 'Settings']);

  await press('Settings');
  expect(where()).toBe('/settings');
});

it('leads back from a page the bar has no place for to the place it was opened from', async () => {
  rememberPlace('/downloads');
  await show('/accounts');
  expect(host.querySelector('h1')!.textContent).toBe('Accounts');
  expect(host.querySelector('.glim-page-head-mark')).toBeNull();
  expect(names()).toEqual(['Back', 'Open the event list']);

  await press('Back');
  expect(where()).toBe('/downloads');
});

it('is not drawn beside the rail', async () => {
  width(1280);
  await show('/collector');
  expect(host.querySelector('header')).toBeNull();
});

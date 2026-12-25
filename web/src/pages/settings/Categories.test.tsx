// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Category } from '../../lib/api';
import { CategoriesCard } from './Categories';
import { SettingsProvider, type SettingsDraft } from './context';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

// The menus come from the server, which a test has none of; the card draws
// its rows without them.
vi.mock('../../lib/api', async (actual) => ({
  ...(await actual<typeof import('../../lib/api')>()),
  fetchOptions: () => new Promise(() => {}),
  fetchMediaHooks: () => Promise.resolve([]),
  fetchAfterDownload: () => new Promise(() => {}),
  priorityChoices: () => Promise.resolve([]),
}));

let root: Root;
let host: HTMLDivElement;
let phone: boolean;

beforeEach(() => {
  phone = false;
  vi.stubGlobal('matchMedia', () => ({ matches: phone, addEventListener() {}, removeEventListener() {} }));
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function mount(categories: Category[], extractTo = '') {
  const patch = vi.fn();
  const draft = {
    cfg: { categories, extractTo },
    patch,
    fieldError: () => undefined,
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  const features = { features: { modules: [], pages: [] }, toggle: async () => {} };
  await act(async () =>
    root.render(
      <MemoryRouter>
        <SettingsProvider draft={draft} features={features}>
          <CategoriesCard hue={0} />
        </SettingsProvider>
      </MemoryRouter>,
    ),
  );
  await act(async () => host.querySelector<HTMLButtonElement>('button[aria-haspopup="dialog"]')!.click());
  return patch;
}

const extractionField = () =>
  document.querySelector('[data-glim-label="Extraction folder"]')!.closest('label')!.querySelector('input')!;

describe('a category', () => {
  it('shows its own extraction folder beside the download folder', async () => {
    await mount([{ id: 'serien', name: 'Serien', extractTo: '/media/serien/<packagename>' }]);
    expect(extractionField().value).toBe('/media/serien/<packagename>');
  });

  it('shows the global extraction folder while it has none of its own', async () => {
    await mount([{ id: 'serien', name: 'Serien' }], '/unpacked');
    expect(extractionField().value).toBe('');
    expect(extractionField().placeholder).toBe('/unpacked');
  });

  it('saves the folder typed into it', async () => {
    const patch = await mount([{ id: 'serien', name: 'Serien' }]);
    const input = extractionField();
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, '/media/serien');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    expect(patch).toHaveBeenLastCalledWith({
      categories: [{ id: 'serien', name: 'Serien', extractTo: '/media/serien' }],
    });
  });
});

describe('two categories', () => {
  it('count as one name when they differ only in a capital İ, as the server folds them', async () => {
    await mount([
      { id: 'indirilenler', name: 'indirilenler' },
      { id: '', name: 'İndirilenler' },
    ]);
    expect(document.body.textContent).toContain('There is already a category with this name.');
  });

  it('count as one name when one only adds a fraction, which the server reads as a separator', async () => {
    await mount([
      { id: 'mix', name: 'Mix' },
      { id: '', name: 'Mix ½' },
    ]);
    expect(document.body.textContent).toContain('There is already a category with this name.');
  });
});

describe('a row of the category list', () => {
  const remove = () => host.querySelector<HTMLButtonElement>('button[aria-label="Remove"]');

  it('keeps its buttons on one line on a phone by showing their glyphs alone', async () => {
    await mount([{ id: 'films', name: 'Films' }]);
    expect(remove()?.textContent).toBe('Remove');

    act(() => root.unmount());
    root = createRoot(host);
    phone = true;
    await mount([{ id: 'films', name: 'Films' }]);
    expect(remove()?.textContent).toBe('');
  });
});

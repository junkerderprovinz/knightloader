// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { IconTrash } from '../lib/icons';
import { ConfirmButton } from './ui';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  localStorage.clear();
});

const button = () => host.querySelector<HTMLButtonElement>('button')!;
const words = () => button().querySelector('.glim-btn-label, .glim-sr-only')?.textContent;

const draw = (onConfirm: () => void, props: { compact?: boolean; tone?: 'neutral' | 'accent' } = {}) =>
  act(async () => {
    root.render(
      <I18nProvider>
        <ConfirmButton verb="remove" label="Remove" icon={<IconTrash />} onConfirm={onConfirm} {...props} />
        <button type="button">Elsewhere</button>
      </I18nProvider>,
    );
  });

it('asks on the first press and does it only on the second', async () => {
  const removed = vi.fn();
  await draw(removed);
  act(() => button().click());
  expect(removed).not.toHaveBeenCalled();
  expect(words()).toBe('Really remove?');
  act(() => button().click());
  expect(removed).toHaveBeenCalledOnce();
  expect(words()).toBe('Remove');
});

it('falls back on Escape without doing it', async () => {
  const removed = vi.fn();
  await draw(removed);
  act(() => button().click());
  act(() => {
    button().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  });
  expect(words()).toBe('Remove');
  act(() => button().click());
  expect(removed).not.toHaveBeenCalled();
});

it('falls back on a press elsewhere without doing it', async () => {
  const removed = vi.fn();
  await draw(removed);
  act(() => button().click());
  act(() => {
    host.querySelectorAll('button')[1].dispatchEvent(new Event('pointerdown', { bubbles: true }));
  });
  expect(words()).toBe('Remove');
  expect(removed).not.toHaveBeenCalled();
});

it('shows its glyph alone at rest and its question in words', async () => {
  await draw(() => {}, { compact: true });
  expect(button().querySelector('.glim-btn-label')).toBeNull();
  act(() => button().click());
  expect(button().querySelector('.glim-btn-label')?.textContent).toBe('Really remove?');
});

it('asks in the language the app is set to', async () => {
  localStorage.setItem('kl-lang', 'de');
  await draw(() => {});
  act(() => button().click());
  expect(words()).toBe('Wirklich entfernen?');
});

it('rests like the buttons beside it and fills only as a window\'s answer', async () => {
  await draw(() => {});
  expect(button().classList.contains('glim-confirm-button--quiet')).toBe(true);
  await draw(() => {}, { tone: 'accent' });
  expect(button().classList.contains('glim-confirm-button--quiet')).toBe(false);
});

it("rests in GlimStone's neutral tone and turns to the accent only once it asks", async () => {
  await draw(() => {});
  expect(button().classList.contains('glim-btn--neutral')).toBe(true);
  expect(button().classList.contains('glim-btn--accent')).toBe(false);
  act(() => button().click());
  expect(button().classList.contains('glim-btn--accent')).toBe(true);
});

it("wears the accent at rest as a window's answer", async () => {
  await draw(() => {}, { tone: 'accent' });
  expect(button().classList.contains('glim-btn--accent')).toBe(true);
});

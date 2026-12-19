// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { IconTrash } from '../lib/icons';
import { ConfirmButton, Modal } from './ui';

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

const button = (words: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === words);

const draw = (onConfirm: () => void) =>
  act(async () => {
    root.render(
      <I18nProvider>
        <Modal
          title="Remove"
          onClose={() => {}}
          footer={<ConfirmButton verb="remove" label="Remove" icon={<IconTrash />} onConfirm={onConfirm} />}
        >
          <p>Remove the login?</p>
        </Modal>
      </I18nProvider>,
    );
  });

it('asks once more on the first press and does it only on the second', async () => {
  const removed = vi.fn();
  await draw(removed);
  act(() => button('Remove')!.click());
  expect(removed).not.toHaveBeenCalled();
  act(() => button('Really remove?')!.click());
  expect(removed).toHaveBeenCalledOnce();
});

it('asks in the language the app is set to', async () => {
  localStorage.setItem('kl-lang', 'de');
  await draw(() => {});
  act(() => button('Remove')!.click());
  expect(button('Wirklich entfernen?')).toBeDefined();
});

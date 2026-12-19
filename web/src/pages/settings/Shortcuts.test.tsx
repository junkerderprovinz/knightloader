// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../../lib/i18n';
import { Shortcuts } from './Shortcuts';

const write = vi.fn();

vi.mock('../../lib/commands/overrides', async (original) => ({
  ...(await original<typeof import('../../lib/commands/overrides')>()),
  useShortcutOverrides: () => [{ 'nav.goDownloads': 'alt+d' }, write],
}));

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  write.mockClear();
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const button = (text: string) => [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === text);

it('resets every shortcut on the second press of Reset all, which asks first', async () => {
  await act(async () =>
    root.render(
      <I18nProvider>
        <Shortcuts />
      </I18nProvider>,
    ),
  );
  await act(async () => button('Reset all to default')!.click());
  expect(write).not.toHaveBeenCalled();
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  await act(async () => button('Really reset all?')!.click());
  expect(write).toHaveBeenCalledWith({});
});

// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from './i18n';
import { ToastProvider } from './toast';
import { useUpdateReadyToast } from './useUpdateReadyToast';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const desktop = vi.hoisted(() => ({ ready: undefined as ((version: string) => void) | undefined, restarts: 0 }));

vi.mock('./desktop', () => ({
  onUpdateReady: (callback: (version: string) => void) => {
    desktop.ready = callback;
    return () => {
      desktop.ready = undefined;
    };
  },
}));

vi.mock('./api', async (original) => ({
  ...(await original<typeof import('./api')>()),
  restartIntoUpdate: async () => {
    desktop.restarts++;
  },
}));

let root: Root;
let host: HTMLDivElement;

function Notice() {
  useUpdateReadyToast();
  return null;
}

beforeEach(async () => {
  desktop.restarts = 0;
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <Notice />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it('offers to restart into a version that waits for the next start', async () => {
  act(() => desktop.ready!('1.9.0'));
  const bubble = host.querySelector('.kl-toast')!;
  expect(bubble.textContent).toContain('Version 1.9.0 has been downloaded');

  const restart = [...bubble.querySelectorAll('button')].find((b) => b.textContent === 'Restart now');
  expect(restart).toBeDefined();
  await act(async () => restart!.click());
  expect(desktop.restarts).toBe(1);
});

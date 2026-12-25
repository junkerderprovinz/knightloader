// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { ToastProvider } from '../../../lib/toast';
import { TestCaptchaCard, testRefusal } from './TestCaptchaCard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let sent: unknown[];

beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
  sent = [];
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function drawCard(accounts: object[]) {
  const answers: Record<string, unknown> = {
    '/api/accounts': accounts,
    '/api/accounts/catalogue': [{ id: '2captcha', label: '2Captcha', kind: 'apiKey', group: 'captchaSolver', whereUrl: '' }],
    '/api/captcha/test': { id: 'test-1' },
  };
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/captcha/test') sent.push(JSON.parse(String(init?.body)));
      return new Response(JSON.stringify(answers[url] ?? {}), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <TestCaptchaCard hue={0} />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
}

const solver = (enabled: boolean) => ({ service: '2captcha', account: '', configured: true, enabled });
const buttons = () => [...host.querySelectorAll<HTMLButtonElement>('.glim-empty-foot button')];
const kinds = () => [...host.querySelectorAll<HTMLElement>('[role="tab"]')];
const send = async (label: string) => {
  await act(async () => buttons().find((b) => b.textContent === label)!.click());
};

describe('the test captcha', () => {
  it('goes to the captcha accounts too while one of them could take it', async () => {
    await drawCard([solver(true)]);
    expect(buttons().map((b) => b.textContent)).toEqual(['Send a test captcha', 'Send one to the captcha accounts too']);
    await send('Send one to the captcha accounts too');
    expect(sent).toEqual([{ solvers: true, kind: 'image' }]);
  });

  it('leaves the captcha accounts out while none is switched on', async () => {
    await drawCard([solver(false)]);
    expect(buttons().map((b) => b.textContent)).toEqual(['Send a test captcha']);
  });

  it('offers a picture and the three widget vendors', async () => {
    await drawCard([]);
    expect(kinds().map((k) => k.textContent)).toEqual(['Picture', 'Turnstile', 'hCaptcha', 'reCAPTCHA']);
  });

  it('goes up as a picture until another kind is picked', async () => {
    await drawCard([]);
    await send('Send a test captcha');
    expect(sent).toEqual([{ solvers: false, kind: 'image' }]);
  });

  it('goes up as the widget picked', async () => {
    await drawCard([]);
    await act(async () => kinds()[2].click());
    await send('Send a test captcha');
    expect(sent).toEqual([{ solvers: false, kind: 'hcaptcha' }]);
  });

  it('names what stands in the way of one that did not go up', () => {
    expect(testRefusal(new ApiError('', 'noCaptchaAccount'))).toBe('settings.captcha.testNoAccount');
    expect(testRefusal(new TypeError('Failed to fetch'))).toBe('captcha.networkError');
  });
});

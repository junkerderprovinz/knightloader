// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import type { Task } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { COLUMN_BY_ID, type CellContext } from './columns';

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
});

const waiting: Task = {
  id: 'a',
  url: 'https://ddownload.com/k3m9x2p7q1ab',
  name: 'Fantastic Mr Fox.mkv',
  package: 'Fantastic Mr Fox',
  resolver: 'ddownload',
  size: 1000,
  loaded: 0,
  speed: 0,
  status: 'running',
  reason: 'captcha',
  note: 'Waiting for the captcha ddownload asks for',
  createdAt: '2026-12-01T21:44:25Z',
  priority: 0,
  position: 0,
  enabled: true,
};

function status(phoneCaptchas: ReadonlySet<string>): string {
  const ctx: CellContext = { t: (key) => en[key], base: '/api', profile: 'downloads', phoneCaptchas };
  act(() => root.render(<I18nProvider>{COLUMN_BY_ID.get('status')?.render(waiting, ctx)}</I18nProvider>));
  return host.textContent ?? '';
}

it('sends a download whose captcha only the phone app shows to the phone app', () => {
  const text = status(new Set(['a']));
  expect(text).toContain(en['captcha.phoneOnly']);
  expect(text).not.toContain(waiting.note);
});

it('keeps the backend’s note while the captcha can be answered on this page', () => {
  const text = status(new Set());
  expect(text).toContain(waiting.note);
  expect(text).not.toContain(en['captcha.phoneOnly']);
});

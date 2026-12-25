// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import { OfflinePill, RepairPill, StatusPill, UnpackPill } from './StatusPill';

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

it.each([
  ['a status', <StatusPill status="done" />],
  ['a file that is gone', <OfflinePill />],
  ['an unpacking', <UnpackPill state="running" percent={40} />],
  ['a par2 check', <RepairPill repair={{ stage: 'verifying' }} />],
])('writes %s as a coloured word with its glyph, without a badge', (_name, pill) => {
  act(() => root.render(pill));
  expect(host.querySelector('svg')).not.toBeNull();
  expect(host.textContent).not.toBe('');
  expect(host.querySelector('.glim-pill, [class*="bg-"]')).toBeNull();
});

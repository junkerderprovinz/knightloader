// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { VpnProvider, VpnState } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { VpnConfigs } from './VpnConfigs';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let fetched: string[];

beforeEach(() => {
  fetched = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      fetched.push(`${init?.method ?? 'GET'} ${url}`);
      return new Promise(() => {});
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

const PROTON: VpnProvider = {
  id: 'protonvpn',
  name: 'Proton VPN',
  fields: ['config'],
  portForwarding: true,
  configured: true,
  state: 'connected',
  configs: [
    { id: '1', name: 'CH#12' },
    { id: '2', name: 'AT#3' },
  ],
  configInUse: '1',
};

function show() {
  const run = vi.fn(async (call: () => Promise<VpnState>) => {
    void call();
  });
  act(() =>
    root.render(
      <I18nProvider>
        <VpnConfigs provider={PROTON} inUse hue={0} act={run} onState={() => {}} />
      </I18nProvider>,
    ),
  );
  return run;
}

it('lists the files by name with the one in use checked', () => {
  show();
  const radios = [...host.querySelectorAll('[role="radio"]')];
  expect(radios.map((r) => r.textContent)).toEqual(['CH#12', 'AT#3']);
  expect(radios.map((r) => r.getAttribute('aria-checked'))).toEqual(['true', 'false']);
});

it('picks another file through the engine, and leaves the one in use alone', () => {
  const run = show();
  const radios = host.querySelectorAll<HTMLButtonElement>('[role="radio"]');
  act(() => radios[0].click());
  expect(run).not.toHaveBeenCalled();
  act(() => radios[1].click());
  expect(run).toHaveBeenCalledOnce();
  expect(fetched).toEqual(['POST /api/vpn/protonvpn/configs/2/use']);
});

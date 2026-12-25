// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { VpnProvider, VpnState } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { ToastProvider } from '../../../lib/toast';
import { VpnCard } from './VpnCard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let calls: string[];
let state: VpnState;

const provider = (fields: Partial<VpnProvider>): VpnProvider => ({
  id: 'mullvad',
  name: 'Mullvad VPN',
  fields: [],
  portForwarding: false,
  configured: true,
  state: 'idle',
  ...fields,
});

const vpn = (active: string, ...providers: VpnProvider[]): VpnState => ({
  active,
  providers,
  routes: { torrents: true, hosters: false, ytdlp: false, debrid: false, usenet: false },
});

beforeEach(() => {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (init?.method && init.method !== 'GET') calls.push(`${init.method} ${url}`);
      return new Response(JSON.stringify(state), { status: 200, headers: { 'Content-Type': 'application/json' } });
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

async function show(next: VpnState) {
  state = next;
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <VpnCard hue={0} routesHue={1} configsHue={4} />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
}

const row = (name: string) => host.querySelector<HTMLElement>(`.glim-connection[aria-label="${name}"]`)!;
const button = (within: HTMLElement, label: string) =>
  [...within.querySelectorAll('button')].find((b) => b.textContent === label)!;

it('shows a provider as a connected service with the file it uses and where it leaves', async () => {
  await show(
    vpn(
      'protonvpn',
      provider({
        id: 'protonvpn',
        name: 'Proton VPN',
        state: 'connected',
        exitIp: '203.0.113.7',
        configs: [
          { id: '1', name: 'CH#12' },
          { id: '2', name: 'AT#3' },
        ],
        configInUse: '2',
      }),
    ),
  );
  expect(row('Proton VPN').querySelector('.glim-connection-status')!.textContent).toBe('AT#3 · Exit address 203.0.113.7');
  expect(row('Proton VPN').textContent).toContain('Connected');
});

it('says in its row why a provider failed', async () => {
  await show(vpn('mullvad', provider({ state: 'failed', errorCode: 'vpn-timeout' })));
  expect(row('Mullvad VPN').querySelector('[role="status"]')!.textContent).toBe('The server did not answer. Try another location.');
});

it('switches the VPN on and off from the row', async () => {
  await show(vpn('mullvad', provider({ state: 'connected' }), provider({ id: 'custom', name: 'My server' })));
  await act(async () => button(row('My server'), 'Enable').click());
  await act(async () => button(row('Mullvad VPN'), 'Disable').click());
  expect(calls).toEqual(['POST /api/vpn/custom/connect', 'POST /api/vpn/disconnect']);
});

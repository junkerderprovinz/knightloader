// The VPN routes as the browser plays them while the instance has none of its
// own: the same answers and refusals, kept in this browser. A connect takes a
// few seconds and then holds an address from the documentation range and, where
// the provider forwards one, a port. What it refuses is worded the way the
// engine refuses it, so the page shows every state:
//
//   a config without [Interface] or a private key that is not one   vpn-config-invalid
//   a login or token with "fail" in it                               vpn-login-refused
//   the location "timeout"                                           vpn-timeout
import { ApiError, type VpnConnectFields, type VpnProvider, type VpnRoutes, type VpnState } from './api';
import { VPN_SETUPS } from './vpnProviders';

const KEY = 'kl-vpn-mock';
export const CONNECT_MS = 2500;

type Login = VpnConnectFields;

/** The WireGuard files of a provider that takes them, the way the engine keeps them. */
interface Files {
  list: { id: string; name: string; config: string }[];
  use: string;
}

interface Stored {
  active: string;
  logins: Record<string, Login>;
  /** When the active connect settles, in ms since the epoch. */
  readyAt: number;
  failCode: string;
  exitIp: string;
  port: number;
  routes?: VpnRoutes;
  files?: Record<string, Files>;
}

const DEFAULT_ROUTES: VpnRoutes = { torrents: true, hosters: false, ytdlp: false, debrid: false, usenet: false };

const ERRORS: Record<string, string> = {
  'vpn-config-invalid': 'This is not a WireGuard configuration.',
  'vpn-login-refused': 'The provider refused the login.',
  'vpn-timeout': 'The server did not answer.',
};

// A 44-character base64 key of 32 bytes, as wg genkey writes it.
const WG_KEY = /^[A-Za-z0-9+/]{42}[AEIMQUYcgkosw480]=$/;

let memory: Stored | null = null;

function load(): Stored {
  if (memory) return memory;
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) memory = JSON.parse(raw) as Stored;
  } catch {
    // Without storage the state lives as long as the page.
  }
  memory ??= { active: '', logins: {}, readyAt: 0, failCode: '', exitIp: '', port: 0 };
  return memory;
}

function save(s: Stored) {
  memory = s;
  try {
    localStorage.setItem(KEY, JSON.stringify(s));
  } catch {
    // As in load.
  }
}

function state(s: Stored, now: number): VpnState {
  const providers = VPN_SETUPS.map((p): VpnProvider => {
    const base: VpnProvider = {
      id: p.id,
      name: p.name,
      fields: [...p.fields],
      portForwarding: p.portForwarding,
      configured: p.id in s.logins,
      state: 'idle',
    };
    const files = s.files?.[p.id];
    if (files) {
      base.configs = files.list.map(({ id, name }) => ({ id, name }));
      base.configInUse = files.use;
    }
    if (p.id !== s.active) return base;
    if (now < s.readyAt) return { ...base, state: 'connecting' };
    if (s.failCode) return { ...base, state: 'failed', error: ERRORS[s.failCode], errorCode: s.failCode };
    return {
      ...base,
      state: 'connected',
      exitIp: s.exitIp,
      ...(p.portForwarding ? { forwardedPort: s.port } : {}),
    };
  });
  return { active: s.active, routes: s.routes ?? DEFAULT_ROUTES, providers };
}

/** failureOf is the code a connect with this login ends in, '' for none. */
function failureOf(login: Login): string {
  if (login.config !== undefined && !(/\[Interface\]/i.test(login.config) && /PrivateKey\s*=/i.test(login.config))) {
    return 'vpn-config-invalid';
  }
  if (login.privateKey !== undefined && !WG_KEY.test(login.privateKey.trim())) return 'vpn-config-invalid';
  const secret = [login.accountNumber, login.token, login.username, login.password].join(' ');
  if (/fail/i.test(secret)) return 'vpn-login-refused';
  if (login.location?.trim().toLowerCase() === 'timeout') return 'vpn-timeout';
  return '';
}

/** serverOf names a file after the server it is for, as the engine does. */
function serverOf(config: string): string {
  const peer = config.split(/\[Peer\]/i)[1] ?? '';
  const comment = /^\s*#\s*(\S.*)$/m.exec(peer);
  if (comment) return comment[1].trim();
  return /Endpoint\s*=\s*\[?([^\]\s]+?)\]?:\d+/i.exec(peer)?.[1] ?? '';
}

/** addFile keeps a file beside a provider's others, the same file once. */
function addFile(files: Files | undefined, name: string, config: string): { files: Files; id: string } {
  const list = files?.list ?? [];
  const same = list.find((f) => f.config === config);
  if (same) return { files: { list, use: files?.use ?? same.id }, id: same.id };
  const id = String(Math.max(0, ...list.map((f) => Number(f.id) || 0)) + 1);
  const next = [...list, { id, name: name.trim() || serverOf(config), config }];
  return { files: { list: next, use: files?.use || id }, id };
}

function setupOf(id: string) {
  const provider = VPN_SETUPS.find((p) => p.id === id);
  if (!provider) throw new ApiError(`no VPN provider "${id}"`, 'vpn-unknown', undefined, 404);
  return provider;
}

function connect(s: Stored, id: string, fields: Login, now: number): Stored {
  const provider = setupOf(id);
  const login: Login = { ...s.logins[id] };
  let files = s.files ?? {};
  const config = fields.config ?? '';
  if (provider.fields.includes('config') && config.trim() !== '') {
    const added = addFile(files[id], fields.name ?? '', config);
    files = { ...files, [id]: { ...added.files, use: added.id } };
  }
  for (const [k, v] of Object.entries(fields) as [keyof Login, string][]) {
    if (k !== 'name' && v.trim() !== '') login[k] = v;
  }
  const kept = files[id];
  if (kept) login.config = kept.list.find((f) => f.id === kept.use)?.config ?? kept.list[0].config;
  const missing = provider.fields.find((f) => f !== 'location' && !login[f]?.trim());
  if (missing) {
    const err = new ApiError(`${missing} is missing`, 'vpn-field-missing', { field: missing }, 400);
    err.field = missing;
    throw err;
  }
  return {
    ...s,
    files,
    active: id,
    logins: { ...s.logins, [id]: login },
    readyAt: now + CONNECT_MS,
    failCode: failureOf(login),
    exitIp: `203.0.113.${2 + Math.floor(Math.random() * 252)}`,
    port: 49152 + Math.floor(Math.random() * 16383),
  };
}

/** changeFiles answers the calls on a provider's WireGuard files. */
function changeFiles(s: Stored, method: string, path: string, body: string, now: number): Stored | null {
  const at = /^\/([^/]+)\/configs(?:\/([^/]+))?(\/use)?$/.exec(path);
  if (!at) return null;
  const id = decodeURIComponent(at[1]);
  const config = at[2] === undefined ? undefined : decodeURIComponent(at[2]);
  if (!setupOf(id).fields.includes('config')) {
    throw new ApiError('this provider keeps no WireGuard files', 'vpn-configs-unsupported', undefined, 400);
  }
  const files = s.files?.[id];
  const keep = (next: Files | undefined): Stored => {
    const all = { ...s.files };
    if (next) all[id] = next;
    else delete all[id];
    return { ...s, files: all };
  };
  if (method === 'POST' && config === undefined) {
    const { name, config: text } = JSON.parse(body) as { name: string; config: string };
    if (failureOf({ config: text })) throw new ApiError('This is not a WireGuard configuration.', 'vpn-config-invalid', { field: 'config' }, 400);
    const next = keep(addFile(files, name, text).files);
    return { ...next, logins: { ...next.logins, [id]: next.logins[id] ?? {} } };
  }
  if (!files || !files.list.some((f) => f.id === config)) {
    throw new ApiError(`no file "${config}"`, 'vpn-config-unknown', undefined, 404);
  }
  if (method === 'PUT' && !at[3]) {
    const { name } = JSON.parse(body) as { name: string };
    return keep({ ...files, list: files.list.map((f) => (f.id === config ? { ...f, name: name.trim() || f.name } : f)) });
  }
  if (method === 'POST' && at[3]) {
    const next = keep({ ...files, use: config! });
    return next.active === id ? connect(next, id, {}, now) : next;
  }
  if (method === 'DELETE' && !at[3]) {
    if (files.list.length === 1) {
      const logins = { ...s.logins };
      delete logins[id];
      return { ...keep(undefined), logins, active: s.active === id ? '' : s.active };
    }
    const i = files.list.findIndex((f) => f.id === config);
    const use = files.use === config ? files.list[(i + 1) % files.list.length].id : files.use;
    const next = keep({ list: files.list.filter((f) => f.id !== config), use });
    return next.active === id && use !== files.use ? connect(next, id, {}, now) : next;
  }
  return null;
}

/** mockVpn answers one call to /api/vpn{path}. */
export async function mockVpn(path: string, init?: RequestInit, now = Date.now()): Promise<VpnState> {
  let s = load();
  const method = init?.method ?? 'GET';
  const connectTo = /^\/([^/]+)\/connect$/.exec(path);
  if (method === 'POST' && connectTo) {
    const body = JSON.parse(String(init?.body ?? '{}')) as { fields?: Login };
    s = connect(s, decodeURIComponent(connectTo[1]), body.fields ?? {}, now);
  } else if (path.includes('/configs')) {
    const next = changeFiles(s, method, path, String(init?.body ?? '{}'), now);
    if (!next) throw new ApiError(`${method} /api/vpn${path} is not a VPN route`, undefined, undefined, 404);
    s = next;
  } else if (method === 'PUT' && path === '/routes') {
    s = { ...s, routes: JSON.parse(String(init?.body ?? '{}')) as VpnRoutes };
  } else if (method === 'POST' && path === '/disconnect') {
    s = { ...s, active: '' };
  } else if (method === 'DELETE' && path.startsWith('/')) {
    const id = decodeURIComponent(path.slice(1));
    const logins = { ...s.logins };
    delete logins[id];
    const files = { ...s.files };
    delete files[id];
    s = { ...s, logins, files, active: s.active === id ? '' : s.active };
  } else if (method !== 'GET' || path !== '') {
    throw new ApiError(`${method} /api/vpn${path} is not a VPN route`, undefined, undefined, 404);
  }
  save(s);
  return state(s, now);
}

/** resetMockVpn drops what the stand-in holds, for tests. */
export function resetMockVpn() {
  memory = null;
  try {
    localStorage.removeItem(KEY);
  } catch {
    // As in load.
  }
}

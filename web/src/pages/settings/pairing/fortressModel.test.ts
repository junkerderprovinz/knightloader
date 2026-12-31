import { describe, expect, it } from 'vitest';
import type { FortressMember } from '../../../lib/api';
import { en } from '../../../lib/locales/en';
import { fortressApps, fortressPermissions, memberStatus, permissionOf, phraseCode, scanCode } from './fortressModel';

const t = (key: keyof typeof en, vars: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(vars[name]));

const member = (over: Partial<FortressMember>): FortressMember => ({
  id: 'm1',
  app: 'arrowloop',
  name: 'ArrowLoop',
  version: '2.1.0',
  device: 'Tower',
  deployment: 'container',
  kind: 'instance',
  online: true,
  relay: false,
  open: true,
  ...over,
});

describe('fortressApps', () => {
  it('puts each other app on one card with a row per place it runs, and leaves KnightLoader out', () => {
    const apps = fortressApps(
      [
        member({}),
        member({ id: 'm2', device: 'Cellar', online: false, lastSeen: 1000 }),
        member({ id: 'm3', app: 'knightloader', name: 'KnightLoader' }),
        member({ id: 'm4', app: 'bombvault', name: 'BombVault', kind: 'mobile', relay: true }),
      ],
      new Set(['m3']),
      (unix) => `at ${unix}`,
      t,
    );
    expect(apps.map((a) => a.id)).toEqual(['arrowloop', 'bombvault']);
    expect(apps[0].instances).toEqual([
      { id: 'm1', device: 'Tower', deviceKind: 'server', form: 'container', version: '2.1.0', presence: 'connected', relay: false, lastSeen: undefined, open: {}, doubt: undefined, print: 'm1' },
      { id: 'm2', device: 'Cellar', deviceKind: 'server', form: 'container', version: '2.1.0', presence: 'away', relay: false, lastSeen: 'at 1000', open: {}, doubt: undefined, print: 'm2' },
    ]);
    expect(apps[1].instances[0]).toMatchObject({ deviceKind: 'phone', relay: true, open: undefined });
  });

  it('lists a KnightLoader that is not in the pairing, so it can be removed', () => {
    const odd = member({ id: 'm9', app: 'knightloader', name: 'KnightLoader' });
    expect(fortressApps([odd], new Set(['m3']), String, t).map((a) => a.id)).toEqual(['knightloader']);
    expect(fortressApps([odd], null, String, t)).toEqual([]);
  });

  it('shows each app with the logo it sends, from whichever of its places knows it', () => {
    const icon = 'data:image/svg+xml;base64,PHN2Zy8+';
    const apps = fortressApps([member({}), member({ id: 'm2', icon }), member({ id: 'm3', app: 'bombvault', name: 'BombVault' })], null, String, t);
    expect(apps.map((a) => [a.id, a.logo])).toEqual([
      ['arrowloop', icon],
      ['bombvault', undefined],
    ]);
  });

  it('shows a member that never said its app by its device, away and with nothing to open', () => {
    const apps = fortressApps(
      [
        member({ id: 'cellar-member', app: '', name: '', version: '', device: 'Cellar', deployment: 'plugin', online: false, open: false, lastSeen: 1000 }),
        member({ id: 'attic-member', app: '', name: '', version: '', device: 'Attic', deployment: '', online: false, open: false }),
      ],
      new Set(['m3']),
      (unix) => `at ${unix}`,
      t,
    );
    expect(apps.map((a) => a.name)).toEqual(['Attic', 'Cellar']);
    expect(apps[1].instances).toEqual([
      { id: 'cellar-member', device: 'Cellar', deviceKind: 'server', form: 'plugin', version: undefined, presence: 'away', relay: false, lastSeen: 'at 1000', open: undefined, doubt: undefined, print: 'r-member' },
    ]);
  });

  it('opens a plugin too, which shows its status instead of pages', () => {
    const [app] = fortressApps([member({ app: 'tollroll', name: 'TollRoll', deployment: 'plugin', open: false })], null, String, t);
    expect(app.instances[0]).toMatchObject({ form: 'plugin', open: {} });
  });

  it('doubts two members that claim one app on one server, and names each by the end of its id', () => {
    const apps = fortressApps(
      [
        member({ id: 'aaaaaaaa11111111', host: 'Tower', device: 'Tower' }),
        member({ id: 'bbbbbbbb22222222', host: 'Tower', device: 'Somewhere' }),
        member({ id: 'cccccccc33333333', host: 'Cellar', device: 'Cellar' }),
        member({ id: 'dddddddd44444444', app: 'bombvault', name: 'BombVault', host: 'Tower', device: 'Tower' }),
      ],
      null,
      String,
      t,
    );
    const [arrow, bomb] = [apps.find((a) => a.id === 'arrowloop')!, apps.find((a) => a.id === 'bombvault')!];
    expect(arrow.instances.map((i) => [i.print, !!i.doubt])).toEqual([
      ['11111111', true],
      ['22222222', true],
      ['33333333', false],
    ]);
    expect(bomb.instances[0].doubt).toBeUndefined();
  });

  it('says nothing of when a member that was never seen was last there', () => {
    const [app] = fortressApps([member({ online: false })], null, (unix) => `at ${unix}`, t);
    expect(app.instances[0].lastSeen).toBeUndefined();
  });

  it('says in words that an instance runs as a server and leaves the other forms to the card', () => {
    const [app] = fortressApps([member({ deployment: 'server' }), member({ id: 'm2', deployment: 'desktop' })], null, String, t);
    expect(app.instances.map((i) => i.form)).toEqual([en['instances.kind.server'], 'desktop']);
  });
});

describe('fortressPermissions', () => {
  const members = [member({}), member({ id: 'm2', app: 'bombvault', name: 'BombVault' })];

  it('words what KnightLoader runs at ArrowLoop and what a backup app may do here, naming both apps', () => {
    const perms = fortressPermissions(
      [
        { from: 'knightloader', to: 'arrowloop', action: 'jobs.run', on: true },
        { from: 'bombvault', to: 'knightloader', action: 'backup.import', on: false },
      ],
      members,
      t,
    );
    expect(perms).toEqual([
      {
        id: '["knightloader","arrowloop","jobs.run"]',
        from: 'knightloader',
        to: ['arrowloop'],
        on: true,
        title: en['pairing.fortressAction.jobsRun'],
        detail: 'Lets KnightLoader do this in ArrowLoop',
        onlyAtReceiver: false,
      },
      {
        id: '["bombvault","knightloader","backup.import"]',
        from: 'bombvault',
        to: ['knightloader'],
        on: false,
        title: en['pairing.fortressAction.backupImport'],
        detail: 'Lets BombVault do this in KnightLoader',
        onlyAtReceiver: true,
      },
    ]);
  });

  it('names the switch that lets another app call the tools for assistants here', () => {
    const [p] = fortressPermissions([{ from: 'bombvault', to: 'knightloader', action: 'mcp.act', on: true }], members, t);
    expect(p).toMatchObject({ title: en['pairing.fortressAction.mcpAct'], detail: 'Lets BombVault do this in KnightLoader' });
  });

  it('shows an action it has no words for by its name', () => {
    const [p] = fortressPermissions([{ from: 'knightloader', to: 'shiplog', action: 'update.run', on: true }], members, t);
    expect(p).toMatchObject({ title: 'update.run', detail: 'Lets KnightLoader do this in shiplog' });
  });

  it('reads a switch back from its id', () => {
    for (const p of [
      { from: 'knightloader', to: 'arrowloop', action: 'jobs.list', on: false },
      { from: 'evil knightloader mcp.act', to: 'knightloader', action: 'x', on: false },
    ]) {
      const [row] = fortressPermissions([p], members, t);
      expect(permissionOf(row.id, false)).toEqual(p);
    }
  });
});

describe('phraseCode', () => {
  const words = ['abandon', 'about'];
  const project = 'wss://parleyport.halleluja.design/relay/connect';
  const code = (relayMode: 'project' | 'own' | 'off', relayUrl: string) => phraseCode(words, { relayMode, relayUrl, projectRelayUrl: project });

  it('carries the words alone on the project relay or none', () => {
    expect(code('project', project)).toBe('abandon about');
    expect(code('off', '')).toBe('abandon about');
  });

  it('names an own relay on a second line as the socket the app dials', () => {
    expect(code('own', 'https://relay.example.com')).toBe('abandon about\nwss://relay.example.com/relay/connect');
    expect(code('own', 'http://10.0.0.5:8080/alpha/')).toBe('abandon about\nws://10.0.0.5:8080/alpha/relay/connect');
    expect(code('own', 'wss://example.com/r/connect')).toBe('abandon about\nwss://example.com/r/connect');
  });

  it('leaves out an own relay that is the project relay or no address', () => {
    expect(code('own', 'https://parleyport.halleluja.design')).toBe('abandon about');
    expect(code('own', 'relay.example.com')).toBe('abandon about');
    expect(code('own', 'ftp://relay.example.com')).toBe('abandon about');
  });
});

describe('scanCode', () => {
  const words = ['abandon', 'about'];
  const group = { relayMode: 'own', relayUrl: 'https://relay.example.com', projectRelayUrl: 'wss://parleyport.halleluja.design/relay/connect' } as const;
  const id = '00b7ff0a'.repeat(5);
  const digits = '000183255010'.repeat(5);

  it('names the instance between the words and the relay', () => {
    expect(scanCode(words, { ...group, id })).toBe(`abandon about\n${digits}\nwss://relay.example.com/relay/connect`);
    expect(scanCode(words, { ...group, relayMode: 'project', id })).toBe(`abandon about\n${digits}`);
  });

  it('carries what Copy does while the instance has no id', () => {
    expect(scanCode(words, { ...group, id: '' })).toBe(phraseCode(words, group));
  });
});

describe('memberStatus', () => {
  it('hands the status window the report and the log with every time formatted', () => {
    const shown = memberStatus(
      {
        report: {
          state: 'warning',
          needsYou: [{ severity: 'warn', text: 'One update waits' }],
          work: null,
          next: [{ title: 'Check', at: '2026-11-12T20:00:00Z' }],
        },
        log: [{ at: '2026-11-12T19:00:00Z', level: 'info', text: 'Updated' }],
      },
      (iso) => `at ${iso}`,
    );
    expect(shown).toEqual({
      report: {
        state: 'warning',
        needsYou: [{ severity: 'warn', text: 'One update waits' }],
        work: [],
        next: [{ title: 'Check', at: 'at 2026-11-12T20:00:00Z' }],
      },
      log: [{ at: 'at 2026-11-12T19:00:00Z', level: 'info', text: 'Updated' }],
    });
  });
});

// The stacks the app opens an instance in. The overview always lies under an
// instance's screens, so Back leaves the instance for the overview, the
// overview's Back leaves the app, and no screen the person has left keeps
// calling the instance from under another.

export type InstanceScreen = 'Downloads' | 'Captchas';

/** The two halves of an instance's list, one screen turned over by its tab. */
export type ListTab = 'downloads' | 'collector';

/** instanceStack opens one instance on `open`, with the overview below it and
 *  its downloads below the captcha list. */
export function instanceStack(open: InstanceScreen = 'Downloads', tab?: ListTab) {
  return {
    index: open === 'Captchas' ? 2 : 1,
    routes: [
      { name: 'Connections' as const },
      { name: 'Downloads' as const, params: tab ? { tab } : {} },
      ...(open === 'Captchas' ? [{ name: 'Captchas' as const }] : []),
    ],
  };
}

/** onScreen is the instance whose tasks or captchas the person is looking at,
 *  so the watch keeps its notices to itself, or null on every other screen. */
export function onScreen(screen: string | undefined, connId: string | null): string | null {
  return screen === 'Downloads' || screen === 'Captchas' ? connId : null;
}

/** The tabs at the foot of the screen. */
export type Tab = 'Connections' | 'Downloads' | 'Collector' | 'Captchas';

/** tabOf is the tab a screen belongs to, or null for one under none, such as the settings. */
export function tabOf(screen: string | undefined, list?: ListTab): Tab | null {
  if (screen === 'Downloads') return list === 'collector' ? 'Collector' : 'Downloads';
  if (screen === 'Connections' || screen === 'Captchas') return screen;
  return null;
}

/** What moves the stack from one tab to another. */
export type TabStep =
  | { kind: 'popTo' | 'push'; name: 'Connections' | 'Downloads' | 'Captchas'; params?: { tab: ListTab } }
  | { kind: 'params'; params: { tab: ListTab } }
  | { kind: 'reset'; state: ReturnType<typeof instanceStack> };

/**
 * tabStep is the move from tab `from` to tab `to`. The downloads and the
 * collector are one screen, so going between them turns it over in place
 * rather than opening it again and asking the instance for everything twice.
 */
export function tabStep(from: Tab | null, to: Tab): TabStep {
  if (to === 'Connections') return { kind: 'popTo', name: 'Connections' };
  if (to === 'Captchas') {
    return from === 'Downloads' || from === 'Collector' ? { kind: 'push', name: 'Captchas' } : { kind: 'reset', state: instanceStack('Captchas') };
  }
  const params = { tab: to === 'Collector' ? ('collector' as const) : ('downloads' as const) };
  if (from === 'Downloads' || from === 'Collector') return { kind: 'params', params };
  if (from === 'Captchas') return { kind: 'popTo', name: 'Downloads', params };
  return { kind: 'push', name: 'Downloads', params };
}

/** The pages the settings open from their first page, the more page. */
export const SETTINGS_PAGES = ['subscriptions', 'cnl', 'general', 'look', 'notifications', 'backups', 'apps', 'info'] as const;
export type SettingsPage = (typeof SETTINGS_PAGES)[number];

/** The pages reached often sit on top as squares, the rest follow as tiles. */
export const SETTINGS_SQUARES: SettingsPage[] = ['subscriptions', 'cnl'];
export const SETTINGS_TILES: SettingsPage[] = ['general', 'look', 'notifications', 'backups', 'apps', 'info'];

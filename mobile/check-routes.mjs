// Back from an instance lands on the overview, Back on the overview leaves the
// app, and the watch only holds back the news of an instance on screen.
//
// src/routes.ts imports nothing at run time, so node strips its types, and
// React Navigation's own stack router plays the actions App.tsx dispatches.
//
// Run by hand and by CI, from mobile/: `node check-routes.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { CommonActions, StackActions, StackRouter } from '@react-navigation/routers';

const here = dirname(fileURLToPath(import.meta.url));
const r = await import(pathToFileURL(join(here, 'src', 'routes.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const routeNames = ['Connections', 'RelayConnect', 'Downloads', 'AddDownload', 'Share', 'Captchas', 'Settings'];
const router = StackRouter({});
const options = { routeNames, routeParamList: {}, routeGetIdList: {} };
const start = (partial) => router.getRehydratedState(partial, options);
const act = (state, action) => router.getStateForAction(state, action, options);
const names = (state) => (state ? state.routes.map((x) => x.name) : null);

let state = start(r.instanceStack());
expect('a cold start on an instance has the overview below it', names(state), ['Connections', 'Downloads']);
state = act(state, StackActions.popTo('Connections'));
expect("the instance's Back badge goes down to the overview", names(state), ['Connections']);
expect("and the overview's Back has nothing to go back to", act(state, CommonActions.goBack()), null);

state = start({ index: 1, routes: [{ name: 'Connections' }, { name: 'RelayConnect' }] });
state = act(state, CommonActions.reset(r.instanceStack()));
expect('a pairing replaces the phrase screen with the instance', names(state), ['Connections', 'Downloads']);
state = act(state, CommonActions.goBack());
expect('so Back from it never shows the words again', names(state), ['Connections']);

state = start({ index: 1, routes: [{ name: 'Connections' }, { name: 'Settings' }] });
state = act(state, CommonActions.reset(r.instanceStack('Captchas')));
expect('a captcha notice opens the list over its instance', names(state), ['Connections', 'Downloads', 'Captchas']);

state = start(r.instanceStack('Downloads', 'collector'));
expect('a share opens on the collector', state.routes[1].params, { tab: 'collector' });

expect('the downloads of an instance are on screen', r.onScreen('Downloads', 'c1'), 'c1');
expect('so is its captcha list', r.onScreen('Captchas', 'c1'), 'c1');
expect('the overview shows no instance', r.onScreen('Connections', 'c1'), null);
expect('nor do the settings', r.onScreen('Settings', 'c1'), null);

// The tab bar: each tab lands on its screen with the overview still below
// the instance, so Back keeps going where it went before.
const tabbed = (state, to) => {
  const step = r.tabStep(r.tabOf(state.routes[state.index].name, state.routes[state.index].params?.tab), to);
  if (step.kind === 'popTo') return act(state, StackActions.popTo(step.name, step.params));
  if (step.kind === 'push') return act(state, StackActions.push(step.name, step.params));
  if (step.kind === 'reset') return act(state, CommonActions.reset(step.state));
  return act(state, { ...CommonActions.setParams(step.params), source: state.routes[state.index].key });
};
const shown = (state) => [names(state), state.routes[state.index].params?.tab ?? 'downloads'];

state = start(r.instanceStack());
state = tabbed(state, 'Collector');
expect('the collector tab turns the same screen over', shown(state), [['Connections', 'Downloads'], 'collector']);
state = tabbed(state, 'Downloads');
expect('and the downloads tab turns it back', shown(state), [['Connections', 'Downloads'], 'downloads']);
state = tabbed(state, 'Captchas');
expect('the captcha tab opens the list over the downloads', names(state), ['Connections', 'Downloads', 'Captchas']);
state = tabbed(state, 'Collector');
expect('a tab from the captchas goes back down to the collector', shown(state), [['Connections', 'Downloads'], 'collector']);
state = tabbed(state, 'Connections');
expect('the overview tab leaves the instance', names(state), ['Connections']);
state = tabbed(state, 'Downloads');
expect('the downloads tab opens the instance again over the overview', names(state), ['Connections', 'Downloads']);
state = tabbed(start({ index: 0, routes: [{ name: 'Connections' }] }), 'Captchas');
expect('the captcha tab from the overview opens the list over its instance', names(state), ['Connections', 'Downloads', 'Captchas']);
expect('the settings belong to no tab', r.tabOf('Settings'), null);

const pages = [...r.SETTINGS_SQUARES, ...r.SETTINGS_TILES];
expect('the more page offers every settings page once', [...new Set(pages)].sort(), [...r.SETTINGS_PAGES].sort());
expect('no settings page is offered twice', pages.length, r.SETTINGS_PAGES.length);
state = start({ index: 1, routes: [{ name: 'Connections' }, { name: 'Settings' }] });
state = act(state, StackActions.push('Settings', { page: r.SETTINGS_TILES[0] }));
expect('a settings page opens over the more page', names(state), ['Connections', 'Settings', 'Settings']);
state = act(state, CommonActions.goBack());
expect('Back from a settings page lands on the more page', [names(state), state.routes.at(-1).params?.page], [['Connections', 'Settings'], undefined]);

if (problems.length) {
  console.error('Where Back goes:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('Routes: an instance opens over the overview, Back leaves it there, and only its own screens hold back its news.');

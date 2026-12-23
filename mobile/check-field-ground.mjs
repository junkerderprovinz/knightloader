// A text field's ground lies on a view round the input, never on the input.
//
// Android hands an input its theme's own padding back whenever its ground
// changes after it is drawn, as switching the theme or the focus step does,
// and the text then sits against the field's edge. The shared TextInput in
// src/components/Text.tsx keeps the input's ground fixed by moving the wash,
// the sink and the corners onto a view, along with what places the field.
//
// Run by hand and by CI, from mobile/: `node check-field-ground.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { React, compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));

const flatten = (s) => (Array.isArray(s) ? Object.assign({}, ...s.map(flatten)) : (s ?? {}));
const palette = { field: 'rgba(0, 0, 0, 0.05)', fieldFocus: 'rgba(252, 196, 25, 0.14)', surface: '#fff', surface2: '#eee', surface3: '#ddd', hoverRaised: '#ccc' };
const text = compile(join(here, 'src', 'components', 'Text.tsx'), {
  react: { ...React, createContext: (value) => ({ value, Provider: 'Provider' }), useContext: (ctx) => ctx.value },
  'react-native': { StyleSheet: { flatten }, Text: 'NativeText', TextInput: 'NativeTextInput', View: 'View' },
  '../i18n/I18nContext': { useT: () => ({ lang: 'en' }) },
  '../theme/AppearanceContext': { useAppearance: () => ({ c: palette }) },
  '../theme/font': { familyFor: () => 'Plex' },
  '../theme/tokens': { TRACKING: {} },
});

const problems = [];
const check = (what, ok) => {
  if (!ok) problems.push(what);
};

const style = [
  { marginTop: 8, flex: 1, paddingHorizontal: 14, paddingVertical: 10, fontSize: 14 },
  { backgroundColor: palette.field, boxShadow: 'inset 0 1px 0 rgba(0, 0, 0, 0.05)', color: '#111', borderRadius: 6 },
];
const shown = mount(() => text.TextInput({ style, value: 'name' }));
const find = (type) => shown.shown().elements.find((e) => e.type === type)?.props;

const input = find('NativeTextInput');
const shell = find('View');
const field = flatten(input?.style);
check('the input is drawn', input !== undefined);
check('a field with a ground stands in a view', shell !== undefined);
check('the input carries no ground of its own', field.backgroundColor === undefined && field.boxShadow === undefined);
check('the input keeps its padding and its text style', field.paddingHorizontal === 14 && field.paddingVertical === 10 && field.color === '#111');
const ground = flatten(shell?.style);
check('the view carries the wash, the sink and the corners', ground.backgroundColor === palette.field && ground.boxShadow !== undefined && ground.borderRadius === 6);
check('the view takes what places the field', ground.marginTop === 8 && ground.flex === 1 && field.marginTop === undefined && field.flex === undefined);

input?.onFocus?.({});
await shown.settle();
check('focus lifts the view to the focus step and leaves the input alone', flatten(find('View')?.style).backgroundColor === palette.fieldFocus && flatten(find('NativeTextInput')?.style).backgroundColor === undefined);

const bare = mount(() => text.TextInput({ style: { flex: 1, fontSize: 14 } }));
check('a field without a ground is the input alone', bare.shown().elements[0]?.type === 'NativeTextInput');

if (problems.length) {
  console.error(`check-field-ground: ${problems.length} problem(s).`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('ok: a field keeps its ground on a view round the input, so a theme or a focus step never moves its text');

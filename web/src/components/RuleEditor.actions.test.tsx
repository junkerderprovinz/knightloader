// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { RuleEditor, ruleSummary, type Grammar, type Rule } from './RuleEditor';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) =>
      new Response(
        JSON.stringify(
          url === '/api/queue/priorities'
            ? [
                { value: 3, id: 'highest' },
                { value: 0, id: 'default' },
                { value: -3, id: 'lowest' },
              ]
            : [],
        ),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    ),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  document.body.replaceChildren();
  vi.unstubAllGlobals();
});

const grammar = {
  fields: [],
  variables: [],
  actions: [
    { id: 'priority', kind: 'int' },
    { id: 'chunks', kind: 'int', min: 1, max: 16 },
  ],
} as unknown as Grammar;

async function edit(action: Rule['action'], onChange = vi.fn()) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <RuleEditor
          rule={{ action } as Rule}
          field="packagizer.rules.0"
          flavour="packagizer"
          grammar={grammar}
          problems={[]}
          categories={[]}
          onChange={onChange}
        />
      </I18nProvider>,
    ),
  );
  return onChange;
}

const picker = () => document.querySelector<HTMLButtonElement>(`[aria-label^="${en['settings.rules.action.priority']}"]`)!;

it('shows the priority of a rule by its name', async () => {
  await edit({ priority: 3 });
  expect(picker().textContent).toContain(en['priority.highest']);
});

it('leaves the priority alone until one is picked', async () => {
  await edit({});
  expect(picker().textContent).toContain(en['settings.rules.unchanged']);
});

it('names the priority in the one-line reading of a rule', () => {
  const t = ((key: string) => (en as Record<string, string>)[key]) as Parameters<typeof ruleSummary>[0];
  const line = ruleSummary(t, { action: { priority: -3 } }, 'packagizer', new Map([[-3, 'lowest']]));
  expect(line).toContain(`${en['settings.rules.action.priority']}: ${en['priority.lowest']}`);
});

const connections = () => document.querySelector<HTMLInputElement>('input[type="number"]')!;
const arrows = () => [...connections().parentElement!.querySelectorAll('button')];

it('starts the connections of a rule at the lowest number', async () => {
  const onChange = await edit({});
  expect(connections().value).toBe('');
  act(() => arrows()[0].click());
  expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ action: { chunks: 1 } }));
});

it('leaves the connections unchanged once the field is empty', async () => {
  const onChange = await edit({ chunks: 4 });
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(connections(), '');
    connections().dispatchEvent(new Event('input', { bubbles: true }));
  });
  expect(onChange.mock.lastCall![0].action.chunks).toBeUndefined();
});

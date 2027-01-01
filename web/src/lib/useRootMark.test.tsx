// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it } from 'vitest';
import { useRootMark } from './useRootMark';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');

function Mark() {
  useRootMark('data-page-actions');
  return null;
}

it('marks the root until the last component that asked is gone', async () => {
  const marked = () => document.documentElement.hasAttribute('data-page-actions');
  const root = createRoot(document.createElement('div'));
  await act(async () => root.render([<Mark key="a" />, <Mark key="b" />]));
  expect(marked()).toBe(true);
  await act(async () => root.render([<Mark key="b" />]));
  expect(marked()).toBe(true);
  await act(async () => root.unmount());
  expect(marked()).toBe(false);
});

it('leaves no rule that makes WebKit style the whole page for every node', () => {
  const css = fs.readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const selectors = [...css.matchAll(/(?:^|[{};])\s*((?::root|html|body):has\([^{]*)\{/g)].map(([, s]) => s.trim());
  expect(selectors).toContain(':root:has(.glim-window-bar)');
  expect(selectors.filter((s) => /\)\s+[.#\[:\w>]/.test(s))).toEqual([]);
});

// @vitest-environment jsdom
import { KIND_GLYPHS, type InstanceKind } from '@glimstone/core';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { GroupNet } from './GroupNet';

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

/** The badge of a node that reports this deployment, or null for one without. */
function badge(deployment: string) {
  act(() =>
    root.render(
      <GroupNet
        self={{ name: 'tower', sub: '' }}
        nodes={[{ key: 'member:other', deployment, name: 'Other', sub: 'Direct' }]}
        parcels={[]}
        onDelivered={() => {}}
        hot={null}
        onPick={() => {}}
        alt="Your group"
      />,
    ),
  );
  return host.querySelector('svg.wide g[data-nk="member:other"] .kl-net-badge');
}

describe('the badge on a shield', () => {
  const kinds: [string, InstanceKind][] = [
    ['container', 'container'],
    ['server', 'server'],
    ['desktop', 'desktop'],
    ['mobile', 'phone'],
    ['extension', 'extension'],
  ];

  it.each(kinds)('marks a %s with the glyph of its kind, in one ink', (deployment, kind) => {
    const glyph = badge(deployment)?.querySelector('svg');
    const d = /\sd="([^"]+)"/.exec(KIND_GLYPHS[kind].svg)![1];
    expect(glyph?.getAttribute('viewBox')).toBe(KIND_GLYPHS[kind].viewBox);
    expect([...glyph!.querySelectorAll('path')].map((p) => p.getAttribute('d'))).toEqual([d]);
    expect(glyph!.querySelector('[fill], [class*="fill"]')).toBeNull();
    expect(glyph!.getAttribute('class')).toBe('kl-net-kind');
  });

  it('is missing for a kind nobody knows', () => {
    expect(badge('toaster')).toBeNull();
  });
});

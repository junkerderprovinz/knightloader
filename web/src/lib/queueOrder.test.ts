import { describe, expect, it } from 'vitest';

import type { Task } from './api';
import { inQueueOrder } from './queueOrder';

const link = (id: string, over: Partial<Task> = {}): Task => ({
  id,
  url: `https://files.example/${id}`,
  name: `${id}.mkv`,
  package: 'Sintel',
  resolver: 'direct',
  size: 1000,
  loaded: 0,
  speed: 0,
  status: 'queued',
  createdAt: '2026-09-24T12:00:00Z',
  priority: 0,
  position: 0,
  enabled: true,
  ...over,
});

const order = (...tasks: Task[]) => inQueueOrder(tasks).map((t) => t.id);

describe('inQueueOrder', () => {
  it('puts a moved link where it was moved to', () => {
    expect(order(link('a', { position: 2 }), link('b', { position: -1 }), link('c'))).toEqual(['b', 'c', 'a']);
  });

  it('puts the package that was started first in front of one with an earlier name', () => {
    const zebra = link('z', { package: 'Zebra', queuedAt: '2026-09-24T13:00:00Z' });
    const apple = link('a', { package: 'Apple', queuedAt: '2026-09-24T14:00:00Z' });
    expect(order(apple, zebra)).toEqual(['z', 'a']);
  });

  it('keeps a link that joined later with its package', () => {
    const first = link('z2', { package: 'Zebra', queuedAt: '2026-09-24T13:00:00Z' });
    const other = link('a', { package: 'Apple', queuedAt: '2026-09-24T14:00:00Z' });
    const late = link('z1', { package: 'Zebra', queuedAt: '2026-09-24T15:00:00Z' });
    expect(order(first, other, late)).toEqual(['z1', 'z2', 'a']);
  });

  it('goes by name inside a package, numbers by their value', () => {
    expect(order(link('part10'), link('part2'), link('part1'))).toEqual(['part1', 'part2', 'part10']);
  });

  it('takes the day a link was added when its start was never recorded', () => {
    const old = link('z', { package: 'Zebra', createdAt: '2026-09-20T12:00:00Z' });
    const fresh = link('a', { package: 'Apple', queuedAt: '2026-09-24T14:00:00Z' });
    expect(order(fresh, old)).toEqual(['z', 'a']);
  });
});

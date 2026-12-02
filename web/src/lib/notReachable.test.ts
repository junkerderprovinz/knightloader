import { describe, expect, it } from 'vitest';
import { fortressText } from '@glimstone/core';

import { load, AVAILABLE } from './locales';

// One test per language: a catalogue is half a megabyte to compile on first
// load, and all of them in one test outlast its time on a busy machine.
describe('instances.notReachable', () => {
  it.each(AVAILABLE)('says what GlimStone says of a fortress member that is away in %s', async (lang) => {
    const dict = await load(lang);
    expect(dict['instances.notReachable']).toBe(fortressText(lang).away);
    expect('instances.notConnected' in dict).toBe(false);
  });
});

// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest';
import { regionLocale } from '@glimstone/core';
import { keepReadableLanguages } from './browserLanguages';

afterEach(() => vi.restoreAllMocks());

it('formats for the next language when the desktop names one that does not exist', () => {
  vi.spyOn(Navigator.prototype, 'languages', 'get').mockReturnValue(['C', 'de-AT']);
  expect(() => regionLocale('de', '')).toThrow(RangeError);

  keepReadableLanguages();
  expect(regionLocale('de', '')).toBe('de-AT');
  Reflect.deleteProperty(navigator, 'languages');
});

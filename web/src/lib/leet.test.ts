import { expect, it } from 'vitest';

import { isLeet } from './leet';

it('wakes for the 1337 KB/s a person types into the speed field, 1024 bytes each', () => {
  expect(isLeet(1337 * 1024)).toBe(true);
  expect(isLeet(1_337_000)).toBe(false);
});

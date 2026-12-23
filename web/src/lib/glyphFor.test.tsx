import { APP_PASSWORD_CARD_KEYS, AUTO_BACKUP_CARD_KEYS, ENCRYPTION_CARD_KEYS, SIGN_IN_TILE_KEYS } from '@glimstone/core';
import { describe, expect, it } from 'vitest';
import { glyphFor } from './glyphFor';

// The label keys GlimStone's fortress, its windows and its app cards ask a glyph for.
const FORTRESS_KEYS = [
  'fortressJoin',
  'fortressLeave',
  'fortressShowPhrase',
  'fortressChangePhrase',
  'unlock',
  'copy',
  'confirm',
  'delete',
  'open',
  'info',
  'deviceServer',
  'devicePhone',
  'common.cancel',
  'common.close',
];

// What the sign-in page's buttons ask for. GlimStone keeps these to itself.
const SIGN_IN_PAGE_KEYS = ['signIn', 'signInWithPasskey', 'forgotPassword', 'back', 'setPassword', 'startLock.open'];

const CARD_KEYS = [
  ...new Set([SIGN_IN_TILE_KEYS, ENCRYPTION_CARD_KEYS, APP_PASSWORD_CARD_KEYS, AUTO_BACKUP_CARD_KEYS].flatMap((keys) => Object.values(keys))),
];

describe('glyphFor', () => {
  it.each([...FORTRESS_KEYS, ...SIGN_IN_PAGE_KEYS, ...CARD_KEYS])('gives %s a glyph', (key) => {
    expect(glyphFor(key)).toBeTruthy();
  });

  it('leaves a key it does not know to the button', () => {
    expect(glyphFor('somethingElse')).toBeUndefined();
  });
});

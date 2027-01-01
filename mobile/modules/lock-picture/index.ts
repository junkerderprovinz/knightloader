import type { ComponentType, Ref } from 'react';
import { requireNativeView } from 'expo';
import type { ViewProps } from 'react-native';

/** What the picture can be told, with every place in points from the view's own corner. */
export interface LockPictureRef {
  /** Where the column with the name begins, which the picture stays clear of. */
  form(left: number, top: number): Promise<void>;
  /** Where a finger is, until lift. */
  point(x: number, y: number): Promise<void>;
  lift(): Promise<void>;
  /** A small wave, for a press of the button. */
  strike(): Promise<void>;
  /** The phone does not know the finger or the face. */
  refuse(): Promise<void>;
  /** Opens the picture and its window for touches at once, and resolves when nothing of it is left. */
  leave(): Promise<void>;
}

export type LockPictureProps = ViewProps & {
  ref?: Ref<LockPictureRef>;
  scene: string;
  dark: boolean;
  ground: string;
  /** How far things go from a finger, 0 for a picture that stands still. */
  reach: number;
};

/** The picture of the lock screen, for a window of its own. */
export const LockPicture: ComponentType<LockPictureProps> = requireNativeView('KnightLockPicture');

export type LockStillProps = ViewProps & {
  scene: string;
  dark: boolean;
  ground: string;
  surface: string;
  ink: string;
  accent: string;
};

/** A still of one lock screen, 320 by 460 or in that proportion. */
export const LockStill: ComponentType<LockStillProps> = requireNativeView('KnightLockPicture', 'LockStill');

export interface LockLogoRef {
  /** Turns the logo red for a moment. */
  refuse(): Promise<void>;
}

/** The logo of the lock screen without a picture, for a square whose top edge is the logo's. */
export const LockLogo: ComponentType<ViewProps & { ref?: Ref<LockLogoRef> }> = requireNativeView('KnightLockPicture', 'LockLogo');

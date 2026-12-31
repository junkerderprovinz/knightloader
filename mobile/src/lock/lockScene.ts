/** The pictures of the lock screen, GlimStone's SignInScene, in the order the picker steps through them. */
export const LOCK_SCENES = ['plain', 'paper', 'grains', 'glass'] as const;

export type LockScene = (typeof LOCK_SCENES)[number];

export const DEFAULT_LOCK_SCENE: LockScene = 'grains';

/** asLockScene reads a stored or filed name, the default for anything else. */
export function asLockScene(v: string | null): LockScene {
  return LOCK_SCENES.find((s) => s === v) ?? DEFAULT_LOCK_SCENE;
}

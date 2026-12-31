import { requireOptionalNativeModule, type NativeModule } from 'expo';

type Events = {
  /** A finger or a face the phone does not know. Closing its dialog is none. */
  onRefused: () => void;
};

declare class KnightAppLockModule extends NativeModule<Events> {
  /** Whether the phone has a PIN, pattern, password or biometric rather than a swipe. */
  hasDeviceLock(): boolean;
  /** Asks for the phone's own lock and resolves true when it was given. */
  confirm(title: string, detail: string): Promise<boolean>;
  /** Keeps the window out of screenshots and the recent apps list. */
  hideContent(on: boolean): void;
  /** Milliseconds since the phone started, its sleep included. */
  elapsed(): number;
  /** Covers every window with colour when the app comes back after ms in the background, 0 never. */
  coverAfter(ms: number, colour: string): void;
  /** Takes that cover off. */
  uncover(): void;
}

/** Null where the module does not exist, which is everywhere but Android. */
export const KnightAppLock = requireOptionalNativeModule<KnightAppLockModule>('KnightAppLock');

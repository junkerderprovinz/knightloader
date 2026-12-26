import { requireOptionalNativeModule, type NativeModule } from 'expo';

declare class KnightNavigationBarModule extends NativeModule {
  /** Dark buttons for a light app, light ones for a dark app. */
  setLight(light: boolean): void;
}

/** Null where the module does not exist, which is everywhere but Android. */
export const KnightNavigationBar =
  requireOptionalNativeModule<KnightNavigationBarModule>('KnightNavigationBar');

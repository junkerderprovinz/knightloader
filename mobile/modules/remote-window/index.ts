import { requireOptionalNativeModule, type NativeModule } from 'expo';

/** What the window shows and how it looks, its colours as the app has them. */
export interface WindowOptions {
  url: string;
  title: string;
  /** The close button's label. */
  close: string;
  background: string;
  surface: string;
  text: string;
  accent: string;
  /** Whether the look is light, for the ink of the system bars. */
  light: boolean;
}

declare class KnightRemoteWindowModule extends NativeModule {
  /** Shows url in a window of its own and resolves once the window is closed. */
  open(options: WindowOptions): Promise<void>;
}

/** Null where the module does not exist, which is everywhere but Android. */
export const KnightRemoteWindow = requireOptionalNativeModule<KnightRemoteWindowModule>('KnightRemoteWindow');

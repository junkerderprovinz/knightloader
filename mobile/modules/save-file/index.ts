import { requireNativeModule, type NativeModule } from 'expo';

declare class KnightSaveFileModule extends NativeModule {
  /** Opens Android's "save as" window on initialUri with name filled in, and
   *  resolves the file picked there, or null when it was closed. */
  pickTargetAsync(name: string, mime: string, initialUri: string | null): Promise<string | null>;
  /** Writes text over the picked file and resolves the path the files app shows. */
  writeAsync(uri: string, text: string): Promise<string>;
  /** Writes bytes over the picked file, as writeAsync does text. */
  writeBytesAsync(uri: string, bytes: Uint8Array): Promise<string>;
}

export const KnightSaveFile = requireNativeModule<KnightSaveFileModule>('KnightSaveFile');

/** The Download folder, where the "save as" window opens. */
export const DOWNLOAD_FOLDER = 'content://com.android.externalstorage.documents/document/primary%3ADownload';

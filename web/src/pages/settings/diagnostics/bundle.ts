import { fetchDiagnosticsBundle } from '../../../lib/api';

/** fileStamp is a sortable UTC stamp for the file name. */
function fileStamp(): string {
  return new Date().toISOString().replace(/[-:]/g, '').replace(/\.\d+Z$/, 'Z');
}

function saveBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

/**
 * saveDiagnostics saves the diagnostics bundle, a zip, for a bug report. The
 * server makes it on request, so it holds the moment it was asked for.
 */
export async function saveDiagnostics(): Promise<void> {
  saveBlob(await fetchDiagnosticsBundle(), `knightloader-diagnostics-${fileStamp()}.zip`);
}

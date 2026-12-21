import { DOWNLOAD_FOLDER, KnightSaveFile } from '../../modules/save-file';
import { loadActiveConnection, loadDefaultConnection } from '../storage/connections';
import { reportName, reportZip } from './bugReport';
import { requestBytes } from './client';

/**
 * saveBugReport asks where the bug report goes, then fetches the ZIP of the
 * instance open on the phone, or of the default one from the list of
 * instances, and saves it there with phone added. It returns where the file
 * went, or null when the window was closed.
 */
export async function saveBugReport(phone: string): Promise<string | null> {
  const now = new Date();
  // Asked first, so the window answers the tap while the instance takes its
  // five seconds of CPU profile.
  const target = await KnightSaveFile.pickTargetAsync(reportName(now), 'application/zip', DOWNLOAD_FOLDER);
  if (!target) return null;
  const conn = (await loadActiveConnection()) ?? (await loadDefaultConnection());
  const zip = await reportZip(phone, conn && (() => requestBytes(conn, '/api', '/diagnostics/bundle')), now);
  return KnightSaveFile.writeBytesAsync(target, zip);
}

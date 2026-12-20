import { ApiError, request } from './client';
import { cannotWeigh, weighCall, type Call, type PriorityChoice } from './taskActions';
import type { ServerConnection } from './types';

/** What a call on a selection answers: the links it touched, and for a
 *  removal the token that undoes it while the instance still holds the rows. */
export interface BulkResult {
  ids: string[];
  count: number;
  undo?: string;
  undoMs?: number;
}

/** sendCall makes one entry's request. Reset and recheck answer with no body,
 *  which comes back as undefined. */
export async function sendCall(conn: ServerConnection, base: string, call: Call): Promise<BulkResult | undefined> {
  return request<BulkResult | undefined>(conn, base, call.path, { method: 'POST', body: JSON.stringify(call.body) });
}

/** How much a removal with files erases. */
export interface DiskWeight {
  files: number;
  bytes: number;
}

/** What is on disk of the links, or nothing where the instance cannot say. */
export async function fetchDiskWeight(conn: ServerConnection, ids: string[]): Promise<DiskWeight> {
  const call = weighCall(ids);
  try {
    return await request<DiskWeight>(conn, '/api', call.path, { method: 'POST', body: JSON.stringify(call.body) });
  } catch (e) {
    if (e instanceof ApiError && cannotWeigh(e.status)) return { files: 0, bytes: 0 };
    throw e;
  }
}

/** The priorities the instance orders by, read rather than built in, so the
 *  sheet cannot offer a value the instance clamps away. */
export async function fetchPriorities(conn: ServerConnection, base = '/api'): Promise<PriorityChoice[]> {
  return (await request<PriorityChoice[] | null>(conn, base, '/queue/priorities')) ?? [];
}

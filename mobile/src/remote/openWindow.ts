import { KnightRemoteWindow, type WindowOptions } from '../../modules/remote-window';
import { request } from '../api/client';
import type { ServerConnection } from '../api/types';
import { lookFragment, type WindowLook } from './windowLook';
import { openWindowServer } from './windowServer';

/** Whether this phone opens another instance in a window, which takes Android. */
export const windowsOpen = KnightRemoteWindow !== null;

/**
 * openRemoteWindow shows member id's whole interface in a window, through
 * opener, the instance of its group the phone sees it from, and resolves once
 * the window is closed. Its bar looks as frame says, its page as look. A
 * refusal of the opener's, such as an instance too old for a window, throws
 * before anything opens.
 */
export async function openRemoteWindow(
  opener: ServerConnection,
  id: string,
  frame: Omit<WindowOptions, 'url' | 'light'>,
  look: WindowLook,
): Promise<void> {
  if (!KnightRemoteWindow) throw new Error('this phone opens no window');
  const member = `/connect/members/${encodeURIComponent(id)}/window`;
  const { path } = await request<{ path: string }>(opener, '/api', member, { method: 'POST' });
  const key = path.split('/')[2] ?? '';
  try {
    const server = await openWindowServer(opener, path);
    try {
      await KnightRemoteWindow.open({ ...frame, light: !look.dark, url: server.url + lookFragment(look) });
    } finally {
      server.close();
    }
  } finally {
    // A close that does not arrive leaves the key to the instance's own short
    // wait for a window nobody uses.
    void request(opener, '/api', `${member}/${encodeURIComponent(key)}`, { method: 'DELETE' }).catch(() => {});
  }
}

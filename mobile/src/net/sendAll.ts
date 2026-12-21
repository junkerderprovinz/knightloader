// Imports nothing at run time, so check-send-all.mjs runs it.

/** The part of a react-native-tcp-socket socket sendAll writes to. */
export interface Outlet {
  write(data: Uint8Array): boolean;
  end(data?: Uint8Array): unknown;
  once(event: 'drain' | 'close', listener: () => void): unknown;
}

/**
 * sendAll writes parts to socket in pieces of at most piece bytes, waiting
 * whenever the socket asks to, and with end set ends the socket on the last
 * piece. The socket writes on one thread and ends on another, so an end of its
 * own could close it under writes still waiting; an end that carries the last
 * piece closes only once that piece is out.
 */
export async function sendAll(socket: Outlet, parts: Uint8Array[], piece: number, end = true): Promise<void> {
  const pieces: Uint8Array[] = [];
  for (const part of parts) {
    for (let at = 0; at < part.length; at += piece) pieces.push(part.subarray(at, at + piece));
  }
  const last = end ? pieces.pop() : undefined;
  for (const p of pieces) {
    if (!socket.write(p)) {
      await new Promise<void>((resolve) => {
        socket.once('drain', resolve);
        socket.once('close', () => resolve());
      });
    }
  }
  if (end) socket.end(last);
}

import TcpSocket from 'react-native-tcp-socket';
import { ApiError, requestBytes } from '../api/client';
import { base64Encode } from '../api/base64';
import type { ServerConnection } from '../api/types';
import { answerHead, refusalAnswer, requestOf, unframe, MAX_BODY, MAX_HEAD } from './windowHttp';

/** A window being served to the web view, and how to stop serving it. */
export interface WindowServer {
  url: string;
  close(): void;
}

type Socket = ReturnType<typeof TcpSocket.createConnection>;

// Writes go over the bridge to the native socket in pieces this large, as the
// player's loopback writes them.
const WRITE_BYTES = 256 << 10;

/**
 * openWindowServer serves the window at path, such as "remote/<id>/<key>/",
 * to a web view on 127.0.0.1, at a random port and below the window's own
 * path alone. Each request goes to opener, the instance that opened the
 * window, which passes it on to the member.
 */
export function openWindowServer(opener: ServerConnection, path: string): Promise<WindowServer> {
  const base = '/' + path;
  const [, , id, key] = base.split('/');
  const route = `/connect/members/${encodeURIComponent(id)}/window/${encodeURIComponent(key)}`;
  const sockets = new Set<Socket>();

  const server = TcpSocket.createServer((socket) => {
    sockets.add(socket);
    socket.on('close', () => sockets.delete(socket));
    socket.on('error', () => socket.destroy());
    let raw = '';
    let answered = false;
    socket.on('data', (chunk) => {
      if (answered) return;
      raw += typeof chunk === 'string' ? chunk : chunk.toString('latin1');
      const asked = raw.length > MAX_HEAD + MAX_BODY ? 413 : requestOf(raw, base);
      if (asked === null) return;
      answered = true;
      if (typeof asked === 'number') {
        socket.end(refusalAnswer(asked, 'badRequest', 'the window cannot send this request'), 'latin1');
        return;
      }
      void carry(socket, asked);
    });
  });

  const carry = async (socket: Socket, asked: Exclude<ReturnType<typeof requestOf>, number | null>) => {
    let out: string | Uint8Array[];
    try {
      const framed = await requestBytes(opener, '/api', route, {
        method: 'POST',
        body: JSON.stringify({
          method: asked.method,
          target: asked.target,
          header: asked.header,
          ...(asked.body.length > 0 ? { body: base64Encode(asked.body) } : {}),
        }),
      });
      const answer = unframe(framed);
      out = answer
        ? [latin1(answerHead(answer.head, answer.body.length)), answer.body]
        : refusalAnswer(502, 'instanceGarbled', 'the instance answered with something that does not read');
    } catch (e) {
      // A refusal of the window itself, such as one that closed, goes to the
      // page as the instance said it. A call that got no answer at all is the
      // way to the instance failing.
      out =
        e instanceof ApiError && e.status >= 400
          ? refusalAnswer(e.status, e.code ?? 'windowRefused', e.message)
          : refusalAnswer(502, 'instanceAway', e instanceof Error ? e.message : String(e));
    }
    if (typeof out === 'string') {
      socket.end(out, 'latin1');
      return;
    }
    for (const part of out) {
      for (let at = 0; at < part.length; at += WRITE_BYTES) {
        if (!socket.write(part.subarray(at, at + WRITE_BYTES))) {
          await new Promise<void>((resolve) => {
            socket.once('drain', resolve);
            socket.once('close', () => resolve());
          });
        }
      }
    }
    socket.end();
  };

  const close = () => {
    for (const s of sockets) s.destroy();
    server.close();
  };

  return new Promise((resolve, reject) => {
    server.on('error', (err) => {
      close();
      reject(err);
    });
    server.listen({ port: 0, host: '127.0.0.1' }, () => {
      const port = server.address()?.port;
      if (!port) {
        close();
        reject(new Error('the window could not be given a port'));
        return;
      }
      resolve({ url: `http://127.0.0.1:${port}${base}`, close });
    });
  });
}

function latin1(text: string): Uint8Array {
  const out = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++) out[i] = text.charCodeAt(i) & 0xff;
  return out;
}

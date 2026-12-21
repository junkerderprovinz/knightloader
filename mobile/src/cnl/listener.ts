import AsyncStorage from '@react-native-async-storage/async-storage';
import TcpSocket from 'react-native-tcp-socket';
import { KnightWatch } from '../../modules/watch';
import { answerCnl, cnlRequestOf, type CnlSubmission } from './cnlHttp';

// The port every Click'n'Load button posts to.
const PORT = 9666;

// Whether this phone listens. A preference rather than a secret, so
// AsyncStorage, as the notification settings are kept.
const KEY = 'knightloader-cnl';

// A page that sends nothing more after this long gets no answer.
const SLOW_MS = 10_000;

/** The words the listener shows, in the app's language. */
export interface CnlWords {
  /** On the quiet notification while it listens. */
  title: string;
  text: string;
  /** On the notification that links arrived. */
  arrived(s: CnlSubmission): { title: string; text: string };
}

type Server = ReturnType<typeof TcpSocket.createServer>;

let server: Server | null = null;
let words: CnlWords | null = null;
const waiting: CnlSubmission[] = [];

export async function cnlWanted(): Promise<boolean> {
  return (await AsyncStorage.getItem(KEY).catch(() => null)) === 'on';
}

export async function setCnlWanted(on: boolean): Promise<void> {
  await AsyncStorage.setItem(KEY, on ? 'on' : 'off');
}

export const cnlListening = (): boolean => server !== null;

/** Sets the words again after a change of language. */
export function cnlWords(next: CnlWords): void {
  words = next;
}

/**
 * startCnl listens on 127.0.0.1:9666 and keeps the app awake for it. Only the
 * app in front can, since Android refuses a foreground service to an app in
 * the background. False when Android refused, or when the port is taken,
 * which another downloader on the phone does.
 */
export function startCnl(next: CnlWords): Promise<boolean> {
  words = next;
  if (server || !KnightWatch) return Promise.resolve(server !== null);
  const listening = TcpSocket.createServer((socket) => {
    let text = '';
    let answered = false;
    const slow = setTimeout(() => socket.destroy(), SLOW_MS);
    socket.on('error', () => socket.destroy());
    socket.on('close', () => clearTimeout(slow));
    socket.on('data', (chunk) => {
      // Bytes after the request would read as the same request once more.
      if (answered) return;
      text += typeof chunk === 'string' ? chunk : chunk.toString('latin1');
      const req = cnlRequestOf(text);
      if (req === null) return;
      answered = true;
      clearTimeout(slow);
      const { reply, submission } = answerCnl(req);
      socket.end(reply, 'utf8');
      if (submission) arrived(submission);
    });
  });
  return new Promise((resolve) => {
    listening.on('error', () => {
      listening.close();
      if (server === listening) stopCnl();
      resolve(false);
    });
    listening.listen({ port: PORT, host: '127.0.0.1' }, () => {
      if (!KnightWatch?.listen(next.title, next.text)) {
        listening.close();
        resolve(false);
        return;
      }
      server = listening;
      resolve(true);
    });
  });
}

export function stopCnl(): void {
  server?.close();
  server = null;
  KnightWatch?.endListen();
}

// One notification for whatever waits, naming the oldest, which a tap opens.
function arrived(s: CnlSubmission): void {
  waiting.push(s);
  show();
}

function show(): void {
  const first = waiting[0];
  if (!first || !words) return;
  const { title, text } = words.arrived(first);
  KnightWatch?.notify({ id: 4, channel: 'cnl', title, text, open: 'cnl', connection: '' });
}

/**
 * takeCnl hands over the oldest links that wait for a tap, and puts the next
 * ones up in the notification.
 */
export function takeCnl(): CnlSubmission | null {
  const first = waiting.shift() ?? null;
  if (waiting.length) show();
  else KnightWatch?.cancel(4);
  return first;
}

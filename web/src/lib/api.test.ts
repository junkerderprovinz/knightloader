import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  addLinksWithOptions,
  ApiError,
  approveDevice,
  fetchTasks,
  leaveConnect,
  onUnauthorized,
  refuseDevice,
  rejoinFortress,
  removeApp,
  removeMember,
  runCleanup,
  setEnabled,
  stepOutOfFortress,
  type Task,
} from './api';

const reply = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

// What an older build sends: a hold flag and a waiting reason this build lacks.
const task = (over: Omit<Partial<Task>, 'waiting'> & { hold?: boolean; waiting?: string }): Task =>
  ({
    id: 'a',
    url: 'https://files.example/a',
    name: 'a.mkv',
    package: '',
    resolver: 'direct',
    size: 1000,
    loaded: 0,
    speed: 0,
    status: 'queued',
    createdAt: '2026-09-24T12:00:00Z',
    priority: 0,
    position: 0,
    enabled: true,
    ...over,
  }) as Task;

afterEach(() => vi.unstubAllGlobals());

describe('a peer on an older build', () => {
  it('shows a held link as a disabled one', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => reply([task({ hold: true, waiting: 'hold' }), task({ id: 'b' })])));
    const [held, free] = await fetchTasks('/api/instances/old');
    expect(held.enabled).toBe(false);
    expect(held.waiting).toBe('disabled');
    expect('hold' in held).toBe(false);
    expect(free.enabled).toBe(true);
  });

  it('has Hold released when a link is enabled there', async () => {
    const calls: string[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        calls.push(url);
        return reply({ ids: ['a'], count: 1 });
      }),
    );
    await setEnabled(['a'], true, '/api/instances/old');
    expect(calls).toEqual(['/api/instances/old/tasks/enabled', '/api/instances/old/tasks/hold']);
  });

  it('leaves this instance and a disable to the switch alone', async () => {
    const calls: string[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        calls.push(url);
        return reply({ ids: ['a'], count: 1 });
      }),
    );
    await setEnabled(['a'], true);
    await setEnabled(['a'], false, '/api/instances/old');
    expect(calls).toEqual(['/api/tasks/enabled', '/api/instances/old/tasks/enabled']);
  });
});

describe('a cleanup', () => {
  it('sends back the digest of the preview it confirms', async () => {
    let sent: { url: string; body: unknown } | null = null;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        sent = { url, body: JSON.parse(String(init?.body)) };
        return reply({ ids: ['a'], count: 1 });
      }),
    );
    await runCleanup('offline', 'd1g3st', true);
    expect(sent).toEqual({ url: '/api/cleanup/offline', body: { digest: 'd1g3st', files: true } });
  });

  it('fails with the code the dialog words when the class changed', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(JSON.stringify({ error: 'changed', code: 'cleanupChanged' }), {
            status: 409,
            headers: { 'Content-Type': 'application/json' },
          }),
      ),
    );
    const err = await runCleanup('offline', 'old').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).code).toBe('cleanupChanged');
  });
});

describe('a refused change to the pairing group', () => {
  const calls: [string, () => Promise<void>][] = [
    ['removeApp', () => removeApp('p1')],
    ['removeMember', () => removeMember('m1')],
    ['approveDevice', () => approveDevice('d1')],
    ['refuseDevice', () => refuseDevice('d1')],
    ['leaveConnect', () => leaveConnect()],
  ];

  it.each(calls)('%s keeps the refusal code instead of the raw body', async (_name, call) => {
    vi.stubGlobal('fetch', async () =>
      Response.json({ error: 'that id belongs to an instance of the group', code: 'memberIsInstance' }, { status: 409 }),
    );
    const e = await call().catch((x: unknown) => x);
    expect(e).toBeInstanceOf(ApiError);
    expect(e).toMatchObject({ code: 'memberIsInstance', message: 'that id belongs to an instance of the group' });
  });

  it.each(calls)('%s brings the sign-in back when the session ended', async (_name, call) => {
    vi.stubGlobal('fetch', async () => new Response('unauthorized', { status: 401 }));
    const ended = vi.fn();
    const stop = onUnauthorized(ended);
    await call().catch(() => {});
    stop();
    expect(ended).toHaveBeenCalledOnce();
  });
});

describe('a batch of links', () => {
  it('asks for the report and names the pages being opened', async () => {
    const sent: unknown[] = [];
    vi.stubGlobal('fetch', async (_url: string, init: RequestInit) => {
      sent.push(JSON.parse(String(init.body)));
      return reply({ tasks: [], listed: [], opening: ['https://www.keeplinks.org/p16/abc'] });
    });
    const got = await addLinksWithOptions('https://www.keeplinks.org/p16/abc', {});
    expect(sent).toEqual([{ links: 'https://www.keeplinks.org/p16/abc', report: true }]);
    expect(got).toEqual({ tasks: [], listed: [], opening: ['https://www.keeplinks.org/p16/abc'] });
  });

  it('reads the bare list a peer on an older build answers with', async () => {
    vi.stubGlobal('fetch', async () => reply([task({})]));
    const got = await addLinksWithOptions('https://files.example/a', {});
    expect(got.tasks.map((x) => x.id)).toEqual(['a']);
    expect(got.opening).toEqual([]);
  });
});

describe('stepping out of the fortress and back', () => {
  it.each([
    ['stepOutOfFortress', stepOutOfFortress, '/api/fortress/step-out'],
    ['rejoinFortress', rejoinFortress, '/api/fortress/rejoin'],
  ] as const)('%s posts to its route and answers the fortress', async (_name, call, path) => {
    const sent: { url: string; method?: string }[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        sent.push({ url, method: init?.method });
        return reply({ joined: path.endsWith('rejoin'), steppedOut: path.endsWith('step-out') });
      }),
    );
    const view = await call();
    expect(sent).toEqual([{ url: path, method: 'POST' }]);
    expect(view.steppedOut).toBe(path.endsWith('step-out'));
  });

  it('keeps the refusal code of an instance with no phrase', async () => {
    vi.stubGlobal('fetch', async () => Response.json({ error: 'KnightLoader is in no fortress', code: 'fortress.noFortress' }, { status: 404 }));
    const e = await rejoinFortress().catch((x: unknown) => x);
    expect(e).toMatchObject({ code: 'fortress.noFortress' });
  });
});

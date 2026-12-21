import { describe, expect, it } from 'vitest';

import { ApiError, type Task } from './api';
import type { TranslationKey } from './i18n';
import { containerRefusal, stagedReport } from './intake';

const t = (key: TranslationKey) => key;
const said = (key: TranslationKey, vars?: Record<string, string | number>) => `${key} ${JSON.stringify(vars ?? {})}`;
const link = (id: string, skipped = false) => ({ id, skipped }) as Task;

describe('upload refusals', () => {
  it('says in the reader’s language why an .nzb was not taken', () => {
    const e = new ApiError('an .nzb is fetched from Usenet through a TorBox or Premiumize account', 'noUsenet');
    expect(containerRefusal(t, e)).toBe('container.noUsenet');
  });

  it('says in the reader’s language that a container would not open', () => {
    const e = new ApiError('KnightLoader cannot open this container', 'containerUnreadable');
    expect(containerRefusal(t, e)).toBe('container.unreadable');
  });

  it('passes a refusal without a code on as the server wrote it', () => {
    expect(containerRefusal(t, new ApiError('this .torrent is damaged'))).toBe('this .torrent is damaged');
  });
});

describe('what became of a batch of links', () => {
  it('counts a link the filter held back as rejected, not as staged', () => {
    expect(stagedReport(said, [link('a'), link('b', true)])).toEqual({
      text: 'collector.filtered.toastHeldBack {"n":1,"held":1}',
      tone: 'ok',
    });
  });

  it('says nothing was staged when every link was held back', () => {
    expect(stagedReport(said, [link('a', true), link('b', true)])).toEqual({
      text: 'collector.filtered.toastAllHeldBack {"held":2}',
      tone: 'info',
    });
  });

  it('names the links that were known already', () => {
    expect(stagedReport(said, [link('a')], 3).text).toBe('collector.toastSkipped {"n":1,"skipped":2}');
    expect(stagedReport(said, [link('a')]).text).toBe('collector.toastStaged {"n":1}');
  });

  it('fails a batch that held no link', () => {
    expect(stagedReport(said, [])).toEqual({ text: 'collector.toastNone {}', tone: 'fail' });
  });

  it('says a protected page is being opened rather than that nothing was found', () => {
    expect(stagedReport(said, [], 1, 1)).toEqual({ text: 'collector.opening {"n":1}', tone: 'info' });
  });

  it('does not count a page being opened as a link known already', () => {
    expect(stagedReport(said, [link('a')], 2, 1).text).toBe('collector.toastStaged {"n":1}');
  });
});

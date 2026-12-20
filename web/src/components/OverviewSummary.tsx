import { ListRow, type ListRowAction, type ListRowMenu } from '@glimstone/react/ListRow';
import { StatusSummary, type StatusNeed, type StatusTile } from '@glimstone/react/StatusSummary';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { ok, restartTasks, type HosterLogin, type Task } from '../lib/api';
import { adviceFor } from '../lib/failureAdvice';
import { openExternal } from '../lib/external';
import { fmtDate, fmtGB, fmtRate, fmtTotal, fmtUptime } from '../lib/format';
import { useT, type TranslationKey } from '../lib/i18n';
import {
  IconAccounts,
  IconCaptcha,
  IconClose,
  IconConfirm,
  IconExternalLink,
  IconEye,
  IconHealth,
  IconHelp,
  IconRetry,
  IconSliders,
  IconTrash,
  IconUndo,
} from '../lib/icons';
import { message } from '../lib/intake';
import { en } from '../lib/locales/en';
import { headState, needGroups, queueFigures, type Need, type NeedGroup, type NeedGroupId } from '../lib/needs';
import { requestReveal } from '../lib/reveal';
import { explainFailure } from '../lib/taskError';
import { taskRefusal } from '../lib/taskRefusal';
import { useToast } from '../lib/toast';
import { downloadsVolume, folderName, useDiskSpace } from '../lib/useDiskSpace';
import { healthLabel } from '../lib/useHealthReport';
import type { NeedsFeed } from '../lib/useNeeds';
import { requestJump } from '../pages/settings/jump';
import { showCaptcha } from './CaptchaModal';
import { failureFallback, reasonKey } from './columns';
import { FailureAdvice } from './FailureAdvice';
import { useRemoval } from './ListToolbar';
import { Button, Modal } from './ui';

type Translate = ReturnType<typeof useT>['t'];

interface Act {
  label: string;
  icon: ReactNode;
  run: () => void;
}

/** What one need shows: its two lines, where a click on it leads and what it offers. */
interface Row {
  name: string;
  sub: string;
  open: () => void;
  main: Act;
  side?: Act;
}

/** Why a login was refused, in the reader's words where this build knows the code. */
function loginDetail(t: Translate, login: HosterLogin): string {
  const key = `accounts.hoster.detail.${login.code ?? ''}` as TranslationKey;
  if (login.code && key in en) return t(key);
  return login.detail || t('health.remedy.accounts.invalid');
}

/** A package's name, or the file's own for a link outside any package. */
const titleOf = (tasks: Task[]): string => tasks[0].package || tasks[0].name || tasks[0].url;

/** The head shows this many tiles at most, the most pressing first. */
const TILES_SHOWN = 3;

const TILE_ORDER: readonly NeedGroupId[] = ['failed', 'captcha', 'conflict', 'unpack', 'accounts', 'limits', 'health'];

/** How one count of needs stands as a tile: its colour, its name and the step it offers. */
function needTile(group: NeedGroup, t: Translate): { tone: 'fail' | 'warn'; label: string; action: string } {
  const n = { n: group.count };
  switch (group.id) {
    case 'failed':
      return { tone: 'fail', label: t('overview.tile.failed'), action: t('common.show') };
    case 'captcha':
      return { tone: 'warn', label: t('overview.tile.captcha', n), action: t('overview.needs.solve') };
    case 'conflict':
      return { tone: 'warn', label: t('conflict.existing'), action: t('common.show') };
    case 'unpack': {
      const password = group.needs.some((need) => need.kind === 'unpack' && need.password);
      return password
        ? { tone: 'warn', label: t('overview.tile.unpack', n), action: t('overview.tile.password') }
        : { tone: 'fail', label: t('overview.tile.unpack', n), action: t('common.show') };
    }
    case 'accounts':
      return { tone: group.tone, label: t('nav.accounts'), action: t('overview.tile.check') };
    case 'limits': {
      const disk = group.needs.every((need) => need.kind === 'disk');
      return { tone: group.tone, label: disk ? t('overview.tile.disk') : t('overview.tile.limits', n), action: t('common.show') };
    }
    case 'health':
      return { tone: group.tone, label: t('settings.health.stateTitle'), action: t('common.show') };
  }
}

/**
 * OverviewSummary opens the overview: a mark and one sentence with what is
 * loading right now under it, and beside them a tile for each of the three
 * most pressing things that wait for the person. A tile opens a window with
 * each of its needs and the step that settles it, and the captchas are solved
 * straight from theirs. With nothing waiting the head turns green and its
 * tiles say what finished today and how much room is left.
 */
export function OverviewSummary({ tasks, feed, doneToday }: { tasks: Task[]; feed: NeedsFeed; doneToday?: number }) {
  const { t } = useT();
  const navigate = useNavigate();
  const figures = useMemo(() => queueFigures(tasks, Date.now()), [tasks]);
  const groups = useMemo(() => needGroups(feed.needs), [feed.needs]);
  const disk = downloadsVolume(useDiskSpace());
  const [open, setOpen] = useState<NeedGroupId | null>(null);
  const shown = groups.find((g) => g.id === open);
  // The window closes once the last of its needs is settled, so a count that
  // comes back later does not open it again by itself.
  useEffect(() => {
    if (open && !shown) setOpen(null);
  }, [open, shown]);

  const state = headState(feed.needs.length, figures);
  const calm = state !== 'needs';
  const line: string[] = [];
  if (figures.running > 0) {
    line.push(
      figures.running === 1 ? t('overview.hero.runningOne') : t('overview.hero.running', { n: figures.running }),
      fmtRate(figures.speed),
    );
  } else if (state === 'done') line.push(t('overview.hero.allDone'));
  else if (state !== 'empty') line.push(t(figures.halted ? 'task.waiting.halted' : 'tray.idle'));
  if (figures.eta !== null) line.push(t('overview.hero.timeLeft', { time: fmtUptime(figures.eta) }));
  if (figures.waiting > 0) line.push(t('overview.hero.inQueue', { n: figures.waiting }));

  const ranked = TILE_ORDER.flatMap((id) => groups.find((g) => g.id === id) ?? []);
  const unseen = ranked.slice(TILES_SHOWN).reduce((sum, g) => sum + g.count, 0);
  if (unseen > 0) line.push(t('overview.head.more', { n: unseen }));

  const openGroup = (group: NeedGroup) => {
    const first = group.needs[0];
    if (first.kind === 'captcha') showCaptcha(first.challenge.id);
    else setOpen(group.id);
  };
  const calmTiles: StatusTile[] = [
    ...(doneToday !== undefined
      ? [
          {
            figure: doneToday,
            tone: 'ok' as const,
            label: t('overview.tile.doneToday'),
            action: { label: t('common.show'), labelKey: null, onClick: () => navigate('/downloads') },
          },
        ]
      : []),
    ...(disk?.known ? [{ figure: fmtTotal(disk.free), label: t('overview.tile.free'), note: folderName(disk.dir) }] : []),
  ];
  const needs: StatusNeed[] = ranked.slice(0, TILES_SHOWN).map((group) => {
    const tile = needTile(group, t);
    return {
      count: group.count,
      tone: tile.tone,
      label: tile.label,
      action: { label: tile.action, labelKey: null, onClick: () => openGroup(group) },
    };
  });

  return (
    <section data-testid="overview-head" data-new="overview-head">
      <StatusSummary
        tiles
        tone={calm ? 'ok' : groups.some((g) => g.tone === 'fail') ? 'fail' : 'warn'}
        title={state === 'needs' ? t('overview.head.needs') : state === 'empty' ? t('overview.noDownloads') : t('overview.head.fine')}
        detail={line.join(' · ') || undefined}
        needs={calm ? undefined : needs}
        calm={calm ? calmTiles : undefined}
      />
      {shown && <NeedsWindow needs={shown.needs} feed={feed} onClose={() => setOpen(null)} />}
    </section>
  );
}

const NOTHING_SELECTED = new Set<string>();

/** NeedsWindow lists the needs behind one count, a row each with the step that settles it. */
function NeedsWindow({ needs, feed, onClose }: { needs: Need[]; feed: NeedsFeed; onClose: () => void }) {
  const { t } = useT();
  const { toast } = useToast();
  const navigate = useNavigate();
  const [advised, setAdvised] = useState<Task | null>(null);
  // The row's Remove works as the one on a download's row.
  const removal = useRemoval({ selected: NOTHING_SELECTED, base: '/api', onDone: () => {} });

  const reveal = (task: Task) => {
    navigate('/downloads');
    requestReveal(task.id, () => toast(t('events.jumpGone'), 'fail'));
  };
  const retry = async (tasks: Task[]) => {
    try {
      await ok(await restartTasks(tasks.map((x) => x.id)));
    } catch (e) {
      toast(taskRefusal(e, t) ?? t('list.failed', { error: message(e) }), 'fail');
    }
  };
  const settings = (page: string, title: TranslationKey) => () => {
    requestJump({ page, title });
    navigate(`/settings/${page}`);
  };
  const accounts = () => navigate('/accounts');
  const openAccounts: Act = { label: t('overview.needs.open'), icon: <IconAccounts />, run: accounts };

  function rowOf(need: Need): Row {
    switch (need.kind) {
      case 'captcha': {
        const solve = () => showCaptcha(need.challenge.id);
        return {
          name: t('overview.needs.captcha', { host: need.challenge.host || '?' }),
          sub: t('health.remedy.captcha.waiting'),
          open: solve,
          main: { label: t('overview.needs.solve'), icon: <IconCaptcha />, run: solve },
        };
      }
      case 'conflict': {
        const show = () => reveal(need.task);
        return {
          name: need.task.name,
          sub: t('conflict.needSub'),
          open: show,
          main: { label: t('events.jump'), icon: <IconEye />, run: show },
        };
      }
      case 'failed': {
        const first = need.tasks[0];
        const why = explainFailure(t, first, failureFallback(first, t))?.line ?? t('status.error');
        const reason = first.reason ? reasonKey[first.reason] : undefined;
        return {
          name: titleOf(need.tasks),
          sub: need.tasks.length > 1 ? `${t('overview.needs.links', { n: need.tasks.length })} · ${why}` : why,
          open: () => reveal(first),
          main: { label: t('common.retry'), icon: <IconRetry />, run: () => void retry(need.tasks) },
          side:
            reason && adviceFor(first.reason)
              ? { label: t('failure.open'), icon: <IconHelp />, run: () => setAdvised(first) }
              : undefined,
        };
      }
      case 'unpack': {
        const show = () => reveal(need.tasks[0]);
        return {
          name: titleOf(need.tasks),
          sub: t(need.password ? 'archive.needsPassword' : 'archive.failed'),
          open: show,
          main: { label: t('events.jump'), icon: <IconEye />, run: show },
        };
      }
      case 'account':
        return {
          name: t('overview.needs.accountFailing', { name: need.name }),
          sub: need.detail,
          open: accounts,
          main: openAccounts,
        };
      case 'login':
        return {
          name: t(
            need.login.signInHere
              ? 'overview.needs.loginNeedsSignIn'
              : need.login.askCode
                ? 'overview.needs.loginNeedsCode'
                : 'overview.needs.loginRejected',
            { name: need.login.host },
          ),
          sub: loginDetail(t, need.login),
          open: accounts,
          main: openAccounts,
        };
      case 'expiry': {
        const url = need.renewUrl;
        return {
          name: t('overview.needs.accountExpires', { name: need.name, date: fmtDate(need.expiry) }),
          sub: t('overview.needs.accountExpiresHint'),
          open: accounts,
          main: openAccounts,
          side: url
            ? { label: t('accounts.renew'), icon: <IconExternalLink />, run: () => openExternal(url) }
            : undefined,
        };
      }
      case 'disk': {
        const limits = settings('downloads', 'settings.downloads.diskTitle');
        const folder = folderName(need.volume.dir);
        const free = fmtTotal(need.volume.free);
        return {
          name: need.waiting
            ? t('overview.needs.diskFull', { folder })
            : t('overview.needs.diskLow', { folder }),
          sub: need.waiting
            ? t('overview.needs.diskWaitHint', { free, n: need.waiting })
            : t(need.stopped ? 'overview.needs.diskStopHint' : 'overview.needs.diskLowHint', { free }),
          open: limits,
          main: { label: t('disk.limits'), icon: <IconSliders />, run: limits },
        };
      }
      case 'volumeCap': {
        const u = need.usage;
        const cap = settings('downloads', 'settings.volume.title');
        const used = t('settings.volume.usedOf', { used: fmtGB(u.used), cap: fmtGB(u.cap) });
        return {
          name: t('settings.volume.title'),
          sub: `${t('settings.volume.reached')} ${used} · ${t('settings.volume.resetsOn', { date: fmtDate(u.periodEnd) })}`,
          open: cap,
          main: { label: t('overview.needs.open'), icon: <IconSliders />, run: cap },
        };
      }
      case 'health': {
        const health = settings('health', 'settings.health.stateTitle');
        const part = healthLabel(t, 'health.part.', need.part.id);
        return {
          name: `${part} · ${healthLabel(t, 'health.state.', need.part.state)}`,
          sub: healthLabel(t, 'health.remedy.', need.part.remedy ?? ''),
          open: health,
          main: { label: t('settings.health.stateTitle'), icon: <IconHealth />, run: health },
        };
      }
    }
  }

  const setAside = (need: Need) => {
    feed.markDone(need);
    toast(t('overview.needs.doneToast'), 'ok', 'action-done', {
      label: t('remove.undo'),
      icon: <IconUndo />,
      run: () => feed.restore(need.covers),
    });
  };

  function removeOf(need: Need): ListRowAction | undefined {
    if (need.kind !== 'failed' && need.kind !== 'unpack') return undefined;
    const ids = need.tasks.map((x) => x.id);
    return { label: t('task.remove'), labelKey: null, glyph: <IconTrash />, onClick: () => void removal.remove(ids) };
  }

  function menuOf(need: Need, row: Row): ListRowMenu | undefined {
    const items = [
      ...(row.side ? [{ label: row.side.label, glyph: row.side.icon, onSelect: row.side.run }] : []),
      ...(need.covers.length > 0
        ? [{ label: t('overview.needs.done'), glyph: <IconConfirm />, onSelect: () => setAside(need) }]
        : []),
    ];
    return items.length > 0 ? { label: t('menu.more'), items } : undefined;
  }

  return (
    <>
      {/* Wide, so a reason reads in a line or two beside the row's buttons. */}
      <Modal
        title={t('overview.needs.title')}
        onClose={onClose}
        wide
        footer={<Button kind="primary" labelled icon={<IconClose />} title={t('common.close')} onClick={onClose} />}
      >
        <div className="-mx-2 flex flex-col">
          {needs.map((need) => {
            const row = rowOf(need);
            return (
              <ListRow
                key={need.key}
                data-need={need.kind}
                dir="auto"
                name={row.name}
                meta={row.sub}
                onClick={row.open}
                action={{ label: row.main.label, labelKey: null, glyph: row.main.icon, onClick: row.main.run }}
                remove={removeOf(need)}
                menu={menuOf(need, row)}
              />
            );
          })}
        </div>
      </Modal>
      {advised?.reason && reasonKey[advised.reason] && (
        <FailureAdvice
          task={advised}
          base="/api"
          reasonLabel={reasonKey[advised.reason]}
          onClose={() => setAdvised(null)}
        />
      )}
      {removal.dialog}
    </>
  );
}

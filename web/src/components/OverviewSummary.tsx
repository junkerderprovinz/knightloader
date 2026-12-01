import { menuPointUnder } from '@glimstone/core/menu';
import { Button as GlimButton } from '@glimstone/react/Button';
import { ContextMenu } from '@glimstone/react/ContextMenu';
import { ListRow, type ListRowMenu } from '@glimstone/react/ListRow';
import { StatusSummary, type StatusNeed } from '@glimstone/react/StatusSummary';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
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
  IconMore,
  IconRetry,
  IconSliders,
  IconUndo,
} from '../lib/icons';
import { message } from '../lib/intake';
import { en } from '../lib/locales/en';
import { headState, needGroups, queueFigures, type Need, type NeedGroup, type NeedGroupId } from '../lib/needs';
import { requestReveal } from '../lib/reveal';
import { explainFailure } from '../lib/taskError';
import { taskRefusal } from '../lib/taskRefusal';
import { useToast } from '../lib/toast';
import { folderName } from '../lib/useDiskSpace';
import { healthLabel } from '../lib/useHealthReport';
import type { NeedsFeed } from '../lib/useNeeds';
import { requestJump } from '../pages/settings/jump';
import { showCaptcha } from './CaptchaModal';
import { failureFallback, reasonKey } from './columns';
import { FailureAdvice } from './FailureAdvice';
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

/**
 * OverviewSummary opens the overview (GlimStone's status summary): one
 * sentence and the live figures under it, and below them only the counts that
 * want something. A count opens a window with each of its needs and the step
 * that settles it. The captchas are solved straight from theirs.
 */
export function OverviewSummary({ tasks, feed }: { tasks: Task[]; feed: NeedsFeed }) {
  const { t } = useT();
  const figures = useMemo(() => queueFigures(tasks, Date.now()), [tasks]);
  const groups = useMemo(() => needGroups(feed.needs), [feed.needs]);
  const [open, setOpen] = useState<NeedGroupId | null>(null);
  const shown = groups.find((g) => g.id === open);
  // The window closes once the last of its needs is settled, so a count that
  // comes back later does not open it again by itself.
  useEffect(() => {
    if (open && !shown) setOpen(null);
  }, [open, shown]);

  const n = feed.needs.length;
  const state = headState(n, figures);
  const count = (one: TranslationKey, many: TranslationKey, of: number) => (of === 1 ? t(one) : t(many, { n: of }));
  const title =
    state === 'needs'
      ? count('overview.hero.needsOne', 'overview.hero.needs', n)
      : state === 'running'
        ? count('overview.hero.runningOne', 'overview.hero.running', figures.running)
        : state === 'waiting'
          ? count('overview.hero.waitingOne', 'overview.hero.waiting', figures.waiting)
          : state === 'empty'
            ? t('overview.noDownloads')
            : t('overview.hero.allDone');

  const line: string[] = [
    figures.running > 0 ? fmtRate(figures.speed) : t(figures.halted ? 'task.waiting.halted' : 'tray.idle'),
  ];
  if (figures.eta !== null) line.push(t('overview.hero.timeLeft', { time: fmtUptime(figures.eta) }));
  // The sentence above already counts them in the waiting state.
  if (figures.waiting > 0 && state !== 'waiting') line.push(t('overview.hero.inQueue', { n: figures.waiting }));

  const stepOf = (group: NeedGroup) => {
    const first = group.needs[0];
    if (first.kind === 'captcha') {
      return { label: t('overview.needs.solve'), glyph: <IconCaptcha />, onClick: () => showCaptcha(first.challenge.id) };
    }
    return { label: t('common.show'), glyph: <IconEye />, onClick: () => setOpen(group.id) };
  };
  const counted: StatusNeed[] = groups.map((group) => ({
    count: group.count,
    label: t(`overview.summary.${group.id}`, { n: group.count }),
    tone: group.tone,
    action: { labelKey: null, ...stepOf(group) },
  }));
  const tone = counted.some((x) => x.tone === 'fail') ? 'fail' : counted.length > 0 ? 'warn' : 'ok';

  return (
    <div data-new="overview-head" className="px-1 pt-1.5">
      <StatusSummary tone={tone} title={title} detail={line.join(' · ')} needs={counted} />
      {shown && <NeedsWindow needs={shown.needs} feed={feed} onClose={() => setOpen(null)} />}
    </div>
  );
}

/** NeedsWindow lists the needs behind one count, a row each with the step that settles it. */
function NeedsWindow({ needs, feed, onClose }: { needs: Need[]; feed: NeedsFeed; onClose: () => void }) {
  const { t } = useT();
  const { toast } = useToast();
  const navigate = useNavigate();
  const [advised, setAdvised] = useState<Task | null>(null);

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
        return {
          name: t('overview.needs.diskLow', { folder: folderName(need.volume.dir) }),
          sub: t(need.stopped ? 'overview.needs.diskStopHint' : 'overview.needs.diskLowHint', {
            free: fmtTotal(need.volume.free),
          }),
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
      <Modal
        title={t('overview.needs.title')}
        onClose={onClose}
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
                actions={<NeedSteps main={row.main} menu={menuOf(need, row)} />}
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
    </>
  );
}

/**
 * NeedSteps is a need's step and its More button, as GlimStone's neutral
 * buttons. ListRow draws its own on surface2 and bare, which on a window's
 * overlay surface stands next to no step off the ground and hardly reads as a
 * button.
 */
function NeedSteps({ main, menu }: { main: Act; menu?: ListRowMenu }) {
  const more = useRef<HTMLButtonElement>(null);
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);
  return (
    <>
      <GlimButton
        tone="neutral"
        label={main.label}
        labelKey={null}
        glyph={main.icon}
        compactBelow={640}
        onClick={main.run}
      />
      {menu && (
        <GlimButton
          ref={more}
          tone="neutral"
          compact
          label={menu.label}
          labelKey={null}
          glyph={<IconMore />}
          aria-haspopup="menu"
          aria-expanded={at !== null}
          onClick={() => setAt(at ? null : menuPointUnder(more.current!))}
        />
      )}
      {menu && at && (
        <ContextMenu
          x={at.x}
          y={at.y}
          end
          items={menu.items}
          label={menu.label}
          opener={more.current}
          onClose={() => setAt(null)}
        />
      )}
    </>
  );
}

// What the accounts page's cards share to draw a connected service as a
// ConnectionRow: the service's mark, its plan and how long it runs as the
// status line, what is left of its allowance as a line under it, and the
// switch that every stored account has beside Test, Edit and Remove.
import { useState, type ComponentProps, type ReactNode } from 'react';
import type { TileMark } from '../lib/catalogs/catalog';
import { fmtBytes, fmtClock, fmtDate, fmtDateFull, fmtGB, fmtTotal } from '../lib/format';
import { useT } from '../lib/i18n';
import { IconPower } from '../lib/icons';
import { ConnectionRow, type ConnectionAction } from './ConnectionRow';
import { HosterIcon, hostPaint, type Paint } from './HosterIcon';
import { ProgressBar } from './ProgressBar';
import { useTooltip } from './ui';

type Translate = ReturnType<typeof useT>['t'];

/**
 * AccountTraffic is an allowance in one of the three shapes services report:
 * unlimited, bytes, or a percentage. A 0 is never read as "unknown" (see
 * app.TrafficState.PercentKnown).
 */
export interface AccountTraffic {
  unlimited?: boolean;
  /** Bytes, when the service quotes bytes. limit 0 means it does not. */
  used?: number;
  limit?: number;
  /** A percentage of an allowance the service does not express in bytes. */
  usedPercent?: number;
  percentKnown?: boolean;
  /** Bytes still available when the service names no total. */
  left?: number;
  /** The service stated `left`, including zero. */
  leftKnown?: boolean;
  /** RFC3339, when the allowance comes back. */
  resetsAt?: string;
}

/**
 * ServiceConnection is a ConnectionRow for a service known by its host: the
 * catalog's mark where GlimStone has one, else the logo HosterIcon finds for
 * the host, lit in the colours read from it, or `glyph` on the accent for a
 * service with neither.
 */
export function ServiceConnection({
  catalogMark,
  host,
  glyph,
  ...row
}: Omit<ComponentProps<typeof ConnectionRow>, 'mark' | 'paint'> & { catalogMark?: TileMark; host: string; glyph?: ReactNode }) {
  const [read, setRead] = useState<Paint>();
  if (catalogMark) return <ConnectionRow mark={catalogMark} {...row} />;
  if (glyph) return <ConnectionRow mark={glyph} {...row} />;
  return <ConnectionRow mark={<HosterIcon host={host} size={40} lit onPaint={setRead} />} paint={read ?? hostPaint(host)} {...row} />;
}

/** ConnectionList holds one card's rows, named after the card. */
export function ConnectionList({ label, children, ...rest }: { label: string; children: ReactNode } & ComponentProps<'div'>) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-2" {...rest}>
      {children}
    </div>
  );
}

/**
 * planLine is the status line of an account that works: its plan and how long
 * it runs. "premium" and "free" are translated, and any other plan, such as
 * TorBox's "essential", is the service's own product name.
 */
export function planLine(t: Translate, tier?: string, expiry?: string): string | undefined {
  const plan =
    !tier || tier === 'unknown'
      ? ''
      : tier === 'premium'
        ? t('accounts.tier.premium')
        : tier === 'free'
          ? t('accounts.tier.free')
          : tier.charAt(0).toUpperCase() + tier.slice(1);
  const until = expiry ? t('accounts.runsUntil', { date: fmtDate(expiry) }) : '';
  return [plan, until].filter(Boolean).join(' · ') || undefined;
}

/** switchAction is the row's button that disables a stored account or enables it again. */
export function switchAction(t: Translate, enabled: boolean, onToggle: (enabled: boolean) => void): ConnectionAction {
  return {
    id: 'switch',
    label: enabled ? t('menu.disable') : t('menu.enable'),
    icon: <IconPower />,
    onClick: () => onToggle(!enabled),
  };
}

/**
 * TrafficLine is what is left of an allowance, as a short bar of what is used
 * beside the words, or nothing for a service that reports none. Byte figures
 * use fmtGB, the unit vendors advertise in.
 */
export function TrafficLine({ traffic }: { traffic?: AccountTraffic }) {
  const { t } = useT();
  if (!traffic) return null;
  if (traffic.unlimited) {
    // No bar without a limit. Some services, such as TorBox, still report the
    // total downloaded, which is shown beside the symbol.
    return (
      <span className="glim-num flex items-center gap-2">
        <span>∞</span>
        {(traffic.used ?? 0) > 0 && t('accounts.trafficUsedTotal', { used: fmtGB(traffic.used ?? 0) })}
      </span>
    );
  }
  const limit = traffic.limit ?? 0;
  if (limit > 0) {
    const used = Math.min(traffic.used ?? 0, limit);
    return (
      <>
        <Allowance percent={(used / limit) * 100} words={trafficCaption(limit - used, limit, t)} />
        <QuotaReset at={traffic.resetsAt} />
      </>
    );
  }
  if (traffic.leftKnown) {
    // No total, so no bar: the remainder alone, with when it refills.
    return (
      <>
        <span className="glim-num">{t('accounts.trafficLeft', { left: fmtTotal(traffic.left ?? 0) })}</span>
        <QuotaReset at={traffic.resetsAt} />
      </>
    );
  }
  if (traffic.percentKnown) {
    const usedPct = Math.max(0, Math.min(100, traffic.usedPercent ?? 0));
    return <Allowance percent={usedPct} words={t('accounts.trafficLeftPercent', { n: Math.floor(100 - usedPct) })} />;
  }
  return null;
}

function Allowance({ percent, words }: { percent: number; words: string }) {
  return (
    <span className="flex items-center gap-2">
      <span className="w-24 shrink-0">
        <ProgressBar active level percent={percent} />
      </span>
      <span className="glim-num min-w-0">{words}</span>
    </span>
  );
}

/** trafficCaption is what is left beside the bar, in the app's translated
 *  "left of total" words. A plan sold in GB keeps that unit; a plan below a
 *  gigabyte, or a remainder of a few megabytes, uses fmtTotal so it does not
 *  collapse to "< 0.1 GB". */
function trafficCaption(left: number, limit: number, t: Translate): string {
  if (limit < 1e9) return t('accounts.trafficLeftOf', { left: fmtTotal(left), total: fmtBytes(limit) });
  const remain = left < 1e8 ? fmtTotal(left) : fmtGB(left);
  return t('accounts.trafficLeftOf', { left: remain, total: fmtGB(limit) });
}

/** fmtReset is the clock time the allowance comes back, in the app's locale,
 *  with the date as well when that is not today. */
function fmtReset(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  if (d.toDateString() !== new Date().toDateString()) return fmtDate(iso);
  return fmtClock(d.getTime());
}

/** QuotaReset is when the allowance comes back. The full sentence is the
 *  tooltip; the line itself keeps the clock time. */
function QuotaReset({ at }: { at?: string }) {
  const { t } = useT();
  const when = at ? fmtReset(at) : '';
  const tip = useTooltip<HTMLSpanElement>(at ? t('failure.quotaUsed.nextReset', { resetsAt: fmtDateFull(at) }) : '');
  if (!when) return null;
  return (
    <>
      <span className="glim-num text-carbon-textSub" {...tip.triggerProps}>
        {when}
      </span>
      {tip.node}
    </>
  );
}

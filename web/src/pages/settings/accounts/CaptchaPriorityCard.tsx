import type { Account, CatalogueService } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { EmptyState, NumberInput, ToggleRow } from '../../../components/ui';
import { PriorityCard, PriorityLadder } from '../../../components/PriorityLadder';
import { useDraft } from '../context';
import { SettingRow } from '../controls';

// The captcha priority card orders the connected captcha accounts the way the
// download priority card beside it orders the backends, and holds when they
// start. The order only says who goes first: every captcha account with a key
// that is switched on is tried, the ones in captchaSolverOrder before the rest.

// Copies of the bounds in internal/settings/settings_captcha.go, which no route
// serves.
const MIN_WAIT = 10;
const MAX_WAIT = 600;

/**
 * connectedSolvers are the captcha accounts that get a captcha, in the order
 * the instance tries them: those in `order` first, the rest in catalogue
 * order. One without a key, or switched off among the captcha accounts, gets
 * none and is left out.
 */
export function connectedSolvers(order: string[], accounts: Account[], catalogue: CatalogueService[]): CatalogueService[] {
  const solvers = catalogue.filter((s) => s.group === 'captchaSolver' && solverAccount(s.id, accounts));
  const place = (id: string) => {
    const at = order.indexOf(id);
    return at < 0 ? order.length : at;
  };
  return solvers
    .map((s, i) => ({ s, i }))
    .sort((a, b) => place(a.s.id) - place(b.s.id) || a.i - b.i)
    .map(({ s }) => s);
}

/**
 * solverAccount is the account whose key the instance hands a solver's
 * captchas to: the unnamed one, or else the first named one that is switched
 * on, the order app.routedAccounts reads them in.
 */
export function solverAccount(id: string, accounts: Account[]): Account | undefined {
  return accounts
    .filter((a) => a.service === id && a.configured && a.enabled)
    .sort((x, y) => (x.account < y.account ? -1 : x.account > y.account ? 1 : 0))[0];
}

/**
 * CaptchaPriorityCard draws the captcha priority card. `accounts` and
 * `catalogue` are the Accounts page's own, so a key saved there shows here at
 * once.
 */
export function CaptchaPriorityCard({
  hue,
  accounts,
  catalogue,
}: {
  hue: number;
  accounts: Account[];
  catalogue: CatalogueService[];
}) {
  const { t } = useT();
  const { cfg, patch } = useDraft();

  const order = cfg.captchaSolverOrder ?? [];
  const solvers = connectedSolvers(order, accounts, catalogue);
  const labelOf = new Map(solvers.map((s) => [s.id, s.label]));
  // A key that failed its check stays in the order, since it is still tried.
  const troubleFor = (id: string) => {
    const a = solverAccount(id, accounts);
    return a && a.detail && !a.ok ? t('accounts.routing.checkFailed', { reason: a.detail }) : undefined;
  };
  // An account whose key is gone keeps its place, for when it comes back.
  const reorder = (next: string[]) =>
    patch({ captchaSolverOrder: [...next, ...order.filter((id) => !next.includes(id))] });
  const title = t('settings.captcha.orderTitle');

  return (
    <PriorityCard
      hue={hue}
      data-new="captcha-priority"
      title={title}
      hint={[
        t('settings.modules.about.captcha'),
        t('settings.captcha.orderHint', { accounts: t('accounts.captcha.title') }),
      ].join(' ')}
    >
      <div data-new="priority-accounts">
        {solvers.length === 0 ? (
          <EmptyState art="captcha"
            nested
            title={t('settings.captcha.orderEmpty')}
          />
        ) : (
          <PriorityLadder
            ids={solvers.map((s) => s.id)}
            title={title}
            entry={t('settings.captcha.orderEntry')}
            labelFor={(id) => labelOf.get(id) ?? id}
            troubleFor={troubleFor}
            thing="robot"
            onReorder={reorder}
          />
        )}
      </div>

      {/* Nothing reads these while no captcha account is connected. */}
      {solvers.length > 0 && (
        <>
          <ToggleRow
            hue={0}
            checked={cfg.captchaSolverOnlyUnwatched}
            onChange={(v) => patch({ captchaSolverOnlyUnwatched: v })}
            label={t('settings.captcha.onlyUnwatched')}
            hint={t('settings.captcha.onlyUnwatchedHint')}
          />
          {/* sanitizeCaptcha clamps to 10..600; onValue does not, or 60 could
              not be typed digit by digit. */}
          {cfg.captchaSolverOnlyUnwatched && (
            <SettingRow control="short" label={t('settings.captcha.wait')} hint={t('settings.captcha.waitHint')}>
              <NumberInput
                value={cfg.captchaSolverWait}
                unit={t('fieldUnit.seconds', { n: cfg.captchaSolverWait })}
                min={MIN_WAIT}
                max={MAX_WAIT}
                step={10}
                onValue={(v) => patch({ captchaSolverWait: v })}
              />
            </SettingRow>
          )}
        </>
      )}
    </PriorityCard>
  );
}

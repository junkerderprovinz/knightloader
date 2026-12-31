import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ApiError,
  fetchHealth,
  fetchUpdateCheck,
  fetchUpdateProgress,
  installUpdate,
  restartIntoUpdate,
  type DeploymentInfo,
  type UpdateCheck,
  type UpdateProgress,
} from '../../../lib/api';
import { onUpdateReady } from '../../../lib/desktop';
import { openExternal } from '../../../lib/external';
import { useT } from '../../../lib/i18n';
import type { TranslationKey } from '../../../lib/locales/en';
import { openWhatsNew, useWhatsNew } from '../../../lib/useWhatsNew';
import { shownVersion, versionCardText, type UpdateRoute, type UpdateState } from '../../../lib/versionCards';
import { useDraft } from '../context';
import { InfoVersionCard } from './cards';

export const REPO_URL = 'https://github.com/junkerderprovinz/knightloader';
export const MANUAL_URL = 'https://junkerderprovinz.github.io/knightloader/';

/**
 * routeOf is how this copy gets a new version. The desktop build fetches and
 * installs its own (desktop/updates.go). A container cannot replace itself,
 * and a Flatpak or a Linux package is installed by somebody else, so those are
 * shown how.
 */
export function routeOf(d: Pick<DeploymentInfo, 'deployment' | 'updatesFromStore'>): UpdateRoute {
  return d.deployment === 'desktop' && !d.updatesFromStore ? 'install' : 'guide';
}

/** Where the manual tells how a copy that cannot replace itself is updated, and why its switch is refused. */
const GUIDES = {
  container: { section: 'updating-the-container', refusal: 'settings.look.updatesRefusedContainer' },
  flatpak: { section: 'the-flatpak', refusal: 'settings.look.updatesRefusedStore' },
  package: { section: 'the-arch-linux-package', refusal: 'settings.look.updatesRefusedPackage' },
} as const satisfies Record<string, { section: string; refusal: TranslationKey }>;

const installing = (p: UpdateProgress | null) => p?.state === 'downloading';

/** How often the card asks how far an update it started has come. */
const INSTALL_POLL = 500;

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * The failures of an update the server names by code. Any other gets the
 * general sentence, since its English text is meant for the log.
 */
const UPDATE_ERRORS: Partial<Record<string, TranslationKey>> = {
  busy: 'settings.info.updateError.busy',
  nothingNewer: 'settings.info.updateError.nothingNewer',
  fromStore: 'settings.info.updateError.fromStore',
  fromPackage: 'settings.look.updatesRefusedPackage',
  taskUnavailable: 'settings.info.updateError.taskUnavailable',
  taskEnded: 'settings.info.updateError.taskEnded',
  unsigned: 'settings.info.updateError.unsigned',
  refused: 'settings.info.updateError.refused',
  notReady: 'settings.info.updateError.notReady',
  shuttingDown: 'settings.info.updateError.shuttingDown',
};

const failure = (e: unknown): UpdateProgress => ({
  state: 'failed',
  code: e instanceof ApiError ? e.code : undefined,
});

/** stateOf puts what the check and a running update came to into the card's terms. */
export function stateOf(s: {
  checking: boolean;
  check: UpdateCheck | null;
  lastCheck?: Date;
  progress: UpdateProgress | null;
  ready?: string;
  t: (key: TranslationKey) => string;
}): UpdateState {
  const p = s.progress;
  if (s.checking) return { kind: 'checking' };
  if (p?.state === 'failed') {
    return { kind: 'failed', reason: s.t((p.code && UPDATE_ERRORS[p.code]) || 'settings.info.updateError.unknown') };
  }
  if (p?.state === 'downloading') {
    const percent = p.total && p.total > 0 ? Math.floor(((p.done ?? 0) * 100) / p.total) : 0;
    return { kind: 'downloading', percent };
  }
  // A downloaded version outranks the offer of it: it only waits for the next start.
  if (s.ready) return { kind: 'ready', version: shownVersion(s.ready) };
  if (!s.check) return { kind: 'unchecked' };
  if (!s.check.checked) return { kind: 'failed' };
  if (s.check.available) return { kind: 'available', version: shownVersion(s.check.latest ?? '') };
  return { kind: 'current', lastCheck: s.lastCheck };
}

/**
 * VersionCard is KnightLoader with its version and where its updates stand.
 * While the switch is on, opening the page asks GitHub once; the desktop
 * build also says there whether a downloaded version waits for its next
 * start. Update now on the desktop build fetches the new version at once,
 * puts it in place, the copy installed for all users through the installer's
 * scheduled task, and restarts into it. A version that already waits needs
 * only Restart now.
 */
export function VersionCard({ deployment, hue }: { deployment: DeploymentInfo; hue: number }) {
  const { t, locale } = useT();
  const { cfg, patch } = useDraft();
  const news = useWhatsNew();
  const [version, setVersion] = useState('');
  const [check, setCheck] = useState<UpdateCheck | null>(null);
  const [lastCheck, setLastCheck] = useState<Date | undefined>();
  const [checking, setChecking] = useState(false);
  const [progress, setProgress] = useState<UpdateProgress | null>(null);
  const [announced, setAnnounced] = useState<string | undefined>();
  const mounted = useRef(true);
  const route = routeOf(deployment);
  const updatesItself = route === 'install';

  useEffect(() => {
    void fetchHealth()
      .then((h) => setVersion(h.version))
      .catch(() => {});
  }, []);

  const onCheck = useCallback(async () => {
    setChecking(true);
    // A failed update outranks every check, so looking again starts afresh.
    setProgress((p) => (p?.state === 'failed' ? null : p));
    let next: UpdateCheck;
    try {
      next = await fetchUpdateCheck();
    } catch {
      next = { checked: false, available: false, current: '' };
    }
    if (!mounted.current) return;
    setCheck(next);
    setLastCheck(new Date());
    setChecking(false);
  }, []);

  // Follows an update until it is past downloading. A poll that gets no
  // answer keeps the last one.
  const follow = useCallback(async (first: UpdateProgress) => {
    let p = first;
    setProgress(p);
    while (mounted.current && installing(p)) {
      await pause(INSTALL_POLL);
      p = await fetchUpdateProgress().catch(() => p);
      if (mounted.current) setProgress(p);
    }
  }, []);

  useEffect(() => {
    mounted.current = true;
    // An update started before the page opened is still shown.
    if (updatesItself) {
      void fetchUpdateProgress()
        .then((p) => (p.state ? follow(p) : undefined))
        .catch(() => {});
    }
    const off = onUpdateReady(setAnnounced);
    return () => {
      mounted.current = false;
      off();
    };
  }, [updatesItself, follow]);

  // Once on opening while the switch is on, never before the stored switch
  // has resolved and not on every settings edit. A copy that cannot replace
  // itself shows the switch refused, so it looks only when asked.
  useEffect(() => {
    if (updatesItself && cfg.autoUpdate) void onCheck();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cfg.autoUpdate]);

  const onRestart = useCallback(async () => {
    try {
      await restartIntoUpdate();
    } catch (e) {
      setProgress(failure(e));
    }
  }, []);

  const onUpdate = useCallback(async () => {
    try {
      await follow(await installUpdate());
    } catch (e) {
      setProgress(failure(e));
    }
  }, [follow]);

  const ready = updatesItself
    ? (announced ?? check?.ready ?? (progress?.state === 'ready' ? progress.version : undefined))
    : undefined;
  const state = stateOf({ checking, check, lastCheck, progress, ready, t });
  // While a newer release is out, What's new is its notes, which only its
  // release page has yet.
  const onWhatsNew = () => {
    if (state.kind === 'available') openExternal(check?.url || `${REPO_URL}/releases/latest`);
    else openWhatsNew();
  };
  const guide = deployment.packaged ? GUIDES.package : deployment.updatesFromStore ? GUIDES.flatpak : GUIDES.container;

  return (
    <InfoVersionCard
      hue={hue}
      data-new="updates-card"
      text={versionCardText(t, locale)}
      name="KnightLoader"
      version={version}
      repoUrl={REPO_URL}
      route={route}
      state={state}
      onCheck={() => void onCheck()}
      onUpdate={() => void onUpdate()}
      onRestart={() => void onRestart()}
      guideUrl={`${MANUAL_URL}installing/#${guide.section}`}
      onWhatsNew={onWhatsNew}
      unseen={news?.unseen.length ?? 0}
      autoUpdate={cfg.autoUpdate}
      onAutoUpdateChange={(on) => patch({ autoUpdate: on })}
      autoRefused={updatesItself ? undefined : t(guide.refusal)}
    />
  );
}

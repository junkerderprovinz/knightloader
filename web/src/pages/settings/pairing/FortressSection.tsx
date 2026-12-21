// FortressSection is KnightLoader's place in the fortress, on the Pairing page:
// the card where KnightLoader steps out of the fortress its pairing put it in
// and back, or leaves one it joined with the phrase, and where the other apps
// are switched on, the name of this server, then GlimStone's fortress with the
// other apps and their permissions, or the twelve words to join one, or
// Rejoin while KnightLoader stepped out. PhraseRow shows and changes
// the phrase on the group's card. Open on another app's card shows its pages
// in a new tab through the fortress, or the status of an app without pages of
// its own. Remove takes another app out, and since the fortress then takes no
// new app until its phrase changes, it offers a new one right after. Once a
// member says the phrase changed and nobody in reach hands the new one over,
// the Fortress card asks for the new words.
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import {
  createFortressFlow,
  fill,
  fortressText,
  joinRefusalText,
  openRefusalText,
  phraseReady,
  storedShowOthers,
  storeShowOthers,
  type ChangeAnswer,
  type FortressAnswer,
  type FortressApp,
  type FortressInstance,
  type FortressLogLine,
  type FortressStatusReport,
  type FortressText,
  type PhraseAnswer,
} from '@glimstone/core';
import { Button } from '@glimstone/react/Button';
import { Fortress, FortressPairing, FortressPhraseRow, FortressSwitchRow } from '@glimstone/react/Fortress';
import { FortressStatusWindow } from '@glimstone/react/FortressStatusWindow';
import { glyphFor } from '@glimstone/react/glyphs';
import { PasswordField } from '@glimstone/react/PasswordField';
import { Window } from '@glimstone/react/Window';
import { Card, SectionTitle, TextInput } from '../../../components/ui';
import {
  ApiError,
  changeFortressPhrase,
  type ConnectInfo,
  fetchFortressMemberStatus,
  joinFortress,
  leaveFortress,
  openFortressMember,
  rejoinFortress,
  removeFortressMember,
  setFortressDevice,
  setFortressPermission,
  showFortressPhrase,
  stepOutOfFortress,
  type FortressState,
} from '../../../lib/api';
import { fmtDate } from '../../../lib/format';
import { useT } from '../../../lib/i18n';
import { useToast } from '../../../lib/toast';
import { SetRow } from './parts';
import { refusalText } from './PhraseCard';
import { SELF, fortressApps, fortressPermissions, memberStatus, permissionOf, phraseCode } from './fortressModel';

type T = ReturnType<typeof useT>['t'];

const TONE = { success: 'ok', warn: 'info', fail: 'fail' } as const;

/** The status window of an app without pages of its own, while it shows. */
interface Shown {
  app: FortressApp;
  instance: FortressInstance;
  report?: FortressStatusReport;
  log?: FortressLogLine[];
  error?: string;
}

const refusalCode = (e: unknown) => (e instanceof ApiError && e.code ? e.code : 'failed');
// The name saves itself after a pause in typing, as the settings do.
const SAVE_AFTER_MS = 800;

/** useFortressText is GlimStone's fortress words as the Pairing page says them. */
function useFortressText(): FortressText {
  const { t, lang } = useT();
  // GlimStone words the fortress for an Instances tab. On this page the
  // group's card has an Enter phrase too, so the fortress's says what it
  // joins, and the hints do not send anybody to Instances. GlimStone's change
  // texts tell members out of reach that they need the new phrase, but the
  // kit lets them follow on the old one for 30 days.
  return useMemo(() => {
    const own = fortressText(lang);
    return {
      ...own,
      enterPhrase: own.joinTitle,
      outHint: t('pairing.fortressOutHint'),
      phraseWhere: t('pairing.fortressPhraseWhere'),
      changePhraseAbout: t('pairing.fortressChangePhraseAbout'),
      changeBody: t('pairing.fortressChangeBody'),
      changeAway: t('pairing.fortressChangeAway'),
      changedLeft: t('pairing.fortressChangedLeft'),
    };
  }, [lang, t]);
}

/** usePhrase is what showing and changing the phrase need, and the window
 *  that asks for the password before a change. */
function usePhrase(view: FortressState, onRefresh: () => void, text: FortressText) {
  const { t } = useT();
  // The step that waits for the password before a new phrase is made.
  const [asking, setAsking] = useState<((answer: ChangeAnswer) => void) | null>(null);
  const onShowPhrase = async (password?: string): Promise<PhraseAnswer> => {
    try {
      const r = await showFortressPhrase(password ?? '');
      return { words: r.phrase.split(' ') };
    } catch (e) {
      return { error: passwordRefusal(t, text, e) };
    }
  };
  // The answer shows the new words, so they come only for the password, as
  // showing the phrase does. GlimStone's change window waits meanwhile.
  const onChangePhrase = (): Promise<ChangeAnswer> =>
    view.passwordSet
      ? new Promise((resolve) => setAsking(() => resolve))
      : changePhrase(t, text, '').then((answer) => {
          if (answer.words) onRefresh();
          return answer;
        });
  const window = asking && (
    <ChangePassword
      text={text}
      onAnswer={(answer) => {
        setAsking(null);
        if (answer.words) onRefresh();
        asking(answer);
      }}
    />
  );
  return { onShowPhrase, onChangePhrase, window };
}

/** PhraseRow is Show phrase and Change on the group's card while KnightLoader is in a fortress. */
export function PhraseRow({ view, group, onRefresh }: { view: FortressState; group: ConnectInfo | null; onRefresh: () => void }) {
  const { lang } = useT();
  const text = useFortressText();
  const phrase = usePhrase(view, onRefresh, text);
  return (
    <>
      <FortressPhraseRow
        text={text}
        lang={lang}
        app={SELF}
        onShowPhrase={view.phrase ? phrase.onShowPhrase : undefined}
        phrasePassword={view.passwordSet}
        phraseQr={group ? (words) => phraseCode(words, group) : undefined}
        onChangePhrase={view.phrase ? phrase.onChangePhrase : undefined}
      />
      {phrase.window}
    </>
  );
}

export function FortressSection({
  view,
  onView,
  onRefresh,
  group,
  hueStart,
}: {
  view: FortressState;
  onView: (v: FortressState) => void;
  /** Asks for the whole page again: joining and leaving move the pairing too. */
  onRefresh: () => void;
  /** The group, whose relay the QR code beside the phrase names for the Android app. */
  group: ConnectInfo | null;
  hueStart: number;
}) {
  const { t, lang } = useT();
  const { toast } = useToast();
  const text = useFortressText();
  const phrase = usePhrase(view, onRefresh, text);
  const [shown, setShown] = useState<Shown | null>(null);
  const [showOthers, setOthers] = useState(storedShowOthers);
  const setShowOthers = (on: boolean) => {
    storeShowOthers(on);
    setOthers(on);
  };

  const apps = fortressApps(view.members, (unix) => fmtDate(new Date(unix * 1000).toISOString()));

  const onJoin = async (words: string[]): Promise<FortressAnswer> => {
    try {
      onView(await joinFortress(words.join(' ')));
      onRefresh();
      return { ok: true };
    } catch (e) {
      if (e instanceof ApiError && e.code === 'fortress.inFortress') return { error: t('pairing.fortressInFortress') };
      if (e instanceof ApiError && e.code === 'closedUntilNewPhrase') return { code: e.code };
      return { error: refusalText(t, e) };
    }
  };
  // Leaving, stepping out and rejoining all move the pairing, so each reads the page again.
  const change = (send: () => Promise<FortressState>) => async (): Promise<FortressAnswer> => {
    try {
      onView(await send());
      onRefresh();
      return { ok: true };
    } catch (e) {
      return { error: refusalText(t, e) };
    }
  };
  const onLeave = change(leaveFortress);
  const onStepOut = change(stepOutOfFortress);
  const onRejoin = change(rejoinFortress);
  // A fortress joined with its own phrase is left for good. The one the
  // pairing's phrase puts every paired instance in is stepped out of instead,
  // keeping the place there.
  const byPairing = !view.phrase;
  // The tab opens right after the answer, which comes quickly, while the
  // browser still counts it as the click's. Its path lies below the base.
  const onOpen = (app: FortressApp, instance: FortressInstance) => {
    if (!view.members.find((m) => m.id === instance.id)?.open) {
      void showStatus(app, instance);
      return;
    }
    openFortressMember(instance.id).then(
      (path) => void window.open(new URL(path.slice(1), document.baseURI).href, '_blank', 'noopener'),
      (e: unknown) => toast(openRefusalText(text, refusalCode(e)), 'fail'),
    );
  };
  const showStatus = async (app: FortressApp, instance: FortressInstance) => {
    setShown({ app, instance });
    const mine = (s: Shown | null) => s?.instance.id === instance.id;
    try {
      const status = memberStatus(await fetchFortressMemberStatus(instance.id, lang), fmtDate);
      setShown((s) => (mine(s) ? { app, instance, ...status } : s));
    } catch (e) {
      setShown((s) => (mine(s) ? { app, instance, error: openRefusalText(text, refusalCode(e)) } : s));
    }
  };
  const onRemove = async (id: string): Promise<FortressAnswer> => {
    try {
      onView(await removeFortressMember(id));
      onRefresh();
      return { ok: true };
    } catch (e) {
      return { error: refusalText(t, e) };
    }
  };
  const onPermission = async (id: string, on: boolean): Promise<FortressAnswer> => {
    try {
      onView(await setFortressPermission(permissionOf(id, on)));
      return { ok: true };
    } catch (e) {
      return { error: refusalText(t, e) };
    }
  };

  return (
    <section id="fortress" className="flex scroll-mt-6 flex-col gap-10">
      {(view.joined || view.steppedOut) && (
        <>
          <FortressPairing
            text={{ ...text, pairing: t('pairing.fortressTitle') }}
            lang={lang}
            app={SELF}
            steppedOut={view.steppedOut}
            onLeave={byPairing ? undefined : onLeave}
            onStepOut={byPairing ? onStepOut : undefined}
            onRejoin={byPairing || view.steppedOut ? onRejoin : undefined}
            pairedWith={view.pairedWith}
            hueIndex={hueStart}
            after={<FortressSwitchRow text={text} lang={lang} apps={apps} on={showOthers} onChange={setShowOthers} />}
          >
            {view.joined && view.phraseChanged && <NewWords text={text} onJoin={onJoin} />}
          </FortressPairing>
          {view.joined && <DeviceCard view={view} onView={onView} hue={hueStart + 1} />}
        </>
      )}
      <Fortress
        text={text}
        lang={lang}
        app={SELF}
        joined={view.joined}
        steppedOut={view.steppedOut}
        onRejoin={onRejoin}
        hideSwitch
        showOthers={showOthers}
        apps={apps}
        permissions={fortressPermissions(view.permissions, view.members, t)}
        onPermission={onPermission}
        notify={(message, severity) => toast(message, TONE[severity])}
        onJoin={onJoin}
        onRemove={onRemove}
        onChangePhrase={view.phrase ? phrase.onChangePhrase : undefined}
        removed={view.removed.map((r) => fill(text.memberOn, { app: r.name, device: r.device }))}
        removedHere={view.removedHere}
        onOpen={onOpen}
        pairedWith={view.pairedWith}
        hueStart={hueStart + 2}
      />
      {shown && (
        <FortressStatusWindow
          app={shown.app}
          instance={shown.instance}
          report={shown.report}
          log={shown.log}
          loading={!shown.report && !shown.error}
          error={shown.error}
          text={text}
          lang={lang}
          onClose={() => setShown(null)}
        />
      )}
      {phrase.window}
    </section>
  );
}

/** DeviceCard holds the name the other members know this server by. */
function DeviceCard({ view, onView, hue }: { view: FortressState; onView: (v: FortressState) => void; hue: number }) {
  const { t } = useT();
  const { toast } = useToast();
  // What is being typed, null while the field shows the saved name.
  const [draft, setDraft] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const save = async (name: string) => {
    try {
      onView(await setFortressDevice(name));
      setDraft((d) => (d === name ? null : d));
      toast(t('settings.saved'), 'ok');
    } catch (e) {
      toast(e instanceof ApiError && e.code === 'fortress.deviceName' ? t('pairing.fortressDeviceTooLong') : refusalText(t, e), 'fail');
    }
  };

  return (
    <Card hue={hue} className="flex flex-col">
      <SectionTitle>{t('pairing.fortressDeviceTitle')}</SectionTitle>
      <SetRow
        label={t('pairing.fortressDeviceName')}
        hint={t('pairing.fortressDeviceHint', { name: view.defaultDevice })}
        htmlFor="fortress-device"
      >
        <div className="w-[18rem] max-w-full">
          <TextInput
            id="fortress-device"
            value={draft ?? view.device}
            placeholder={view.defaultDevice}
            spellCheck={false}
            autoComplete="off"
            onChange={(e) => {
              const name = e.target.value;
              setDraft(name);
              clearTimeout(timer.current);
              timer.current = setTimeout(() => void save(name), SAVE_AFTER_MS);
            }}
          />
        </div>
      </SetRow>
    </Card>
  );
}

/** passwordRefusal words a refusal of the phrase routes, which ask for the
 *  login password and turn away a run of wrong ones for a while. */
function passwordRefusal(t: T, text: FortressText, e: unknown): string {
  if (e instanceof ApiError && e.code === 'passwordWrong') return text.passwordWrong;
  if (e instanceof ApiError && e.status === 429) return t('auth.tooMany');
  return refusalText(t, e);
}

/** changePhrase asks the server for a new phrase and words its answer for GlimStone's flow. */
async function changePhrase(t: T, text: FortressText, password: string): Promise<ChangeAnswer & { wrong?: boolean }> {
  try {
    const r = await changeFortressPhrase(password);
    const left = (r.left ?? []).map((l) => (l.app ? fill(text.memberOn, { app: l.app, device: l.device }) : l.device));
    return { words: r.phrase.split(' '), left };
  } catch (e) {
    return { wrong: e instanceof ApiError && e.code === 'passwordWrong', error: passwordRefusal(t, text, e) };
  }
}

/** NewWords says on the Fortress card that the fortress has a new phrase
 *  KnightLoader could not follow on its own, and takes its words. With them
 *  KnightLoader stays the member it was. */
function NewWords({ text, onJoin }: { text: FortressText; onJoin: (words: string[]) => Promise<FortressAnswer> }) {
  const latest = useRef({ text, onJoin });
  latest.current = { text, onJoin };
  const flow = useMemo(
    () =>
      createFortressFlow(() => ({
        onJoin: latest.current.onJoin,
        failed: latest.current.text.failed,
        joinRefusal: (code) => joinRefusalText(latest.current.text, code),
      })),
    [],
  );
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  const w = s.window?.kind === 'join' ? s.window : null;

  return (
    <>
      <div className="glim-fortress-removed" data-fortress="moved" role="status">
        {glyphFor('info')}
        <span>
          <strong>{text.changedTitle}</strong> {fill(text.phraseMoved, { app: SELF.name })}
        </span>
        <Button label={text.enterPhrase} labelKey="fortressJoin" tone="subtle" onClick={flow.openJoin} data-fortress="open-new-words" />
      </div>
      {w && (
        <Window
          title={text.changedTitle}
          size="wide"
          text={{ cancel: text.cancel, close: text.close }}
          onClose={flow.close}
          actions={[
            {
              label: text.join,
              labelKey: 'fortressJoin',
              primary: true,
              disabled: s.busy === 'join' || !phraseReady(w.words),
              attrs: { 'data-fortress': 'join' },
              onClick: () => {
                void flow.join();
                return false;
              },
            },
          ]}
        >
          <form
            className="glim-fortress-text"
            onSubmit={(e) => {
              e.preventDefault();
              void flow.join();
            }}
          >
            <p>{fill(text.phraseMoved, { app: SELF.name })}</p>
            <div className="glim-phrase-fields">
              {w.words.map((word, i) => (
                <label key={i} className="glim-phrase-field">
                  <span className="glim-phrase-number glim-num">{i + 1}</span>
                  <input
                    className="glim-input"
                    data-word={i}
                    value={word}
                    aria-label={fill(text.word, { n: i + 1 })}
                    autoComplete="off"
                    autoCapitalize="none"
                    autoCorrect="off"
                    spellCheck={false}
                    onChange={(e) => flow.enter(i, e.target.value)}
                  />
                </label>
              ))}
            </div>
            <button type="submit" hidden />
            <p className="glim-fortress-sub">{text.phraseWhere}</p>
            {s.error && (
              <p className="glim-fortress-error" role="alert">
                {s.error}
              </p>
            )}
          </form>
        </Window>
      )}
    </>
  );
}

/** ChangePassword asks for the login password in front of a phrase change.
 *  A wrong one keeps it open, and closing it keeps the phrase. */
function ChangePassword({ text, onAnswer }: { text: FortressText; onAnswer: (answer: ChangeAnswer) => void }) {
  const { t } = useT();
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const send = async () => {
    if (busy || password === '') return;
    setBusy(true);
    const answer = await changePhrase(t, text, password);
    setBusy(false);
    if (answer.wrong) {
      setError(answer.error ?? text.passwordWrong);
      return;
    }
    onAnswer(answer);
  };

  return (
    <Window
      title={text.phraseTitle}
      text={{ cancel: text.cancel, close: text.close }}
      onClose={() => onAnswer({ error: t('pairing.fortressChangeKept') })}
      actions={[
        {
          label: text.changeConfirm,
          labelKey: 'fortressChangePhrase',
          primary: true,
          disabled: busy || password === '',
          attrs: { 'data-fortress': 'change-unlock' },
          onClick: () => {
            void send();
            return false;
          },
        },
      ]}
    >
      <form
        className="glim-fortress-text"
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        <p>{fill(text.phrasePassword, { app: SELF.name })}</p>
        <PasswordField
          aria-label={fill(text.password, { app: SELF.name })}
          placeholder={fill(text.password, { app: SELF.name })}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          text={{ show: text.showPassword, hide: text.hidePassword }}
          autoFocus
        />
        {error && (
          <p className="glim-fortress-error" role="alert">
            {error}
          </p>
        )}
      </form>
    </Window>
  );
}

import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { PhraseError, frameKeyFromPhrase, keyFromPhrase, peerAuthFromPhrase } from '../api/seedphrase';
import { splitPhrase } from '../api/phraseWords';
import { toHex } from '../api/sha256';
import { DamagedAge, WrongPassword } from '../backup/age';
import { countOf, folderLabel, nextRun, type AutoPrefs } from '../backup/autoBackup';
import { backupBeforeImport, backupPassword, keysPassword, loadAuto, saveAuto, setBackupPassword } from '../backup/autoRun';
import { pickBackup, restoreBackup, writeBackup } from '../backup/phoneSettings';
import { pickFolder } from '../api/saveFile';
import {
  groupsOf,
  hasLockedKeys,
  identityOf,
  joinKeys,
  openSecrets,
  readSettingsFile,
  type Identity,
  type Secrets,
  type SettingsBackup,
} from '../backup/settingsFile';
import type { TranslationKey } from '../i18n/en';
import { useT } from '../i18n/I18nContext';
import { AVAILABLE } from '../i18n/index';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { asMotion } from '../theme/motion';
import { NUM, TYPE } from '../theme/tokens';
import { PasswordDialog, PhraseDialog } from './BackupDialogs';
import { ConfirmDialog } from './ConfirmDialog';
import { GlimButton, GlimRow, GlimToggle, NotchCard } from './glim';
import { Glyph } from './glyphs';
import { Connect, Restore } from './IconBadge';
import { InfoTip } from './InfoTip';
import { NumberField } from './NumberField';
import { Row, RowList, Tile } from './rows';
import { Text } from './Text';
import { TimeSheet } from './TimeSheet';

type Step =
  | { ask: 'replace'; name: string; backup: SettingsBackup }
  | { ask: 'password'; backup: SettingsBackup; error?: string }
  | { ask: 'words'; backup: SettingsBackup; secrets: Secrets; index: number; error?: string };

const REFUSED = { kind: 'backup.notOurs', version: 'backup.otherVersion', damaged: 'backup.damaged' } as const;

/**
 * useSettingsBackup is the export and the restore of the settings backup, for
 * the settings card and for the overview a fresh install opens on. An export
 * locks the keys with the backup password the card keeps, and a password typed
 * to open a backup is held by its window for the one restore. onRestored hears
 * the language the restore set, null for the phone's own.
 */
export function useSettingsBackup(onRestored: (language: string | null) => void) {
  const { t, setLanguage } = useT();
  const { filedLook, restoreLook } = useAppearance();
  const { chosen: motion, setMotion } = useMotion();
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState('');
  const [step, setStep] = useState<Step | null>(null);

  const failure = (e: unknown) => (e instanceof DamagedAge ? t('backup.damaged') : (e as Error).message);

  const exportSettings = async () => {
    setBusy(true);
    setSaid('');
    try {
      const where = await writeBackup({ ...filedLook, motion }, await keysPassword(await loadAuto()));
      if (where) setSaid(t('backup.exported', { path: where }));
    } catch (e) {
      setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const restore = async () => {
    setBusy(true);
    setSaid('');
    try {
      const file = await pickBackup();
      if (!file) return;
      const read = readSettingsFile(file.text);
      if ('refused' in read) setSaid(t(REFUSED[read.refused]));
      else setStep({ ask: 'replace', name: file.name, backup: read.backup });
    } catch (e) {
      setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const apply = async (backup: SettingsBackup, secrets: Secrets, identity: Identity | null) => {
    setStep(null);
    setBusy(true);
    try {
      // A copy that cannot be written leaves the import to go on: it was asked for.
      await backupBeforeImport().catch(() => {});
      const connections = joinKeys(backup.connections, secrets);
      await restoreBackup(backup, connections, identity);
      const language = backup.language && AVAILABLE.includes(backup.language) ? backup.language : null;
      setLanguage(language);
      restoreLook(backup.appearance);
      setMotion(asMotion(backup.appearance.motion));
      const left = backup.connections.filter((c) => !connections.some((k) => k.id === c.id)).map((c) => c.name);
      setSaid(left.length ? `${t('backup.restored')} ${t('backup.leftOut', { names: left.join(', ') })}` : t('backup.restored'));
      onRestored(language);
    } catch (e) {
      setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const askWords = (backup: SettingsBackup, secrets: Secrets, index: number) => {
    if (index < groupsOf(backup.connections).length) setStep({ ask: 'words', backup, secrets, index });
    else void apply(backup, secrets, null);
  };

  const unlock = async (backup: SettingsBackup, password: string) => {
    setStep(null);
    setBusy(true);
    try {
      const secrets = await openSecrets(backup, password);
      await apply(backup, secrets, identityOf(secrets));
    } catch (e) {
      // Nothing was replaced yet, so the window comes back for another try.
      if (e instanceof WrongPassword) setStep({ ask: 'password', backup, error: t('backup.wrongPassword') });
      else setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const takeWords = (words: string) => {
    if (step?.ask !== 'words') return;
    const { backup, secrets, index } = step;
    const phrase = splitPhrase(words).join(' ');
    try {
      const groups = [...secrets.groups];
      groups[groupsOf(backup.connections)[index].group] = {
        relayKey: keyFromPhrase(phrase),
        relayFrameKey: toHex(frameKeyFromPhrase(phrase)),
        peerAuthKey: toHex(peerAuthFromPhrase(phrase)),
      };
      askWords(backup, { groups }, index + 1);
    } catch (e) {
      const problem = e instanceof PhraseError ? e.problem : null;
      const error =
        problem?.reason === 'unknown_word'
          ? t('phrase.errUnknownWord', { position: problem.position, word: problem.word })
          : problem?.reason === 'word_count'
            ? t('phrase.errWordCount', { count: problem.count })
            : t('phrase.errChecksum');
      setStep({ ...step, error });
    }
  };

  const group = step?.ask === 'words' ? groupsOf(step.backup.connections)[step.index] : undefined;

  const dialogs = (
    <>
      <ConfirmDialog
        visible={step?.ask === 'replace'}
        title={t('backup.importTitle')}
        message={step?.ask === 'replace' ? t('backup.confirm', { file: step.name }) : ''}
        cancelLabel={t('settings.cancel')}
        confirmLabel={t('backup.importTitle')}
        confirmIcon={(ink) => <Restore color={ink} />}
        onCancel={() => setStep(null)}
        onConfirm={() => {
          if (step?.ask !== 'replace') return;
          if (hasLockedKeys(step.backup)) setStep({ ask: 'password', backup: step.backup });
          else askWords(step.backup, { groups: [] }, 0);
        }}
      />
      <PasswordDialog
        visible={step?.ask === 'password'}
        title={t('backup.importTitle')}
        message={t('backup.locked')}
        error={step?.ask === 'password' ? step.error : undefined}
        confirmLabel={t('backup.importTitle')}
        confirmIcon={(ink) => <Restore color={ink} />}
        onCancel={() => setStep(null)}
        onConfirm={(password) => step?.ask === 'password' && void unlock(step.backup, password)}
      />
      <PhraseDialog
        visible={step?.ask === 'words'}
        names={group?.names ?? []}
        error={step?.ask === 'words' ? step.error : undefined}
        confirmIcon={(ink) => <Connect color={ink} />}
        onSkip={() => step?.ask === 'words' && askWords(step.backup, step.secrets, step.index + 1)}
        onConfirm={takeWords}
      />
    </>
  );

  return { busy, said, dialogs, exportSettings: () => void exportSettings(), restore: () => void restore() };
}

/** nextLine says when the next copy comes: today, tomorrow or on its date. */
function nextLine(t: (key: TranslationKey, vars?: Record<string, string>) => string, lang: string, due: number): string {
  const at = new Date(due).toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit' });
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const days = Math.round((new Date(due).setHours(0, 0, 0, 0) - today.getTime()) / 86_400_000);
  if (days <= 0) return t('backup.nextToday', { at });
  if (days === 1) return t('backup.nextTomorrow', { at });
  return t('backup.nextOn', { day: new Date(due).toLocaleDateString(lang, { day: 'numeric', month: 'short' }), at });
}

/**
 * The settings card for automatic backups: the plan for the copies, where they
 * go, the password that locks the keys in them and in an export, and Import
 * and Export by hand.
 */
export function BackupCard({ hue, onRestored }: { hue: number; onRestored: (language: string | null) => void }) {
  const { t, lang } = useT();
  const { c, corners } = useAppearance();
  const backup = useSettingsBackup(onRestored);
  const [prefs, setPrefs] = useState<AutoPrefs | null>(null);
  const [days, setDays] = useState('');
  const [keep, setKeep] = useState('');
  const [sealed, setSealed] = useState(false);
  const [timeOpen, setTimeOpen] = useState(false);
  const [passwordOpen, setPasswordOpen] = useState(false);

  const fill = (p: AutoPrefs) => {
    setPrefs(p);
    setDays(String(p.days));
    setKeep(String(p.keep));
  };
  const change = async (patch: Partial<AutoPrefs>) => fill(await saveAuto(patch));

  useEffect(() => {
    void loadAuto().then(fill);
    void backupPassword().then((p) => setSealed(p !== ''));
  }, []);

  const chooseFolder = async (): Promise<string | null> => {
    const folder = await pickFolder();
    if (folder) await change({ folder: folder.uri, failed: null, failedAt: null });
    return folder?.uri ?? null;
  };

  const switchTo = async (on: boolean) => {
    if (on && !prefs?.folder && !(await chooseFolder())) return;
    await change({ on, since: on ? Date.now() : null, checked: null });
  };

  const typed = (text: string, set: (s: string) => void, key: 'days' | 'keep') => {
    const n = countOf(text);
    if (n === 'refused') return;
    set(text);
    // Saved without filling the fields again, which would undo what is being typed.
    if (n !== null) void saveAuto({ [key]: n }).then(setPrefs);
  };

  if (!prefs) return null;
  const due = nextRun(prefs);
  const when = prefs.made ? new Date(prefs.made).toLocaleString(lang, { dateStyle: 'short', timeStyle: 'short' }) : '';
  const state = [prefs.made ? t('backup.lastMade', { when }) : t('backup.noneYet'), due !== null ? nextLine(t, lang, due) : '']
    .filter(Boolean)
    .join(' · ');

  return (
    <NotchCard title={t('backup.autoTitle')} hue={hue} info={t('backup.autoHint')}>
      <GlimRow
        label={prefs.on ? t('backup.stateOn') : t('backup.stateOff')}
        sub={prefs.on ? state : undefined}
        control={<GlimToggle value={prefs.on} onChange={(on) => void switchTo(on)} hue={hue} label={t('backup.autoSwitch')} />}
      />
      {prefs.on && prefs.failed ? (
        <Text style={[styles.said, { color: c.statusFailText }]}>{t('backup.failed', { error: prefs.failed })}</Text>
      ) : null}
      {prefs.on ? (
        <>
          <GlimRow
            label={t('backup.every')}
            control={
              <NumberField
                value={days}
                onChange={(x) => typed(x, setDays, 'days')}
                fits={(x) => countOf(x) !== 'refused'}
                onBlur={() => setDays(String(prefs.days))}
                label={t('backup.every')}
                unit={prefs.days === 1 ? t('backup.day') : t('backup.days')}
              />
            }
          />
          <GlimRow
            label={t('backup.at')}
            info={t('backup.atHint')}
            control={
              <Pressable
                onPress={() => setTimeOpen(true)}
                accessibilityRole="button"
                accessibilityLabel={`${t('backup.at')} ${prefs.at}`}
                style={[styles.time, corners.control, { backgroundColor: c.field, boxShadow: c.fieldSink }]}
              >
                <Glyph name="schedules" color={c.textSub} size={16} />
                <Text style={[styles.timeText, NUM, { color: c.text }]}>{prefs.at}</Text>
              </Pressable>
            }
          />
          <GlimRow
            label={t('backup.keep')}
            info={t('backup.keepHint')}
            control={
              <NumberField
                value={keep}
                onChange={(x) => typed(x, setKeep, 'keep')}
                fits={(x) => countOf(x) !== 'refused'}
                onBlur={() => setKeep(String(prefs.keep))}
                label={t('backup.keep')}
              />
            }
          />
        </>
      ) : null}
      <RowList>
        <Row
          tile={<Tile glyph="folder" />}
          name={t('backup.folder')}
          sub={prefs.folder ? folderLabel(prefs.folder) : t('backup.folderNone')}
          onPress={() => void chooseFolder()}
        />
      </RowList>
      <View style={[styles.note, corners.control, { backgroundColor: sealed ? c.statusOkWash : c.statusWarnWash }]}>
        <Glyph name={sealed ? 'shieldOn' : 'unlock'} color={sealed ? c.statusOkText : c.statusWarnText} size={20} />
        <Text style={[styles.noteText, { color: c.text }]}>{sealed ? t('backup.sealed') : t('backup.open')}</Text>
        <InfoTip text={t('backup.passwordInfo')} />
        {sealed ? (
          <GlimButton
            tone="quiet"
            label={t('actions.remove')}
            ask={t('ask.remove')}
            icon={(ink) => <Glyph name="keyRevoke" color={ink} size={18} />}
            onPress={() => void setBackupPassword('').then(() => setSealed(false))}
            style={styles.noteButton}
          />
        ) : (
          <GlimButton
            tone="quiet"
            label={t('backup.setPassword')}
            icon={(ink) => <Glyph name="key" color={ink} size={18} />}
            onPress={() => setPasswordOpen(true)}
            style={styles.noteButton}
          />
        )}
      </View>
      {sealed ? (
        <GlimRow
          label={t('backup.withKeys')}
          info={t('backup.withKeysHint')}
          control={<GlimToggle value={prefs.keys} onChange={(keys) => void change({ keys })} hue={hue} />}
        />
      ) : null}
      <View style={styles.actions}>
        <GlimButton
          grow
          label={t('backup.import')}
          icon={(ink) => <Glyph name="import" color={ink} size={18} />}
          busy={backup.busy}
          onPress={backup.restore}
        />
        <GlimButton
          grow
          label={t('backup.export')}
          icon={(ink) => <Glyph name="export" color={ink} size={18} />}
          busy={backup.busy}
          onPress={backup.exportSettings}
        />
      </View>
      {backup.said ? <Text style={[styles.said, { color: c.textSub }]}>{backup.said}</Text> : null}
      {backup.dialogs}
      <TimeSheet
        visible={timeOpen}
        value={prefs.at}
        onClose={() => setTimeOpen(false)}
        onPick={(at) => {
          setTimeOpen(false);
          void change({ at });
        }}
      />
      <PasswordDialog
        visible={passwordOpen}
        title={t('backup.setPassword')}
        message={t('backup.passwordInfo')}
        twice
        confirmLabel={t('settings.save')}
        confirmIcon={(ink) => <Glyph name="key" color={ink} size={18} />}
        onCancel={() => setPasswordOpen(false)}
        onConfirm={(password) => {
          setPasswordOpen(false);
          if (password) void setBackupPassword(password).then(() => setSealed(true));
        }}
      />
    </NotchCard>
  );
}

const styles = StyleSheet.create({
  actions: { flexDirection: 'row', gap: 8, marginTop: 12 },
  said: { fontSize: TYPE.body, lineHeight: 20, marginTop: 10 },
  time: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 40, paddingHorizontal: 12, direction: 'ltr' },
  timeText: { fontSize: TYPE.body, fontWeight: '500' },
  note: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 44, paddingVertical: 8, paddingStart: 12, paddingEnd: 4, marginTop: 6 },
  noteText: { fontSize: TYPE.body, flexShrink: 1 },
  noteButton: { marginStart: 'auto' },
});

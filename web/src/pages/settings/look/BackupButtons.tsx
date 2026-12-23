import { useRef, useState } from 'react';
import { Button, ConfirmButton, FieldError, Modal, PasswordInput, TextInput } from '../../../components/ui';
import { IconClose, IconConfirm, IconDownload, IconUpload } from '../../../lib/icons';
import { useT, type TranslationKey } from '../../../lib/i18n';
import { ApiError, checkRestore, downloadBackup, uploadRestore, type RestoreKeys, type RestoreReport } from '../../../lib/api';
import { useToast } from '../../../lib/toast';
import { SettingRow } from '../controls';

/**
 * BackupButtons saves this box and puts a saved one back, as the last row of
 * the automatic backups card: one archive of the whole install, restored
 * wholesale at the next start. A restore that restarts the server reports
 * through `onShutdown`.
 */
export function BackupButtons({ onShutdown }: { onShutdown: () => void }) {
  const { t, lang } = useT();
  const { toast } = useToast();

  const fileInput = useRef<HTMLInputElement>(null);
  const [pendingFile, setPendingFile] = useState<File | null>(null);
  // How the chosen file is locked: with a password, or sealed with the app key
  // an older version had.
  const [pendingLock, setPendingLock] = useState<'sealed' | 'password' | null>(null);
  const [sourceKey, setSourceKey] = useState('');
  const [sourcePassword, setSourcePassword] = useState('');
  // What the chosen backup brings, said before the restore is confirmed. A
  // check that fails leaves it unknown; the restore itself names the problem.
  const [report, setReport] = useState<RestoreReport | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [restoreStatus, setRestoreStatus] = useState('');
  // The failure counter of the confirm button, so a repeated refusal shakes it again.
  const [restoreShake, setRestoreShake] = useState(0);
  // Upload pulses once a restore is staged.
  const [restored, setRestored] = useState(0);
  const [busy, setBusy] = useState(false);
  const [downloadShake, setDownloadShake] = useState(0);

  async function download() {
    setBusy(true);
    try {
      const { blob, name } = await downloadBackup();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = name;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      toast(t('settings.system.backupFailed', { error: String(e).replace(/^Error:\s*/, '') }), 'fail');
      setDownloadShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  async function choose(file: File) {
    const head = new TextDecoder().decode(await file.slice(0, Math.max(SEALED_MAGIC.length, LOCKED_MAGIC.length)).arrayBuffer());
    setPendingLock(head.startsWith(SEALED_MAGIC) ? 'sealed' : head.startsWith(LOCKED_MAGIC) ? 'password' : null);
    setSourceKey('');
    setSourcePassword('');
    setReport(null);
    setPendingFile(file);
    void check(file, {});
  }

  async function check(file: File, keys: RestoreKeys) {
    try {
      setReport(await checkRestore(file, keys));
    } catch {
      setReport(null);
    }
  }

  async function confirmRestore() {
    if (!pendingFile) return;
    setRestoring(true);
    try {
      const res = await uploadRestore(pendingFile, { appKey: sourceKey, backupPassword: sourcePassword });
      setRestoreStatus(res.status);
      setRestored((n) => n + 1);
      if (res.restarting) onShutdown();
      setPendingFile(null);
    } catch (e) {
      // The window stays open so the pressed button can shake.
      const refusal = e instanceof ApiError ? RESTORE_REFUSAL[e.code ?? ''] : undefined;
      const message = refusal
        ? t(refusal)
        : t('settings.system.restoreFailed', { error: String(e).replace(/^Error:\s*/, '') });
      toast(message, 'fail');
      setRestoreShake((n) => n + 1);
    } finally {
      setRestoring(false);
    }
  }

  return (
    <div className="flex flex-col gap-3">
      <input
        ref={fileInput}
        type="file"
        accept="application/zip,.zip,.sealed,.age"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          // Cleared so picking the same file again fires a change event.
          e.target.value = '';
          if (f) void choose(f);
        }}
      />

      {restoreStatus && (
        <span className="text-sm text-statusOk">{t('settings.system.restoreStaged', { status: restoreStatus })}</span>
      )}

      <div data-new="backup-everything" className="flex flex-wrap items-center justify-end gap-2">
        <Button
          kind="secondary"
          icon={<IconDownload width={16} height={16} />}
          shake={downloadShake}
          onClick={() => void download()}
          disabled={busy}
        >
          {t('settings.system.backupButton')}
        </Button>
        <Button
          kind="secondary"
          icon={<IconUpload width={16} height={16} />}
          onClick={() => fileInput.current?.click()}
          disabled={restoring}
          confirm={restored}
        >
          {t('settings.system.restoreButton')}
        </Button>
      </div>

      {pendingFile && (
        <Modal
          title={t('settings.system.restoreConfirmTitle')}
          closeOnBackdrop={false}
          onClose={() => (restoring ? undefined : setPendingFile(null))}
          footer={
            <>
              <span className="flex-1" />
              <Button
                kind="secondary"
                labelled
                icon={<IconClose />}
                title={t('settings.system.confirmCancel')}
                onClick={() => setPendingFile(null)}
                disabled={restoring}
              />
              <ConfirmButton
                verb="overwrite"
                label={restoring ? t('settings.system.restoring') : t('settings.system.confirmProceed')}
                icon={<IconConfirm />}
                tone="accent"
                shake={restoreShake}
                onConfirm={() => void confirmRestore()}
                disabled={restoring}
              />
            </>
          }
        >
          <p className="text-sm text-stone-text">{t('settings.system.restoreConfirmBody', { name: pendingFile.name })}</p>
          {report && (
            <p className={`mt-2 text-sm ${report.login === 'none' ? 'text-statusWarn' : 'text-stone-text'}`}>
              {t(LOGIN_OUTCOME[report.login])}
            </p>
          )}
          {report?.paired && <p className="mt-2 text-sm text-statusWarn">{t('settings.system.restorePairing')}</p>}
          {report?.withoutSecrets && (
            <p className="mt-2 text-sm text-stone-text">{t('settings.system.restoreWithoutSecrets')}</p>
          )}
          {report?.reEnter && report.reEnter.length > 0 && (
            <p className="mt-2 text-sm text-statusWarn">
              {t('settings.system.restoreReEnter', {
                list: new Intl.ListFormat(lang, { type: 'conjunction' }).format(
                  report.reEnter.map((g) => (SECRET_GROUP[g] ? t(SECRET_GROUP[g]) : g)),
                ),
              })}
            </p>
          )}
          {pendingLock === 'password' && (
            // Checked again once the password is in, so the confirmation can
            // say what the backup brings.
            <div className="mt-4" onBlur={() => void check(pendingFile, { backupPassword: sourcePassword })}>
              <SettingRow control="long" label={t('settings.system.backupPassword')} hint={t('settings.system.restorePasswordHint')}>
                <PasswordInput
                  autoComplete="off"
                  value={sourcePassword}
                  onChange={setSourcePassword}
                  showLabel={t('common.showPassword')}
                  hideLabel={t('common.hidePassword')}
                  autoFocus
                />
              </SettingRow>
            </div>
          )}
          {pendingLock === 'sealed' && (
            <div className="mt-4">
              <SettingRow control="long" label={t('settings.system.restoreKeyLabel')} hint={t('settings.system.restoreKeyHint')}>
                <TextInput
                  type="password"
                  dir="ltr"
                  autoComplete="off"
                  value={sourceKey}
                  onChange={(e) => setSourceKey(e.target.value)}
                  onBlur={() => void check(pendingFile, { appKey: sourceKey })}
                />
              </SettingRow>
            </div>
          )}
        </Modal>
      )}
    </div>
  );
}

/** The first line of a sealed backup (internal/backup's sealedMagic). */
const SEALED_MAGIC = 'KnightLoader sealed backup 1\n';

/** The first line of a backup locked with a password, age's own header
 *  (internal/backup's lockMagic). */
const LOCKED_MAGIC = 'age-encryption.org/v1\n';

/** The words for what a backup without its passwords leaves to enter again,
 *  by the names internal/settings and internal/backup give them. */
const SECRET_GROUP: Record<string, TranslationKey> = {
  accounts: 'settings.system.secretsAccounts',
  router: 'settings.system.secretsRouter',
  proxies: 'settings.system.secretsProxies',
  torrent: 'settings.system.secretsTorrent',
  feeds: 'settings.system.secretsFeeds',
  notifications: 'settings.system.secretsNotifications',
  programs: 'settings.system.secretsPrograms',
  archivePasswords: 'settings.system.secretsArchivePasswords',
};

/** What the confirmation says about the login, by RestoreReport.login. */
const LOGIN_OUTCOME: Record<
  RestoreReport['login'],
  'settings.system.restoreLoginRestored' | 'settings.system.restoreLoginKept' | 'settings.system.restoreLoginNone'
> = {
  restored: 'settings.system.restoreLoginRestored',
  kept: 'settings.system.restoreLoginKept',
  none: 'settings.system.restoreLoginNone',
};

/** The restore refusals that say what to do rather than what failed. A restore
 *  wants a fresh sign-in, which the password question answers on its own
 *  unless it is switched off or cancelled. */
const RESTORE_REFUSAL: Record<
  string,
  | 'settings.system.restoreKeyMissing'
  | 'settings.system.restoreKeyWrong'
  | 'settings.system.restoreKeyInvalid'
  | 'settings.system.restoreNewerSchema'
  | 'settings.system.restoreLocked'
  | 'settings.system.restorePasswordWrong'
  | 'signin.errors.signInAgain'
> = {
  'restore.appKeyMissing': 'settings.system.restoreKeyMissing',
  'restore.appKeyWrong': 'settings.system.restoreKeyWrong',
  'restore.appKeyInvalid': 'settings.system.restoreKeyInvalid',
  'restore.newerSchema': 'settings.system.restoreNewerSchema',
  'restore.backupLocked': 'settings.system.restoreLocked',
  'restore.backupPasswordWrong': 'settings.system.restorePasswordWrong',
  signInAgain: 'signin.errors.signInAgain',
};

import { useEffect, useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import * as Clipboard from 'expo-clipboard';
import { checkPhrase } from '../api/phraseWords';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { GlimButton } from './glim';
import { Cross, Paste } from './IconBadge';
import { Sheet } from './Sheet';
import { Text, TextInput } from './Text';

function useField() {
  const { c, corners } = useAppearance();
  return [styles.field, { backgroundColor: c.field, boxShadow: c.fieldSink, color: c.text, ...corners.control }];
}

/**
 * The password of a backup. On export it is typed twice and may stay empty,
 * which leaves the keys out of the file. The words live in this sheet alone
 * and go when it closes.
 */
export function PasswordDialog({
  visible,
  title,
  message,
  twice,
  error,
  confirmLabel,
  confirmIcon,
  onCancel,
  onConfirm,
}: {
  visible: boolean;
  title: string;
  message: string;
  twice?: boolean;
  error?: string;
  confirmLabel: string;
  confirmIcon: (ink: string) => ReactNode;
  onCancel: () => void;
  onConfirm: (password: string) => void;
}) {
  const { t } = useT();
  const { c } = useAppearance();
  const field = useField();
  const [password, setPassword] = useState('');
  const [again, setAgain] = useState('');
  const [mismatch, setMismatch] = useState(false);
  useEffect(() => {
    setPassword('');
    setAgain('');
    setMismatch(false);
  }, [visible]);
  const said = mismatch ? t('backup.passwordMismatch') : error;
  const confirm = () => {
    if (twice && password !== again) {
      setMismatch(true);
      return;
    }
    onConfirm(password);
  };
  return (
    <Sheet
      visible={visible}
      title={title}
      onClose={onCancel}
      foot={
        <View style={styles.actions}>
          <GlimButton tone="quiet" grow label={t('settings.cancel')} icon={(ink) => <Cross color={ink} />} onPress={onCancel} />
          <GlimButton grow label={confirmLabel} icon={confirmIcon} disabled={!twice && password === ''} onPress={confirm} />
        </View>
      }
    >
      <Text style={[styles.message, { color: c.textSub }]}>{message}</Text>
      <TextInput
        style={[field, styles.gap]}
        value={password}
        onChangeText={(next) => {
          setPassword(next);
          setMismatch(false);
        }}
        placeholder={t('backup.password')}
        placeholderTextColor={c.fieldPlaceholder}
        accessibilityLabel={t('backup.password')}
        secureTextEntry
        autoCapitalize="none"
        autoCorrect={false}
        autoComplete="off"
      />
      {twice && (
        <TextInput
          style={[field, styles.gap]}
          value={again}
          onChangeText={(next) => {
            setAgain(next);
            setMismatch(false);
          }}
          placeholder={t('backup.passwordRepeat')}
          placeholderTextColor={c.fieldPlaceholder}
          accessibilityLabel={t('backup.passwordRepeat')}
          secureTextEntry
          autoCapitalize="none"
          autoCorrect={false}
          autoComplete="off"
        />
      )}
      {said ? <Text style={[styles.error, { color: c.statusFailSolid }]}>{said}</Text> : null}
    </Sheet>
  );
}

/**
 * Asks for the twelve words of one group, for a backup that carries no keys.
 * Skipping leaves that group's instances out of the restore.
 */
export function PhraseDialog({
  visible,
  names,
  error,
  confirmIcon,
  onSkip,
  onConfirm,
}: {
  visible: boolean;
  names: string[];
  error?: string;
  confirmIcon: (ink: string) => ReactNode;
  onSkip: () => void;
  onConfirm: (words: string) => void;
}) {
  const { t } = useT();
  const { c } = useAppearance();
  const field = useField();
  const [words, setWords] = useState('');
  const group = names.join(', ');
  // The overview polls and hands over a fresh array each time, so the field
  // empties only when the dialog opens or asks for another group.
  useEffect(() => setWords(''), [visible, group]);
  const check = checkPhrase(words);
  return (
    <Sheet
      visible={visible}
      title={t('backup.phraseTitle')}
      onClose={onSkip}
      foot={
        <View style={styles.actions}>
          <GlimButton tone="quiet" grow label={t('backup.phraseSkip')} icon={(ink) => <Cross color={ink} />} onPress={onSkip} />
          <GlimButton
            grow
            label={t('relay.joinButton')}
            icon={confirmIcon}
            disabled={!check.complete}
            onPress={() => onConfirm(words)}
          />
        </View>
      }
    >
      <Text style={[styles.message, { color: c.textSub }]}>{t('backup.phraseAsk', { names: group })}</Text>
      <TextInput
        style={[field, styles.gap, styles.words]}
        value={words}
        onChangeText={setWords}
        placeholder={t('relay.phrasePlaceholder')}
        placeholderTextColor={c.fieldPlaceholder}
        accessibilityLabel={t('relay.phraseLabel')}
        multiline
        autoCapitalize="none"
        autoCorrect={false}
        autoComplete="off"
      />
      {error ? <Text style={[styles.error, { color: c.statusFailSolid }]}>{error}</Text> : null}
      <GlimButton
        tone="quiet"
        style={styles.gap}
        label={t('relay.pasteButton')}
        icon={(ink) => <Paste color={ink} />}
        onPress={async () => {
          const text = await Clipboard.getStringAsync();
          if (text.trim()) setWords(text.trim());
        }}
      />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  message: { fontSize: TYPE.body, lineHeight: 20, marginTop: 4 },
  field: { minHeight: 44, paddingHorizontal: 14, paddingVertical: 10, fontSize: TYPE.body },
  words: { minHeight: 88, textAlignVertical: 'top' },
  gap: { marginTop: 12 },
  error: { marginTop: 12, fontSize: TYPE.subline },
  actions: { flex: 1, flexDirection: 'row', gap: 8 },
});

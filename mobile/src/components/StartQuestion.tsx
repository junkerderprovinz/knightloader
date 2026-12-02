import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import type { StartAnswers, StartCounts } from '../api/startQuestion';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { TYPE } from '../theme/tokens';
import { GlimButton, NotchCard, WellSelector } from './glim';
import { Check, Cross, Play } from './IconBadge';
import { InfoTip } from './InfoTip';
import { NoArrival } from './Moving';
import { Text } from './Text';

type Answer = 'include' | 'exclude';

/**
 * The questions a start asks when some of its links are offline or already in
 * the list, the web's window in ConfirmDialog's form: one choice per question,
 * both on leaving the links where they are, and Cancel and Start below. The
 * back gesture and a press on the scrim cancel, which starts nothing.
 */
export function StartQuestion({ counts, onAnswer }: { counts: StartCounts; onAnswer: (answers: StartAnswers | null) => void }) {
  const { t } = useT();
  const { c, accent, accentContrast, corners } = useAppearance();
  const { motion } = useMotion();
  const [offline, setOffline] = useState<Answer>('exclude');
  const [dupes, setDupes] = useState<Answer>('exclude');
  const [remember, setRemember] = useState(false);
  const cancel = () => onAnswer(null);
  const options: { value: Answer; label: string }[] = [
    { value: 'include', label: t('downloads.startAsk.include') },
    { value: 'exclude', label: t('downloads.startAsk.exclude') },
  ];
  return (
    <Modal visible transparent animationType={motion === 'off' ? 'none' : 'fade'} onRequestClose={cancel}>
      <NoArrival>
        <Pressable style={[styles.scrim, { backgroundColor: c.scrim }]} onPress={cancel}>
          {/* Swallows the press so a tap on the card itself cancels nothing. */}
          <Pressable style={styles.window} onPress={() => {}} accessibilityViewIsModal>
            <NotchCard title={t('downloads.startAsk.title')} floating style={styles.flush}>
              {counts.offline > 0 && (
                <View style={styles.question}>
                  <Text style={[styles.message, { color: c.text }]}>
                    {t('downloads.startAsk.offline', { n: counts.offline })}
                  </Text>
                  <WellSelector options={options} value={offline} onPick={setOffline} />
                </View>
              )}
              {counts.dupes > 0 && (
                <View style={styles.question}>
                  <Text style={[styles.message, { color: c.text }]}>{t('downloads.startAsk.dupes', { n: counts.dupes })}</Text>
                  <WellSelector options={options} value={dupes} onPick={setDupes} />
                </View>
              )}
              {counts.others > 0 && (
                <Text style={[styles.message, styles.others, { color: c.textSub }]}>{t('downloads.startAsk.others')}</Text>
              )}
              <View style={styles.remember}>
                <Pressable
                  onPress={() => setRemember((on) => !on)}
                  accessibilityRole="checkbox"
                  accessibilityState={{ checked: remember }}
                  hitSlop={8}
                  style={styles.box}
                >
                  <View
                    style={[
                      styles.square,
                      corners.control,
                      remember ? { backgroundColor: accent, borderColor: accent } : { borderColor: c.textSub },
                    ]}
                  >
                    {remember && <Check color={accentContrast} size={14} />}
                  </View>
                  <Text style={[styles.rememberLabel, { color: c.textSub }]}>{t('downloads.startAsk.remember')}</Text>
                </Pressable>
                <InfoTip text={t('downloads.startAsk.rememberHint')} />
              </View>
              <View style={styles.actions}>
                <GlimButton tone="quiet" grow label={t('downloads.startAsk.cancel')} icon={(ink) => <Cross color={ink} />} onPress={cancel} />
                <GlimButton
                  grow
                  label={t('downloads.start')}
                  icon={(ink) => <Play color={ink} />}
                  onPress={() =>
                    onAnswer({
                      ...(counts.offline > 0 ? { offline } : {}),
                      ...(counts.dupes > 0 ? { dupes } : {}),
                      remember,
                    })
                  }
                />
              </View>
            </NotchCard>
          </Pressable>
        </Pressable>
      </NoArrival>
    </Modal>
  );
}

const styles = StyleSheet.create({
  // No backgroundColor here: it is `c.scrim`, applied at render time, so it
  // follows the theme.
  scrim: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
  window: { width: '100%', maxWidth: 420 },
  flush: { marginTop: 0 },
  question: { gap: 10, marginTop: 4, marginBottom: 12 },
  message: { fontSize: TYPE.body, lineHeight: 20 },
  others: { marginBottom: 4 },
  remember: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 8 },
  box: { flexDirection: 'row', alignItems: 'center', gap: 10, flexShrink: 1 },
  square: { width: 20, height: 20, borderWidth: 2, alignItems: 'center', justifyContent: 'center' },
  rememberLabel: { fontSize: TYPE.body, flexShrink: 1 },
  actions: { flexDirection: 'row', gap: 8, marginTop: 20 },
});

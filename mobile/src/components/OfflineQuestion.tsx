import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import type { OfflineAnswer } from '../api/startOffline';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { TYPE } from '../theme/tokens';
import { GlimButton, NotchCard } from './glim';
import { Check, Cross, Play } from './IconBadge';
import { InfoTip } from './InfoTip';
import { NoArrival } from './Moving';
import { Text } from './Text';

/**
 * The question a start asks when a check has found some of its links offline,
 * the web's window in ConfirmDialog's form. The answers stand one under the
 * other, since "Leave them in the link collector" does not share a phone's
 * width with two more buttons, and the safe one ends the column. The back
 * gesture and a press on the scrim cancel, which starts nothing.
 */
export function OfflineQuestion({
  offline,
  others,
  onAnswer,
}: {
  offline: number;
  others: number;
  onAnswer: (answer: OfflineAnswer | null) => void;
}) {
  const { t } = useT();
  const { c, accent, accentContrast, corners } = useAppearance();
  const { motion } = useMotion();
  const [remember, setRemember] = useState(false);
  const cancel = () => onAnswer(null);
  const body = t('downloads.offlineAsk.body', { n: offline });
  return (
    <Modal visible transparent animationType={motion === 'off' ? 'none' : 'fade'} onRequestClose={cancel}>
      <NoArrival>
        <Pressable style={[styles.scrim, { backgroundColor: c.scrim }]} onPress={cancel}>
          {/* Swallows the press so a tap on the card itself cancels nothing. */}
          <Pressable style={styles.window} onPress={() => {}} accessibilityViewIsModal>
            <NotchCard title={t('downloads.offlineAsk.title')} floating style={styles.flush}>
              <Text style={[styles.message, { color: c.textSub }]}>
                {others > 0 ? `${body} ${t('downloads.offlineAsk.others')}` : body}
              </Text>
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
                  <Text style={[styles.rememberLabel, { color: c.textSub }]}>{t('downloads.offlineAsk.remember')}</Text>
                </Pressable>
                <InfoTip text={t('downloads.offlineAsk.rememberHint')} />
              </View>
              <View style={styles.actions}>
                <GlimButton tone="quiet" label={t('downloads.offlineAsk.cancel')} icon={(ink) => <Cross color={ink} />} onPress={cancel} />
                <GlimButton
                  tone="quiet"
                  label={t('downloads.offlineAsk.include')}
                  icon={(ink) => <Play color={ink} />}
                  onPress={() => onAnswer({ offline: 'include', remember })}
                />
                <GlimButton
                  label={t('downloads.offlineAsk.exclude')}
                  icon={(ink) => <Check color={ink} />}
                  onPress={() => onAnswer({ offline: 'exclude', remember })}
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
  message: { fontSize: TYPE.body, lineHeight: 20, marginTop: 4 },
  remember: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 16 },
  box: { flexDirection: 'row', alignItems: 'center', gap: 10, flexShrink: 1 },
  square: { width: 20, height: 20, borderWidth: 2, alignItems: 'center', justifyContent: 'center' },
  rememberLabel: { fontSize: TYPE.body, flexShrink: 1 },
  actions: { gap: 8, marginTop: 20 },
});

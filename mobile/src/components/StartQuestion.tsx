import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import type { StartAnswers, StartCounts } from '../api/startQuestion';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { GlimButton, WellSelector } from './glim';
import { Check, Cross, Play } from './IconBadge';
import { InfoTip } from './InfoTip';
import { Sheet } from './Sheet';
import { Text } from './Text';

type Answer = 'include' | 'exclude';

/**
 * The questions a start asks when some of its links are offline or already in
 * the list, as a sheet: one choice per question, both on leaving the links
 * where they are, and Cancel and Start in the foot. The back gesture and a
 * press on the scrim cancel, which starts nothing.
 */
export function StartQuestion({ counts, onAnswer }: { counts: StartCounts; onAnswer: (answers: StartAnswers | null) => void }) {
  const { t } = useT();
  const { c, accent, accentContrast, corners } = useAppearance();
  const [offline, setOffline] = useState<Answer>('exclude');
  const [dupes, setDupes] = useState<Answer>('exclude');
  const [remember, setRemember] = useState(false);
  const cancel = () => onAnswer(null);
  const options: { value: Answer; label: string }[] = [
    { value: 'include', label: t('downloads.startAsk.include') },
    { value: 'exclude', label: t('downloads.startAsk.exclude') },
  ];
  return (
    <Sheet
      visible
      title={t('downloads.startAsk.title')}
      onClose={cancel}
      foot={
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
      }
    >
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
    </Sheet>
  );
}

const styles = StyleSheet.create({
  question: { gap: 10, marginTop: 4, marginBottom: 12 },
  message: { fontSize: TYPE.body, lineHeight: 20 },
  others: { marginBottom: 4 },
  remember: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 8 },
  box: { flexDirection: 'row', alignItems: 'center', gap: 10, flexShrink: 1 },
  square: { width: 20, height: 20, borderWidth: 2, alignItems: 'center', justifyContent: 'center' },
  rememberLabel: { fontSize: TYPE.body, flexShrink: 1 },
  actions: { flex: 1, flexDirection: 'row', gap: 8 },
});

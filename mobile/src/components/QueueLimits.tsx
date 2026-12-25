import { useEffect, useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { errorText } from '../api/client';
import { fetchLimits, setLimits, type QueueLimits as Limits } from '../api/listActions';
import type { ServerConnection } from '../api/types';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { FieldRows } from './FieldRows';
import { GlimButton } from './glim';
import IconBadge, { Cross, Save } from './IconBadge';
import { speedUnit } from '../api/speedUnit';
import { amountIn, bytesOf, countOf, fitsAmount, fitsCount, rateUnits, stepCount, unitFor, type RateUnit } from './limitForm';
import { NumberField } from './NumberField';
import { Sheet } from './Sheet';
import { Text } from './Text';

/**
 * QueueLimits is the web's quick settings for the two values people reach for
 * while downloads run: the speed limit and how many run at once. They are read
 * each time the window opens, so a change made on the web shows, and saved
 * together through the queue's own route, since the settings stay closed to a
 * phone. A sheet from the foot of the screen, with the way out first and Save
 * at the end of its foot.
 */
export function QueueLimits({
  conn,
  visible,
  onClose,
  onSaved,
}: {
  conn: ServerConnection;
  visible: boolean;
  onClose: () => void;
  /** After a save, so the speed graph can show the new limit. */
  onSaved: (limits: Limits) => void;
}) {
  const { t } = useT();
  const { c } = useAppearance();
  const [stored, setStored] = useState<Limits | null>(null);
  const units = rateUnits(speedUnit());
  const [unit, setUnit] = useState<RateUnit>(units[0]);
  const [speedText, setSpeedText] = useState('');
  const [countText, setCountText] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!visible) return;
    let alive = true;
    setStored(null);
    setError('');
    fetchLimits(conn).then(
      (l) => {
        if (!alive) return;
        const u = unitFor(l.speedLimit, speedUnit());
        setStored(l);
        setUnit(u);
        setSpeedText(amountIn(l.speedLimit, u));
        setCountText(String(l.maxConcurrent));
      },
      (e) => alive && setError(errorText(t, e)),
    );
    return () => {
      alive = false;
    };
  }, [visible, conn, t]);

  const speed = bytesOf(speedText, unit);
  const count = countOf(countText);

  // Switching the unit keeps the amount the field shows, the way a unit typed
  // after the digits does on the web, so "2" in KB/s becomes 2 MB/s.
  const pickUnit = (label: RateUnit['label']) => setUnit((shown) => units.find((u) => u.label === label) ?? shown);

  const step = (by: 1 | -1) => setCountText(String(stepCount(count ?? stored?.maxConcurrent ?? 1, by)));

  const save = async () => {
    if (speed === null || count === null) return;
    setBusy(true);
    setError('');
    try {
      const saved = await setLimits(conn, { speedLimit: speed, maxConcurrent: count });
      onSaved(saved);
      onClose();
    } catch (e) {
      setError(errorText(t, e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      visible={visible}
      title={t('quick.title')}
      onClose={onClose}
      foot={
        <>
          <GlimButton tone="quiet" label={t('settings.cancel')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
          <GlimButton
            label={t('settings.save')}
            icon={(ink) => <Save color={ink} />}
            busy={busy}
            disabled={stored === null || speed === null || count === null}
            onPress={save}
          />
        </>
      }
    >
      {stored === null && error === '' ? (
        <ActivityIndicator style={styles.loading} color={c.textMuted} />
      ) : stored !== null ? (
        <FieldRows
          fields={[
            {
              label: t('settings.globalSpeedLimit'),
              info: t('settings.speedHint'),
              field: (
                <NumberField
                  value={speedText}
                  onChange={setSpeedText}
                  fits={fitsAmount}
                  label={t('settings.globalSpeedLimit')}
                  unit={unit.label}
                  units={units.length > 1 ? units.map((u) => u.label) : undefined}
                  onUnit={pickUnit}
                  decimal
                />
              ),
            },
            {
              label: t('settings.maxConcurrent'),
              info: t('settings.maxConcurrentHint'),
              field: (
                <View style={styles.stepper}>
                  <IconBadge symbol="−" onPress={() => step(-1)} accessibilityLabel={`${t('settings.maxConcurrent')} −1`} />
                  <View style={styles.count}>
                    <NumberField value={countText} onChange={setCountText} fits={fitsCount} label={t('settings.maxConcurrent')} />
                  </View>
                  <IconBadge symbol="+" onPress={() => step(1)} accessibilityLabel={`${t('settings.maxConcurrent')} +1`} />
                </View>
              ),
            },
          ]}
        />
      ) : null}

      {error !== '' && (
        <Text style={[styles.error, { color: c.statusFailSolid }]} numberOfLines={3}>
          {error}
        </Text>
      )}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  loading: { marginVertical: 24 },
  stepper: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  count: { flex: 1 },
  error: { marginTop: 12, fontSize: TYPE.subline },
});

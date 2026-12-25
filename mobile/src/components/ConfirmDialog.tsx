import type { ReactNode } from 'react';
import { StyleSheet } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { GlimButton } from './glim';
import { Cross } from './IconBadge';
import { Sheet } from './Sheet';
import { Text } from './Text';

/**
 * GlimStone's ConfirmDialog, drawn on the phone as a sheet from the foot of the
 * screen: the title, the question, and the answers in its foot with the way out
 * first. It is for a question the app asks by itself, such as after an import
 * or a removed group; a button whose press removes something asks on its
 * second press instead.
 */
export function ConfirmDialog({
  visible,
  title,
  message,
  cancelLabel,
  confirmLabel,
  confirmIcon,
  other,
  confirmAsk,
  onCancel,
  onConfirm,
}: {
  visible: boolean;
  title: string;
  message: string;
  cancelLabel: string;
  confirmLabel: string;
  /** The glyph of the act being confirmed, which no fixed key can name. */
  confirmIcon: (ink: string) => ReactNode;
  /** The milder answer, between the way out and the one that goes ahead. */
  other?: { label: string; icon: (ink: string) => ReactNode; onPress: () => void };
  /** The question the confirm button asks once more, for an answer that cannot be undone. */
  confirmAsk?: string;
  onCancel: () => void;
  /** A promise keeps the asked button busy until it is settled. */
  onConfirm: () => unknown;
}) {
  const { c } = useAppearance();
  return (
    <Sheet
      visible={visible}
      title={title}
      onClose={onCancel}
      foot={
        <>
          <GlimButton tone="quiet" label={cancelLabel} icon={(ink) => <Cross color={ink} />} onPress={onCancel} />
          {other && <GlimButton tone="quiet" label={other.label} icon={other.icon} onPress={other.onPress} />}
          <GlimButton label={confirmLabel} ask={confirmAsk} icon={confirmIcon} onPress={onConfirm} />
        </>
      }
    >
      <Text style={[styles.message, { color: c.textSub }]}>{message}</Text>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  message: { fontSize: TYPE.body, lineHeight: 20 },
});

import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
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
 *
 * A question with a second answer stacks its buttons, since three labels do
 * not fit beside each other on a phone.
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
  onConfirm: () => void;
}) {
  const { c } = useAppearance();
  return (
    <Sheet
      visible={visible}
      title={title}
      onClose={onCancel}
      foot={
        <View style={[styles.actions, other && styles.stacked]}>
          <GlimButton tone="quiet" grow={!other} label={cancelLabel} icon={(ink) => <Cross color={ink} />} onPress={onCancel} />
          {other && <GlimButton tone="quiet" label={other.label} icon={other.icon} onPress={other.onPress} />}
          <GlimButton grow={!other} label={confirmLabel} ask={confirmAsk} icon={confirmIcon} onPress={onConfirm} />
        </View>
      }
    >
      <Text style={[styles.message, { color: c.textSub }]}>{message}</Text>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  message: { fontSize: TYPE.body, lineHeight: 20 },
  actions: { flex: 1, flexDirection: 'row', gap: 8 },
  stacked: { flexDirection: 'column' },
});

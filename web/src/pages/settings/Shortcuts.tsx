import { useEffect, useMemo, useState } from 'react';
import { Button, Card, ConfirmButton, EmptyState, Modal, SectionTitle } from '../../components/ui';
import { IconClose, IconPencil, IconRefresh } from '../../lib/icons';
import { useT, type TranslationKey } from '../../lib/i18n';
import { en } from '../../lib/locales/en';
import { allCommands } from '../../lib/commands/allCommands';
import { formatShortcut, keyToken } from '../../lib/commands/shortcuts';
import { effectiveShortcut, findConflict, useShortcutOverrides, type ShortcutOverrides } from '../../lib/commands/overrides';
import type { Command } from '../../lib/commands/types';
import { ListKeysCard } from './shortcuts/ListKeys';

/**
 * The Shortcuts tab lists every command with a default shortcut, grouped by
 * `Command.group`, with the binding in effect and a way to change or reset it.
 * It uses allCommands() rather than a surface filter, so a command from a
 * closed tab stays rebindable. Rebindings live in the uistate field that the
 * keyboard dispatcher also reads (lib/commands/overrides.ts).
 *
 * groupLabel treats `group` as a catalogue key when it is one and falls back to
 * the raw string, since some command files set a plain word.
 */
function groupLabel(t: (key: TranslationKey) => string, group: string): string {
  return group in en ? t(group as TranslationKey) : group;
}

/** Groups a flat command list by `.group`, preserving first-seen order. */
function groupCommands(commands: Command[]): [string, Command[]][] {
  const order: string[] = [];
  const byGroup = new Map<string, Command[]>();
  for (const c of commands) {
    if (!byGroup.has(c.group)) {
      byGroup.set(c.group, []);
      order.push(c.group);
    }
    byGroup.get(c.group)!.push(c);
  }
  return order.map((g) => [g, byGroup.get(g)!]);
}

export function Shortcuts() {
  const { t } = useT();
  const [overrides, setOverrides] = useShortcutOverrides();
  const [captureFor, setCaptureFor] = useState<Command | null>(null);
  const [confirmResetAll, setConfirmResetAll] = useState(false);

  // The command arrays are module-level constants.
  const commands = useMemo(() => allCommands().filter((c) => !!c.defaultShortcut), []);
  const groups = useMemo(() => groupCommands(commands), [commands]);
  const hasOverrides = Object.keys(overrides).length > 0;

  function saveOverride(id: string, combo: string) {
    setOverrides({ ...overrides, [id]: combo });
    setCaptureFor(null);
  }

  function resetOne(id: string) {
    if (!(id in overrides)) return;
    const next = { ...overrides };
    delete next[id];
    setOverrides(next);
  }

  function resetAll() {
    setOverrides({});
    setConfirmResetAll(false);
  }

  return (
    <div className="flex flex-col gap-10">
      {groups.length === 0 && (
        <EmptyState art="keyboard" title={t('settings.shortcuts.empty')} />
      )}

      {groups.map(([group, cmds], i) => (
        <div key={group} className="flex flex-col gap-3">
          {/* The title sits outside the divide-y flow, so no divider lands
              under the badge. */}
          <Card hue={i} padding="none" className="flex flex-col">
            <div className="p-5 pb-0">
              {/* The page has no card of its own for it, so the reset for every
                  group stands at the head of the first, with what the page is
                  for behind its (i). */}
              <SectionTitle
                right={
                  i === 0 && (
                    <Button
                      icon={<IconRefresh />}
                      kind="secondary"
                      className="shrink-0"
                      disabled={!hasOverrides}
                      hint={t('settings.shortcuts.subtitle')}
                      onClick={() => setConfirmResetAll(true)}
                    >
                      {t('settings.shortcuts.resetAll')}
                    </Button>
                  )
                }
              >
                {groupLabel(t, group)}
              </SectionTitle>
            </div>
            <div className="flex flex-col divide-y divide-stone-border/60">
              {cmds.map((cmd) => (
                <ShortcutRow
                  key={cmd.id}
                  cmd={cmd}
                  overrides={overrides}
                  onChange={() => setCaptureFor(cmd)}
                  onReset={() => resetOne(cmd.id)}
                  hue={i}
                />
              ))}
            </div>
          </Card>
        </div>
      ))}

      {/* Not a command group: these keys cannot be rebound. Its hue carries on
          from the last group. */}
      <ListKeysCard hue={groups.length} />

      {captureFor && (
        <CaptureModal
          cmd={captureFor}
          overrides={overrides}
          allCmds={commands}
          onSave={saveOverride}
          onCancel={() => setCaptureFor(null)}
        />
      )}

      {confirmResetAll && (
        <Modal
          title={t('settings.shortcuts.resetAllConfirmTitle')}
          onClose={() => setConfirmResetAll(false)}
          footer={
            <>
              <span className="flex-1" />
              <Button
                kind="secondary"
                labelled
                icon={<IconClose />}
                title={t('common.cancel')}
                onClick={() => setConfirmResetAll(false)}
              />
              <ConfirmButton
                question={t('settings.shortcuts.resetAllAsk')}
                label={t('settings.shortcuts.resetAllConfirm')}
                icon={<IconRefresh />}
                onConfirm={resetAll}
              />
            </>
          }
        >
          <p className="text-sm text-stone-text">{t('settings.shortcuts.resetAllConfirmBody')}</p>
        </Modal>
      )}
    </div>
  );
}

function ShortcutRow({
  cmd,
  overrides,
  onChange,
  onReset,
  hue,
}: {
  cmd: Command;
  overrides: ShortcutOverrides;
  onChange: () => void;
  onReset: () => void;
  /** The group's hue, shared by every Change button in it. */
  hue: number;
}) {
  const { t } = useT();
  const Icon = cmd.icon;
  const bound = effectiveShortcut(cmd, overrides);
  const isOverridden = cmd.id in overrides;

  return (
    // The command keeps its whole name: where the row is too narrow for both,
    // the keys and the buttons move under it and keep the row's end.
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-4 py-2.5">
      <span className="flex min-w-[min(100%,11rem)] flex-1 items-center gap-3">
        {Icon && <Icon className="h-4 w-4 shrink-0 text-stone-textMuted" />}
        <span className="min-w-0 text-sm text-stone-text">{t(cmd.labelKey)}</span>
      </span>
      <span className="ms-auto flex items-center gap-3">
        <kbd className="glim-num shrink-0 rounded-[var(--radius-control)] bg-stone-surface2 px-2 py-1 text-meta font-medium text-stone-textSub">
          {bound ? formatShortcut(bound, t) : ''}
        </kbd>
        {/* Reset, then Change, which moves the row on. JSX order, so the pair
            mirrors in right-to-left languages. */}
        {isOverridden && (
          <Button kind="secondary" icon={<IconRefresh />} className="shrink-0 px-2.5 py-1 text-xs" onClick={onReset}>
            {t('settings.shortcuts.reset')}
          </Button>
        )}
        <Button kind="secondary" icon={<IconPencil />} className="shrink-0 px-2.5 py-1 text-xs" onClick={onChange}>
          {t('settings.shortcuts.change')}
        </Button>
      </span>
    </div>
  );
}

// A combo is incomplete while only modifiers are held. Kept here rather than
// in lib/commands/shortcuts.ts because this is the one place that builds a
// combo from a live keydown, in the shape parseShortcut reads.
const MODIFIER_ONLY_KEYS = new Set(['Control', 'Meta', 'Alt', 'Shift']);

function comboFromKeydown(e: KeyboardEvent): string | null {
  if (MODIFIER_ONLY_KEYS.has(e.key)) return null;
  const parts: string[] = [];
  if (e.ctrlKey || e.metaKey) parts.push('mod');
  if (e.altKey) parts.push('alt');
  if (e.shiftKey) parts.push('shift');
  parts.push(keyToken(e.key));
  return parts.join('+');
}

/**
 * CaptureModal records the next key combination for a command. Escape cancels
 * instead of being recorded, since it closes dialogs everywhere else. The
 * listener runs in the capture phase on window and stops propagation, so
 * nothing else sees the keystroke while the dialog is open.
 */
function CaptureModal({
  cmd,
  overrides,
  allCmds,
  onSave,
  onCancel,
}: {
  cmd: Command;
  overrides: ShortcutOverrides;
  allCmds: Command[];
  onSave: (id: string, combo: string) => void;
  onCancel: () => void;
}) {
  const { t } = useT();
  const [error, setError] = useState('');

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      e.preventDefault();
      e.stopPropagation();
      if (e.key === 'Escape') {
        onCancel();
        return;
      }
      const combo = comboFromKeydown(e);
      if (!combo) return; // only modifiers held so far - keep listening
      const conflict = findConflict(allCmds, overrides, combo, cmd.id);
      if (conflict) {
        setError(t('settings.shortcuts.conflict', { combo: formatShortcut(combo, t), command: t(conflict.labelKey) }));
        return;
      }
      onSave(cmd.id, combo);
    }
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [cmd, overrides, allCmds, onSave, onCancel, t]);

  return (
    <Modal
      title={t('settings.shortcuts.captureTitle', { name: t(cmd.labelKey) })}
      onClose={onCancel}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onCancel} />
        </>
      }
    >
      <p className="text-sm text-stone-textSub">{t('settings.shortcuts.captureHint')}</p>
      {error && <p className="text-sm text-statusFail">{error}</p>}
    </Modal>
  );
}

// The Downloads page's page-level actions as commands. Each run() calls the
// same function the page's own buttons call, or what the page publishes
// through pageContext.ts; nothing here reimplements an action. Stopping and
// starting the queue live in commands/queue.ts, on every surface.
import { type Task, pauseTasks, resumeTasks, restartTasks, moveTasks, queueMove } from '../api';
import { message } from '../intake';
import { taskRefusal } from '../taskRefusal';
import { MOVE_STATES, RENAME_SHORTCUT } from '../../components/ListToolbar';
import {
  IconFirst,
  IconLatest,
  IconMoveDown,
  IconMoveUp,
  IconPause,
  IconPencil,
  IconPlay,
  IconRetry,
  IconSearch,
  IconSelectAll,
  IconTrash,
} from '../icons';
import type { Command, CommandContext } from './types';

/**
 * singlePackage is the one package the selection belongs to, or null when it
 * is empty or spans several. A one-place move has to say which package goes
 * first, so up and down act on a single package; top and bottom send the ids.
 */
function singlePackage(ctx: CommandContext): string | null {
  const chosen = ctx.tasks.filter((x) => ctx.selection.includes(x.id));
  if (chosen.length === 0) return null;
  const names = new Set(chosen.map((x) => x.package ?? ''));
  return names.size === 1 ? [...names][0]! : null;
}

/**
 * canMoveSelection reports whether the server would move any of the
 * selection. MOVE_STATES mirrors movable() in internal/app/app_queue.go
 * (checked by check-queue-reach.mjs). The move route answers 204 even when
 * nothing moved, so the command has to know beforehand.
 */
function canMoveSelection(ctx: CommandContext): boolean {
  return ctx.tasks.some((x) => ctx.selection.includes(x.id) && MOVE_STATES.includes(x.status));
}

/**
 * movablePackage is singlePackage while that package still has a movable
 * row. It asks about the package, not the selected rows, because
 * queueMove({ package }) moves the whole package.
 */
function movablePackage(ctx: CommandContext): string | null {
  const name = singlePackage(ctx);
  if (name === null) return null;
  return ctx.tasks.some((x) => (x.package ?? '') === name && MOVE_STATES.includes(x.status)) ? name : null;
}

const pausable = (x: Task) => x.status === 'running' || x.status === 'queued';

/** reported runs a bulk request and says so in a toast when it is refused. */
async function reported(ctx: CommandContext, send: () => Promise<unknown>): Promise<void> {
  try {
    await send();
  } catch (e) {
    ctx.toast(taskRefusal(e, ctx.t) ?? ctx.t('list.failed', { error: message(e) }), 'fail');
  }
}

// Clean-up always runs on this instance, so it is not offered over a peer's list.
const cleansFinished = (ctx: CommandContext) => ctx.instance === '' && !!ctx.cleanup.classes?.includes('finished');

// The move shortcuts are the ones desktop download managers use (Alt+Home,
// Alt+Up, Alt+Down, Alt+End), and mod+F is "Find".
export const downloadsCommands: Command[] = [
  {
    id: 'downloads.pauseAll',
    labelKey: 'downloads.pauseAll',
    icon: IconPause,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'mod+shift+p',
    enabled: (ctx) => ctx.tasks.some(pausable),
    visible: (ctx) => ctx.tasks.some(pausable),
    // Waiting links are paused too, or the slots the running ones free would
    // start them.
    run: (ctx) =>
      reported(ctx, () =>
        pauseTasks(
          ctx.tasks.filter(pausable).map((x) => x.id),
          ctx.base,
        ),
      ),
  },
  {
    id: 'downloads.resumeAll',
    labelKey: 'downloads.resumeAll',
    icon: IconPlay,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'mod+shift+r',
    enabled: (ctx) => ctx.tasks.some((x) => x.status === 'paused'),
    visible: (ctx) => ctx.tasks.some((x) => x.status === 'paused'),
    run: (ctx) =>
      reported(ctx, () =>
        resumeTasks(
          ctx.tasks.filter((x) => x.status === 'paused').map((x) => x.id),
          ctx.base,
        ),
      ),
  },
  {
    id: 'downloads.retryFailed',
    labelKey: 'downloads.retryFailed',
    icon: IconRetry,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'mod+shift+z',
    enabled: (ctx) => ctx.tasks.some((x) => x.status === 'error'),
    visible: (ctx) => ctx.tasks.some((x) => x.status === 'error'),
    // An empty id list retries every failed link.
    run: (ctx) => void restartTasks([], ctx.base),
  },
  {
    id: 'downloads.selectAll',
    labelKey: 'select.all',
    icon: IconSelectAll,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'mod+a',
    enabled: (ctx) => ctx.visible.length > 0,
    visible: (ctx) => ctx.visible.length > 0,
    // Every row on screen, like the toolbar's "Select all", not the whole list.
    run: (ctx) => ctx.setSelection(new Set(ctx.visible)),
  },
  {
    id: 'downloads.removeSelected',
    labelKey: 'task.remove',
    icon: IconTrash,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    enabled: (ctx) => ctx.selection.length > 0,
    visible: (ctx) => ctx.selection.length > 0,
    // Keeps the files, like the toolbar's Remove. No shortcut: useRemoval
    // already binds Del to the same call.
    run: (ctx) => ctx.removeSelected(ctx.selection),
  },
  {
    id: 'downloads.rename',
    labelKey: 'rename.menu',
    icon: IconPencil,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: RENAME_SHORTCUT,
    enabled: (ctx) => ctx.selection.length > 0,
    visible: (ctx) => ctx.selection.length > 0,
    // The same window as the list menu's entry, for the focused row.
    run: (ctx) => ctx.rename(ctx.selection),
  },
  {
    id: 'downloads.clearFinished',
    labelKey: 'cleanup.finished',
    icon: IconTrash,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'mod+shift+f',
    enabled: cleansFinished,
    // Left out rather than greyed when there is nothing to find, as in the
    // toolbar's menu.
    visible: (ctx) => cleansFinished(ctx) && ctx.tasks.some((x) => x.status === 'done'),
    // Opens the same count preview and confirmation as the "Clean up" menu.
    run: (ctx) => ctx.cleanup.preview('finished'),
  },
  {
    // The id stays as it is, since stored shortcut overrides are keyed by it.
    id: 'downloads.toggleSearch',
    // The search's own name, not the empty field's placeholder
    // (check-placeholder-as-label.mjs).
    labelKey: 'search.toggle',
    icon: IconSearch,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'mod+f',
    enabled: () => true,
    visible: () => true,
    run: (ctx) => ctx.openSearch(),
  },
  {
    id: 'downloads.moveTop',
    labelKey: 'task.moveTop',
    icon: IconFirst,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'alt+home',
    // Left out, not greyed, for a selection the server would not move, the
    // same gate the queue menu in ListToolbar.tsx uses.
    enabled: (ctx) => canMoveSelection(ctx),
    visible: (ctx) => canMoveSelection(ctx),
    run: (ctx) => void moveTasks(ctx.selection, 'top', ctx.base),
  },
  {
    id: 'downloads.moveUp',
    labelKey: 'task.moveUp',
    icon: IconMoveUp,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'alt+up',
    enabled: (ctx) => movablePackage(ctx) !== null,
    visible: (ctx) => movablePackage(ctx) !== null,
    run: (ctx) => void queueMove({ package: movablePackage(ctx)! }, 'up', ctx.base),
  },
  {
    id: 'downloads.moveDown',
    labelKey: 'task.moveDown',
    icon: IconMoveDown,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'alt+down',
    enabled: (ctx) => movablePackage(ctx) !== null,
    visible: (ctx) => movablePackage(ctx) !== null,
    run: (ctx) => void queueMove({ package: movablePackage(ctx)! }, 'down', ctx.base),
  },
  {
    id: 'downloads.moveBottom',
    labelKey: 'task.moveBottom',
    icon: IconLatest,
    group: 'commands.group.downloads',
    surfaces: ['downloads'],
    defaultShortcut: 'alt+end',
    enabled: (ctx) => canMoveSelection(ctx),
    visible: (ctx) => canMoveSelection(ctx),
    run: (ctx) => void moveTasks(ctx.selection, 'bottom', ctx.base),
  },
];

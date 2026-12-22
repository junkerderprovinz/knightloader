// The collector's file intake for .torrent, link-container (.txt/.dlc/.ccf/
// .rsdf) and .nzb files, reached through AddLinksForm's picker button and
// paste box. A file is tried as a torrent first, which the server sniffs by
// content, and falls back to the container endpoint. The picker's `accept` is
// a convenience, not a gate.
import { forwardRef, useImperativeHandle, useRef, useState } from 'react';
import { parseTorrentUpload, stageTorrent, uploadContainer, type Task, type TorrentTree } from '../lib/api';
import { fmtBytes } from '../lib/format';
import { rejectionReason } from '../lib/rejectionReason';
import { containerRefusal, message } from '../lib/intake';
import { useT } from '../lib/i18n';
import { Button, Toggle } from './ui';
import { Tip } from './columns';
import { IconAdd, IconClearSelection, IconClose, IconSelectAll } from '../lib/icons';

/** What the form's owner reaches through the ref, for AddLinksForm's picker
 *  button and paste box drops. */
export interface FileDropHandle {
  openPicker: () => void;
  handleFiles: (files: File[]) => void;
}

const FILE_ACCEPT = '.torrent,.txt,.dlc,.ccf,.rsdf,.nzb';

// Mirror container.MaxBytes in internal/container and usenet.MaxNZBBytes in
// internal/usenet.
const MAX_CONTAINER_BYTES = 8 << 20;
const MAX_NZB_BYTES = 64 << 20;

const isNZB = (name: string) => name.toLowerCase().endsWith('.nzb');

// Structured, so the sentence follows a language change after the upload.
type Outcome =
  | { file: string; kind: 'container-staged'; links: number; created: number; pkg: string }
  | { file: string; kind: 'nzb-sent'; service: string; own: boolean }
  | { file: string; kind: 'torrent-staged'; task: Task }
  | { file: string; kind: 'torrent-held'; task: Task }
  | { file: string; kind: 'torrent-duplicate' }
  | { file: string; kind: 'failed'; reason: string };

function Result({ o }: { o: Outcome }) {
  const { t } = useT();

  if (o.kind === 'failed') {
    return <p className="text-xs text-statusFail">{t('container.failed', { file: o.file, reason: o.reason })}</p>;
  }
  if (o.kind === 'nzb-sent') {
    return (
      <p className="text-xs text-stone-textSub">
        {o.own ? t('container.usenetOwn', { file: o.file }) : t('container.usenet', { file: o.file, service: o.service })}
      </p>
    );
  }
  if (o.kind === 'torrent-duplicate') {
    return <p className="text-xs text-stone-textSub">{t('torrent.duplicate', { file: o.file })}</p>;
  }
  if (o.kind === 'torrent-held') {
    const reason = rejectionReason(t, o.task.skipCode, o.task.skipParams, o.task.skipReason);
    return <p className="text-xs text-statusWarn">{t('torrent.held', { file: o.file, reason })}</p>;
  }
  if (o.kind === 'torrent-staged') {
    return (
      <p className="text-xs text-statusOk">
        {o.task.package ? t('torrent.stagedIn', { file: o.file, pkg: o.task.package }) : t('torrent.staged', { file: o.file })}
      </p>
    );
  }
  // Every link was already in the list.
  if (o.created === 0) {
    return <p className="text-xs text-stone-textSub">{t('container.allKnown', { file: o.file, n: o.links })}</p>;
  }
  const known = o.links - o.created;
  return (
    <p className="text-xs text-statusOk">
      {o.pkg ? t('container.stagedIn', { n: o.created, file: o.file, pkg: o.pkg }) : t('container.staged', { n: o.created, file: o.file })}
      {known > 0 && ` ${t('container.alsoKnown', { n: known })}`}
    </p>
  );
}

// Pending is a multi-file torrent awaiting file selection before staging;
// selected is indexed like tree.files.
interface Pending {
  file: string;
  tree: TorrentTree;
  selected: boolean[];
}

// TorrentFileRow is one line of the tree. The whole row answers a click: a
// <label> hands it to the switch inside, as in CollectorFacets.tsx's FacetRow.
function TorrentFileRow({
  path,
  size,
  checked,
  hue,
  onToggle,
}: {
  path: string;
  size: number;
  checked: boolean;
  hue: number;
  onToggle: () => void;
}) {
  return (
    <label className="flex w-full cursor-pointer items-center gap-2 px-2.5 py-1.5 text-xs text-stone-textSub transition-colors hover:bg-hover">
      <Tip dir="ltr" tip={path} className="min-w-0 flex-1 truncate text-start">
        {path}
      </Tip>
      <span className="glim-num shrink-0 text-stone-textMuted">{fmtBytes(size)}</span>
      <Toggle hideLabel label={path} checked={checked} onChange={onToggle} hue={hue} />
    </label>
  );
}

function TorrentTreeCard({
  pending,
  onChange,
  onCancel,
  onConfirm,
  busy,
}: {
  pending: Pending;
  onChange: (selected: boolean[]) => void;
  onCancel: () => void;
  onConfirm: () => void;
  busy: boolean;
}) {
  const { t } = useT();
  const selectedCount = pending.selected.filter(Boolean).length;
  const selectedSize = pending.tree.files.reduce((sum, f, i) => (pending.selected[i] ? sum + f.size : sum), 0);

  function setAll(v: boolean) {
    onChange(pending.tree.files.map(() => v));
  }
  function toggle(i: number) {
    const next = [...pending.selected];
    next[i] = !next[i];
    onChange(next);
  }

  return (
    // A well, since this renders inside AddLinksForm's card.
    <div className="glim-well flex flex-col gap-3 p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <Tip tip={pending.tree.name} className="block truncate text-sm font-medium text-stone-text">
            {pending.tree.name}
          </Tip>
          <p className="text-xs text-stone-textSub">
            {t('torrent.tree.summary', { n: selectedCount, total: pending.tree.files.length, size: fmtBytes(selectedSize) })}
          </p>
        </div>
        {pending.tree.private && (
          <span className="shrink-0 rounded-[var(--radius-pill)] bg-stone-surface3 px-2 py-0.5 text-meta text-stone-textSub">
            {t('torrent.tree.private')}
          </span>
        )}
      </div>

      <div className="flex items-center gap-2">
        <Button kind="secondary" icon={<IconSelectAll />} onClick={() => setAll(true)}>
          {t('torrent.tree.selectAll')}
        </Button>
        <Button kind="secondary" icon={<IconClearSelection />} onClick={() => setAll(false)}>
          {t('torrent.tree.selectNone')}
        </Button>
      </div>

      {/* Hairlines rather than a fill, which would vanish on the surface2 well. */}
      <div className="max-h-64 divide-y divide-stone-border/60 overflow-y-auto rounded-[var(--radius-control)]">
        {pending.tree.files.map((f, i) => (
          <TorrentFileRow
            key={f.path}
            path={f.path}
            size={f.size}
            checked={pending.selected[i]}
            hue={i}
            onToggle={() => toggle(i)}
          />
        ))}
      </div>

      <div className="flex justify-end gap-2">
        <Button kind="secondary" icon={<IconClose />} onClick={onCancel} disabled={busy}>
          {t('torrent.tree.cancel')}
        </Button>
        <Button kind="secondary" icon={<IconAdd />} onClick={onConfirm} disabled={busy || selectedCount === 0}>
          {busy ? t('torrent.staging') : t('torrent.tree.add')}
        </Button>
      </div>
    </div>
  );
}

/**
 * FileDrop handles files handed over through its ref and renders only the
 * torrent review card and a batch's outcome lines.
 */
export const FileDrop = forwardRef<FileDropHandle, { pkg?: string }>(function FileDrop({ pkg = '' }, ref) {
  const { t } = useT();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [results, setResults] = useState<Outcome[]>([]);
  const [pending, setPending] = useState<Pending | null>(null);

  useImperativeHandle(ref, () => ({
    // Same guard as sendFiles, so the picker does not open when its files
    // would be refused.
    openPicker: () => {
      if (!busy && !pending) input.current?.click();
    },
    handleFiles: (files: File[]) => void sendFiles(files),
  }));

  async function commitTorrent(file: string, tree: TorrentTree, selected: boolean[]): Promise<Outcome> {
    try {
      // The tree arrives with the file rules' choice ticked, and undefined lets
      // the server make that choice again. Anything changed by hand is sent as
      // it is, a return to every file included, or the rules would win.
      const untouched = selected.every((v, i) => v === tree.files[i].selected);
      const selectedPaths = untouched ? undefined : tree.files.filter((_, i) => selected[i]).map((f) => f.path);
      const task = await stageTorrent(tree.uri, pkg, selectedPaths);
      if (!task) return { file, kind: 'torrent-duplicate' };
      // Held back by a filter rule or a banned tracker: in the list, but not in
      // the collector.
      if (task.skipped) return { file, kind: 'torrent-held', task };
      return { file, kind: 'torrent-staged', task };
    } catch (e) {
      return { file, kind: 'failed', reason: message(e) };
    }
  }

  async function confirmPending() {
    if (!pending) return;
    setBusy(true);
    const out = await commitTorrent(pending.file, pending.tree, pending.selected);
    setResults((r) => [...r, out]);
    setBusy(false);
    setPending(null);
  }

  // sendOne tries a file as a torrent, then as a container. It returns
  // 'pending' after opening the review for a multi-file torrent.
  async function sendOne(f: File): Promise<Outcome | 'pending'> {
    // An .nzb is never a torrent, and a large one is not worth uploading twice.
    if (!isNZB(f.name)) {
      try {
        const tree = await parseTorrentUpload(f);
        if (tree.files.length <= 1) {
          return await commitTorrent(f.name, tree, tree.files.map(() => true));
        }
        setPending({ file: f.name, tree, selected: tree.files.map((x) => x.selected) });
        return 'pending';
      } catch {
        // Not a torrent; try it as a container.
      }
    }
    if (isNZB(f.name) && f.size > MAX_NZB_BYTES) {
      return { file: f.name, kind: 'failed', reason: t('container.nzbTooBig', { max: fmtBytes(MAX_NZB_BYTES) }) };
    }
    if (!isNZB(f.name) && f.size > MAX_CONTAINER_BYTES) {
      return { file: f.name, kind: 'failed', reason: t('container.tooBig', { max: fmtBytes(MAX_CONTAINER_BYTES) }) };
    }
    try {
      const r = await uploadContainer(f, pkg);
      if (r.handedTo === 'usenet') {
        return { file: f.name, kind: 'nzb-sent', service: r.service, own: !!r.own };
      }
      // Read from the created tasks, since a Packagizer rule may have renamed it.
      const landed = new Set(r.created.map((c) => c.package).filter(Boolean));
      return {
        file: f.name,
        kind: 'container-staged',
        links: r.links,
        created: r.created.length,
        pkg: landed.size === 1 ? [...landed][0] : '',
      };
    } catch (e) {
      return { file: f.name, kind: 'failed', reason: containerRefusal(t, e) };
    }
  }

  async function sendFiles(files: File[]) {
    // Refused rather than queued, since the results report one batch.
    if (!files.length || busy || pending) return;
    setBusy(true);
    setResults([]);
    const out: Outcome[] = [];
    let stopped = false;
    for (const f of files) {
      if (stopped) {
        // A review is open, so the remaining files are reported as refused.
        out.push({ file: f.name, kind: 'failed', reason: t('torrent.onlyOne') });
        setResults([...out]);
        continue;
      }
      const r = await sendOne(f);
      if (r === 'pending') {
        stopped = true;
        continue;
      }
      out.push(r);
      setResults([...out]);
    }
    setBusy(false);
  }

  return (
    <div className="flex flex-col gap-1.5">
      <input
        ref={input}
        type="file"
        hidden
        multiple
        accept={FILE_ACCEPT}
        onChange={(e) => {
          void sendFiles([...(e.target.files ?? [])]);
          // Cleared so picking the same file again fires a change event.
          e.target.value = '';
        }}
      />

      {busy && <p className="px-1 text-xs text-stone-textMuted">{t('container.uploading')}</p>}

      {pending && (
        <TorrentTreeCard
          pending={pending}
          onChange={(selected) => setPending({ ...pending, selected })}
          onCancel={() => setPending(null)}
          onConfirm={() => void confirmPending()}
          busy={busy}
        />
      )}

      {results.map((o, i) => (
        <Result key={`${o.file}|${i}`} o={o} />
      ))}
    </div>
  );
});

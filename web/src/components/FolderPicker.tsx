// The folder chooser shared by every path field. A download folder may be a
// template such as "/downloads/<date>/<hoster>", and browsing may only
// replace the real directory before the first placeholder. The server splits
// the path into `path` and `tail`; this file puts them back together without
// ever dropping the tail.
import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Selector } from '@glimstone/react/Selector';
import { ApiError, json } from '../lib/api';
import { useT, type TranslationKey } from '../lib/i18n';
import { IconAdd, IconBack, IconCheck, IconClose, IconFolder, IconFolderAdd } from '../lib/icons';
import { SearchBox } from './SearchBox';
import { Button, FieldError, InfoBubble, Modal, TextInput, Toggle } from './ui';

interface FolderEntry {
  name: string;
  path: string;
  /** Where a link that leads nowhere points, set only for such a link. */
  target?: string;
  /** The folders inside, the hidden ones apart. */
  folders: number;
  hidden?: number;
  /** Set when counting stopped before the end. */
  more?: boolean;
  /** Set when the folder could not be read, which leaves it uncounted. */
  unread?: boolean;
}

/**
 * Listing is GET /api/folders' answer. For a folder that does not exist yet,
 * `listed` is the deepest existing parent, the one `entries` describes, and
 * `link` is set when a link on the way leads to a folder the server cannot
 * see, such as an Unraid share on exclusive access.
 */
interface Listing {
  path: string;
  tail: string;
  exists: boolean;
  link?: { path: string; target: string; missing: string };
  listed: string;
  parent: string;
  roots: string[];
  entries: FolderEntry[];
  truncated: boolean;
}

/** A refusal is an ApiError whose code names the reason, as for makeFolder. */
async function fetchFolders(path: string): Promise<Listing> {
  return json<Listing>(await fetch(`/api/folders?path=${encodeURIComponent(path)}`));
}

/**
 * makeFolder creates an empty folder inside `parent` on the server and returns
 * its path. A refusal is an ApiError whose code names the reason.
 */
async function makeFolder(parent: string, name: string): Promise<string> {
  const r = await fetch('/api/folders', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ parent, name }),
  });
  // A proxy in front of the server can answer with a page of its own.
  const body = (await r.json().catch(() => ({}))) as { path?: string; error?: string; code?: string };
  if (!r.ok || !body.path) throw new ApiError(body.error || String(r.status), body.code, undefined, r.status);
  return body.path;
}

/**
 * The refusals of a listing or a new folder that a person can act on. The
 * rest show the server's sentence.
 */
const REFUSALS: Partial<Record<string, TranslationKey>> = {
  relative: 'folders.error.relative',
  unreachable: 'folders.error.unreachable',
  unreadable: 'folders.error.unreadable',
  roots: 'folders.error.roots',
  exists: 'folders.error.exists',
  denied: 'folders.error.denied',
  outside: 'folders.error.outside',
  missing: 'folders.error.missing',
  separator: 'folders.error.separator',
  dots: 'folders.error.dots',
  character: 'folders.error.character',
  trailing: 'folders.error.trailing',
  reserved: 'folders.error.reserved',
  tooLong: 'folders.error.tooLong',
};

/** refusalText words a refusal by its code, or in the server's sentence. */
function refusalText(t: (key: TranslationKey, vars?: Record<string, string>) => string, e: unknown, name = ''): string {
  const key = e instanceof ApiError && e.code ? REFUSALS[e.code] : undefined;
  if (key) return t(key, { name });
  return e instanceof Error ? e.message : String(e);
}

const TRAILING_SEP = /[\\/]+$/;

/**
 * joinTail appends the template tail to a chosen folder. The tail brings its
 * own leading separator, and a path that already contains placeholders is
 * taken as it stands.
 */
export function joinTail(path: string, tail: string): string {
  if (!tail || path.includes('<')) return path;
  return path.replace(TRAILING_SEP, '') + tail;
}

const sameFolder = (a: string, b: string) => a.replace(TRAILING_SEP, '') === b.replace(TRAILING_SEP, '');

/**
 * under reports whether a path sits at or below a root. A prefix match alone
 * would put "/mnt/archive" under "/mnt/a", so the next character must be a
 * separator of either kind.
 */
function under(root: string, p: string): boolean {
  if (p === root) return true;
  const base = root.replace(TRAILING_SEP, '');
  if (!p.startsWith(base)) return false;
  const next = p.charAt(base.length);
  return next === '/' || next === '\\';
}

/**
 * PathInput is a path field with a browse button. The text box comes first
 * because the surrounding Field is a <label>, which forwards a caption click to
 * its first labelable child.
 */
export function PathInput({
  value,
  onValue,
  placeholder,
  title,
  label,
  autoFocus,
  local = true,
  error,
  missingHint,
}: {
  value: string;
  onValue: (next: string) => void;
  placeholder?: string;
  /** The chooser's heading, when the field is not the download folder. */
  title?: string;
  /** See FolderPicker. */
  missingHint?: string;
  /** The text box's name, for a field that stands under a row title rather than inside a Field. */
  label?: string;
  autoFocus?: boolean;
  /**
   * False for a folder on a peer instance. The peer proxy does not forward
   * the chooser, which would browse this machine's disk instead, so the field
   * has no browse button there.
   */
  local?: boolean;
  /** Why the server refused what the box holds, shown beneath it. */
  error?: string;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const errorId = useId();

  return (
    <span className="flex flex-col gap-1">
      <span className="flex items-center gap-2">
        {/* In an RTL locale a trailing slash would render on the wrong end. */}
        <TextInput
          aria-label={label}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? errorId : undefined}
          autoFocus={autoFocus}
          dir="ltr"
          value={value}
          placeholder={placeholder}
          spellCheck={false}
          onChange={(e) => onValue(e.target.value)}
        />
        {local && (
          <Button
            type="button"
            kind="secondary"
            className="shrink-0"
            icon={<IconFolder width={16} height={16} />}
            title={t('folders.browse')}
            aria-label={t('folders.browse')}
            onClick={() => setOpen(true)}
          />
        )}
        {/* Portalled out of the <label>, which would forward every click inside
            the dialog to the field behind it. */}
        {open &&
          createPortal(
            <FolderPicker
              value={value}
              title={title}
              missingHint={missingHint}
              onClose={() => setOpen(false)}
              onPick={(next) => {
                onValue(next);
                setOpen(false);
              }}
            />,
            document.body,
          )}
      </span>
      {error && <FieldError id={errorId}>{error}</FieldError>}
    </span>
  );
}

type Crumb = { label: string; path: string };

/**
 * crumbsOf cuts a path into the folders that lead to it, each with the path
 * that opens it. The first is the root, a drive or a network share.
 */
function crumbsOf(path: string): Crumb[] {
  const [, head = '', rest = ''] = /^(\\\\[^\\]+\\[^\\]+\\?|[A-Za-z]:[\\/]?|[\\/])?([\s\S]*)$/.exec(path) ?? [];
  const sep = path.includes('\\') ? '\\' : '/';
  const names = rest.split(/[\\/]/).filter(Boolean);
  const crumbs: Crumb[] = head ? [{ label: head, path: head }] : [];
  names.forEach((name, i) => crumbs.push({ label: name, path: head + names.slice(0, i + 1).join(sep) }));
  return crumbs;
}

// No folder name holds a separator, so a search that does is a path to open.
const isPath = (q: string) => /[\\/]/.test(q);

const HIDDEN_KEY = 'kl-folders-hidden';

// Filled in either glyph set, since the accent folder is what tells a folder
// row from the rows around it.
function FolderMark() {
  return (
    <svg width="16" height="16" viewBox="0 0 14 14" fill="currentColor" aria-hidden="true" className="shrink-0 text-accent">
      <path d="M6.12675 0.805269c-0.2708 -0.205804 -0.60343 -0.313418 -0.9433 -0.305333H1.5c-0.39782 0 -0.779356 0.158035 -1.06066 0.43934C0.158035 1.22058 0 1.60211 0 1.99994v9.99996c0 0.3979 0.158035 0.7794 0.43934 1.0607 0.281304 0.2813 0.66283 0.4393 1.06066 0.4393h11c0.3978 0 0.7794 -0.158 1.0607 -0.4393S14 12.3978 14 11.9999V3.99994c0 -0.39783 -0.158 -0.77936 -0.4393 -1.06066 -0.2813 -0.28131 -0.6629 -0.43934 -1.0607 -0.43934H6.89039l-0.21495 -0.85979c-0.08224 -0.33249 -0.27599 -0.62762 -0.54869 -0.834881Z" />
    </svg>
  );
}

const ROW =
  'flex w-full items-center gap-3 rounded-[var(--radius-control)] px-3 py-2.5 text-start transition-colors hover:bg-hover disabled:pointer-events-none disabled:text-off';

/**
 * FolderPicker is the browsing dialog on its own. `value` is the field's
 * contents, template included, and `onPick` receives the chosen folder with
 * the template tail put back.
 */
export function FolderPicker({
  value,
  onPick,
  onClose,
  title,
  missingHint,
}: {
  value: string;
  onPick: (next: string) => void;
  onClose: () => void;
  title?: string;
  /**
   * What is said about a folder that does not exist yet, for a field whose
   * folder is not created by the first download, such as the watch folder.
   */
  missingHint?: string;
}) {
  const { t } = useT();
  // The folder that is chosen, which a failed listing does not take back.
  const [text, setText] = useState('');
  const [asked, setAsked] = useState(value);
  const [data, setData] = useState<Listing | null>(null);
  // The raw refusal, worded at render so it follows the language.
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  // Taken from the first answer only: later requests name plain folders, for
  // which the server reports an empty tail.
  const [tail, setTail] = useState('');
  const seeded = useRef(false);
  const [search, setSearch] = useState('');
  const [hidden, setHidden] = useState(() => localStorage.getItem(HIDDEN_KEY) === '1');
  // The row that names a new folder, in place of its button while open.
  const [naming, setNaming] = useState(false);
  const [name, setName] = useState('');
  const [nameError, setNameError] = useState('');
  const [making, setMaking] = useState(false);
  const newId = useId();
  const errorId = useId();

  useEffect(() => {
    let live = true;
    setBusy(true);
    fetchFolders(asked)
      .then((d) => {
        if (!live) return;
        setData(d);
        setError(null);
        if (!seeded.current) {
          seeded.current = true;
          setText(d.path);
          setTail(d.tail);
        }
      })
      .catch((e: unknown) => {
        // The last good listing stays, so there is a way back.
        if (live) setError(e);
      })
      .finally(() => {
        if (live) setBusy(false);
      });
    return () => {
      live = false;
    };
  }, [asked]);

  function navigate(path: string) {
    setText(path);
    setAsked(path);
    // A filter typed for one folder rarely fits the next.
    setSearch('');
  }

  function showHidden(next: boolean) {
    setHidden(next);
    localStorage.setItem(HIDDEN_KEY, next ? '1' : '0');
  }

  // The row takes the button's place, so focus has to be handed back to it
  // once the row is gone.
  function closeNaming() {
    setNaming(false);
    setName('');
    setNameError('');
    requestAnimationFrame(() => document.getElementById(newId)?.focus());
  }

  async function create() {
    const clean = name.trim();
    if (!data || clean === '' || making) return;
    setMaking(true);
    try {
      const made = await makeFolder(data.listed, clean);
      closeNaming();
      navigate(made);
    } catch (e) {
      setNameError(refusalText(t, e, clean));
    } finally {
      setMaking(false);
    }
  }

  // The longest matching root, since roots can nest.
  const activeRoot =
    data?.roots.filter((r) => under(r, text)).sort((a, b) => b.length - a.length)[0] ?? null;

  const shown = data && sameFolder(text, data.path) ? data : null;
  const crumbs = crumbsOf(text);
  const sep = text.includes('\\') ? '\\' : '/';
  const needle = isPath(search) ? '' : search.trim().toLowerCase();
  const listed = (data?.entries ?? []).filter(
    (e) => (hidden || !e.name.startsWith('.')) && (!needle || e.name.toLowerCase().includes(needle)),
  );

  function countText(e: FolderEntry): string {
    const n = e.folders + (hidden ? (e.hidden ?? 0) : 0);
    if (e.more) return t('folders.window.countMore', { n });
    return n === 0 ? t('folders.window.none') : t('folders.window.count', { n });
  }

  return (
    <Modal
      title={title ?? t('folders.title')}
      closeOnBackdrop={false}
      onClose={onClose}
      wide
      footer={
        <>
          <span className="me-auto">
            <Toggle checked={hidden} label={t('folders.window.hidden')} onChange={showHidden} />
          </span>
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          <Button icon={<IconCheck />} onClick={() => onPick(joinTail(text, tail))} disabled={text.trim() === '' || !!shown?.link}>
            {t('folders.use')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div
          className="flex min-h-11 items-center gap-3 rounded-[var(--radius-nested)] px-3.5 py-2.5"
          style={{ background: 'color-mix(in oklab, var(--accent) 12%, var(--stone-surface2))' }}
        >
          <FolderMark />
          <span className="shrink-0 text-xs text-stone-textSub">{t('folders.window.chosen')}</span>
          <span dir="ltr" className="flex min-w-0 flex-wrap items-baseline font-mono text-sm" title={text}>
            {crumbs.map((c, i) => {
              const glue = i > 0 && !/[\\/]$/.test(crumbs[i - 1]!.label) ? sep : '';
              return (
                <span key={c.path} className="whitespace-pre">
                  {i > 0 && <span className="px-0.5 text-stone-textSub">{glue}</span>}
                  {i === crumbs.length - 1 ? (
                    <span className="font-semibold text-stone-text">{c.label}</span>
                  ) : (
                    <button
                      type="button"
                      onClick={() => navigate(c.path)}
                      className="text-accentInk underline decoration-dotted underline-offset-4 transition hover:decoration-solid"
                    >
                      {c.label}
                    </button>
                  )}
                </span>
              );
            })}
          </span>
        </div>

        {tail && (
          <p className="flex min-w-0 items-center gap-2 text-xs">
            <span className="glim-eyebrow shrink-0">{t('folders.tail')}</span>
            <code dir="ltr" className="truncate text-xs text-stone-text">
              {tail}
            </code>
            <InfoBubble tip={t('folders.tailHint')} />
          </p>
        )}

        {data && data.roots.length > 1 && (
          <Selector
            label={t('folders.roots')}
            size="sm"
            items={data.roots.map((r) => ({ id: r, label: r }))}
            value={activeRoot}
            // Each selection lists a whole root, so arrow keys only move focus.
            activation="manual"
            onChange={navigate}
          />
        )}

        <SearchBox
          value={search}
          onChange={setSearch}
          label={t('folders.window.search')}
          hint={t('folders.window.searchHint')}
          autoFocus
          spellCheck={false}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && isPath(search)) navigate(search.trim());
          }}
        />

        {/* Bounded height, so the buttons stay put while browsing. */}
        <ul className="glim-well flex h-[min(20rem,50dvh)] flex-col overflow-y-auto p-1.5">
          {data?.parent && (
            <li data-new="folder-back">
              <button
                type="button"
                onClick={() => navigate(data.parent)}
                className={`${ROW} text-xs text-stone-textSub hover:text-stone-text`}
              >
                <IconBack width={14} height={14} className="shrink-0 rtl:-scale-x-100" />
                {t('folders.up')}
              </button>
            </li>
          )}
          {!data && busy && <li className="px-3 py-2.5 text-sm text-stone-textMuted">{t('common.loading')}</li>}
          {listed.map((e) => (
            <li key={e.path}>
              <button
                type="button"
                onClick={() => navigate(e.path)}
                className={`${ROW} text-sm ${e.target ? 'text-stone-textMuted' : 'text-stone-text'}`}
              >
                <FolderMark />
                <span dir="ltr" className="min-w-0 flex-1 truncate font-medium">
                  {e.name}
                </span>
                {e.target && (
                  <span dir="ltr" className="min-w-0 truncate text-xs">
                    {e.target}
                  </span>
                )}
                {!e.target && !e.unread && (
                  <span className="glim-num shrink-0 text-xs text-stone-textSub">{countText(e)}</span>
                )}
                <span aria-hidden className="inline-block text-stone-textSub rtl:-scale-x-100">
                  ›
                </span>
              </button>
            </li>
          ))}
          {data && listed.length === 0 && (
            <li className="px-3 py-2.5 text-sm text-stone-textMuted">
              {needle ? t('folders.window.noMatch') : t('folders.empty')}
            </li>
          )}
          <li>
            {naming ? (
              <form
                className="flex items-center gap-2 p-1"
                onSubmit={(e) => {
                  e.preventDefault();
                  void create();
                }}
              >
                <TextInput
                  autoFocus
                  dir="auto"
                  value={name}
                  spellCheck={false}
                  aria-label={t('folders.newName')}
                  placeholder={t('folders.newName')}
                  aria-invalid={nameError ? true : undefined}
                  aria-describedby={nameError ? errorId : undefined}
                  onChange={(e) => {
                    setName(e.target.value);
                    setNameError('');
                  }}
                  onKeyDown={(e) => {
                    // Escape gives up the name, not the whole chooser.
                    if (e.key === 'Escape') {
                      e.stopPropagation();
                      closeNaming();
                    }
                  }}
                />
                <Button
                  type="button"
                  kind="secondary"
                  className="shrink-0"
                  icon={<IconClose width={16} height={16} />}
                  title={t('common.cancel')}
                  onClick={closeNaming}
                />
                {/* Secondary, since "Use this folder" is the window's one accent button. */}
                <Button
                  type="submit"
                  kind="secondary"
                  className="shrink-0"
                  icon={<IconFolderAdd width={16} height={16} />}
                  disabled={name.trim() === '' || making}
                >
                  {t('folders.create')}
                </Button>
              </form>
            ) : (
              <button
                type="button"
                id={newId}
                disabled={!data || !!data.link}
                onClick={() => setNaming(true)}
                className={`${ROW} text-sm text-stone-textSub hover:text-stone-text`}
              >
                <IconAdd width={16} height={16} className="shrink-0" />
                {t('folders.newFolder')}
              </button>
            )}
          </li>
        </ul>

        {nameError && (
          <FieldError id={errorId} role="alert">
            {nameError}
          </FieldError>
        )}
        {error !== null && (
          <p dir="auto" className="text-xs text-statusFail">
            {refusalText(t, error)}
          </p>
        )}
        {shown?.link && (
          <p data-new="exclusive-shares" className="text-xs text-statusWarn">
            {t('folders.deadLink', { target: shown.link.target, missing: shown.link.missing })}
          </p>
        )}
        {shown && !shown.exists && !shown.link && (
          <p className="text-xs text-statusWarn">{missingHint ?? t('folders.new')}</p>
        )}
        {data?.truncated && (
          <p className="glim-num text-xs text-stone-textMuted">
            {t('folders.truncated', { n: data.entries.length })}
          </p>
        )}
      </div>
    </Modal>
  );
}

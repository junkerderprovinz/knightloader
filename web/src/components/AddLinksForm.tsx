// The add-links form: the paste box plus per-batch destination, category,
// priority, unpacking, comment, the archive and hoster passwords (two
// different secrets, see TaskOptionsPatch) and a history of recent
// destinations.
//
// A matching Packagizer rule wins over priority, unpacking and comment unless
// "Overrule" is on; a destination picked here always wins (see
// app.LinkBatchOptions).
//
// The collector draws it as its first card, the one place links are added.
// The batch's options open in a window of their own, and the button that opens
// it is marked while one of them is set, since they apply unseen. Click'n'Load
// and the clipboard watch stand beside it as buttons that show their state:
// they bring links in by themselves and belong to no batch.
import { useCallback, useEffect, useRef, useState, type CSSProperties } from 'react';
import { hueVars } from '../lib/appearance';
import {
  addLinksWithOptions,
  type LinkReport,
  priorityChoices,
  type PriorityChoice,
} from '../lib/api';
import { useT, type TranslationKey } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { stagedReport } from '../lib/intake';
import { useUIState } from '../lib/uistate';
import { useCategories } from '../lib/useCategories';
import { Dropdown } from './Dropdown';
import { PathInput } from './FolderPicker';
import { AnchoredPanel } from './AnchoredPanel';
import { LinkIntakeButtons } from './LinkIntakeButtons';
import { IndexerSearchDialog, useIndexerNames } from './IndexerSearch';
import { Tabs } from './Tabs';
import { Button, Field, IconBadge, SectionTitle, TextArea, TextInput, ToggleRow } from './ui';
import { SettingRow } from '../pages/settings/controls';
import { IconAdd, IconCollector, IconFolder, IconGear, IconGlobe } from '../lib/icons';

// Enough for every folder in use without a list that has to scroll.
const DESTINATION_HISTORY_MAX = 25;
const DESTINATION_HISTORY_KEY = 'addLinks.recentDestinations';
const OVERRULE_KEY = 'addLinks.overrule';

// usePriorityTabs mirrors TaskList.tsx's usePriorities.
function usePriorityTabs(): { id: string; label: string }[] {
  const { t } = useT();
  const [choices, setChoices] = useState<PriorityChoice[]>([]);
  useEffect(() => {
    let live = true;
    void priorityChoices().then(
      (p) => {
        if (live) setChoices(p);
      },
      () => {
        // The strip stays empty rather than guessing.
      },
    );
    return () => {
      live = false;
    };
  }, []);
  return choices
    .slice()
    .reverse()
    .map((p) => ({ id: String(p.value), label: t(`priority.${p.id}` as TranslationKey) }));
}

function pushRecent(list: string[], value: string): string[] {
  const next = [value, ...list.filter((d) => d !== value)];
  return next.slice(0, DESTINATION_HISTORY_MAX);
}

/** useStagedReport toasts stagedReport for a batch the form sent, for onStaged. */
export function useStagedReport(): (report: LinkReport, submittedCount: number) => void {
  const { t } = useT();
  const { toast } = useToast();
  return (report, submittedCount) => {
    const { text, tone } = stagedReport(t, report.tasks, submittedCount, report.opening.length);
    toast(text, tone);
  };
}

export function AddLinksForm({
  pkg,
  onPkgChange,
  onStaged,
  onChooseFile,
  onFilesDropped,
  footer,
}: {
  pkg: string;
  onPkgChange: (v: string) => void;
  /** `created` is what the server staged; `submittedCount` is how many distinct
   *  URL lines the box held, for the "already known" toast. */
  onStaged: (report: LinkReport, submittedCount: number) => void;
  /** Opens FileDrop's file picker. */
  onChooseFile: () => void;
  /** Hands dropped files to FileDrop, since this box is the only drop target. */
  onFilesDropped: (files: File[]) => void;
  /** FileDrop's output, rendered inside this card beside the drop target. */
  footer?: React.ReactNode;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const priorities = usePriorityTabs();

  const [links, setLinks] = useState('');
  const [dragOver, setDragOver] = useState(false);
  const [busy, setBusy] = useState(false);
  // The add badge's failure counter, so a repeated refusal shakes it again.
  const [shake, setShake] = useState(0);

  const [optionsOpen, setOptionsOpen] = useState(false);
  const [searching, setSearching] = useState(false);
  const indexers = useIndexerNames();
  const closeOptions = useCallback(() => setOptionsOpen(false), []);
  const optionsAnchor = useRef<HTMLSpanElement>(null);
  const [recent, setRecent] = useUIState<string[]>(DESTINATION_HISTORY_KEY, []);
  const [overrule, setOverrule] = useUIState(OVERRULE_KEY, false);

  const [dir, setDir] = useState('');
  const categories = useCategories('/api');
  const [category, setCategory] = useState('');
  // A category deleted while it was picked would refuse the whole batch.
  const filed = categories.some((c) => c.id === category) ? category : '';
  const [priority, setPriority] = useState<string | null>(null);
  const [autoExtract, setAutoExtract] = useState<'inherit' | 'on' | 'off'>('inherit');
  const [comment, setComment] = useState('');
  const [password, setPassword] = useState('');
  const [downloadPassword, setDownloadPassword] = useState('');

  async function onAdd() {
    if (!links.trim() || busy) return;
    const submittedCount = new Set(
      links
        .split(/[\r\n]+/)
        .map((l) => l.trim())
        .filter((l) => /^https?:\/\//i.test(l)),
    ).size;

    setBusy(true);
    try {
      const report = await addLinksWithOptions(links, {
        package: pkg,
        dir: dir.trim() || undefined,
        password: password.trim() || undefined,
        downloadPassword: downloadPassword.trim() || undefined,
        comment: comment.trim() || undefined,
        category: filed || undefined,
        priority: priority === null ? undefined : Number(priority),
        autoExtract: autoExtract === 'inherit' ? undefined : autoExtract === 'on',
        overrule: overrule || undefined,
      });
      setLinks('');
      // Comment and passwords belong to this batch; destination, category,
      // priority, unpacking and Overrule carry over to the next one.
      setComment('');
      setPassword('');
      setDownloadPassword('');
      if (dir.trim()) setRecent(pushRecent(recent, dir.trim()));
      onStaged(report, submittedCount);
    } catch (e) {
      toast(t('list.failed', { error: e instanceof Error ? e.message : String(e) }), 'fail', 'action-failed');
      setShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  function onDrop(e: React.DragEvent) {
    e.preventDefault();
    setDragOver(false);
    // Files go to FileDrop; text is appended to the box.
    const files = [...e.dataTransfer.files];
    if (files.length) {
      onFilesDropped(files);
      return;
    }
    const text = e.dataTransfer.getData('text');
    if (text) setLinks((l) => (l ? `${l}\n${text}` : text));
  }

  const box = (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        setDragOver(true);
      }}
      onDragLeave={() => setDragOver(false)}
      onDrop={onDrop}
      className={`relative rounded-[var(--radius-control)] m-3 flex-1 transition-colors ${
        dragOver ? 'bg-accentSoft shadow-[0_0_0_var(--focus-ring-width)_var(--focus-ring)]' : 'bg-stone-surface2'
      }`}
    >
      <textarea
        dir="ltr"
        placeholder={t('collector.placeholder')}
        rows={4}
        value={links}
        onChange={(e) => setLinks(e.target.value)}
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') void onAdd();
        }}
        className="h-full min-h-[6rem] w-full resize-y rounded-[var(--radius-control)] bg-transparent px-4 py-3 text-sm text-stone-text outline-none"
      />
      {dragOver && (
        <div className="pointer-events-none absolute inset-0 grid place-items-center rounded-[var(--radius-control)]">
          <span className="flex items-center gap-2 text-sm font-medium text-accentInk">
            <IconCollector width={18} height={18} />
            {t('collector.add')}
          </span>
        </div>
      )}
    </div>
  );

  // Options opens the batch's settings, the two standing ways in follow it,
  // and the two ways to hand links over end the row. With labels on, the row
  // is wider than a narrow card, so it wraps, and the trailing actions wrap as
  // one group pushed over by ms-auto. A flex-1 spacer would drop everything
  // after it to a line of its own.
  const optionsSet =
    pkg.trim() !== '' ||
    dir.trim() !== '' ||
    filed !== '' ||
    priority !== null ||
    autoExtract !== 'inherit' ||
    comment.trim() !== '' ||
    password.trim() !== '' ||
    downloadPassword.trim() !== '' ||
    overrule;

  const actions = (
    <div className="flex flex-wrap items-center gap-3 px-4 pb-4">
      <span ref={optionsAnchor} className="relative">
        <IconBadge
          labelled
          icon={<IconGear width={16} height={16} />}
          hue={0}
          title={t('collector.options')}
          aria-label={t('collector.options')}
          aria-haspopup="dialog"
          aria-expanded={optionsOpen}
          data-new="collector-options"
          onClick={() => setOptionsOpen(true)}
        />
        {optionsSet && (
          <span
            aria-hidden
            data-marked
            className="pointer-events-none absolute -end-1 -top-1 h-2 w-2 rounded-[var(--radius-pill)] bg-accent"
          />
        )}
      </span>
      <LinkIntakeButtons hue={1} />
      <div className="ms-auto flex flex-wrap items-center justify-end gap-3">
        {indexers.length > 0 && (
          <IconBadge
            labelled
            icon={<IconGlobe width={16} height={16} />}
            hue={2}
            title={t('indexerSearch.open')}
            aria-label={t('indexerSearch.open')}
            aria-haspopup="dialog"
            onClick={() => setSearching(true)}
          />
        )}
        <IconBadge
          labelled
          icon={<IconFolder width={16} height={16} />}
          hue={3}
          title={t('container.choose')}
          aria-label={t('container.choose')}
          onClick={onChooseFile}
        />
        <IconBadge
          labelled
          icon={<IconAdd width={16} height={16} />}
          hue={4}
          title={t('collector.add')}
          aria-label={t('collector.add')}
          data-new="add-links-home"
          shake={shake}
          onClick={() => void onAdd()}
          disabled={!links.trim() || busy}
        />
      </div>
    </div>
  );

  const options = (
    <>
      <SettingRow control="long" label={t('collector.package')}>
        <TextInput value={pkg} onChange={(e) => onPkgChange(e.target.value)} />
      </SettingRow>
      <SettingRow
        control="long"
        label={t('collector.destination')}
        hint={`${t('settings.downloadDirHint')} ${t('settings.pathVars')}`}
      >
        <PathInput value={dir} placeholder="/downloads" title={t('collector.destination')} onValue={setDir} />
      </SettingRow>
      {recent.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <span className="glim-eyebrow text-stone-textSub">{t('collector.destinationRecent')}</span>
          <div dir="ltr" className="flex flex-wrap gap-1.5">
            {recent.map((d) => (
              <Button
                key={d}
                type="button"
                kind="secondary"
                className="max-w-[220px] truncate px-2 py-1 text-xs"
                title={d}
                onClick={() => setDir(d)}
              >
                {d}
              </Button>
            ))}
          </div>
        </div>
      )}

      {categories.length > 0 && (
        <SettingRow control="long" label={t('collector.category')} hint={t('collector.categoryHint')}>
          <Dropdown
            value={filed}
            onChange={setCategory}
            options={[
              { value: '', label: t('menu.categoryNone') },
              ...categories.map((c) => ({ value: c.id, label: c.name || c.id })),
            ]}
            label={t('collector.category')}
          />
        </SettingRow>
      )}

      <div data-new="batch-priority-inherit">
        <SettingRow fit label={t('props.priority')} hint={t('props.priorityHint')}>
          <Tabs
            variant="well"
            size="sm"
            inline
            hug
            label={t('props.priority')}
            active={priority ?? 'inherit'}
            onSelect={(id) => setPriority(id === 'inherit' ? null : id)}
            items={[{ id: 'inherit', label: t('props.inherit') }, ...priorities]}
          />
        </SettingRow>
      </div>

      <SettingRow label={t('props.autoExtract')} hint={t('props.autoExtractHint')}>
        <Tabs
          variant="well"
          size="sm"
          inline
          hug
          label={t('props.autoExtract')}
          active={autoExtract}
          onSelect={(id) => setAutoExtract(id as 'inherit' | 'on' | 'off')}
          items={[
            { id: 'inherit', label: t('props.inherit') },
            { id: 'on', label: t('props.on') },
            { id: 'off', label: t('props.off') },
          ]}
        />
      </SettingRow>

      <SettingRow control="long" label={t('task.password')} hint={t('collector.archivePasswordHint')}>
        <TextInput value={password} onChange={(e) => setPassword(e.target.value)} />
      </SettingRow>
      <SettingRow control="long" label={t('collector.linkPassword')} hint={t('collector.linkPasswordHint')}>
        <TextInput value={downloadPassword} onChange={(e) => setDownloadPassword(e.target.value)} />
      </SettingRow>

      <ToggleRow
        checked={overrule}
        onChange={setOverrule}
        label={t('collector.overrule')}
        hint={t('collector.overruleHint')}
      />

      <Field label={t('props.comment')} hint={t('props.commentHint')}>
        <TextArea rows={2} value={comment} onChange={(e) => setComment(e.target.value)} />
      </Field>
    </>
  );

  // A window rather than a fold under the form (GlimStone rule 26), opening
  // under its button as the quick settings do. Every field in it is kept as
  // it is typed, so its one answer is Close.
  const optionsWindow = optionsOpen && (
    <AnchoredPanel anchor={optionsAnchor} title={t('collector.options')} hue={0} onClose={closeOptions}>
      {options}
    </AnchoredPanel>
  );

  return (
    <div className="flex h-full flex-col gap-3">
      {/* flex-1 on the card itself so the row's cards match in height; the
          parent's items-stretch only reaches this wrapper. No overflow-hidden,
          which would clip SectionTitle's pill over the top edge. .glim-hue
          needs the hueVars style beside it. */}
      <div className="glim-card glim-hue flex flex-1 flex-col p-0" style={hueVars(0) as CSSProperties}>
        <div className="px-4 pt-3">
          <SectionTitle>{t('nav.collector')}</SectionTitle>
        </div>
        {box}
        {actions}
        {footer && <div className="flex flex-col gap-1.5 px-4 pb-4">{footer}</div>}
      </div>

      {optionsWindow}
      {searching && <IndexerSearchDialog pkg={pkg} hue={2} onClose={() => setSearching(false)} />}
    </div>
  );
}

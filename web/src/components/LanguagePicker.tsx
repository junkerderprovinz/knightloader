import { useEffect, useRef, useState } from 'react';
import { regionFlag } from '@glimstone/core';
import { useT } from '../lib/i18n';
import { setLangPickerOpen, toggleLangPickerOpen, useLangPickerOpen } from '../lib/langPickerOpen';
import { useTooltip } from './ui';

// The language picker. Its open state lives in lib/langPickerOpen.ts so the
// command palette can open the sidebar's instance.
export function LanguagePicker({
  className,
  standalone,
  direction = 'up',
}: {
  className?: string;
  /**
   * Keeps the open state local, for a second instance mounted alongside the
   * sidebar's. A shared flag would let the sidebar's outside-click handler
   * close this one before an option's click lands.
   */
  standalone?: boolean;
  /** 'up' in the sidebar at the bottom of the screen, 'down' higher up a page. */
  direction?: 'up' | 'down';
}) {
  const { t, lang, setLang, languages } = useT();
  const shared = useLangPickerOpen();
  const [localOpen, setLocalOpen] = useState(false);
  const open = standalone ? localOpen : shared;
  const setOpen = standalone ? setLocalOpen : setLangPickerOpen;
  const toggleOpen = standalone ? () => setLocalOpen((v) => !v) : toggleLangPickerOpen;
  const ref = useRef<HTMLDivElement>(null);
  const current = languages.find((l) => l.code === lang) ?? languages[0];
  // The button already shows the language, so the bubble names only what the
  // button is for.
  const tip = useTooltip<HTMLButtonElement>(t('lang.label'));
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;

  // Loaded lazily so the flag sheet stays out of the first paint.
  useEffect(() => {
    void import('@glimstone/core/flags.css');
  }, []);

  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    document.addEventListener('mousedown', onClick);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onClick);
      document.removeEventListener('keydown', onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  if (!current) return null;

  return (
    <div className="relative" ref={ref}>
      <button
        aria-label={`${t('lang.label')}: ${current.label}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={toggleOpen}
        className={className}
        {...tipHoverProps}
      >
        <Flag code={current.flag} />
        <span className="flex-1 text-start">{current.label}</span>
      </button>
      {tip.node}

      {open && (
        <div
          role="listbox"
          aria-label={t('lang.label')}
          className={`glim-card glim-overlay absolute start-0 z-50 max-h-72 w-52 overflow-y-auto p-1 ${
            direction === 'up' ? 'bottom-full mb-2' : 'top-full mt-2'
          }`}
        >
          {languages.map((l) => (
            <button
              key={l.code}
              role="option"
              aria-selected={l.code === lang}
              onClick={() => {
                setLang(l.code);
                setOpen(false);
              }}
              className={`flex w-full items-center gap-2.5 rounded-[var(--radius-control)] px-2.5 py-1.5 text-start text-sm transition-colors ${
                l.code === lang
                  ? 'bg-stone-surface2 text-stone-text'
                  : 'text-stone-textSub hover:bg-hover hover:text-stone-text'
              }`}
            >
              <Flag code={l.flag} />
              <span>{l.label}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function Flag({ code }: { code: string }) {
  const { flag, text } = regionFlag(code);
  return (
    <span className="glim-flag shrink-0 rounded-[2px]" data-flag={flag} aria-hidden>
      {text}
    </span>
  );
}

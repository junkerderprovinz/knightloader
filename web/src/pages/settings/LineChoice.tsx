import { useRef, useState, type KeyboardEvent } from 'react';
import { accentChoices, accentName, accentOwn, accentPlace, hueChoiceStep } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { ColorPicker } from '@glimstone/react/ColorPicker';

import { useT } from '../../lib/i18n';

const PRESETS = accentChoices(undefined);
const CHOICES = ['', ...PRESETS];

/**
 * LineChoice picks the colour of one line of the speed graphs: the accent row
 * behind a disc for the default, drawn as a ring because the default is often
 * one of the presets beside it.
 */
export function LineChoice({
  label,
  value,
  fallback,
  onChange,
}: {
  label: string;
  /** The colour stored, '' for the default. */
  value: string;
  fallback: string;
  onChange: (hex: string) => void;
}) {
  const { t, lang } = useT();
  const text = componentText(lang).accentChoice;
  const row = useRef<HTMLDivElement>(null);
  const ownDisc = useRef<HTMLButtonElement>(null);
  const [mixing, setMixing] = useState(false);
  const own = value ? accentOwn(value) : undefined;
  const checked = own ? -1 : value ? accentPlace(value)! + 1 : 0;

  function step(e: KeyboardEvent<HTMLButtonElement>, at: number) {
    const rtl = getComputedStyle(e.currentTarget).direction === 'rtl';
    const next = hueChoiceStep(e.key, at, CHOICES.length, rtl);
    if (next === undefined) return;
    e.preventDefault();
    onChange(CHOICES[next]);
    row.current?.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next].focus();
  }

  return (
    <div className="glim-hue-choice">
      <div ref={row} role="radiogroup" aria-label={label} className="contents">
        {CHOICES.map((choice, at) => {
          const name = choice ? accentName(choice, text) : t('settings.accentReset');
          return (
            <button
              key={choice}
              type="button"
              role="radio"
              aria-checked={at === checked}
              aria-label={name}
              title={name}
              tabIndex={at === Math.max(checked, 0) ? 0 : -1}
              className="glim-hue-disc"
              onClick={() => onChange(choice)}
              onKeyDown={(e) => step(e, at)}
            >
              <span
                style={{
                  background: choice || `radial-gradient(closest-side, transparent 52%, ${fallback} 56%)`,
                }}
              />
            </button>
          );
        })}
      </div>
      <button
        ref={ownDisc}
        type="button"
        aria-pressed={!!own}
        aria-label={own ? accentName(own, text) : text.own}
        title={own ? accentName(own, text) : text.ownHint}
        className="glim-hue-disc glim-hue-disc--own"
        onClick={() => setMixing(!mixing)}
      >
        <span style={own ? { background: own } : undefined} />
      </button>
      {mixing && (
        <ColorPicker
          value={value || fallback}
          anchor={ownDisc.current}
          text={text.picker}
          names={false}
          onApply={onChange}
          onClose={() => setMixing(false)}
        />
      )}
    </div>
  );
}

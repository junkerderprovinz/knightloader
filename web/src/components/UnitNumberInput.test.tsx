// @vitest-environment jsdom
import { act, useState } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { SIZE_UNITS } from '../lib/format';
import { interpolate } from '../lib/interpolate';
import { de } from '../lib/locales/de';
import { en } from '../lib/locales/en';
import { ru } from '../lib/locales/ru';
import { NumberInput, UnitNumberInput, type FieldUnit } from './ui';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const KB = 1024;
const MB = 1024 * KB;

let root: Root;
let host: HTMLDivElement;
let sent: number[];

beforeEach(() => {
  sent = [];
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

/** The field over sizes and a value it owns, as a settings page keeps one. */
function Size({ start }: { start: number }) {
  const [value, setValue] = useState(start);
  return (
    <UnitNumberInput
      value={value}
      units={SIZE_UNITS}
      onValue={(v) => {
        sent.push(v);
        setValue(v);
      }}
    />
  );
}

const field = () => host.querySelector('input')!;
const shown = () => field().getAttribute('aria-valuetext');
const latest = () => sent[sent.length - 1];

function type(text: string) {
  const input = field();
  // React tracks the value it last rendered, so the native setter is what
  // makes the input event count as a change.
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
  act(() => input.dispatchEvent(new Event('input', { bubbles: true })));
}

function press(key: string) {
  act(() => field().dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true })));
}

describe('UnitNumberInput', () => {
  it('keeps the unit while a number is typed and moves to a larger one on Enter', () => {
    act(() => root.render(<Size start={0} />));
    expect(shown()).toBe('0 KB');

    type('1337');
    expect(shown()).toBe('1337 KB');
    expect(latest()).toBe(1337 * KB);

    press('Enter');
    expect(shown()).toBe('1.31 MB');
    expect(latest()).toBe(1337 * KB);
  });

  it('crosses the unit boundary when stepped either way', () => {
    act(() => root.render(<Size start={768 * KB} />));
    press('ArrowUp');
    expect(shown()).toBe('1 MB');
    expect(latest()).toBe(MB);

    press('ArrowDown');
    expect(shown()).toBe('768 KB');
    expect(latest()).toBe(768 * KB);
  });

  it('steps a typed value to the next whole step of its unit', () => {
    act(() => root.render(<Size start={2 * MB} />));
    type('1.3');
    expect(latest()).toBe(Math.round(1.3 * MB));
    press('ArrowUp');
    expect(shown()).toBe('2 MB');

    type('1.3');
    press('ArrowDown');
    expect(shown()).toBe('1 MB');
  });

  it('sends nothing for text that is not a number and shows the value again on leaving', () => {
    act(() => root.render(<Size start={2 * MB} />));
    act(() => field().focus());
    type('fast');
    expect(sent).toEqual([]);
    expect(field().value).toBe('fast');

    act(() => field().blur());
    expect(shown()).toBe('2 MB');
  });

  it('never steps below zero', () => {
    act(() => root.render(<Size start={0} />));
    press('ArrowDown');
    expect(sent).toEqual([]);
    expect(shown()).toBe('0 KB');
  });

  it('reads a unit typed after the number, in any case and with or without a space', () => {
    act(() => root.render(<Size start={0} />));
    type('500k');
    expect(latest()).toBe(500 * KB);
    type('2m');
    expect(latest()).toBe(2 * MB);
    expect(shown()).toBe('2 MB');
    type('1.5 MB');
    expect(latest()).toBe(1.5 * MB);
    type('3 GB');
    expect(latest()).toBe(3 * 1024 * MB);
    type('640 KB');
    expect(latest()).toBe(640 * KB);
  });

  it('takes a size typed in MB as that many times 1024 KB', () => {
    act(() => root.render(<Size start={0} />));
    type('30 MB');
    expect(latest()).toBe(30 * 1024 ** 2);
    press('Enter');
    expect(field().value).toBe('30');
    expect(shown()).toBe('30 MB');
  });

  it('reads a binary spelling as the unit the field shows', () => {
    act(() => root.render(<Size start={0} />));
    type('2 MiB');
    expect(latest()).toBe(2 * MB);
    type('500 KiB');
    expect(latest()).toBe(500 * KB);
  });

  it('moves to the unit the typed value named once it lets go', () => {
    act(() => root.render(<Size start={0} />));
    type('3M');
    press('Enter');
    expect(field().value).toBe('3');
    expect(shown()).toBe('3 MB');
  });

  it('sends nothing for a unit the field does not have', () => {
    act(() => root.render(<Size start={2 * MB} />));
    type('5 h');
    type('5 ms');
    expect(sent).toEqual([]);
  });

  it('reads seconds and minutes typed into a time field', () => {
    const window: FieldUnit[] = [
      { label: 's', factor: 1, step: 10 },
      { label: 'min', factor: 60, step: 60 },
    ];
    function Window() {
      const [value, setValue] = useState(30);
      return (
        <UnitNumberInput
          value={value}
          units={window}
          onValue={(v) => {
            sent.push(v);
            setValue(v);
          }}
        />
      );
    }
    act(() => root.render(<Window />));
    type('90s');
    expect(latest()).toBe(90);
    type('2 min');
    expect(latest()).toBe(120);
    type('1.5m');
    expect(latest()).toBe(90);
    press('Enter');
    expect(shown()).toBe('1.5 min');
  });
});

describe('NumberInput with a unit', () => {
  afterEach(() => document.documentElement.removeAttribute('lang'));

  /** Days in a field, the unit worded for the figure as the settings pages word it. */
  function Days({ unit = en['fieldUnit.days'] }: { unit?: string }) {
    const [value, setValue] = useState(7);
    return (
      <NumberInput
        value={value}
        unit={interpolate(unit, { n: value })}
        min={0}
        max={10}
        step={0.5}
        onValue={(v) => {
          sent.push(v);
          setValue(v);
        }}
      />
    );
  }

  it('shows the unit inside the field and reads it with the figure', () => {
    act(() => root.render(<Days />));
    expect(host.textContent).toContain('days');
    expect(shown()).toBe('7 days');
  });

  it('sends a typed figure as it is, without clamping it', () => {
    act(() => root.render(<Days />));
    type('2.5');
    expect(latest()).toBe(2.5);
    type('12');
    expect(latest()).toBe(12);
  });

  it('names the unit in the form the figure takes', () => {
    document.documentElement.lang = 'en';
    act(() => root.render(<Days />));
    type('1');
    expect(shown()).toBe('1 day');
    type('2');
    expect(shown()).toBe('2 days');
  });

  it('uses the forms of the page language', () => {
    document.documentElement.lang = 'de';
    act(() => root.render(<Days unit={de['fieldUnit.days']} />));
    type('1');
    expect(shown()).toBe('1 Tag');
    type('2');
    expect(shown()).toBe('2 Tage');

    document.documentElement.lang = 'ru';
    act(() => root.render(<Days unit={ru['fieldUnit.days']} />));
    type('1');
    expect(shown()).toBe('1 день');
    type('2');
    expect(shown()).toBe('2 дня');
    type('5');
    expect(shown()).toBe('5 дней');
  });
});

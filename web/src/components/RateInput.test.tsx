// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { setSpeedUnit } from '../lib/speedUnit';
import { RateInput } from './RateInput';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

async function show(bytes: number, onValue = vi.fn()) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <RateInput value={bytes} onValue={onValue} label="Speed limit" />
      </I18nProvider>,
    ),
  );
  return onValue;
}

const input = () => host.querySelector<HTMLInputElement>('input[aria-label="Speed limit"]')!;

function type(value: string) {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input(), value);
  input().dispatchEvent(new Event('input', { bubbles: true }));
}

describe('the rate field', () => {
  it("is GlimStone's rate field and reads a stored limit in MB/s from one megabyte on", async () => {
    await show(1.5 * 1024 * 1024);
    expect(host.querySelector('[data-glim="RateField"]')).not.toBeNull();
    expect(input().value).toBe('1.5');
    expect(host.querySelector('.glim-num-unit')!.textContent).toBe('MB/s');
  });

  it('reads in Mbit/s where speeds are shown in bits, and stores bytes either way', async () => {
    setSpeedUnit('bits');
    const onValue = await show(1_250_000);
    expect(input().value).toBe('10');
    expect(host.querySelector('.glim-num-unit')!.textContent).toBe('Mbit/s');
    await act(async () => type('20'));
    expect(Math.round(onValue.mock.lastCall![0] / 1000)).toBe(2500);
    act(() => setSpeedUnit('bytes'));
  });

  it('shows no limit as an empty field', async () => {
    await show(0);
    expect(input().value).toBe('');
  });

  it('stores what is typed in bytes per second', async () => {
    const onValue = await show(0);
    await act(async () => type('750'));
    expect(onValue).toHaveBeenLastCalledWith(750 * 1024);
    await act(async () => type(''));
    expect(onValue).toHaveBeenLastCalledWith(0);
  });
});

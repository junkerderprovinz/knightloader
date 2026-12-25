// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../lib/i18n';
import { Button, CardFoot, Modal } from './ui';

let host: HTMLDivElement;
let root: Root;

// A row too narrow for its last button until the buttons move closer together.
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.spyOn(Element.prototype, 'getClientRects').mockReturnValue([{}] as unknown as DOMRectList);
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    const wrapped = this.textContent === 'Save' && !this.closest('[data-row-fit]');
    return new DOMRect(0, wrapped ? 40 : 0, 80, 32);
  });
  host = document.body.appendChild(document.createElement('div'));
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const show = (ui: ReactNode) =>
  act(() => root.render(<I18nProvider>{ui}</I18nProvider>));

const buttons = (
  <>
    <Button>Cancel</Button>
    <Button>Save</Button>
  </>
);

describe('a row of buttons short of room', () => {
  it('moves the buttons of a card closer together', () => {
    show(<CardFoot>{buttons}</CardFoot>);
    expect(host.querySelector('.glim-empty-foot')?.getAttribute('data-row-fit')).toBe('tight');
  });

  it('moves the buttons of a window closer together', () => {
    show(
      <Modal title="Rename" onClose={() => {}} footer={buttons}>
        <p>Name</p>
      </Modal>,
    );
    expect(document.querySelector('.glim-modal-foot')?.getAttribute('data-row-fit')).toBe('tight');
  });
});

// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { HEAD_LABEL, useHeadWidths } from './columns';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

it('measures the heads of a language once and hands the widths to the next list at once', async () => {
  const measure = vi
    .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
    .mockImplementation(() => new DOMRect(0, 0, 50, 10));
  const seen: Array<ReturnType<typeof useHeadWidths>> = [];
  function List() {
    seen.push(useHeadWidths());
    return <p className={HEAD_LABEL} />;
  }
  const open = async () => {
    const root = createRoot(document.createElement('div'));
    await act(async () => root.render(<List />));
    await act(async () => root.unmount());
  };

  await open();
  expect(seen[seen.length - 1].name).toBe(66);

  measure.mockClear();
  seen.length = 0;
  await open();
  expect(seen[0].name).toBe(66);
  expect(measure).not.toHaveBeenCalled();
});

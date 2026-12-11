// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { LanguagePicker } from './LanguagePicker';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  localStorage.clear();
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

it('draws the language in force with GlimStone\'s flag', () => {
  act(() =>
    root.render(
      <I18nProvider>
        <LanguagePicker standalone />
      </I18nProvider>,
    ),
  );
  expect(host.querySelector('button .glim-flag[data-flag="gb"]')).not.toBeNull();
});

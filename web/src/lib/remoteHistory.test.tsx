// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { BrowserRouter, Navigate, Route, Routes, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { basePath } from './basePath';
import { keepPageInHistory } from './remoteHistory';

const windowBase = `/remote/${'0a'.repeat(20)}/${'A'.repeat(26)}`;
const native = { pushState: history.pushState, replaceState: history.replaceState };

/** The address rule of a document without an origin, as WebKit applies it. */
function refuseNewAddresses() {
  for (const change of ['pushState', 'replaceState'] as const) {
    history[change] = function (state, unused, url) {
      if (url != null && new URL(url, location.href).href !== location.href) {
        throw new DOMException('Blocked attempt to change session history URL', 'SecurityError');
      }
      native[change].call(history, state, unused);
    };
  }
}

function setBase(href: string) {
  document.head.innerHTML = `<base href="${href}/">`;
}

let go: ReturnType<typeof useNavigate>;
let root: Root | undefined;

const render = () => act(async () => {
  root = createRoot(document.body);
  root.render(<App />);
});
const shown = () => document.body.textContent;

function Settings() {
  go = useNavigate();
  return <p>settings</p>;
}

function App() {
  return (
    <BrowserRouter basename={basePath()}>
      <Routes>
        <Route path="/settings/general" element={<Settings />} />
        <Route path="/downloads" element={<p>downloads</p>} />
        <Route path="*" element={<Navigate to="/settings/general" replace />} />
      </Routes>
    </BrowserRouter>
  );
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  native.replaceState.call(history, null, '', `${windowBase}/`);
  setBase(windowBase);
});

afterEach(async () => {
  await act(async () => root?.unmount());
  root = undefined;
  Object.assign(history, native);
  document.head.innerHTML = '';
  native.replaceState.call(history, null, '', '/');
});

describe('keepPageInHistory', () => {
  it('redirects, goes on and comes back where the browser refuses every new address', async () => {
    refuseNewAddresses();
    keepPageInHistory();
    await render();
    expect(shown()).toBe('settings');

    await act(async () => go('/downloads'));
    expect(shown()).toBe('downloads');
    expect(location.pathname).toBe(`${windowBase}/`);

    await act(async () => {
      history.back();
      await new Promise((done) => addEventListener('popstate', done, { once: true }));
    });
    expect(shown()).toBe('settings');
  });

  it('keeps the page in the address where the browser takes it', async () => {
    keepPageInHistory();
    await render();
    expect(location.pathname).toBe(`${windowBase}/settings/general`);
    expect(history.state.masked).toBeUndefined();
  });

  it('keeps the look the window was opened with in every address', async () => {
    native.replaceState.call(history, null, '', `${windowBase}/#theme=dark&lang=de`);
    keepPageInHistory();
    await render();
    expect(location.hash).toBe('#theme=dark&lang=de');
    await act(async () => go('/downloads#top'));
    expect(location.hash).toBe('#top');
    await act(async () => go('/settings/general'));
    expect(location.pathname + location.hash).toBe(`${windowBase}/settings/general#theme=dark&lang=de`);
  });

  it('leaves the history alone outside a remote window', () => {
    setBase('/kl');
    const push = vi.fn();
    history.pushState = push;
    keepPageInHistory();
    expect(history.pushState).toBe(push);
  });
});

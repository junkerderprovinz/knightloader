/**
 * Catches a Click'n'Load submission inside the page, before it leaves.
 *
 * It runs in the page's main world because only code in that context sees the
 * page's fetch, XHR and forms. The main world has no chrome.* APIs, so every
 * catch goes by postMessage to cnl-relay.js in the isolated world.
 *
 * It runs at document_start, since a patch installed after the site captured
 * `fetch` never fires. The page gets the "success\r\n" a Click'n'Load listener
 * sends (internal/cnl/cnl.go), so the button behaves as always and the user does not
 * click again.
 */
(() => {
  const HOSTS = ['127.0.0.1:9666', 'localhost:9666'];
  const TAG = 'knightloader-cnl';

  // Sites probe for a Click'n'Load listener with
  // <script src="http://127.0.0.1:9666/jdcheck.js"> before they show the button. Declaring the globals here answers
  // every site that reads them; sites that go by the script's onerror are
  // answered by the redirect in cnl-rules.json.
  //
  // The flag cannot be cleared. filecrypt's helper page sets it to false and
  // waits for jdcheck.js to set it again, but its Content-Security-Policy
  // blocks that script before the redirect sees it, so it would wait forever.
  try {
    Object.defineProperty(window, 'jdownloader', { get: () => true, set() {}, configurable: true });
    // Same number internal/cnl/cnl.go serves.
    if (typeof window.version === 'undefined') window.version = '90000';
  } catch {
    // A frame that will not take the property; nothing else depends on it.
  }

  // The jdcheck.js probe goes out, so the redirect in cnl-rules.json answers it
  // and a script element fires its onload.
  const aimedAtCnl = (raw) => {
    try {
      const u = new URL(raw, location.href);
      return HOSTS.includes(u.host) && u.pathname !== '/jdcheck.js';
    } catch {
      return false;
    }
  };

  /** Hands one submission to the isolated world without making the page wait. */
  const hand = (path, fields) => {
    // "*" because location.origin does not match the window's own origin on
    // file:// pages, sandboxed iframes and data: URLs, and the message would be
    // dropped. It only reaches this window, the receiver checks event.source,
    // and the payload is the page's own submission.
    try {
      window.postMessage({ [TAG]: true, path, fields }, '*');
    } catch {
      // Nothing left to try.
    }
  };

  const fieldsFromBody = (body) => {
    const out = {};
    if (!body) return out;
    if (typeof body === 'string') {
      for (const [k, v] of new URLSearchParams(body)) out[k] = v;
      return out;
    }
    // A helper window's URLSearchParams and FormData come from its own realm
    // and fail instanceof, so both are known by their methods.
    if (typeof body.append === 'function' && typeof body.entries === 'function') {
      for (const [k, v] of body.entries()) if (typeof v === 'string') out[k] = v;
    }
    return out;
  };

  // Byte-identical to the Go server's reply.
  const ok = () => new Response('success\r\n', { status: 200, headers: { 'Content-Type': 'text/plain' } });

  // A URL object carries its address in href, a Request in url.
  const targetOf = (input) => (typeof input === 'string' ? input : (input?.url ?? input?.href ?? String(input ?? '')));

  /** The fields of a fetch, which a Request carries in its own body when init has none. */
  const fetchFields = async (input, init) => {
    if (init?.body || typeof input?.clone !== 'function') return fieldsFromBody(init?.body);
    try {
      return fieldsFromBody(await input.clone().formData());
    } catch {
      return fieldsFromBody(await input.clone().text().catch(() => ''));
    }
  };

  const XHR_ANSWER = { readyState: 4, status: 200, responseText: 'success\r\n' };

  /**
   * Patches fetch and XHR in one realm: this window, or a helper window the
   * page opened, which has its own prototypes.
   */
  const patchRequests = (win) => {
    const theirFetch = win.fetch;
    if (typeof theirFetch === 'function') {
      win.fetch = function (input, init) {
        try {
          const url = targetOf(input);
          if (url && aimedAtCnl(url)) {
            const path = new URL(url, location.href).pathname;
            return fetchFields(input, init).then((fields) => {
              hand(path, fields);
              return ok();
            });
          }
        } catch {
          // A bug here must not break the page's own fetch.
        }
        return theirFetch.apply(this, arguments);
      };
    }

    const proto = win.XMLHttpRequest?.prototype;
    const theirOpen = proto?.open;
    const theirSend = proto?.send;
    if (!theirOpen || !theirSend) return;
    proto.open = function (method, url) {
      // A page can reuse one object for its next request, which must reach the
      // network and read its real state again.
      this.__klCnl = undefined;
      for (const key of Object.keys(XHR_ANSWER)) delete this[key];
      try {
        if (url && aimedAtCnl(url)) this.__klCnl = new URL(url, location.href).pathname;
      } catch {
        /* see above */
      }
      return theirOpen.apply(this, arguments);
    };
    proto.send = function (body) {
      if (!this.__klCnl) return theirSend.apply(this, arguments);
      hand(this.__klCnl, fieldsFromBody(body));
      // Complete the request the page waits for, or it reports a failure.
      for (const [key, value] of Object.entries(XHR_ANSWER)) Object.defineProperty(this, key, { value, configurable: true });
      // The events reach the onload and onreadystatechange properties too, so
      // calling those as well would run them twice.
      win.setTimeout(() => {
        try {
          this.dispatchEvent(new win.Event('readystatechange'));
          this.dispatchEvent(new win.Event('load'));
          this.dispatchEvent(new win.Event('loadend'));
        } catch {
          /* the page's own handler threw; not ours to fix */
        }
      }, 0);
    };
  };

  patchRequests(window);

  // form.submit() fires no submit event, and a click on a submit button never
  // calls form.submit(), so both are caught.
  const fieldsFromForm = (form) => {
    const out = {};
    try {
      for (const [k, v] of new FormData(form)) if (typeof v === 'string') out[k] = v;
    } catch {
      /* a form mid-teardown */
    }
    return out;
  };

  const realSubmit = HTMLFormElement.prototype.submit;
  HTMLFormElement.prototype.submit = function () {
    try {
      if (this.action && aimedAtCnl(this.action)) {
        hand(new URL(this.action, location.href).pathname, fieldsFromForm(this));
        return;
      }
    } catch {
      /* fall through to the real submit */
    }
    return realSubmit.apply(this, arguments);
  };

  // Older sites reach port 9666 through window.open, sendBeacon, an element's
  // src or a plain link. The element cases patch the src setter rather than
  // observing the whole document, which is cheaper and catches the assignment
  // itself.

  const realOpen2 = window.open;
  if (typeof realOpen2 === 'function') {
    window.open = function (url, ...rest) {
      try {
        if (url && aimedAtCnl(url)) {
          const u = new URL(url, location.href);
          hand(u.pathname, Object.fromEntries(u.searchParams));
          // null would make the site think the popup was blocked.
          return window;
        }
      } catch {
        /* fall through to the real open */
      }
      const opened = realOpen2.apply(this, arguments);
      // A helper window submits from its own realm, so every opened window is
      // patched, and again on load because navigating brings new prototypes.
      try {
        installInOpened(opened);
        opened?.addEventListener?.('load', () => installInOpened(opened), { once: false });
      } catch {
        /* cross-origin; nothing reachable to patch */
      }
      return opened;
    };
  }

  /**
   * Patches a window the page just opened. A site that opens a helper window on
   * its own domain or about:blank and submits from inside it uses that window's
   * own fetch, XHR and forms, a realm this file never ran in, so the request
   * would reach port 9666 directly instead.
   *
   * Only the three paths a helper window uses are patched. Reaching into a
   * cross-origin window throws, so everything is wrapped. `hand` posts to this
   * window, where the relay listens.
   */
  const installInOpened = (win) => {
    if (!win || win === window) return;
    try {
      // 'load' can fire more than once for one window.
      if (win.__klCnlPatched) return;
      win.__klCnlPatched = true;

      patchRequests(win);

      const theirSubmit = win.HTMLFormElement?.prototype?.submit;
      if (theirSubmit) {
        win.HTMLFormElement.prototype.submit = function () {
          try {
            if (this.action && aimedAtCnl(this.action)) {
              hand(new URL(this.action, location.href).pathname, fieldsFromForm(this));
              return;
            }
          } catch {
            /* fall through */
          }
          return theirSubmit.apply(this, arguments);
        };
      }

      win.addEventListener(
        'submit',
        (e) => {
          try {
            const form = e.target;
            if (form?.action && aimedAtCnl(form.action)) {
              e.preventDefault();
              e.stopPropagation();
              hand(new URL(form.action, location.href).pathname, fieldsFromForm(form));
            }
          } catch {
            /* fall through */
          }
        },
        true,
      );
    } catch {
      // Cross-origin, or the window closed in the meantime.
    }
  };

  if (navigator.sendBeacon) {
    const realBeacon = navigator.sendBeacon.bind(navigator);
    navigator.sendBeacon = function (url, data) {
      try {
        if (url && aimedAtCnl(url)) {
          hand(new URL(url, location.href).pathname, fieldsFromBody(data));
          return true;
        }
      } catch {
        /* fall through */
      }
      return realBeacon(url, data);
    };
  }

  // An <iframe>, <img> or <script> pointed at the port sends the GET
  // "/flash/add" ping.
  for (const [Ctor, name] of [
    [window.HTMLIFrameElement, 'HTMLIFrameElement'],
    [window.HTMLImageElement, 'HTMLImageElement'],
    [window.HTMLScriptElement, 'HTMLScriptElement'],
  ]) {
    try {
      const desc = Ctor && Object.getOwnPropertyDescriptor(Ctor.prototype, 'src');
      if (!desc?.set) continue;
      Object.defineProperty(Ctor.prototype, 'src', {
        ...desc,
        set(value) {
          try {
            if (value && aimedAtCnl(value)) {
              const u = new URL(value, location.href);
              hand(u.pathname, Object.fromEntries(u.searchParams));
              // Left unset: the port has no listener, so it would only log an
              // error.
              return;
            }
          } catch {
            /* fall through to the real setter */
          }
          desc.set.call(this, value);
        },
      });
    } catch {
      // This prototype cannot be redefined; the other paths still work.
      void name;
    }
  }

  // A plain <a href="http://127.0.0.1:9666/flash/add?...">. Capture phase so the
  // page's own handler cannot stop it first.
  document.addEventListener(
    'click',
    (e) => {
      try {
        const a = e.target?.closest?.('a[href]');
        if (!a || !aimedAtCnl(a.href)) return;
        const u = new URL(a.href, location.href);
        hand(u.pathname, Object.fromEntries(u.searchParams));
        e.preventDefault();
        e.stopPropagation();
      } catch {
        /* let the click through rather than swallow it */
      }
    },
    true,
  );

  document.addEventListener(
    'submit',
    (e) => {
      try {
        const form = e.target;
        if (form?.action && aimedAtCnl(form.action)) {
          e.preventDefault();
          e.stopPropagation();
          hand(new URL(form.action, location.href).pathname, fieldsFromForm(form));
        }
      } catch {
        /* never block a submission we failed to understand */
      }
    },
    true,
  );
})();

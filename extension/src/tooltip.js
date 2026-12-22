/**
 * The tooltip and info bubble engine, ported from glimstone's
 * packages/core/src/tooltip.ts. The one addition is closing when the trigger leaves the page, the rule
 * packages/react/src/useTipBubble.tsx keeps for a component framework.
 *
 * One floating bubble, a direct child of <body>, serves every tooltip and "(i)"
 * icon, so no `overflow: hidden` on a card can clip it. It is clamped into the
 * viewport, flips above when opening below would clip, and its arrow follows
 * the trigger's centre.
 */
(() => {
  const BUBBLE_ID = 'glim-bubble';
  // Long enough to read the longest refusal reason twice.
  const FLASH_MS = 6000;
  // How long the pointer rests on a control before its tooltip opens, and how
  // soon after one closes the next opens without the wait, so running along a
  // row of controls reads each tip at once.
  const TOOLTIP_DELAY_MS = 500;
  const TOOLTIP_SKIP_MS = 300;
  let lastTipClose = -Infinity;
  let restTimer = 0;
  let currentTrigger = null;
  // A flashed bubble answers a press, so it stays when the pointer or focus
  // moves on.
  let pinned = false;
  let flashTimer = 0;
  let wired = false;
  // Whether the last input was a pointer rather than a key. Focus that follows
  // a press is a side effect (the click itself, or a dialog handing focus back
  // to its opener), so it must not open the bubble.
  let pointerWasLast = false;

  // Only a control's native title is turned into a bubble (GlimStone 3.7.0).
  // A title on structure, such as a card or a list, can be data another
  // script reads.
  const TITLED_CONTROL = [
    'button', 'a', 'input', 'select', 'textarea', 'summary', 'img', 'svg', 'i',
    '[role="button"]', '[role="link"]', '[role="tab"]', '[role="switch"]', '[tabindex]',
  ]
    .map((s) => `${s}[title]`)
    .join(', ');

  function bubbleEl() {
    let el = document.getElementById(BUBBLE_ID);
    if (!el) {
      el = document.createElement('div');
      el.id = BUBBLE_ID;
      el.className = 'glim-bubble';
      el.style.display = 'none';
      document.body.appendChild(el);
    }
    return el;
  }

  function hide() {
    clearTimeout(restTimer);
    const el = document.getElementById(BUBBLE_ID);
    if (el && el.style.display !== 'none') {
      el.style.display = 'none';
      el.removeAttribute('role');
      if (el.classList.contains('glim-bubble--tip')) lastTipClose = performance.now();
    }
    currentTrigger = null;
    pinned = false;
    clearTimeout(flashTimer);
  }

  // A tooltip names a control and an info bubble explains, so the "(i)" and a
  // refusal's reason get the roomier bubble.
  function show(trigger, tip = trigger.getAttribute('data-tip'), explains = trigger.classList.contains('glim-info-icon')) {
    if (!tip) return;
    const el = bubbleEl();
    const rect = trigger.getBoundingClientRect();
    el.textContent = tip;
    el.classList.toggle('glim-bubble--info', explains);
    el.classList.toggle('glim-bubble--tip', !explains);
    // Shown before measuring: offsetWidth/Height only resolve while the
    // element is actually laid out.
    el.style.display = 'block';
    const vw = document.documentElement.clientWidth || window.innerWidth;
    const vh = document.documentElement.clientHeight || window.innerHeight;
    const w = el.offsetWidth;
    const h = el.offsetHeight;
    const cx = rect.left + rect.width / 2;
    // Clamped so an icon near either edge does not push the bubble off-screen.
    const x = Math.max(8 + w / 2, Math.min(vw - 8 - w / 2, cx));
    el.style.left = `${x}px`;
    // Flips above only when below would clip and there is room above.
    const above = rect.bottom + 8 + h > vh && rect.top - 8 - h >= 0;
    el.classList.toggle('glim-bubble--above', above);
    el.style.top = `${above ? rect.top - 8 - h : rect.bottom + 8}px`;
    el.style.setProperty('--glim-tip-ax', `${Math.max(10, Math.min(w - 10, cx - (x - w / 2)))}px`);
  }

  /**
   * Wires the delegated listeners once for the whole document. Anything with
   * `data-tip` shows the bubble on hover or focus; a stray native `title` on a
   * control is upgraded to `data-tip` on its first hover and the native
   * attribute removed, so the browser's own balloon never fires alongside it.
   */
  function wireTooltips() {
    if (wired) return;
    wired = true;

    function over(event) {
      if (event.type === 'focusin' && pointerWasLast) return;
      const target = event.target;
      if (!(target instanceof Element)) return;
      const trigger = target.closest(`[data-tip], ${TITLED_CONTROL}`);
      if (!trigger) return;
      if (!trigger.getAttribute('data-tip')) {
        const native = trigger.getAttribute('title');
        if (native && native.trim()) {
          trigger.setAttribute('data-tip', native);
          trigger.removeAttribute('title');
        } else {
          return;
        }
      }
      if (trigger === currentTrigger) return;
      hide();
      currentTrigger = trigger;
      // A control's tooltip waits for the pointer to rest; focus and the "(i)"
      // answer at once.
      const waits = event.type === 'mouseover' && !trigger.classList.contains('glim-info-icon');
      const ms = waits && performance.now() - lastTipClose >= TOOLTIP_SKIP_MS ? TOOLTIP_DELAY_MS : 0;
      if (ms) restTimer = setTimeout(() => currentTrigger === trigger && show(trigger), ms);
      else show(trigger);
    }

    function out(event) {
      if (!currentTrigger || pinned) return;
      const to = event.relatedTarget;
      if (to instanceof Node && currentTrigger.contains(to)) return;
      hide();
    }

    document.addEventListener('mouseover', over);
    document.addEventListener('mouseout', out);
    document.addEventListener('focusin', over);
    document.addEventListener('focusout', out);
    // A press means the person is acting, not reading, except on an "(i)",
    // which is there to be read.
    document.addEventListener(
      'pointerdown',
      (event) => {
        pointerWasLast = true;
        const info = event.target instanceof Element ? event.target.closest('.glim-info-icon[data-tip]') : null;
        if (!info) return hide();
        clearTimeout(restTimer);
        if (info !== currentTrigger || bubbleEl().style.display === 'none') show(info);
        currentTrigger = info;
        pinned = true;
      },
      true,
    );
    document.addEventListener('keydown', () => (pointerWasLast = false), true);
    // Capture, so scrolling an inner container also hides the fixed bubble.
    window.addEventListener('scroll', hide, true);
    // Escape hides the tip but keeps focus on the trigger. An (i) is caught on
    // the way down and the key goes no further, so the first press closes its
    // bubble and leaves the window around it open.
    document.addEventListener(
      'keydown',
      (event) => {
        if (event.key !== 'Escape' || !currentTrigger) return;
        if (currentTrigger.classList.contains('glim-info-icon')) event.stopPropagation();
        hide();
      },
      true,
    );
    // The pages redraw rows and swatches by replacing them, and a trigger taken
    // out of the page fires neither mouseout nor focusout, so its bubble would
    // stay up for good.
    new MutationObserver(() => {
      if (currentTrigger && !currentTrigger.isConnected) hide();
    }).observe(document.body, { childList: true, subtree: true });
  }

  /**
   * The "(i)" trigger. `text` is both the bubble's content and the icon's
   * accessible name, set together so a language switch changes both.
   */
  function infoIcon(text) {
    const span = document.createElement('span');
    span.className = 'glim-info-icon';
    span.innerHTML =
      '<svg viewBox="0 0 16 16" fill="none" aria-hidden="true">' +
      '<path class="glim-glyph-filled" fill="currentColor" fill-rule="evenodd" d="M0 0h16v16H0ZM8 3.5a1 1 0 1 0 0 2a1 1 0 1 0 0-2ZM7.2 7.6a.8.8 0 0 1 1.6 0v3.4a.8.8 0 0 1-1.6 0Z"/>' +
      '<g class="glim-glyph-line"><circle cx="8" cy="4.6" r="0.9" fill="currentColor"/>' +
      '<path d="M8 7v4.4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/></g></svg>';
    span.setAttribute('data-tip', text);
    // A bare span may not carry a name, so it says what it is.
    span.setAttribute('role', 'img');
    span.setAttribute('aria-label', text);
    span.tabIndex = 0;
    return span;
  }

  /**
   * setInfo puts or updates the info icon on a card heading, where every
   * explanation on the page lives. applyStaticText() calls it again on each
   * language change, so it reuses an existing icon.
   */
  function setInfo(headingId, text) {
    const heading = document.getElementById(headingId);
    if (!heading) return;
    const existing = heading.querySelector('.glim-info-icon');
    if (existing) {
      existing.setAttribute('data-tip', text);
      existing.setAttribute('aria-label', text);
      return;
    }
    heading.appendChild(infoIcon(text));
  }

  /**
   * refreshTip re-reads a trigger's `data-tip` while its bubble is open, for a
   * control whose tip changes when pressed, such as the reveal eye. With the
   * keyboard the bubble is already open when Enter runs the click handler.
   */
  function refreshTip(el) {
    if (currentTrigger === el && bubbleEl().style.display !== 'none') show(el);
  }

  /**
   * flashTip opens the bubble at a control that refused a press, with the
   * reason as its text. The next press, Escape, a scroll or FLASH_MS close it.
   * The role lets a screen reader read the reason the eye finds in the bubble.
   */
  function flashTip(trigger, text) {
    hide();
    bubbleEl().setAttribute('role', 'status');
    currentTrigger = trigger;
    pinned = true;
    show(trigger, text, true);
    flashTimer = setTimeout(hide, FLASH_MS);
  }

  window.wireTooltips = wireTooltips;
  window.glimInfoIcon = infoIcon;
  window.glimSetInfo = setInfo;
  window.glimRefreshTip = refreshTip;
  window.glimFlashTip = flashTip;
})();

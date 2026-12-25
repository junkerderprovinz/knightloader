// Shared by background.js (importScripts), popup.js, picker.js and options.js
// (<script> tag): the instance card, the language listbox and the other pieces
// more than one page draws, so the pages stay alike.

/**
 * deploymentLabel names what an instance is, since there is no address to
 * show. The keys are written out because check-locales.mjs cannot see a key
 * assembled at runtime.
 */
function deploymentLabel(dep) {
  if (dep === 'desktop') return t('picker.deployment.desktop');
  if (dep === 'container') return t('picker.deployment.container');
  if (dep === 'server') return t('picker.deployment.server');
  return t('picker.viaRelay');
}

/**
 * replay plays a one-shot animation class again, also on an element that still
 * has it. Removing and re-adding the class in one frame does not restart an
 * animation, and cloning the node would drop its listeners, so a forced reflow
 * sits in between. The class goes once its own animation ends; one that ends
 * inside the element, such as a checkmark being drawn, does not count.
 */
function replay(el, cls) {
  if (!el) return;
  el.classList.remove(cls);
  // Reading a layout property flushes the class removal.
  void el.offsetWidth;
  el.classList.add(cls);
  const done = (event) => {
    if (event.target !== el) return;
    el.removeEventListener('animationend', done);
    el.classList.remove(cls);
  };
  el.addEventListener('animationend', done);
}

/**
 * shake plays GlimStone's failure feedback on the control that was clicked,
 * and confirmPulse its success pulse. An action either fails or succeeds, and
 * each takes the other's class away, since two animation rules on one element
 * would let only one of them play.
 */
function shake(el) {
  el?.classList.remove('glim-confirm');
  replay(el, 'glim-shake');
}

function confirmPulse(el) {
  el?.classList.remove('glim-shake');
  replay(el, 'glim-confirm');
}

/** A motion dial's current duration in milliseconds, 0 where the level sets none. */
function motionMs(dial) {
  const value = getComputedStyle(document.documentElement).getPropertyValue(dial).trim();
  if (value.endsWith('ms')) return parseFloat(value) || 0;
  return parseFloat(value) * 1000 || 0;
}

/**
 * staggerRows gives list rows GlimStone's staggered entrance the first time
 * their key is drawn. `rows` are [key, element] pairs. The lists here are drawn
 * afresh on every update, the popup's every two seconds, so `starts` keeps the
 * moment each row's entrance began, and a row drawn again carries on from
 * there, or stands finished once that is past.
 */
function staggerRows(starts, rows) {
  const now = performance.now();
  const step = motionMs('--motion-stagger-step');
  const cap = motionMs('--motion-stagger-cap');
  let arriving = 0;
  for (const [key, row] of rows) {
    if (!starts.has(key)) starts.set(key, now + Math.min(arriving++ * step, cap));
    row.classList.add('glim-stagger-row');
    row.style.animationDelay = `${starts.get(key) - now}ms`;
  }
}

/**
 * instanceCard draws one instance as the web UI's Instances tab does: the mark
 * along the left edge, the name, what it is, and a badge for the default.
 *
 * `onPick` makes the card the chooser for this send. `onSetDefault` sits in the
 * right-click menu, since the default is set once and a button on every card
 * would be louder than it deserves. `index` is the card's palette position.
 */
function instanceCard(inst, { index, isDefault, isChosen, onPick, onSetDefault, status, onOpen }) {
  // A div, since the card holds buttons and a button inside a button is
  // dropped by browsers. A pickable card gets the radio role and its keyboard
  // handling instead.
  const card = document.createElement('div');
  card.className = 'glim-instance';
  card.dataset.instanceId = inst.instanceId;
  if (onPick) {
    card.setAttribute('role', 'radio');
    card.setAttribute('aria-checked', String(!!isChosen));
    // aria-checked is for screen readers; .glim-active lets the reactive
    // rainbow colour the chosen card at rest, not only on hover.
    card.classList.toggle('glim-active', !!isChosen);
    card.tabIndex = 0;
  }
  if (typeof index === 'number') setHue(card, index);

  const mark = cardMark();

  const body = document.createElement('span');
  body.className = 'glim-instance-body';
  const name = document.createElement('span');
  name.className = 'glim-instance-name';
  name.textContent = instanceLabel(inst);
  const what = document.createElement('span');
  what.className = 'glim-instance-what';
  what.textContent = deploymentLabel(inst.deployment);

  // The status badge shares the name's line. `undefined` means the caller did
  // not ask, and a card that never checked must not claim to be online. A
  // locked desktop app answers and waits for its owner, which is no fault.
  const locked = status === null && inst.refusal === 'refusal.desktopLocked';
  if (status !== undefined) {
    const top = document.createElement('span');
    top.className = 'glim-instance-top';
    const badge = document.createElement('span');
    if (locked) {
      badge.className = 'glim-status glim-status--wait';
      badge.textContent = t('instance.locked');
    } else {
      badge.className = status === null ? 'glim-status glim-status--off' : 'glim-status glim-status--on';
      badge.textContent = t(status === null ? 'instance.notReachable' : 'instance.connected');
    }
    top.append(name, badge);
    body.append(top, what);
  } else {
    body.append(name, what);
  }

  // What the instance is doing. The popup does not ask, so it stays fast;
  // null means it asked and got no answer.
  if (status !== undefined) {
    const line = document.createElement('span');
    line.className = 'glim-instance-stats glim-num';
    line.textContent = locked ? t('refusal.desktopLocked') : status === null ? t('instance.notReachable') : statusLine(status);
    if (status === null) line.classList.add('glim-instance-stats--off');
    if (status && downloading(status)) livePulse(line);
    body.appendChild(line);
  }

  card.append(mark, body);

  if (isDefault) {
    const badge = document.createElement('span');
    badge.className = 'glim-instance-badge';
    badge.textContent = t('options.defaultBadge');
    card.appendChild(badge);
  }

  // The popup links to each instance's web interface, which is where its
  // queue is run; the extension only hands links over. The options page sets
  // the group up and only lists it.
  if (onOpen) {
    const actions = document.createElement('span');
    actions.className = 'glim-instance-actions';
    // Disabled rather than hidden without an address, so every card has the
    // same control.
    const url = status?.webUrl ?? '';
    // 16px, half the square (GlimStone 1.8.0).
    actions.appendChild(squareAction(glimGlyph('IconExternalLink', 16), t('instance.open'), !url, (el) => onOpen(inst, url, el)));
    card.appendChild(actions);
  }

  if (onPick) {
    card.addEventListener('click', (e) => {
      // Pressing an action must not also change where the next send goes.
      if (e.target.closest('.glim-instance-actions')) return;
      onPick(inst);
    });
    card.addEventListener('keydown', (e) => {
      if (e.key === ' ' || e.key === 'Enter') {
        e.preventDefault();
        onPick(inst);
      }
    });
  }
  if (onSetDefault) {
    card.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      openInstanceMenu(e, inst, isDefault, onSetDefault);
    });
  }
  return card;
}

/**
 * deviceCard draws one phone or browser of the group (GET /api/group/apps) as
 * the web UI's AppCard does, without actions, since the settings page does not
 * operate devices. `own` marks this browser.
 */
function deviceCard(app, { index, own }) {
  const card = document.createElement('div');
  card.className = 'glim-instance';
  card.dataset.instanceId = app.id;
  if (typeof index === 'number') setHue(card, index);

  const mark = cardMark();

  const body = document.createElement('span');
  body.className = 'glim-instance-body';
  const top = document.createElement('span');
  top.className = 'glim-instance-top';
  const name = document.createElement('span');
  name.className = 'glim-instance-name';
  name.textContent = app.name?.trim() || app.id.slice(0, 16);
  const badge = document.createElement('span');
  top.append(name, badge);
  // A browser opens a session only while it is used, so one that is approved
  // reads as paired rather than as gone.
  if (app.connected) {
    badge.className = 'glim-status glim-status--on';
    badge.textContent = t('instance.connected');
  } else if (app.approved === false) {
    badge.className = 'glim-status glim-status--wait';
    badge.textContent = t('device.pending');
  } else if (app.deployment === 'extension') {
    badge.className = 'glim-status glim-status--on';
    badge.textContent = t('device.paired');
    top.appendChild(glimInfoIcon(t('device.pairedTip')));
  } else {
    notReachableBadge(badge);
  }

  const what = document.createElement('span');
  what.className = 'glim-instance-what';
  what.textContent = app.deployment === 'extension' ? t('device.kindExtension') : t('device.kindMobile');
  body.append(top, what);
  if (app.lastSeen > 0) body.appendChild(lastSeenLine(app.lastSeen));

  card.append(mark, body);
  if (own) {
    const self = document.createElement('span');
    self.className = 'glim-instance-badge';
    self.textContent = t('device.thisDevice');
    card.appendChild(self);
  }
  return card;
}

/**
 * awayCard draws an instance approved in the group that is not there now, such
 * as a desktop app that was closed, as the web UI's AwayCard does: what it last
 * said it is and when it was last seen. It takes no send until it is back.
 */
function awayCard(member, { index }) {
  const card = document.createElement('div');
  card.className = 'glim-instance';
  card.dataset.instanceId = member.id;
  if (typeof index === 'number') setHue(card, index);

  const body = document.createElement('span');
  body.className = 'glim-instance-body';
  const top = document.createElement('span');
  top.className = 'glim-instance-top';
  const name = document.createElement('span');
  name.className = 'glim-instance-name';
  name.textContent = instanceLabel({ name: member.name, instanceId: member.id });
  const badge = document.createElement('span');
  notReachableBadge(badge);
  top.append(name, badge);
  const what = document.createElement('span');
  what.className = 'glim-instance-what';
  what.textContent = deploymentLabel(member.deployment);
  body.append(top, what);
  if (member.lastSeen > 0) body.appendChild(lastSeenLine(member.lastSeen));

  card.append(cardMark(), body);
  return card;
}

/**
 * behindList draws the devices that stayed on the old phrase when the group
 * moved into a fortress, as one quiet list under the cards, by name and kind
 * only. Taking one out is left to an instance's web interface, since the
 * extension cannot remove members.
 */
function behindList(devices) {
  const section = document.createElement('div');
  section.className = 'behind';
  const title = document.createElement('p');
  title.className = 'behind-title glim-eyebrow';
  title.append(document.createTextNode(t('options.groupBehind')), glimInfoIcon(t('options.groupBehindTip')));
  const rows = document.createElement('ul');
  rows.className = 'behind-list glim-well';
  for (const device of devices) {
    const row = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'glim-instance-name';
    name.textContent = device.name?.trim() || device.id.slice(0, 16);
    const what = document.createElement('span');
    what.className = 'glim-instance-what';
    what.textContent = behindKind(device);
    row.append(name, what);
    rows.appendChild(row);
  }
  section.append(title, rows);
  return section;
}

/** The keys are written out for check-locales.mjs. */
function behindKind(device) {
  if (device.kind === 'mobile') return t('device.kindMobile');
  if (device.kind === 'extension') return t('device.kindExtension');
  return deploymentLabel(device.deployment);
}

/** The logo along a card's start edge. */
function cardMark() {
  const mark = document.createElement('span');
  mark.className = 'glim-instance-mark';
  const logo = document.createElement('img');
  logo.src = 'logo.svg';
  logo.alt = '';
  logo.setAttribute('aria-hidden', 'true');
  mark.appendChild(logo);
  return mark;
}

/** Grey rather than red, since being closed or away is no fault. */
function notReachableBadge(badge) {
  badge.className = 'glim-status glim-status--idle';
  badge.textContent = t('instance.notReachable');
}

function lastSeenLine(unix) {
  const seen = document.createElement('span');
  seen.className = 'glim-instance-stats';
  const when = new Date(unix * 1000).toLocaleString(currentLanguage(), { dateStyle: 'medium', timeStyle: 'short' });
  seen.textContent = t('device.lastSeen', { time: when });
  return seen;
}

function squareAction(icon, label, disabled, onClick) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'glim-square glim-btn-neutral';
  b.disabled = !!disabled;
  b.setAttribute('aria-label', label);
  b.setAttribute('data-tip', label);
  b.appendChild(icon);
  // The button passes itself so a failure shakes the clicked node, since the
  // card is rebuilt on every render.
  b.addEventListener('click', () => onClick(b));
  return b;
}

/**
 * statusLine turns the two queue readings into one line of standalone status
 * words and counters, which read correctly in every language where a sentence
 * such as "3 running" would not.
 */
function statusLine(s) {
  const q = s.queue ?? {};
  const c = s.counters ?? {};
  const parts = [];
  if (q.halted) parts.push(t('instance.paused'));
  else if (downloading(s)) parts.push(t('instance.running'));
  else if ((c.files ?? 0) > 0) parts.push(t('instance.queued'));

  // The file count is shown even at zero, so the card keeps its height when a
  // download appears.
  parts.push(`${c.files ?? 0} ${tn('instance.files', c.files ?? 0)}`);
  if ((c.remaining ?? 0) > 0) parts.push(`${fmtBytes(c.remaining)} ${t('instance.left')}`);
  if ((c.speed ?? 0) > 0) parts.push(fmtRate(c.speed));
  return parts.join(' · ');
}

/** Whether an instance is downloading, the status line's "running". */
function downloading(s) {
  return !s.queue?.halted && (s.counters?.running ?? s.queue?.running ?? 0) > 0;
}

/**
 * livePulse marks a line as in progress with GlimStone's `.glim-live` pulse.
 * The popup draws its cards afresh every two seconds, so the pulse starts at
 * the phase one clock gives every line rather than at full strength each time.
 */
function livePulse(el) {
  el.classList.add('glim-live');
  const period = motionMs('--motion-pulse-dur');
  if (period > 0) el.style.animationDelay = `-${Math.round(performance.now() % period)}ms`;
}

const SIZE_UNITS = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'];
const BIT_RATES = ['bit/s', 'Kbit/s', 'Mbit/s', 'Gbit/s'];

/** GlimStone's KB beside MB: the k of a two-letter unit such as kB or кБ, not that of a word written out. */
const SHORT_K = /(^|\P{L})[kк](?=\p{L}(?!\p{L}))/u;

/** figure steps n into one of `units`, as GlimStone's formatFileSize and formatRate do. */
function figure(n, step, units) {
  let unit = 0;
  let value = Number.isFinite(n) && n > 0 ? n : 0;
  while (value >= step && unit < units - 1) {
    value /= step;
    unit++;
  }
  return { value, unit, digits: { maximumFractionDigits: unit === 0 || value >= 100 ? 0 : 1 } };
}

/** A size as the web UI shows it: steps of 1024 in the extension's language. */
function fmtBytes(n) {
  const { value, unit, digits } = figure(n, 1024, SIZE_UNITS.length);
  const size = new Intl.NumberFormat(currentLanguage(), { style: 'unit', unit: SIZE_UNITS[unit], unitDisplay: 'short', ...digits }).format(value);
  return unit === 1 ? size.replace(SHORT_K, (k) => k.toUpperCase()) : size;
}

/** A speed as a size a second, or in bits where the followed look says so (applySpeedUnit). */
function fmtRate(n) {
  if (document.documentElement.dataset.speedUnit !== 'bits') return `${fmtBytes(n)}/s`;
  const { value, unit, digits } = figure(n * 8, 1000, BIT_RATES.length);
  return `${new Intl.NumberFormat(currentLanguage(), digits).format(value)} ${BIT_RATES[unit]}`;
}

/**
 * The card's right-click menu. It has one entry, and the entry explains what
 * the default is. A second right-click replaces the menu; a click outside,
 * Escape or a scroll closes it.
 */
function openInstanceMenu(event, inst, isDefault, onSetDefault) {
  closeInstanceMenu();
  const menu = document.createElement('div');
  menu.className = 'glim-menu';
  menu.id = 'glim-instance-menu';

  const item = document.createElement('button');
  item.type = 'button';
  item.textContent = isDefault ? t('options.alreadyDefault') : t('options.makeDefault');
  item.disabled = !!isDefault;
  item.addEventListener('click', async () => {
    closeInstanceMenu();
    await onSetDefault(inst);
  });
  menu.appendChild(item);

  document.body.appendChild(menu);
  // Measured once in the DOM, then clamped into the small popup window.
  const r = menu.getBoundingClientRect();
  // On a right-to-left page the menu hangs to the left of the pointer. left
  // and top stay physical because pointer coordinates are.
  const rtl = document.documentElement.dir === 'rtl';
  const anchorX = rtl ? event.clientX - r.width : event.clientX;
  const x = Math.min(anchorX, document.documentElement.clientWidth - r.width - 8);
  const y = Math.min(event.clientY, document.documentElement.clientHeight - r.height - 8);
  menu.style.left = `${Math.max(8, x)}px`;
  menu.style.top = `${Math.max(8, y)}px`;

  setTimeout(() => {
    // Only presses outside close it; otherwise pressing the entry would remove
    // the menu before the click lands.
    document.addEventListener('pointerdown', onMenuPointerDown, true);
    document.addEventListener('keydown', escInstanceMenu);
    window.addEventListener('scroll', closeInstanceMenu, { once: true, capture: true });
  }, 0);
}

function onMenuPointerDown(e) {
  const menu = document.getElementById('glim-instance-menu');
  if (menu && !menu.contains(e.target)) closeInstanceMenu();
}

function escInstanceMenu(e) {
  if (e.key === 'Escape') closeInstanceMenu();
}

function closeInstanceMenu() {
  document.getElementById('glim-instance-menu')?.remove();
  document.removeEventListener('keydown', escInstanceMenu);
  document.removeEventListener('pointerdown', onMenuPointerDown, true);
}

/**
 * listbox builds the language picker, since a native <option> cannot show a
 * flag. `options` are { value, label, flag }; the flag is a `fi fi-XX` span
 * from the same stylesheet the web UI uses.
 */
function listbox(host, options, current, onPick) {
  host.innerHTML = '';
  const chosen = options.find((o) => o.value === current) ?? options[0];

  const trigger = document.createElement('button');
  trigger.type = 'button';
  trigger.className = 'glim-listbox-trigger';
  trigger.setAttribute('aria-haspopup', 'listbox');
  trigger.setAttribute('aria-expanded', 'false');
  const flag = document.createElement('span');
  flag.className = `fi fi-${chosen.flag}`;
  const label = document.createElement('span');
  label.textContent = chosen.label;
  const caret = document.createElement('span');
  caret.className = 'glim-listbox-caret';
  caret.textContent = '▾';
  trigger.append(flag, label, caret);
  host.appendChild(trigger);

  let menu = null;
  const close = () => {
    menu?.remove();
    menu = null;
    trigger.setAttribute('aria-expanded', 'false');
  };
  const open = () => {
    if (menu) return close();
    menu = document.createElement('div');
    menu.className = 'glim-listbox-menu';
    menu.setAttribute('role', 'listbox');
    for (const o of options) {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'glim-listbox-option';
      b.setAttribute('role', 'option');
      b.setAttribute('aria-selected', String(o.value === current));
      const f = document.createElement('span');
      f.className = `fi fi-${o.flag}`;
      const l = document.createElement('span');
      l.textContent = o.label;
      b.append(f, l);
      b.addEventListener('click', () => {
        close();
        onPick(o.value);
      });
      menu.appendChild(b);
    }
    host.appendChild(menu);
    trigger.setAttribute('aria-expanded', 'true');
    // Opens scrolled to the current choice.
    menu.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' });
    setTimeout(() => {
      document.addEventListener('pointerdown', onAway);
      document.addEventListener('keydown', onEsc);
    }, 0);
  };
  const onAway = (e) => {
    if (!host.contains(e.target)) {
      close();
      document.removeEventListener('pointerdown', onAway);
      document.removeEventListener('keydown', onEsc);
    }
  };
  const onEsc = (e) => {
    if (e.key === 'Escape') {
      close();
      trigger.focus();
      document.removeEventListener('pointerdown', onAway);
      document.removeEventListener('keydown', onEsc);
    }
  };
  trigger.addEventListener('click', open);

  /**
   * The wheel changes the choice without opening the list (GlimStone rule 14),
   * but only while the trigger has focus, as the number fields do: on hover
   * alone, scrolling the page past it would switch the language. `passive:
   * false` so preventDefault keeps the page from scrolling at the same time. It
   * stops at both ends rather than wrapping.
   */
  trigger.addEventListener(
    'wheel',
    (event) => {
      if (document.activeElement !== trigger || event.deltaY === 0 || options.length < 2) return;
      event.preventDefault();
      const at = options.findIndex((o) => o.value === chosen.value);
      const next = Math.min(options.length - 1, Math.max(0, at + (event.deltaY > 0 ? 1 : -1)));
      if (next === at) return;
      close();
      onPick(options[next].value);
    },
    { passive: false },
  );
}

/**
 * The translation key for the popup's send button, given what is parked: the
 * current tab when nothing is, otherwise a right-clicked link, image or
 * selection, a video from the button on its player, or a caught Click'n'Load
 * batch. A payload without `kind` keeps the page label.
 */
function sendLabelKey(pending) {
  if (!pending) return 'popup.send';
  if (pending.origin === 'cnl') return 'popup.sendLinks';
  switch (pending.payload?.kind) {
    case 'link':
      return 'popup.sendLink';
    case 'image':
      return 'popup.sendImage';
    case 'selection':
      return 'popup.sendSelection';
    case 'video':
      return 'popup.sendVideo';
    default:
      return 'popup.send';
  }
}

/**
 * joinCnlBatches is a parked Click'n'Load batch with a later one added. Some
 * sites post their links in more than one submission, the first part alone and
 * the rest after it, and the later post must not replace the earlier one.
 */
function joinCnlBatches(held, next) {
  const lines = [held.text, next.text].flatMap((t) => String(t ?? '').split('\n')).filter(Boolean);
  const passwords = [...new Set([...(held.passwords ?? []), ...(next.passwords ?? [])])];
  return { ...held, text: [...new Set(lines)].join('\n'), title: held.title || next.title, ...(passwords.length && { passwords }) };
}

/**
 * How long a caught Click'n'Load batch waits before it sends itself, in
 * seconds; 0 means ask. The value is clamped on read too, so a hand-edited one
 * cannot park the popup for an hour.
 */
const CNL_COUNTDOWN_DEFAULT = 5;
const CNL_COUNTDOWN_MAX = 60;

async function readCnlCountdown() {
  try {
    const { cnlCountdown } = await chrome.storage.local.get('cnlCountdown');
    const n = Number(cnlCountdown);
    if (!Number.isFinite(n) || n < 0) return CNL_COUNTDOWN_DEFAULT;
    return Math.min(Math.round(n), CNL_COUNTDOWN_MAX);
  } catch {
    return CNL_COUNTDOWN_DEFAULT;
  }
}

async function writeCnlCountdown(seconds) {
  const n = Number(seconds);
  const safe = !Number.isFinite(n) || n < 0 ? CNL_COUNTDOWN_DEFAULT : Math.min(Math.round(n), CNL_COUNTDOWN_MAX);
  await chrome.storage.local.set({ cnlCountdown: safe });
  return safe;
}

/**
 * The site access Click'n'Load runs on. A button can sit on any site, and the
 * jdcheck.js redirect needs access to the page that asks as well as to the
 * port. It is optional, so the browser asks when the switch is turned on.
 */
const CNL_ACCESS = { origins: ['<all_urls>'] };

/**
 * Click'n'Load's state. `wanted` is the stored switch, where nothing stored
 * means on; `on` also needs the access, which the browser can withhold or take
 * back at any time. Wanted without access is the state the options page offers
 * to fix with one click, and the popup points there.
 */
async function cnlState() {
  const { cnlEnabled } = await chrome.storage.local.get('cnlEnabled');
  const wanted = cnlEnabled !== false;
  return { wanted, on: wanted && (await chrome.permissions.contains(CNL_ACCESS)) };
}

/**
 * Asks for the access and stores the answer as the switch, so a refusal leaves
 * Click'n'Load off rather than waiting. The request has to come before any
 * other await, while the click still counts as a user gesture; Firefox refuses
 * it otherwise.
 */
async function requestCnlAccess() {
  // It rejects instead of answering false when the gesture is gone or another
  // request is still open.
  const granted = await chrome.permissions.request(CNL_ACCESS).catch(() => false);
  await chrome.storage.local.set({ cnlEnabled: granted });
  return granted;
}

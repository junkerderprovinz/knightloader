// The service worker: builds the context-menu entries and puts what the user
// picked into one of the instances in the group, through the relay (group.js,
// relay.js). Membership is the credential, so the API's same-origin guard is
// never worked around.
//
// Chrome runs this as a service worker and needs importScripts. Firefox ignores
// background.service_worker and runs background.scripts as an event page,
// where importScripts does not exist; the manifest lists the dependencies there
// instead.
if (typeof importScripts === 'function') {
  importScripts(
    'shared.js',
    'i18n.js',
    'wordlist.js',
    'phrase.js',
    'relay.js',
    'relay-offscreen.js',
    'group.js',
    'cnl.js',
    'i18n-capture.js',
    'i18n-video.js',
    'capture.js',
    'takeover.js',
    'media.js',
    'signin.js',
    'clipwatch.js',
    'video.js',
    'video-worker.js',
  );
}

// The browser starts this page again and again, many times a day, and each
// start would speak English until something loaded the chosen language.
const languageLoaded = loadLanguage().catch(() => {});

const MENU_PAGE = 'knightloader-send-page';
const MENU_LINK = 'knightloader-send-link';
const MENU_IMAGE = 'knightloader-send-image';
const MENU_SELECTION = 'knightloader-send-selection';

/** menuTitles returns the current translation of every context-menu entry. */
function menuTitles() {
  return {
    [MENU_PAGE]: t('menu.page'),
    [MENU_LINK]: t('menu.link'),
    [MENU_IMAGE]: t('menu.image'),
    [MENU_SELECTION]: t('menu.selection'),
  };
}

// Every use of chrome.contextMenus is guarded. Firefox for Android has no such
// API, and an unguarded call at top level would stop the file before the
// message listener is registered. check-background.mjs loads it without one.
chrome.runtime.onInstalled.addListener(async (details) => {
  await loadLanguage();
  if (chrome.contextMenus) {
    const titles = menuTitles();
    chrome.contextMenus.create({
      id: MENU_PAGE,
      title: titles[MENU_PAGE],
      contexts: ['page'],
    });
    chrome.contextMenus.create({
      id: MENU_LINK,
      title: titles[MENU_LINK],
      contexts: ['link'],
    });
    chrome.contextMenus.create({
      id: MENU_IMAGE,
      title: titles[MENU_IMAGE],
      // Separate from MENU_LINK: a linked image shows both entries, and the
      // link and the image source usually differ.
      contexts: ['image'],
    });
    chrome.contextMenus.create({
      id: MENU_SELECTION,
      title: titles[MENU_SELECTION],
      contexts: ['selection'],
    });
  }

  // A fresh install wants Click'n'Load on, and the options page it opens asks
  // for the access. An update never switches it back on for someone who turned
  // it off.
  if (details.reason === 'install') {
    await chrome.storage.local.set({ cnlEnabled: true });
  }
  await applyCnl();

  // A fresh install opens the options page when there is no phrase yet, or
  // when Chromium has hidden the new button behind the puzzle piece, which it
  // does by default. An extension cannot pin itself, so the page explains where
  // it went.
  const hidden = await notOnToolbar();
  if (details.reason === 'install' && (!(await inGroup()) || hidden)) {
    if (hidden) await chrome.storage.local.set({ showPinHint: true });
    chrome.runtime.openOptionsPage();
    return;
  }
  // An update that finds Click'n'Load wanted but without its access opens the
  // page that asks for it, since only a click can request it. Otherwise the
  // feature would stop without a word.
  if (details.reason === 'update') {
    const cnl = await cnlState();
    if (cnl.wanted && !cnl.on) chrome.runtime.openOptionsPage();
  }
});

/**
 * Whether the toolbar button is hidden behind the puzzle piece. False wherever
 * the browser cannot answer, since the hint only applies to Chromium.
 */
async function notOnToolbar() {
  try {
    if (!chrome.action?.getUserSettings) return false;
    const s = await chrome.action.getUserSettings();
    return s?.isOnToolbar === false;
  } catch {
    return false;
  }
}

// The switch lives in storage, whichever page flips it.
chrome.storage.onChanged.addListener((changes, area) => {
  if (area === 'local' && changes.cnlEnabled) void applyCnl();
});

// The access comes and goes from the options page and the browser's own
// site-access settings alike.
chrome.permissions.onAdded.addListener(() => void applyCnl());
chrome.permissions.onRemoved.addListener(() => void applyCnl());

// Menu titles are fixed at creation, so a language change from the options
// page updates the existing entries.
chrome.storage.onChanged.addListener(async (changes, area) => {
  if (area !== 'local' || !changes.language || !chrome.contextMenus) return;
  await loadLanguage();
  const titles = menuTitles();
  for (const [id, title] of Object.entries(titles)) {
    chrome.contextMenus.update(id, { title });
  }
});

// `kind` is for the popup's button label when the send is parked (sendLabelKey
// in shared.js); deliver() reads only url, text and title.
chrome.contextMenus?.onClicked.addListener(async (info, tab) => {
  const payload =
    info.menuItemId === MENU_LINK
      ? { kind: 'link', url: info.linkUrl, title: tab?.title }
      : info.menuItemId === MENU_IMAGE
        ? { kind: 'image', url: info.srcUrl, title: tab?.title }
        : info.menuItemId === MENU_SELECTION
          ? { kind: 'selection', text: info.selectionText, title: tab?.title }
          : { kind: 'page', url: info.pageUrl || tab?.url, title: tab?.title };
  await sendToInstance(payload);
});

/**
 * sendToInstance sends a payload to the group. With one instance it goes
 * straight through; with more, the popup opens preset to the default. The group
 * is read live from the relay, so only instances that are online are offered.
 */
async function sendToInstance(payload, origin, pageUrl) {
  let siblings;
  try {
    siblings = await groupInstances();
  } catch (e) {
    // Without a phrase the popup explains and offers the options page, rather
    // than a download button opening a settings tab.
    if (e?.code === 'no-phrase') {
      await showPopupOrMark(pageUrl);
      return;
    }
    notifyCnl('send.relayFailed');
    return;
  }
  if (siblings.length === 0) {
    notifyCnl('send.noneOnline');
    return;
  }
  // A Click'n'Load batch always goes through the popup, even with one
  // instance, because the page acted rather than the user and the countdown
  // and its cancel are there to catch it.
  if (siblings.length === 1 && origin !== 'cnl') {
    await deliver(siblings[0].instanceId, payload);
    return;
  }
  // The popup counts down only for a Click'n'Load batch.
  await park({ payload, defaultName: await readDefaultTarget(), siblings, origin: origin ?? '' });

  // Always the extension's own popup, never a window of its own. If the popup
  // cannot be opened the send stays parked and the badge says so; opening the
  // popup by hand shows it.
  await showPopupOrMark(pageUrl);
}

/** parking chains the read and write of the parked send, so two Click'n'Load
 *  submissions caught together cannot both read the old value. */
let parking = Promise.resolve();

/**
 * Parks one send for the popup. A Click'n'Load batch that finds another still
 * parked joins it instead of replacing it. A video it replaces has its button
 * waiting, which is called off. Any other send it replaces has not been seen
 * yet, so it waits in parkedEarlier for the popup after this one.
 */
function park(entry) {
  const run = parking.then(async () => {
    const { pendingSend: held, parkedEarlier = [] } = await chrome.storage.session.get(['pendingSend', 'parkedEarlier']);
    if (entry.origin === 'cnl' && held?.origin === 'cnl') {
      await chrome.storage.session.set({ pendingSend: { ...entry, payload: joinCnlBatches(held.payload, entry.payload) } });
      return;
    }
    if (held?.payload?.kind === 'video') answerVideoButton(held.payload, null);
    else if (held) parkedEarlier.unshift(held);
    await chrome.storage.session.set({ pendingSend: entry, parkedEarlier });
  });
  parking = run.catch(() => {});
  return run;
}

/**
 * Hands the popup the parked send and clears it in the parking chain, so a
 * batch parked between a read and a remove is not removed unseen. With `cnl`
 * it takes only a Click'n'Load batch. A send waiting behind it moves up, and
 * the badge goes on saying that one waits.
 */
function takeParked({ cnl = false } = {}) {
  const run = parking.then(async () => {
    const { pendingSend: held, parkedEarlier = [] } = await chrome.storage.session.get(['pendingSend', 'parkedEarlier']);
    if (!held || (cnl && held.origin !== 'cnl')) return null;
    const [next, ...rest] = parkedEarlier;
    if (next) {
      await chrome.storage.session.set({ pendingSend: next, parkedEarlier: rest });
      flashBadge('…', '#f1c21b', 'send.waiting', true);
    } else {
      await chrome.storage.session.remove(['pendingSend', 'parkedEarlier']);
      clearBadge();
    }
    return held;
  });
  parking = run.catch(() => {});
  return run;
}

/**
 * Opens the extension's popup, or marks the toolbar icon when the browser will
 * not open it. `pageUrl` is the page that sent, used to find its window.
 */
async function showPopupOrMark(pageUrl) {
  try {
    await chrome.action.openPopup();
    return;
  } catch {
    // Retried below in a browser window.
  }
  // Click'n'Load often arrives from a site's helper window, such as filecrypt's,
  // which has the focus and no toolbar. Chrome finds nothing to anchor the
  // popup to, Firefox shows it only in the focused window, and the helper
  // closes itself seconds later, so the browser window showing the same site
  // is brought forward instead.
  try {
    const originOf = (url) => {
      try {
        return new URL(url).origin;
      } catch {
        return null;
      }
    };
    const site = originOf(pageUrl);
    const wins = (await chrome.windows.getAll({ populate: true })).filter((w) => w.type === 'normal');
    const win = wins.find((w) => site && w.tabs.some((tab) => tab.active && originOf(tab.url) === site)) ?? wins[0];
    await chrome.windows.update(win.id, { focused: true });
    await chrome.action.openPopup({ windowId: win.id });
  } catch {
    flashBadge('…', '#f1c21b', 'send.waiting', true);
  }
}

/**
 * deliver puts one payload into one instance through the relay. `text` carries
 * a whole batch; the server pulls every URL out of it, so a Click'n'Load batch
 * and a single link take the same path. `origin: 'cnl'` tells the collector it
 * came from the browser rather than the paste box. A video from the button on
 * its player goes its own way, with its choice, and its button reports it.
 */
async function deliver(target, payload) {
  if (payload.kind === 'video') return deliverVideo(target, payload);
  const links = [payload.url, payload.text].filter(Boolean).join('\n\n');
  if (!links) return;
  try {
    const res = await withGroup(({ call }) =>
      call(
        target,
        'POST',
        '/api/links',
        JSON.stringify({
          links,
          package: payload.title || '',
          origin: 'cnl',
          ...(payload.passwords?.length && { passwords: payload.passwords }),
        }),
      ),
    );
    if (res.status >= 200 && res.status < 300) {
      flashBadge('✓', '#24a148', 'send.delivered');
    } else {
      notifyCnl(refusalKey(res));
    }
  } catch {
    notifyCnl('send.relayFailed');
  }
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  // Only the popup picks a target. A content script runs inside any site's
  // renderer, so a send it asks for would skip the popup and its countdown.
  const fromPage = String(sender?.url ?? '').startsWith(chrome.runtime.getURL(''));
  if (msg?.type === 'knightloader-send-to' && fromPage && msg.target && msg.payload) {
    void deliver(msg.target, msg.payload);
    // Answered before the delivery: the popup only waits for the hand-over
    // (handOver in popup.js), and the badge reports the rest.
    sendResponse({ accepted: true });
  }
  if (msg?.type === 'knightloader-cnl') {
    void handleCnl(msg);
  }
  // From the offscreen document that reads the clipboard. The links are pulled
  // out again here, so only links can reach an instance whatever the message
  // holds.
  if (msg?.type === 'knightloader-clip' && fromPage) {
    const links = clipLinks(msg.links);
    if (links) void deliverClip(links);
  }
  if (msg?.type === 'knightloader-clip-refused' && fromPage) {
    void clipRefused();
  }
  if (msg?.type === 'knightloader-take-parked' && fromPage) {
    void takeParked({ cnl: msg.cnl === true }).then(sendResponse, () => sendResponse(null));
    return true;
  }
  if (msg?.type === 'knightloader-offscreen-ready' && fromPage) {
    void clipState().then(({ on }) => sendResponse({ clip: on }));
    return true;
  }
  // From the settings page once the phrase is in, and from either page once
  // the browser granted the access.
  if (msg?.type === 'knightloader-signins' && fromPage) {
    void runSignIns();
  }
});

// Passing sign-ins on (signin.js). One sync runs at a time, asks that arrive
// while one waits share it, and the burst of cookies a sign-in sets becomes
// one sync once it settles.
const SIGNIN_ALARM = 'knightloader-signins';
let signinQueue = Promise.resolve();
let signinWaiting = null;
function runSignIns() {
  if (signinWaiting) return signinWaiting;
  signinWaiting = signinQueue
    .catch(() => {})
    .then(() => {
      signinWaiting = null;
      return withGroup(({ siblings, call }) => syncSignIns(siblings, call));
    })
    .then(async ({ retry }) => {
      await chrome.storage.local.set({ signinSyncedAt: Date.now() });
      if (retry) chrome.alarms?.create(SIGNIN_ALARM, { delayInMinutes: 1 });
    })
    .catch(() => {});
  signinQueue = signinWaiting;
  return signinWaiting;
}

const SIGNIN_SETTLE_MS = 2000;
let signinTimer = 0;
async function onSignInCookie(change) {
  if (!signInCookieChanged(await storedSites(), change)) return;
  noteSignInChange(change);
  clearTimeout(signinTimer);
  signinTimer = setTimeout(() => void runSignIns(), SIGNIN_SETTLE_MS);
}

// A tab on a site's sign-in page is most likely one an instance opened to wait
// for the sign-in, and a browser signed in already changes no cookie there.
// Its address is visible only once the extension may read the site.
chrome.tabs?.onUpdated.addListener((tabId, change) => {
  if (change.url) void onSignInPage(change.url);
});
async function onSignInPage(url) {
  if (signInPageOpened(await storedSites(), url)) void runSignIns();
}

// chrome.cookies exists only once the optional permission is granted, so the
// listener is added at start when it is there and again after a grant.
let signinWired = false;
function wireSignIns() {
  if (signinWired || !chrome.cookies?.onChanged) return;
  signinWired = true;
  chrome.cookies.onChanged.addListener((change) => void onSignInCookie(change));
}
wireSignIns();
chrome.permissions.onAdded.addListener(() => {
  wireSignIns();
  void runSignIns();
});
chrome.runtime.onStartup?.addListener(() => void runSignIns());
chrome.runtime.onInstalled.addListener(() => void runSignIns());

// An extension switched on again starts without either event, and the
// browser wakes this page for every event, so a start syncs only when the
// last sync is a while ago.
const SIGNIN_RESYNC_MS = 10 * 60 * 1000;
void chrome.storage.local.get('signinSyncedAt').then(({ signinSyncedAt }) => {
  if (!(Date.now() - (signinSyncedAt ?? 0) < SIGNIN_RESYNC_MS)) void runSignIns();
});
chrome.storage.onChanged.addListener((changes, area) => {
  if (area === 'local' && changes.signinEnabled) void runSignIns();
});
// An instance that did not answer gets the session a minute later.
chrome.alarms?.onAlarm.addListener((alarm) => {
  if (alarm.name === SIGNIN_ALARM) void runSignIns();
});

/**
 * One Click'n'Load submission, caught by cnl-main.js and relayed by
 * cnl-relay.js. The decoded links go through sendToInstance like every other
 * send.
 */
async function handleCnl(msg) {
  // A tab opened while the feature was on keeps its script until it reloads.
  if (!(await cnlState()).on) return;

  const f = msg.fields || {};
  let links = [];
  try {
    if (f.crypted && f.jk) {
      links = await cnlDecrypt(f.jk, f.crypted);
    } else if (f.urls) {
      // /flash/add posts an unencrypted list.
      links = splitCnlLinks(f.urls);
    } else if (f.crypted) {
      // addcrypted v1 is encrypted to an RSA key KnightLoader does not hold
      // (docs/clicknload.md).
      notifyCnl('cnl.containerUnsupported');
      return;
    }
  } catch (e) {
    notifyCnl('cnl.decodeFailed');
    return;
  }
  if (links.length === 0) {
    // The page was told the submission went through, so an addcrypted2 that
    // carried nothing to decode must not vanish without a word. A probe of
    // /flash/ has no fields at all.
    if (/\/addcrypted2$/.test(msg.path ?? '')) notifyCnl('cnl.decodeFailed');
    return;
  }

  // The site's `package` or `source` field names the batch; the page title
  // beats the first link's file name as a fallback.
  const title = f.package || f.source || msg.pageTitle || '';
  const passwords = cnlPasswords(f);
  await sendToInstance({ text: links.join('\n'), title, ...(passwords.length && { passwords }) }, 'cnl', msg.pageUrl);
}

/**
 * The two content scripts that catch a Click'n'Load submission: cnl-main.js in
 * the page's main world and cnl-relay.js in the isolated world, which only work
 * as a pair.
 *
 * matchOriginAsFallback reaches about:blank, data: and blob: documents, which
 * no URL pattern matches. Sites such as filecrypt open a blank window and write
 * their Click'n'Load form into it.
 */
const CNL_SCRIPTS = [
  {
    id: 'cnl-main',
    matches: ['<all_urls>'],
    js: ['cnl-main.js'],
    runAt: 'document_start',
    allFrames: true,
    matchOriginAsFallback: true,
    world: 'MAIN',
    persistAcrossSessions: true,
  },
  {
    id: 'cnl-relay',
    matches: ['<all_urls>'],
    js: ['cnl-relay.js'],
    runAt: 'document_start',
    allFrames: true,
    matchOriginAsFallback: true,
    persistAcrossSessions: true,
  },
];

/**
 * Whether a registration the browser holds matches the current definition.
 * Persisted registrations outlive the code that made them, so matching ids is
 * not enough. Only the fields that decide behaviour are compared.
 */
function cnlScriptMatches(have, want) {
  return (
    (have.matches || []).join('|') === want.matches.join('|') &&
    (have.js || []).join('|') === want.js.join('|') &&
    have.runAt === want.runAt &&
    !!have.allFrames === !!want.allFrames &&
    !!have.matchOriginAsFallback === !!want.matchOriginAsFallback &&
    (have.world || 'ISOLATED') === (want.world || 'ISOLATED')
  );
}

/**
 * Registers, updates or removes the interception scripts to match the flag.
 * It reconciles rather than only filling gaps, because a persisted
 * registration keeps its old definition after an update until something
 * rewrites it.
 */
async function syncCnlScripts(on) {
  let live;
  try {
    live = await reconcileCnlScripts(on);
  } catch (e) {
    console.warn('[KnightLoader] Click’n’Load scripts not registered:', e);
    live = false;
    await reconcileCnlScripts(false).catch(() => {});
  }
  // The jdcheck.js redirect (cnl-rules.json) follows the scripts rather than
  // the flag: on its own it would bring up a site's button that then leads
  // nowhere. It is written on every sync because an update resets a static
  // ruleset's state.
  try {
    await chrome.declarativeNetRequest.updateEnabledRulesets(live ? { enableRulesetIds: ['cnl'] } : { disableRulesetIds: ['cnl'] });
  } catch (e) {
    console.warn('[KnightLoader] Click’n’Load redirect rule not switched:', e);
  }
}

/** Brings the registered scripts in line with `on` and returns it. Throws when
 *  the browser refuses, and syncCnlScripts then switches everything off. */
async function reconcileCnlScripts(on) {
  const have = await chrome.scripting.getRegisteredContentScripts();
  const mine = have.filter((s) => s.id.startsWith('cnl-'));
  if (!on) {
    if (mine.length) await chrome.scripting.unregisterContentScripts({ ids: mine.map((s) => s.id) });
    return false;
  }
  const stale = mine.filter((s) => {
    const want = CNL_SCRIPTS.find((w) => w.id === s.id);
    // An id this version no longer defines is stale too.
    return !want || !cnlScriptMatches(s, want);
  });
  if (stale.length) await chrome.scripting.unregisterContentScripts({ ids: stale.map((s) => s.id) });
  const kept = new Set(mine.filter((s) => !stale.includes(s)).map((s) => s.id));
  const missing = CNL_SCRIPTS.filter((s) => !kept.has(s.id));
  if (missing.length) await chrome.scripting.registerContentScripts(missing);
  return true;
}

/**
 * Applies the switch and the access together (cnlState in shared.js). Calls
 * run one after another: granting the access and storing the switch arrive as
 * two events, and two overlapping syncs would register the same script twice.
 */
let cnlQueue = Promise.resolve();
function applyCnl() {
  cnlQueue = cnlQueue.catch(() => {}).then(async () => syncCnlScripts((await cnlState()).on));
  return cnlQueue;
}

// Reapplied on every start, since not every browser reports a withdrawn
// access as an event.
chrome.runtime.onStartup?.addListener(() => void applyCnl());

/** Marks the toolbar icon when a send ends with nothing arriving. */
function notifyCnl(key) {
  flashBadge('!', '#da1e28', key);
}

/**
 * flashBadge is the extension's only feedback channel: a tick when a send
 * arrived, an exclamation mark when it did not. A badge needs no
 * `notifications` permission, and the tooltip carries the sentence.
 */
let badgeReset = 0;
function flashBadge(mark, colour, key, sticky) {
  void languageLoaded.then(() => {
    // Each mark replaces the one before, and the reset of an earlier mark
    // would otherwise take a later one with it.
    clearTimeout(badgeReset);
    try {
      chrome.action.setBadgeText({ text: mark });
      chrome.action.setBadgeBackgroundColor({ color: colour });
      chrome.action.setTitle({ title: `KnightLoader: ${t(key)}` });
      // A sticky mark stands for a parked send and stays until the popup takes
      // it.
      if (sticky) return;
      badgeReset = setTimeout(clearBadge, 6000);
    } catch {
      // The action API can be missing during startup; the send itself is done.
    }
  });
}

/** Takes the mark off the toolbar icon. An empty title restores the
 *  manifest's default_title. */
function clearBadge() {
  void languageLoaded.then(() => {
    clearTimeout(badgeReset);
    try {
      chrome.action.setBadgeText({ text: '' });
      chrome.action.setTitle({ title: '' });
    } catch {
      // The action API can be missing during startup.
    }
  });
}

/** The alarm that renews the watch's lease and, in Firefox, wakes the page
 *  that reads the clipboard. */
const CLIP_ALARM = 'knightloader-clip';

/** Stops the Firefox reader; null while it is not running. */
let stopClipPoller = null;

/**
 * Starts or stops the clipboard watch to match its switch and permission
 * (clipState in clipwatch.js). Calls run one after another, like applyCnl,
 * since the switch and the permission change in two events.
 */
let clipQueue = Promise.resolve();
function applyClip() {
  clipQueue = clipQueue.catch(() => {}).then(async () => {
    const { on } = await clipState();
    if (on) {
      await startClipReader();
      // Creating an alarm that exists starts its minute over, and this runs
      // whenever the browser wakes the background, which can be more often.
      if (chrome.alarms && !(await chrome.alarms.get(CLIP_ALARM))) {
        chrome.alarms.create(CLIP_ALARM, { periodInMinutes: 1 });
      }
    } else {
      await stopClipReader();
      await chrome.alarms?.clear(CLIP_ALARM);
    }
  });
  return clipQueue;
}

async function startClipReader() {
  if (chrome.offscreen) {
    // A document created here asks for the switch itself (offscreen.js); one
    // that is already open for a relay socket gets told.
    await syncOffscreen();
    tellOffscreenClip(true);
    return;
  }
  if (stopClipPoller || typeof document === 'undefined') return;
  // The hash of the last text read survives the page being unloaded, so a
  // link copied while it slept is sent when it wakes, and an old one is not.
  let remembered = null;
  try {
    ({ clipSeen: remembered = null } = await chrome.storage.session.get('clipSeen'));
  } catch {
    remembered = null;
  }
  stopClipPoller = startClipPoller({
    remembered,
    onLinks: (links) => void deliverClip(links),
    onSeen: (hash) => void chrome.storage.session.set({ clipSeen: hash }).catch(() => {}),
    onRefused: () => void clipRefused(),
  });
}

async function stopClipReader() {
  if (chrome.offscreen) {
    tellOffscreenClip(false);
    await syncOffscreen();
    return;
  }
  stopClipPoller?.();
  stopClipPoller = null;
  // The hash only bridges an unload while the watch stays on. Switched on
  // again, the watch starts like a first start and sends nothing copied
  // while it was off.
  await chrome.storage.session.remove('clipSeen').catch(() => {});
}

function tellOffscreenClip(on) {
  chrome.runtime.sendMessage({ type: 'knightloader-clip-switch', on }).catch(() => {});
}

/** The browser stopped handing out the clipboard. The switch goes off and the
 *  options page says why. */
async function clipRefused() {
  await chrome.storage.local.set({ clipWatch: false, clipNotice: 'refused' });
  notifyCnl('options.clipRefused');
}

/**
 * deliverClip sends copied links to the default instance, the one a send goes
 * to without asking, since nobody is there to pick one.
 */
async function deliverClip(links) {
  if (!(await clipState()).on) return;
  try {
    const res = await withGroup(async ({ siblings, call }) => {
      const target = defaultOf(siblings, await readDefaultTarget());
      if (!target) return null;
      return call(target, 'POST', '/api/links', JSON.stringify({ links, package: '' }));
    });
    if (!res) notifyCnl('send.noneOnline');
    else if (res.status >= 200 && res.status < 300) flashBadge('✓', '#24a148', 'send.delivered');
    else notifyCnl(refusalKey(res));
  } catch {
    notifyCnl('send.relayFailed');
  }
}

/**
 * renewClipLease keeps this browser on the group's list of watchers, with the
 * instance it sends to. When another device asked this watch to stop, the
 * answer says so and the switch goes off. A failed round is tried again with
 * the next alarm.
 */
async function renewClipLease() {
  const id = await clipWatcherId();
  try {
    const stop = await withGroup(async ({ siblings, call }) => {
      const target = defaultOf(siblings, await readDefaultTarget());
      if (!target) return false;
      const res = await call(target, 'PUT', clipWatcherPath(id), JSON.stringify({ name: clipDeviceLabel(), kind: 'extension' }));
      if (res.status !== 200) return false;
      return JSON.parse(res.body)?.stop === true;
    });
    if (stop) await chrome.storage.local.set({ clipWatch: false, clipNotice: 'stopped' });
  } catch {
    // The relay is out of reach; the next alarm tries again.
  }
}

chrome.storage.onChanged.addListener((changes, area) => {
  if (area !== 'local' || !changes.clipWatch) return;
  void applyClip();
  if (changes.clipWatch.newValue === true) void renewClipLease();
  else void leaveClipLease();
});
chrome.permissions.onAdded.addListener(() => void applyClip());
chrome.permissions.onRemoved.addListener(() => void applyClip());
chrome.runtime.onStartup?.addListener(() => void applyClip());
chrome.runtime.onInstalled.addListener(() => void applyClip());

chrome.alarms?.onAlarm.addListener(async (alarm) => {
  if (alarm.name !== CLIP_ALARM) return;
  await applyClip();
  if ((await clipState()).on) await renewClipLease();
});

// Firefox reloads this page for any event after unloading it, and the reader
// has to start again with it.
void applyClip();

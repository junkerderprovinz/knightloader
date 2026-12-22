// The options page: the group this browser belongs to (group.js), the
// language, the look, Click'n'Load, the clipboard watch, and a report for
// when something is wrong.
//
// As GlimStone asks, every explanation is an info bubble on a heading or label,
// and every switch is a toggle rather than a checkbox.

const list = document.getElementById('list');
const status = document.getElementById('status');
const groupHeadingEl = document.getElementById('groupHeading');
const joinForm = document.getElementById('joinForm');
const phraseInput = document.getElementById('phrase');
const joinBtn = document.getElementById('join');
const leaveBtn = document.getElementById('leave');
const refreshBtn = document.getElementById('refreshGroup');
const ownKeyEl = document.getElementById('ownKey');
const phraseMovedEl = document.getElementById('phraseMoved');
const languageHeadingEl = document.getElementById('languageHeading');
const languageBox = document.getElementById('languageBox');
const cnlEnabledEl = document.getElementById('cnlEnabled');
const cnlCountdownEl = document.getElementById('cnlCountdown');
const cnlCountdownRow = document.getElementById('cnlCountdownRow');
const cnlCountdownLabelEl = document.getElementById('cnlCountdownLabel');
const cnlCountdownUnitEl = document.getElementById('cnlCountdownUnit');
const cnlCountdownUpEl = document.getElementById('cnlCountdownUp');
const cnlCountdownDownEl = document.getElementById('cnlCountdownDown');
const cnlRefusedEl = document.getElementById('cnlRefused');
const cnlAccessEl = document.getElementById('cnlAccess');
const cnlAccessAllowEl = document.getElementById('cnlAccessAllow');
const cnlAccessKeepOffEl = document.getElementById('cnlAccessKeepOff');
const rainbowOnEl = document.getElementById('rainbowOn');
const rainbowReactiveEl = document.getElementById('rainbowReactive');
const rainbowRotateEl = document.getElementById('rainbowRotate');
const rainbowDiscoEl = document.getElementById('rainbowDisco');
const rainbowRow = document.getElementById('rainbowRow');
const rainbowReactiveRow = document.getElementById('rainbowReactiveRow');
const rainbowRotateRow = document.getElementById('rainbowRotateRow');
const rainbowDiscoRow = document.getElementById('rainbowDiscoRow');
const paletteRow = document.getElementById('paletteRow');
const paletteSwatches = document.getElementById('paletteSwatches');
const followInstanceEl = document.getElementById('followInstance');
const oledEl = document.getElementById('oled');
const accentLabelEl = document.getElementById('accentLabel');
// The labels of the rows that get dimmed.
const rainbowLabelEl = document.getElementById('rainbowLabel');
const rainbowReactiveLabelEl = document.getElementById('rainbowReactiveLabel');
const rainbowRotateLabelEl = document.getElementById('rainbowRotateLabel');
const paletteLabelEl = document.getElementById('paletteLabel');
const leaveConfirmEl = document.getElementById('leaveConfirm');
const leaveConfirmTitleEl = document.getElementById('leaveConfirmTitle');
const leaveConfirmMessageEl = document.getElementById('leaveConfirmMessage');
const leaveConfirmCancelEl = document.getElementById('leaveConfirmCancel');
const leaveConfirmCommitEl = document.getElementById('leaveConfirmCommit');
const clipEnabledEl = document.getElementById('clipEnabled');
const clipNoticeEl = document.getElementById('clipNotice');
const clipElsewhereEl = document.getElementById('clipElsewhere');
const clipElsewhereListEl = document.getElementById('clipElsewhereList');
const clipElsewhereCancelEl = document.getElementById('clipElsewhereCancel');
const clipElsewhereKeepEl = document.getElementById('clipElsewhereKeep');
const clipElsewhereStopEl = document.getElementById('clipElsewhereStop');
const problemsHeadingEl = document.getElementById('problemsHeading');
const aboutHeadingEl = document.getElementById('aboutHeading');
const phraseEye = document.getElementById('phraseEye');
const phrasePaste = document.getElementById('phrasePaste');
const deviceNameEl = document.getElementById('deviceName');
const relayAddressEl = document.getElementById('relayAddress');
const pairNoticeEl = document.getElementById('pairNotice');
const pairNoticeOpenEl = document.getElementById('pairNoticeOpen');

/**
 * Builds a filled glyph with createElementNS, because Mozilla's linter, a
 * release gate here, fails an innerHTML assignment from a variable
 * (UNSAFE_VAR_ASSIGNMENT).
 *
 * A brand mark keeps fill="currentColor" and takes its colour from the class
 * on its box (`.glim-paypal-mark` and the others in glimstone.css). A coin
 * paints its disc with var(--mark-ink, currentColor), which a lit brand tile
 * sets to its ink.
 */
const NS = 'http://www.w3.org/2000/svg';
function glyph(d, size, box = '0 0 16 16', fill = 'currentColor') {
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', box);
  svg.setAttribute('width', String(size));
  svg.setAttribute('height', String(size));
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(NS, 'path');
  path.setAttribute('fill', fill);
  path.setAttribute('d', d);
  svg.appendChild(path);
  return svg;
}

// PayPal from Simple Icons, CC0 1.0, on a 24-unit grid, the mark the web UI's
// About card draws (web/src/components/donateMarks.tsx).
const D_PAYPAL =
  'M15.607 4.653H8.941L6.645 19.251H1.82L4.862 0h7.995c3.754 0 6.375 2.294 6.473 5.513-.648-.478-2.105-.86-3.722-.86' +
  'm6.57 5.546c0 3.41-3.01 6.853-6.958 6.853h-2.493L11.595 24H6.74l1.845-11.538h3.592c4.208 0 7.346-3.634 7.153-6.949' +
  'a5.24 5.24 0 0 1 2.848 4.686M9.653 5.546h6.408c.907 0 1.942.222 2.363.541-.195 2.741-2.655 5.483-6.441 5.483H8.714Z';
// GitHub's Octicon "mark-github", which GitHub publishes for this use.
const D_GITHUB =
  'M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49' +
  '-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82' +
  '.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15' +
  '-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27' +
  '1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95' +
  '.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.012 8.012 0 0 0 16 8c0-4.42-3.58-8-8-8z';
// Discord's mark from Simple Icons, CC0 1.0, on a 24-unit grid, GlimStone's IconDiscord.
const D_DISCORD =
  'M20.317 4.3698a19.7913 19.7913 0 00-4.8851-1.5152.0741.0741 0 00-.0785.0371' +
  'c-.211.3753-.4447.8648-.6083 1.2495-1.8447-.2762-3.68-.2762-5.4868 0-.1636-.3933-.4058-.8742-.6177-1.2495' +
  'a.077.077 0 00-.0785-.037 19.7363 19.7363 0 00-4.8852 1.515.0699.0699 0 00-.0321.0277' +
  'C.5334 9.0458-.319 13.5799.0992 18.0578a.0824.0824 0 00.0312.0561' +
  'c2.0528 1.5076 4.0413 2.4228 5.9929 3.0294a.0777.0777 0 00.0842-.0276' +
  'c.4616-.6304.8731-1.2952 1.226-1.9942a.076.076 0 00-.0416-.1057' +
  'c-.6528-.2476-1.2743-.5495-1.8722-.8923a.077.077 0 01-.0076-.1277c.1258-.0943.2517-.1923.3718-.2914' +
  'a.0743.0743 0 01.0776-.0105c3.9278 1.7933 8.18 1.7933 12.0614 0a.0739.0739 0 01.0785.0095' +
  'c.1202.099.246.1981.3728.2924' +
  'a.077.077 0 01-.0066.1276 12.2986 12.2986 0 01-1.873.8914.0766.0766 0 00-.0407.1067' +
  'c.3604.698.7719 1.3628 1.225 1.9932a.076.076 0 00.0842.0286c1.961-.6067 3.9495-1.5219 6.0023-3.0294' +
  'a.077.077 0 00.0313-.0552c.5004-5.177-.8382-9.6739-3.5485-13.6604a.061.061 0 00-.0312-.0286z' +
  'M8.02 15.3312' +
  'c-1.1825 0-2.1569-1.0857-2.1569-2.419 0-1.3332.9555-2.4189 2.157-2.4189 1.2108 0 2.1757 1.0952 2.1568 2.419 0 1.3332-.9555 2.4189-2.1569 2.4189' +
  'zm7.9748 0' +
  'c-1.1825 0-2.1569-1.0857-2.1569-2.419 0-1.3332.9554-2.4189 2.1569-2.4189 1.2108 0 2.1757 1.0952 2.1568 2.419 0 1.3332-.946 2.4189-2.1568 2.4189' +
  'Z';
/** Buy Me a Coffee's button artwork (appMarks.js), cup and lettering. */
function coffeeArt() {
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', COFFEE_BUTTON_ART.box);
  svg.setAttribute('aria-hidden', 'true');
  for (const p of COFFEE_BUTTON_ART.paths) {
    const path = document.createElementNS(NS, 'path');
    path.setAttribute('fill', p.fill);
    if (p.evenodd) path.setAttribute('fill-rule', 'evenodd');
    path.setAttribute('d', p.d);
    svg.appendChild(path);
  }
  return svg;
}

/**
 * The check a copy button shows once the copy landed, one stroke that
 * GlimStone's glim-check-draw traces. pathLength="1" lets the dash offset run
 * from 1 to 0 whatever the path's real length.
 */
function checkGlyph(size) {
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('width', String(size));
  svg.setAttribute('height', String(size));
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(NS, 'path');
  path.setAttribute('class', 'glim-check-draw');
  path.setAttribute('pathLength', '1');
  // As wide as the copy glyph it replaces, so the label does not shift.
  path.setAttribute('d', 'M2.5 8.5l3.5 3.5 7.5-8');
  path.setAttribute('fill', 'none');
  path.setAttribute('stroke', 'currentColor');
  path.setAttribute('stroke-width', '2');
  path.setAttribute('stroke-linecap', 'round');
  path.setAttribute('stroke-linejoin', 'round');
  svg.appendChild(path);
  return svg;
}

/**
 * readmeFace fills one of the About card's README buttons (GlimStone's
 * .glim-readme-btn): its mark, painted at rest by `markClass`, and its name on
 * one line, as on the README's give buttons, so nothing moves up under the
 * pointer. `art` is a vendor's own button artwork in place of both.
 */
function readmeFace(el, { name, mark, markClass, art }) {
  el.setAttribute('aria-label', name);
  if (art) {
    const box = document.createElement('span');
    box.className = 'glim-readme-btn-art';
    box.setAttribute('aria-hidden', 'true');
    box.appendChild(art);
    el.replaceChildren(box);
    return;
  }
  const markBox = document.createElement('span');
  markBox.className = `glim-readme-btn-mark ${markClass}`;
  markBox.setAttribute('aria-hidden', 'true');
  markBox.append(...[mark].flat());
  const text = document.createElement('span');
  text.className = 'glim-readme-btn-text';
  const label = document.createElement('span');
  label.className = 'glim-readme-btn-name';
  label.textContent = name;
  text.appendChild(label);
  el.replaceChildren(markBox, text);
}

/**
 * Shrinks a translation longer than its README button instead of cutting it
 * off. A line measures nothing before it is laid out, so the rows are fitted
 * again whenever they resize and once the fonts are in.
 */
function fitReadmeText(root) {
  for (const line of root.querySelectorAll('.glim-readme-btn-name')) {
    line.style.fontSize = '';
    if (line.clientWidth === 0) continue;
    const over = line.scrollWidth / line.clientWidth;
    if (over > 1) line.style.fontSize = `${parseFloat(getComputedStyle(line).fontSize) / over}px`;
  }
}

/**
 * The page's status line, which clears itself after four seconds like a
 * GlimStone toast, so an old failure does not look current. `hold` keeps a
 * progress message such as "connecting" until its outcome replaces it.
 */
let sayTimer = 0;

function say(text, ok, hold) {
  status.textContent = text;
  status.className = ok ? 'ok' : '';
  clearTimeout(sayTimer);
  if (text && !hold) {
    sayTimer = setTimeout(() => {
      status.textContent = '';
      status.className = '';
    }, 4000);
  }
}

/**
 * labelWords puts a row label's words in a span of their own, so dimming can
 * land on the words while the "(i)" beside them stays readable (GlimStone
 * 1.9.0). applyStaticText() calls it on every language change, so it reuses
 * the span.
 */
function labelWords(id, text) {
  const host = document.getElementById(id);
  if (!host) return;
  let span = host.querySelector('.glim-label-words');
  if (!span) {
    // Drop the markup's English placeholder text, but keep the "(i)" element.
    for (const node of [...host.childNodes]) {
      if (node.nodeType === Node.TEXT_NODE) node.remove();
    }
    span = document.createElement('span');
    span.className = 'glim-label-words';
    host.prepend(span);
  }
  span.textContent = text;
}

/**
 * setDimmed marks a setting whose value is overridden elsewhere but still in
 * force. It dims only; it never switches the control off (GlimStone 1.16.0). A
 * control with nothing behind it is removed instead, and one that refuses uses
 * setRefused(), since pointer-events: none would still let the keyboard press
 * it.
 *
 * Callers pass the label's words, not the row, so the "(i)" keeps full
 * strength.
 */
function setDimmed(parts, off) {
  for (const el of parts) el?.classList.toggle('glim-dim', off);
}

/**
 * setRefused switches controls off through their own `disabled`, which screen
 * readers and the keyboard respect; the stylesheet's `:disabled` rules do the
 * greying. `groups` may be buttons or containers of buttons.
 */
function setRefused(groups, off) {
  for (const el of groups) {
    if (!el) continue;
    const buttons = el.tagName === 'BUTTON' ? [el] : [...el.querySelectorAll('button')];
    for (const b of buttons) b.disabled = off;
  }
}

/**
 * rowLabel writes a row's label and bubble, and names a switch passed as
 * `control` after the words alone. The label sits outside the switch, since a
 * focusable icon inside a <button> is invalid and a click on it would flip it.
 */
function rowLabel(id, text, tip, control) {
  labelWords(id, text);
  glimSetInfo(id, tip);
  control?.setAttribute('aria-label', text);
}

/** The words inside a row label, or null before applyStaticText() has run. */
function labelWordsOf(labelEl) {
  return labelEl?.querySelector('.glim-label-words') ?? null;
}

/**
 * applyStaticText fills every fixed label in the current language, on load and
 * on every language change.
 */
function applyStaticText() {
  groupHeadingEl.textContent = t('options.groupHeading');
  glimSetInfo('groupHeading', t('options.groupInfo'));
  phraseInput.placeholder = t('options.phrasePlaceholder');
  phraseMovedEl.textContent = t('options.phraseMoved');
  renderPhraseEye();
  renderPhrasePaste();
  joinBtn.replaceChildren(glimGlyph('IconLink', 14), document.createTextNode(t('options.join')));
  // The badge has no text; its name is in aria-label and the tooltip.
  leaveBtn.textContent = '';
  leaveBtn.setAttribute('aria-label', t('options.leave'));
  leaveBtn.setAttribute('data-tip', t('options.leave'));
  // A glyph alone in a square fills half of it (GlimStone 1.8.0).
  leaveBtn.replaceChildren(glimGlyph('IconUnlink', 16));
  refreshBtn.replaceChildren(glimGlyph('IconRetry', 14), document.createTextNode(t('options.refresh')));
  rowLabel('deviceNameLabel', t('options.deviceName'), t('options.deviceNameHint'), deviceNameEl);
  rowLabel('relayAddressLabel', t('options.relayAddress'), t('options.relayAddressHint'), relayAddressEl);
  relayAddressEl.placeholder = t('options.relayAddressPlaceholder');
  // The default is worded in the page's language.
  void renderDeviceName();

  // Both buttons are neutral, since a destructive control is not coloured
  // (GlimStone 1.12.0), and the committing one names its action.
  leaveConfirmTitleEl.textContent = t('options.leaveConfirmTitle');
  leaveConfirmCancelEl.replaceChildren(glimGlyph('IconClose', 14), document.createTextNode(t('common.cancel')));
  leaveConfirmCommitEl.replaceChildren(glimGlyph('IconUnlink', 14), document.createTextNode(t('options.leave')));

  languageHeadingEl.textContent = t('options.languageHeading');
  glimSetInfo('languageHeading', t('options.languageSub'));

  // The Display and In the browser cards have no heading bubble because
  // each of their rows explains itself.
  document.getElementById('browserHeading').textContent = t('options.browserHeading');
  rowLabel('cnlLabel', t('options.cnlToggle'), `${t('options.cnlSub')} ${t('options.cnlAccessInfo')}`, cnlEnabledEl);
  document.getElementById('cnlRefusedTitle').textContent = t('options.cnlRefusedTitle');
  document.getElementById('cnlRefusedReason').textContent = t('options.cnlRefused');
  document.getElementById('cnlAccessHeading').textContent = t('options.cnlAccessHeading');
  document.getElementById('cnlAccessBody').textContent = t('options.cnlAccessBody');
  cnlAccessAllowEl.textContent = t('options.cnlAccessAllow');
  cnlAccessKeepOffEl.textContent = t('options.cnlAccessKeepOff');

  rowLabel('clipLabel', t('options.clipToggle'), `${t('options.clipSub')} ${t('options.clipAccessInfo')}`, clipEnabledEl);
  document.getElementById('clipElsewhereTitle').textContent = t('options.clipElsewhereTitle');
  document.getElementById('clipElsewhereMessage').textContent = t('options.clipElsewhereBody');
  clipElsewhereCancelEl.replaceChildren(glimGlyph('IconClose', 14), document.createTextNode(t('common.cancel')));
  clipElsewhereKeepEl.textContent = t('options.clipElsewhereKeep');
  clipElsewhereStopEl.textContent = t('options.clipElsewhereStop');

  document.getElementById('displayHeading').textContent = t('options.displayHeading');

  rowLabel('accentLabel', t('options.accentLabel'), t('options.accentHint'));
  rowLabel('toneLabel', t('options.toneLabel'), t('options.toneHint'));
  rowLabel('toneStrengthLabel', t('options.toneStrengthLabel'));
  rowLabel('rainbowLabel', t('options.rainbow'), t('options.rainbowHint'), rainbowOnEl);
  rowLabel('rainbowReactiveLabel', t('options.rainbowReactive'), t('options.rainbowReactiveHint'), rainbowReactiveEl);
  rowLabel('rainbowRotateLabel', t('options.rainbowRotate'), t('options.rainbowRotateHint'), rainbowRotateEl);
  rowLabel('rainbowDiscoLabel', t('options.disco'), t('options.discoGlideHint'), rainbowDiscoEl);
  rowLabel('paletteLabel', t('options.paletteLabel'), t('options.paletteHint'));
  rowLabel('followInstanceLabel', t('options.followInstance'), t('options.followInstanceHint'), followInstanceEl);
  rowLabel('themeLabel', t('options.themeLabel'), t('options.themeHint', { system: t('options.themeSystem') }));
  rowLabel('oledLabel', t('options.oled'), t('options.oledHint'), oledEl);
  rowLabel('shapeLabel', t('options.shapeLabel'), t('options.shapeHint'));
  rowLabel('lightLabel', t('options.lightLabel'), t('options.lightHint', { edge: t('options.lightEdge'), glow: t('options.lightGlow') }));
  rowLabel('glyphsLabel', t('options.glyphsLabel'), t('options.glyphsHint'));
  rowLabel('layoutLabel', t('options.layoutLabel'), t('options.layoutHint'));

  document.getElementById('pairNoticeHeading').textContent = t('common.pairTitle');
  glimSetInfo('pairNoticeHeading', t('options.pairBody'));
  document.getElementById('pairNoticeGlyph').replaceChildren(glimGlyph('IconLink', 20));
  document.getElementById('pairNoticeTitle').textContent = t('options.pairEmptyTitle');
  pairNoticeOpenEl.replaceChildren(glimGlyph('IconLink', 14), document.createTextNode(t('common.pairOpen')));

  const pinHeading = document.getElementById('pinHeading');
  const pinBody = document.getElementById('pinBody');
  const pinDismiss = document.getElementById('pinDismiss');
  if (pinHeading) pinHeading.textContent = t('options.pinHeading');
  if (pinBody) pinBody.textContent = t('options.pinBody');
  pinDismiss?.replaceChildren(glimGlyph('IconConfirm', 14), document.createTextNode(t('options.pinDismiss')));

  problemsHeadingEl.textContent = t('options.problemsHeading');
  document.getElementById('helpHeading').textContent = t('options.helpHeading');
  aboutHeadingEl.textContent = t('options.aboutHeading');
  renderAbout();
  glimSetInfo('problemsHeading', t('options.problemsSub'));
  // renderReport() labels the report's button and link.
}

/**
 * The card explaining that the extension sits behind the puzzle piece. It
 * shows when background.js saw an unpinned button at install and the button is
 * still unpinned.
 */
async function renderPinHint() {
  const card = document.getElementById('pinHint');
  if (!card) return;
  const { showPinHint } = await chrome.storage.local.get('showPinHint');
  if (!showPinHint) return;
  let hidden = false;
  try {
    const s = await chrome.action?.getUserSettings?.();
    hidden = s?.isOnToolbar === false;
  } catch {
    hidden = false;
  }
  if (!hidden) {
    await chrome.storage.local.remove('showPinHint');
    return;
  }
  card.hidden = false;
  document.getElementById('pinDismiss')?.addEventListener('click', async () => {
    await chrome.storage.local.remove('showPinHint');
    card.hidden = true;
  });
}

pairNoticeOpenEl.addEventListener('click', () => {
  phraseInput.scrollIntoView({ block: 'center', behavior: 'smooth' });
  phraseInput.focus({ preventScroll: true });
});

/**
 * The phrase is masked because it is a credential for every instance in the
 * group, and options pages get opened with others looking on. The eye shows
 * what was pasted. The glyph and its name are redrawn with every toggle and
 * language change.
 */
function renderPhraseEye() {
  const shown = phraseInput.type === 'text';
  // Half of .glim-eye's 28px box.
  phraseEye.replaceChildren(glimGlyph(shown ? 'IconEyeOff' : 'IconEye', 14));
  const name = shown ? t('options.phraseHide') : t('options.phraseShow');
  phraseEye.setAttribute('aria-label', name);
  phraseEye.setAttribute('data-tip', name);
  // With the keyboard the bubble is already open with the old text.
  glimRefreshTip(phraseEye);
}

phraseEye.addEventListener('click', () => {
  phraseInput.type = phraseInput.type === 'password' ? 'text' : 'password';
  renderPhraseEye();
});

/** Draws the paste button's glyph and name together, like the eye. */
function renderPhrasePaste() {
  phrasePaste.replaceChildren(glimGlyph('IconPaste', 14));
  const name = t('options.phrasePaste');
  phrasePaste.setAttribute('aria-label', name);
  phrasePaste.setAttribute('data-tip', name);
  glimRefreshTip(phrasePaste);
}

/**
 * Pastes the phrase and normalises it; validation happens on join.
 *
 * clipboardRead is an optional permission, because adding a required one would
 * disable the extension for existing users until they approve it. The request
 * has to be the first await, while the click still counts as a user gesture,
 * and it prompts only once.
 */
phrasePaste.addEventListener('click', async () => {
  try {
    await chrome.permissions.request({ permissions: ['clipboardRead'] });
  } catch {
    // Firefox rejects without a gesture and Chrome throws for a permission not
    // listed as optional; the read is tried anyway.
  }
  // The request's answer says nothing reliable, so the read itself decides.
  let text = '';
  try {
    text = await navigator.clipboard.readText();
  } catch {
    // Reported whatever the permission said, for example after a dismissed
    // paste prompt in Firefox or with no text on the clipboard.
    say(t('options.phrasePasteBlocked'), false);
    shake(phrasePaste);
    return;
  }
  if (!text.trim()) return;
  takePhrase(text);
  // The field stays masked; the eye is beside it.
  phraseInput.focus();
});

/**
 * Puts copied words into their field, in the case and spacing they are stored
 * in. An instance on its own relay copies that relay's address along on a
 * second line, and it goes into the Relay field.
 */
function takePhrase(text) {
  const parts = text.trim().split(/\s+/);
  if (parts.at(-1).includes('://')) relayAddressEl.value = parts.pop();
  phraseInput.value = parts.join(' ').toLowerCase();
}

// A single-line field drops the line break, which would join the last word and
// the address.
phraseInput.addEventListener('paste', (e) => {
  const text = e.clipboardData.getData('text');
  if (!text.includes('://')) return;
  e.preventDefault();
  takePhrase(text);
});

/**
 * phraseProblemText turns a PhraseError into a translated sentence, naming the
 * word and its position where that applies.
 */
function phraseProblemText(err) {
  const p = err?.problem;
  if (!p) return t('options.phraseBad');
  if (p.reason === 'word_count') return t('options.phraseWordCount', { count: p.count });
  if (p.reason === 'unknown_word') return t('options.phraseUnknownWord', { word: p.word, position: p.position });
  return t('options.phraseChecksum');
}

/**
 * renderGroup shows who is in the group, asked of the relay: the instances
 * that are online, the ones approved in the group that are away, below them
 * the group's phones and browsers, and last the devices that did not follow it
 * into a fortress. `quiet` keeps what is on screen until the answer is in, for
 * the checks recheckGroup runs while the page waits for something.
 */
async function renderGroup({ quiet = false } = {}) {
  // A later render, by a click or by the timer, supersedes this one, so two
  // never fill the list together.
  const turn = ++groupTurn;
  clearTimeout(recheckTimer);
  recheckDue = false;
  const phrase = await readPhrase();
  const followed = await followedIntoFortress();
  const relayAddress = await readRelayAddress();
  if (turn !== groupTurn) return;
  const joined = phrase !== '' || followed;
  pairNoticeEl.hidden = joined;
  // The fields may hold a phrase or an address being typed.
  if (!quiet) {
    phraseInput.value = phrase;
    relayAddressEl.value = relayAddress;
  }
  phraseMovedEl.hidden = !followed;
  leaveBtn.hidden = !joined;
  refreshBtn.hidden = !joined;
  joinBtn.replaceChildren(glimGlyph('IconLink', 14), document.createTextNode(joined ? t('options.reconnect') : t('options.join')));
  if (!joined || !quiet) {
    list.innerHTML = '';
    ownKeyEl.hidden = true;
  }
  if (!joined) return;

  let loading = null;
  if (!quiet) {
    void showOwnKey();
    loading = document.createElement('div');
    loading.className = 'empty';
    loading.textContent = t('options.groupLoading');
    list.appendChild(loading);
  }

  const preferredId = await readDefaultTarget();
  let view;
  try {
    // The roster plus what each instance is doing; the popup only needs the
    // roster.
    view = await groupView(preferredId);
  } catch {
    if (turn !== groupTurn) return;
    if (loading) loading.textContent = t('options.groupUnreachable');
    recheckGroup();
    return;
  }
  if (turn !== groupTurn) return;
  const siblings = view.instances;
  list.innerHTML = '';
  if (siblings.length === 0 || siblings.some((s) => s.status === null)) recheckGroup();
  if (siblings.length === 0) {
    // The shared empty state, without a card of its own inside the Group card
    // and without an action button, since connect and refresh sit right above.
    const empty = document.createElement('div');
    empty.className = 'emptyState glim-content-fade';
    const glyph = document.createElement('span');
    glyph.className = 'emptyGlyph';
    glyph.appendChild(glimGlyph('IconFleet', 20));
    empty.appendChild(glyph);
    const title = document.createElement('span');
    title.textContent = t('options.groupEmpty');
    empty.appendChild(title);
    list.appendChild(empty);
    return;
  }

  // The same card the popup draws (shared.js), without its queue and open
  // actions: this page sets the group up and the popup operates it (GlimStone
  // rule 22), so a settings card never carries buttons that act on a running
  // instance. The popup keeps all three. The default is changed by
  // right-clicking another card.
  const preferred = defaultOf(siblings, preferredId);
  const cards = siblings.map((inst, i) => [
    inst.instanceId,
    instanceCard(inst, {
      index: i,
      isDefault: inst.instanceId === preferred,
      status: inst.status,
      onSetDefault: async (picked) => {
        await writeDefaultTarget(picked.instanceId);
        await renderGroup();
        // The report names the default instance.
        void renderReport();
      },
    }),
  ]);
  view.away.forEach((member) => {
    cards.push([member.id, awayCard(member, { index: cards.length })]);
  });
  const ownId = (await readMember())?.id;
  if (turn !== groupTurn) return;
  view.apps.forEach((app) => {
    cards.push([app.id, deviceCard(app, { index: cards.length, own: app.id === ownId })]);
  });
  if (view.behind.length > 0) cards.push(['behind', behindList(view.behind)]);
  staggerRows(rosterArrivals, cards);
  list.append(...cards.map(([, card]) => card));
  // A browser waiting for approval sees every instance as offline, so the
  // reason is said once above the list.
  const refusal = siblings.find((s) => s.refusal && s.refusal !== 'send.refused')?.refusal;
  if (refusal) {
    refusalNotice = t(refusal);
    say(refusalNotice, false, true);
  } else if (refusalNotice) {
    // Held notices never time out, so an approval has to take it back.
    if (status.textContent === refusalNotice) say('', false);
    refusalNotice = '';
  }
}

/** The approval notice renderGroup holds above the list. */
let refusalNotice = '';

/** Counts renderGroup's calls, so only the latest one draws. */
let groupTurn = 0;

/**
 * How long the page waits before asking the group again while it is not
 * settled: an instance shows offline, this browser waits for approval, or the
 * relay is out of reach. Nothing tells the page when an owner approves the
 * browser on an instance, so it has to ask.
 */
const GROUP_RECHECK_MS = 5000;
let recheckTimer = 0;
/** Whether a check came due while the page was hidden. */
let recheckDue = false;

/** recheckGroup schedules the next quiet check; a hidden page holds it back
 *  until it is shown again. */
function recheckGroup() {
  clearTimeout(recheckTimer);
  recheckTimer = setTimeout(() => {
    recheckDue = true;
    if (!document.hidden) void renderGroup({ quiet: true });
  }, GROUP_RECHECK_MS);
}

document.addEventListener('visibilitychange', () => {
  if (!document.hidden && recheckDue) void renderGroup({ quiet: true });
});

/**
 * showOwnKey shows this browser's key the way an instance shows it beside the
 * browser while it waits for approval there, so the owner can compare them.
 */
async function showOwnKey() {
  if (!(await inGroup())) return;
  const member = await readMember();
  if (!member) return;
  ownKeyEl.textContent = t('options.ownKey', { fingerprint: await relayFingerprint(member.key.publicKey) });
  ownKeyEl.appendChild(glimInfoIcon(t('options.ownKeyTip')));
  ownKeyEl.hidden = false;
}

/** When each instance's card first came in, kept across redraws (staggerRows). */
const rosterArrivals = new Map();

joinForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  joinBtn.disabled = true;
  say(t('options.joining'), true, true);
  if (!(await writeRelayAddress(relayAddressEl.value))) {
    joinBtn.disabled = false;
    joinBtn.setAttribute('data-tip', t('options.relayAddressRefused'));
    say('', false);
    shake(joinBtn);
    return;
  }
  try {
    await writePhrase(phraseInput.value);
  } catch (err) {
    joinBtn.disabled = false;
    // The reason goes into the button's tooltip rather than a sentence that
    // never clears (GlimStone "Failure feedback").
    joinBtn.setAttribute('data-tip', phraseProblemText(err));
    say('', false);
    shake(joinBtn);
    return;
  }
  // A phrase that decodes may still reach nobody, so the relay is asked before
  // this counts as a success.
  try {
    const siblings = await groupInstances();
    // The cards show the members; only an empty group needs a sentence.
    say(siblings.length ? '' : t('options.joinedEmpty'), true);
    joinBtn.removeAttribute('data-tip');
    confirmPulse(joinBtn);
    // The background learns the group's sites and passes on what this
    // browser is already signed in to.
    chrome.runtime.sendMessage({ type: 'knightloader-signins' }).catch(() => {});
  } catch {
    joinBtn.setAttribute('data-tip', t('options.groupUnreachable'));
    say('', false);
    shake(joinBtn);
  }
  joinBtn.disabled = false;
  await renderGroup();
  // With a group the follow switch can turn on, and the report names it.
  await renderAppearance();
  void renderReport();
});

/** Fills the name field with the name in force; the default stands in as the
 *  placeholder for an emptied field. */
async function renderDeviceName() {
  deviceNameEl.maxLength = DEVICE_NAME_MAX;
  deviceNameEl.placeholder = defaultDeviceName();
  if (document.activeElement !== deviceNameEl) deviceNameEl.value = await readDeviceName();
}

/**
 * Saves the name on Enter or when the field is left, through 'change', and as
 * the page goes. The default is not stored, so it keeps following the language,
 * and an emptied field goes back to it. The group hears the name with the next
 * session, so a joined page asks again to show it on this browser's card.
 */
async function saveDeviceName() {
  const typed = deviceNameEl.value.trim();
  const next = typed === defaultDeviceName() ? '' : typed;
  const { deviceName } = await chrome.storage.local.get('deviceName');
  if (next === (deviceName ?? '')) {
    deviceNameEl.value = await readDeviceName();
    return;
  }
  deviceNameEl.value = await writeDeviceName(next);
  confirmPulse(deviceNameEl);
  if (await inGroup()) void renderGroup({ quiet: true });
}

deviceNameEl.addEventListener('change', () => void saveDeviceName());
deviceNameEl.addEventListener('keydown', (e) => {
  if (e.key === 'Enter') deviceNameEl.blur();
});
addEventListener('pagehide', () => void saveDeviceName());

/**
 * The confirmation before leaving the group. GlimStone 1.12.0 keeps the bin
 * neutral because an irreversible action asks first, stating what is at stake.
 *
 * The count comes from the list on screen rather than a relay round trip, so
 * the window opens at once. Escape and a press on the backdrop cancel; there is
 * no corner X.
 */
function openLeaveConfirm() {
  leaveConfirmMessageEl.textContent = t('options.leaveConfirmBody', {
    count: String(list.querySelectorAll('.glim-instance').length),
  });
  leaveConfirmEl.hidden = false;
  // Focus starts on the answer that changes nothing.
  leaveConfirmCancelEl.focus();
  document.addEventListener('keydown', onLeaveConfirmKey);
}

/** `back` receives focus afterwards; after leaving, the bin is hidden, so it
 *  cannot always be the bin. */
function closeLeaveConfirm(back) {
  leaveConfirmEl.hidden = true;
  document.removeEventListener('keydown', onLeaveConfirmKey);
  back?.focus();
}

/**
 * Escape closes the window, and Tab cycles between its two buttons, as
 * aria-modal promises.
 */
function onLeaveConfirmKey(event) {
  if (event.key === 'Escape') {
    event.preventDefault();
    closeLeaveConfirm(leaveBtn);
    return;
  }
  if (event.key !== 'Tab') return;
  const stops = [leaveConfirmCancelEl, leaveConfirmCommitEl];
  const at = stops.indexOf(document.activeElement);
  event.preventDefault();
  // -1 means focus is on the page behind; Tab pulls it back in.
  const next = event.shiftKey ? (at <= 0 ? stops.length - 1 : at - 1) : at === stops.length - 1 ? 0 : at + 1;
  stops[next].focus();
}

leaveBtn.addEventListener('click', () => openLeaveConfirm());
leaveConfirmCancelEl.addEventListener('click', () => closeLeaveConfirm(leaveBtn));
// Only a press on the backdrop itself cancels.
leaveConfirmEl.addEventListener('click', (event) => {
  if (event.target === leaveConfirmEl) closeLeaveConfirm(leaveBtn);
});

leaveConfirmCommitEl.addEventListener('click', async () => {
  // Focus goes to Connect, since renderGroup() hides the bin.
  closeLeaveConfirm(joinBtn);
  // The instances drop this browser's watch lease while the keys still reach
  // them; once they are gone the lease can only run out.
  if ((await clipState()).wanted) await leaveClipLease();
  await forgetGroup();
  // A group joined later arrives afresh, even with the same instances in it.
  rosterArrivals.clear();
  // Leaving stops following and restores the local look, since without a group
  // no instance is left to follow.
  const { followInstance } = await chrome.storage.local.get('followInstance');
  if (followInstance === true) {
    await restoreLocalLook();
    await writeAppearance({ followInstance: false });
    await applyStoredLook();
  }
  phraseInput.value = '';
  phraseInput.type = 'password';
  renderPhraseEye();
  say(t('options.left'), true);
  await renderGroup();
  await renderAppearance();
  void renderReport();
});

refreshBtn.addEventListener('click', async () => {
  refreshBtn.disabled = true;
  await renderGroup();
  // A look that changed on the instance since it was taken comes along.
  if (followInstanceEl.getAttribute('aria-checked') === 'true' && (await adoptFromInstance().catch(() => false))) {
    await applyStoredLook();
    await renderAppearance();
  }
  refreshBtn.disabled = false;
});

/**
 * The language picker: a listbox with flags and no "Automatic" entry. Until the
 * user chooses, the browser's language is resolved and selected, so the picker
 * always shows the language in use.
 */
async function renderLanguagePicker() {
  listbox(
    languageBox,
    LANGUAGES.map((l) => ({ value: l.code, label: l.label, flag: l.flag })),
    currentLanguage(),
    async (code) => {
      await setLanguage(code);
      await loadLanguage();
      applyStaticText();
      await renderLanguagePicker();
      // renderCnl writes the countdown's texts, which applyStaticText does not.
      await renderCnl();
      await renderClip();
      await renderAppearance();
      await renderGroup();
      void renderReport();
    },
  );
}

/**
 * Whether the browser refused the access since this page opened. Page state:
 * the notice explains the switch falling back, and a reload has nothing to
 * explain.
 */
let cnlRefused = false;

/**
 * The switch shows whether Click'n'Load runs, never only whether it is wanted,
 * so it cannot read "on" while the browser withholds the access. Wanted
 * without access brings up the card at the top, whose button asks for it.
 * Switching off unregisters the content scripts, so sites reach
 * 127.0.0.1:9666 as before.
 */
async function renderCnl() {
  const { wanted, on } = await cnlState();
  cnlEnabledEl.setAttribute('aria-checked', String(on));
  cnlAccessEl.hidden = !wanted || on;
  cnlRefusedEl.hidden = on || !cnlRefused;

  // The countdown goes with its switch (GlimStone 1.10.0 and 1.16.0): with
  // Click'n'Load off no batch is ever parked, so nothing reads the number.
  cnlCountdownRow.hidden = !on;

  cnlCountdownLabelEl.textContent = t('options.cnlCountdown');
  cnlCountdownUnitEl.textContent = t('options.seconds');
  cnlCountdownEl.value = String(await readCnlCountdown());
  cnlCountdownUpEl.setAttribute('aria-label', t('options.cnlCountdownUp'));
  cnlCountdownUpEl.setAttribute('data-tip', t('options.cnlCountdownUp'));
  cnlCountdownDownEl.setAttribute('aria-label', t('options.cnlCountdownDown'));
  cnlCountdownDownEl.setAttribute('data-tip', t('options.cnlCountdownDown'));
  markCountdownEnds();
}

/** Disables a stepper at the end of its range, read from the input's min and
 *  max. */
function markCountdownEnds() {
  const v = Number(cnlCountdownEl.value);
  cnlCountdownDownEl.disabled = v <= Number(cnlCountdownEl.min);
  cnlCountdownUpEl.disabled = v >= Number(cnlCountdownEl.max);
}

/**
 * The field's own stepper arrows replace the native ones (GlimStone 1.7.0), so
 * the value can be nudged without typing. stepUp and stepDown honour the
 * element's min, max and step, and the dispatched 'change' saves the value.
 */
function stepCountdown(by) {
  try {
    if (by > 0) cnlCountdownEl.stepUp();
    else cnlCountdownEl.stepDown();
  } catch {
    // stepUp throws when the field is empty or out of range. Land somewhere
    // valid rather than doing nothing.
    cnlCountdownEl.value = String(CNL_COUNTDOWN_DEFAULT);
  }
  cnlCountdownEl.dispatchEvent(new Event('change'));
}

cnlCountdownUpEl.addEventListener('click', () => stepCountdown(1));
cnlCountdownDownEl.addEventListener('click', () => stepCountdown(-1));

/**
 * The wheel nudges the field, but only while it has focus (GlimStone 1.8.0), so
 * scrolling past it cannot change the value. preventDefault comes before the
 * range check because while focused this handler is the scroll. Only the sign
 * of the delta counts, since trackpads report fractions; the steppers' disabled
 * state marks the ends.
 */
cnlCountdownEl.addEventListener(
  'wheel',
  (event) => {
    if (document.activeElement !== cnlCountdownEl) return;
    if (event.deltaY === 0) return;
    const up = event.deltaY < 0;
    event.preventDefault();
    if (up ? cnlCountdownUpEl.disabled : cnlCountdownDownEl.disabled) return;
    stepCountdown(up ? 1 : -1);
  },
  { passive: false },
);

// Saved on 'change' rather than 'input', which would store 3 on the way to 30.
// writeCnlCountdown clamps the value.
cnlCountdownEl.addEventListener('change', async () => {
  cnlCountdownEl.value = String(await writeCnlCountdown(cnlCountdownEl.value));
  markCountdownEnds();
});

// No status message: the switch is the feedback, and say() writes into the
// group card. Switching off also hands the access back.
cnlEnabledEl.addEventListener('click', async () => {
  if (cnlEnabledEl.getAttribute('aria-checked') !== 'true') {
    await turnCnlOn();
    return;
  }
  cnlEnabledEl.setAttribute('aria-checked', 'false');
  // The countdown row follows the switch at once.
  cnlCountdownRow.hidden = true;
  cnlRefused = false;
  // The access to all websites stays while taking over downloads or finding
  // media still runs on it.
  await releaseFeature('cnlEnabled');
  await renderCnl();
});

/** Nothing may be awaited before requestCnlAccess, or the click stops counting
 *  as a gesture. */
async function turnCnlOn() {
  const granted = await requestCnlAccess();
  cnlRefused = !granted;
  await renderCnl();
  if (!granted) {
    shake(cnlEnabledEl);
    cnlRefusedEl.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }
}

cnlAccessAllowEl.addEventListener('click', () => void turnCnlOn());
cnlAccessKeepOffEl.addEventListener('click', async () => {
  await chrome.storage.local.set({ cnlEnabled: false });
  await renderCnl();
});

// The browser's own extension settings change the access too.
chrome.permissions.onAdded.addListener(() => void renderCnl());
chrome.permissions.onRemoved.addListener(() => void renderCnl());

/**
 * Devices whose watch could not be switched off from here, for the notice.
 * Page state, like cnlRefused.
 */
let clipStopFailed = '';

/**
 * The switch shows whether the watch runs (clipState in clipwatch.js). Off,
 * the notice says why when the reason is not the user's own click: the browser
 * refused the clipboard, another device switched it off, or there is no group
 * to send to. clipNotice in storage carries the first two from background.js.
 */
async function renderClip() {
  const { wanted, on } = await clipState();
  const { clipNotice } = await chrome.storage.local.get('clipNotice');
  clipEnabledEl.setAttribute('aria-checked', String(on));
  let title = '';
  let reason = '';
  if (on) {
    if (clipStopFailed) {
      title = t('options.clipToggle');
      reason = t('options.clipElsewhereStopFailed', { device: clipStopFailed });
    }
  } else if (wanted || clipNotice === 'refused') {
    title = t('options.clipRefusedTitle');
    reason = t('options.clipRefused');
  } else if (clipNotice === 'stopped') {
    title = t('options.clipStoppedTitle');
    reason = t('options.clipStopped');
  } else if (clipNotice === 'noGroup') {
    title = t('options.clipToggle');
    reason = t('options.clipNoGroup', { card: t('options.groupHeading') });
  }
  document.getElementById('clipNoticeTitle').textContent = title;
  document.getElementById('clipNoticeReason').textContent = reason;
  clipNoticeEl.hidden = !reason;
}

clipEnabledEl.addEventListener('click', async () => {
  if (clipEnabledEl.getAttribute('aria-checked') !== 'true') {
    await turnClipOn();
    return;
  }
  clipStopFailed = '';
  await chrome.storage.local.set({ clipWatch: false, clipNotice: '' });
  await renderClip();
});

/**
 * Nothing may be awaited before the permission request, or the click stops
 * counting as a gesture. With the permission and a group, the group is asked
 * who else watches; when another device does, the window asks what to do.
 */
async function turnClipOn() {
  let granted = false;
  try {
    granted = await chrome.permissions.request({ permissions: ['clipboardRead'] });
  } catch {
    granted = false;
  }
  if (!granted || !(await inGroup())) {
    await chrome.storage.local.set({ clipNotice: granted ? 'noGroup' : 'refused' });
    await renderClip();
    shake(clipEnabledEl);
    clipNoticeEl.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    return;
  }
  clipEnabledEl.disabled = true;
  let others = [];
  try {
    others = await clipOthers();
  } catch {
    // Nobody to warn about is the better guess than refusing the switch.
    others = [];
  }
  clipEnabledEl.disabled = false;
  if (others.length) {
    openClipElsewhere(others);
    return;
  }
  await switchClipOn();
}

async function switchClipOn() {
  await chrome.storage.local.set({ clipWatch: true, clipNotice: '' });
  await renderClip();
}

/** The other watchers in the group, as the default instance lists them. */
async function clipOthers() {
  const me = await clipWatcherId();
  return withGroup(async ({ siblings, call }) => {
    const target = defaultOf(siblings, await readDefaultTarget());
    if (!target) return [];
    const res = await call(target, 'GET', '/api/clipboard-watchers');
    if (res.status !== 200) return [];
    const list = JSON.parse(res.body);
    return Array.isArray(list) ? list.filter((w) => w && typeof w.id === 'string' && w.id !== me) : [];
  });
}

/** Asks each watcher to stop and returns the names of those that could not be reached. */
async function stopClipOthers(others) {
  const missed = new Set(others.map((w) => w.name || w.id));
  try {
    await withGroup(async ({ siblings, call }) => {
      const target = defaultOf(siblings, await readDefaultTarget());
      if (!target) return;
      for (const w of others) {
        const res = await call(target, 'POST', `${clipWatcherPath(w.id)}/stop`).catch(() => null);
        if (res?.status === 204) missed.delete(w.name || w.id);
      }
    });
  } catch {
    // Every name stays in the list.
  }
  return [...missed];
}

/** clipKindLabel names a kind of watcher. The keys are written out for check-locales.mjs. */
function clipKindLabel(kind) {
  if (kind === 'desktop') return t('options.clipKind.desktop');
  if (kind === 'web') return t('options.clipKind.web');
  return t('options.clipKind.extension');
}

let clipPending = [];

function openClipElsewhere(others) {
  clipPending = others;
  clipElsewhereListEl.replaceChildren(
    ...others.map((w) => {
      const li = document.createElement('li');
      li.textContent = t('options.clipWatcherLine', {
        device: w.name || w.id,
        kind: clipKindLabel(w.kind),
        instance: w.instance || '',
      });
      return li;
    }),
  );
  clipElsewhereEl.hidden = false;
  clipElsewhereCancelEl.focus();
  document.addEventListener('keydown', onClipElsewhereKey);
}

function closeClipElsewhere() {
  clipElsewhereEl.hidden = true;
  document.removeEventListener('keydown', onClipElsewhereKey);
  clipEnabledEl.focus();
}

/** Escape cancels and Tab cycles through the three buttons, as in the leave window. */
function onClipElsewhereKey(event) {
  if (event.key === 'Escape') {
    event.preventDefault();
    closeClipElsewhere();
    return;
  }
  if (event.key !== 'Tab') return;
  const stops = [clipElsewhereCancelEl, clipElsewhereKeepEl, clipElsewhereStopEl];
  const at = stops.indexOf(document.activeElement);
  event.preventDefault();
  const next = event.shiftKey ? (at <= 0 ? stops.length - 1 : at - 1) : at === stops.length - 1 ? 0 : at + 1;
  stops[next].focus();
}

clipElsewhereCancelEl.addEventListener('click', () => closeClipElsewhere());
clipElsewhereEl.addEventListener('click', (event) => {
  if (event.target === clipElsewhereEl) closeClipElsewhere();
});
clipElsewhereKeepEl.addEventListener('click', async () => {
  closeClipElsewhere();
  await switchClipOn();
});
clipElsewhereStopEl.addEventListener('click', async () => {
  clipElsewhereStopEl.disabled = true;
  clipStopFailed = (await stopClipOthers(clipPending)).join(', ');
  clipElsewhereStopEl.disabled = false;
  closeClipElsewhere();
  await switchClipOn();
});

// background.js switches the watch off when the browser refuses the clipboard
// or another device asks it to stop.
chrome.storage.onChanged.addListener((changes, area) => {
  if (area === 'local' && (changes.clipWatch || changes.clipNotice)) void renderClip();
});
chrome.permissions.onAdded.addListener(() => void renderClip());
chrome.permissions.onRemoved.addListener(() => void renderClip());

// Appearance: theme, corners, accent and the rainbow. appearance.js applies
// them at the top of every page, and the look can also be taken from the
// default instance (adoptFromInstance in appearance.js).

/**
 * Whether disco has been found while this page is open. Page state and never
 * storage: once somebody leaves with disco off, the switch is gone until the
 * gesture is made again. The turn-ons are counted here too.
 */
let discoFound = false;
const discoTaps = { taps: 0, last: 0 };

/** The same for the leaf, the shape found by tapping a chosen square five more
 *  times (leafTap in appearance.js). */
let leafFound = false;
const leafTaps = { taps: 0 };

/** The same for the stone, the light found by tapping a chosen glow five more
 *  times (stoneTap in appearance.js). */
let stoneFound = false;
const stoneTaps = { taps: 0 };

/** Wires a rainbow switch: write, apply, redraw. */
function wireRainbowSwitch(el, key) {
  el.addEventListener('click', async () => {
    const on = el.getAttribute('aria-checked') !== 'true';
    const patch = { [key]: on };
    // A fresh offset makes turning rotation on visible, as on the web UI's
    // Look page.
    if (key === 'rainbowRotate' && on) {
      patch.rainbowSeed = 1 + Math.floor(Math.random() * (RAINBOW.length - 1));
    }
    // The fifth quick turn-on of the rainbow unlocks disco and starts it, so
    // the gesture ends on a palette that is already walking.
    if (key === 'rainbow' && discoTap(discoTaps, on, Date.now())) {
      patch.rainbowDisco = true;
      discoFound = true;
    }
    await writeAppearance(patch);
    const next = await readAppearance();
    // Disco walks the palette on its own clock, and a wipe would only drag
    // behind it.
    if (key !== 'rainbowDisco') wipeColours();
    applyRainbow(next.rainbow);
    await renderAppearance();
  });
}

let wipeTimer = 0;

/**
 * wipeColours lets the next change of the rainbow, or of the whole look, cross
 * the page together instead of every hued element snapping on its own
 * (GlimStone's colour wipe). The class stays only as long as the wipe, so
 * ordinary hovers keep their own timing. Not for a colour being dragged in the
 * picker, which has to follow the pointer.
 */
function wipeColours() {
  const root = document.documentElement;
  root.classList.add('glim-colour-wipe');
  clearTimeout(wipeTimer);
  wipeTimer = setTimeout(() => root.classList.remove('glim-colour-wipe'), motionMs('--motion-wipe-dur') + 50);
}
wireRainbowSwitch(rainbowOnEl, 'rainbow');
wireRainbowSwitch(rainbowReactiveEl, 'rainbowReactive');
wireRainbowSwitch(rainbowRotateEl, 'rainbowRotate');
wireRainbowSwitch(rainbowDiscoEl, 'rainbowDisco');

/**
 * Takes the look from the default instance, or goes back to the local one.
 * The look is stored, so no page waits on the relay before painting, and taken
 * again whenever a page opens (refreshFollowedLook) or Refresh is pressed.
 */
followInstanceEl.addEventListener('click', async () => {
  const on = followInstanceEl.getAttribute('aria-checked') !== 'true';
  // Without a group there is no instance to ask, so the switch stays off and
  // the bubble names the card that fixes it.
  if (on && !(await inGroup())) {
    shake(followInstanceEl);
    glimFlashTip(followInstanceEl, t('options.followNoGroup', { card: t('options.groupHeading') }));
    return;
  }
  if (on) {
    followInstanceEl.setAttribute('aria-checked', 'true');
    // A snapshot first, so switching off restores the local look.
    await stashLocalLook();
    const ok = await adoptFromInstance().catch(() => false);
    if (!ok) {
      followInstanceEl.setAttribute('aria-checked', 'false');
      say(t('options.followFailed'), false);
      // The switch snaps back visibly.
      shake(followInstanceEl);
      return;
    }
    // The instance answered, which is the part that could have failed.
    confirmPulse(followInstanceEl);
  } else {
    await restoreLocalLook();
  }
  await writeAppearance({ followInstance: on });
  await applyStoredLook();
  await renderAppearance();
});

/** applyStoredLook puts the whole stored look on the page, after it was taken
 *  from the instance or given back. */
async function applyStoredLook() {
  const next = await readAppearance();
  applyTheme(next.theme);
  applyShape(next.shape);
  applyLight(next.light);
  applyGlyphs(next.glyphs);
  applyLayout(next.layout);
  wipeColours();
  applyAccent(next.accent);
  applyRainbow(next.rainbow);
}

/**
 * The keys adopting the instance's look replaces or clears, and so the ones
 * the stash keeps.
 */
const ADOPTED_KEYS = [
  'theme', 'accent', 'tone', 'toneStrength',
  'shape', 'light', 'glyphs', 'layout', 'rainbow', 'rainbowReactive', 'rainbowRotate', 'rainbowSeed', 'rainbowPalette',
];

async function stashLocalLook() {
  const mine = await chrome.storage.local.get(ADOPTED_KEYS);
  await chrome.storage.local.set({ lookBeforeFollow: mine });
}

/**
 * restoreLocalLook puts back the look from before adopting and drops the
 * snapshot. Keys that were absent are removed, since chrome.storage would keep
 * an undefined as a value.
 */
async function restoreLocalLook() {
  const { lookBeforeFollow } = await chrome.storage.local.get('lookBeforeFollow');
  if (!lookBeforeFollow) return;
  const put = {};
  const drop = [];
  for (const k of ADOPTED_KEYS) {
    if (k in lookBeforeFollow) put[k] = lookBeforeFollow[k];
    else drop.push(k);
  }
  if (drop.length) await chrome.storage.local.remove(drop);
  if (Object.keys(put).length) await chrome.storage.local.set(put);
  await chrome.storage.local.remove('lookBeforeFollow');
}

const themeSeg = document.getElementById('themeSeg');
const shapeSeg = document.getElementById('shapeSeg');
const lightSeg = document.getElementById('lightSeg');
const glyphsSeg = document.getElementById('glyphsSeg');
const layoutSeg = document.getElementById('layoutSeg');
const toneSeg = document.getElementById('toneSeg');
const accentChoice = document.getElementById('accentChoice');
const toneChoice = document.getElementById('toneChoice');

oledEl.addEventListener('click', async () => {
  if (oledEl.getAttribute('aria-disabled') === 'true') return shake(oledEl);
  const on = oledEl.getAttribute('aria-checked') !== 'true';
  await writeAppearance({ oled: on });
  applyOled(on);
  await renderAppearance();
});

// The device's dark decides whether OLED shows under System, and the system's
// colour can change in its settings while this page waits behind them.
matchMedia('(prefers-color-scheme: light)').addEventListener('change', () => void renderAppearance());
addEventListener('focus', async () => {
  const a = await readAppearance();
  if (a.accent !== SYSTEM_ACCENT) return;
  applyAccent(a.accent);
  await renderAppearance();
});

/**
 * paintHues gives every card a palette position and the rainbow rows their own
 * run. A position points at the root's colours, so a palette change or a
 * rotation needs no second pass.
 */
function paintHues() {
  // Positions go on the card, so everything inside that uses --accent follows.
  setHues([...document.querySelectorAll('.glim-card')]);
  // The rainbow rows are a set of their own, as on the web UI's Look page.
  setHues([rainbowRow, rainbowReactiveRow, rainbowRotateRow, rainbowDiscoRow]);
  // Every selector that sets a value wears a colour of its own on its chosen
  // segment, counted in the order they stand (GlimStone 3.5.0).
  setHues([themeSeg, shapeSeg, lightSeg, glyphsSeg, layoutSeg, toneSeg]);
}

let openPicker = null;

/**
 * pickColour floats GlimStone's picker under `anchor`. Every move is taken at
 * once, so backing out with Escape or a click beside it hands `revert` the
 * colour it opened on. A second click on the anchor leaves the open one be.
 */
function pickColour(anchor, start, { take, revert, onClose }) {
  if (openPicker?.anchor === anchor) return;
  const picker = GlimStone.mountColorPicker(document.body, {
    value: start,
    anchor,
    names: false,
    text: GlimStone.componentText(currentLanguage()).colorPicker,
    onInput: take,
    onApply: take,
    onCancel: revert,
    onClose: () => {
      if (openPicker?.picker === picker) openPicker = null;
      onClose();
    },
  });
  openPicker = { anchor, picker };
}

/** swatch builds one round button of the rainbow palette, which opens the picker on its colour. */
function swatch(hex, { label: name, onEdit, onEditClose }) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'glim-swatch';
  b.style.backgroundColor = hex;
  b.setAttribute('data-tip', name);
  b.setAttribute('aria-label', name);
  b.addEventListener('click', () => pickColour(b, hex, { take: onEdit, revert: () => onEdit(hex), onClose: onEditClose }));
  return b;
}

/** The presets' names, by the name ACCENTS gives them. */
const PRESET_WORDS = {
  Sunflower: 'options.hueSunflower',
  Blue: 'options.hueBlue',
  Green: 'options.hueGreen',
  Red: 'options.hueRed',
  Purple: 'options.huePurple',
  Orange: 'options.hueOrange',
  Teal: 'options.hueTeal',
  Magenta: 'options.hueMagenta',
};

/** presetName is what a preset is called in the page's language. */
function presetName(hex) {
  const at = ACCENTS.findIndex((a) => a.hex.toLowerCase() === hex.toLowerCase());
  return t(PRESET_WORDS[ACCENTS[at].name]);
}

const TONE_STRENGTH_WORDS = { neutral: 'options.toneNeutral', soft: 'options.toneSoft', strong: 'options.toneStrong' };
const TONE_STRENGTH_GLYPHS = { neutral: 'IconToneNeutral', soft: 'IconToneSoft', strong: 'IconToneStrong' };

/**
 * hueRow draws GlimStone's AccentChoice or ToneChoice into `host`: a radio
 * group of discs with the arrows moving round it, then the swatch of one's own
 * that opens the picker. `disc` says how a choice is drawn and named, and
 * `was` is the stored value a picker closed without a choice goes back to.
 */
function hueRow(host, { label, choices, checked, disc, onChoose, own, ownStart, was, onMix }) {
  host.replaceChildren();
  const group = document.createElement('div');
  group.setAttribute('role', 'radiogroup');
  group.setAttribute('aria-label', label);
  group.style.display = 'contents';
  const radios = choices.map((choice, at) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.setAttribute('role', 'radio');
    b.setAttribute('aria-checked', String(at === checked));
    b.tabIndex = at === Math.max(checked, 0) ? 0 : -1;
    b.className = 'glim-hue-disc';
    const face = document.createElement('span');
    b.appendChild(face);
    const name = disc(choice, b, face);
    b.setAttribute('aria-label', name);
    b.setAttribute('data-tip', name);
    b.addEventListener('click', () => onChoose(choice));
    b.addEventListener('keydown', (e) => {
      const next = hueChoiceStep(e.key, at, choices.length, getComputedStyle(b).direction === 'rtl');
      if (next === undefined) return;
      e.preventDefault();
      // The row is drawn again, so the focus goes to the new one by its place.
      void Promise.resolve(onChoose(choices[next])).then(() => host.querySelectorAll('[role="radio"]')[next]?.focus());
    });
    group.appendChild(b);
    return b;
  });
  const mine = document.createElement('button');
  mine.type = 'button';
  mine.className = 'glim-hue-disc glim-hue-disc--own';
  const mineFace = document.createElement('span');
  mine.appendChild(mineFace);
  const nameOwn = (hex) => {
    const name = hex ? `${t('options.hueOwn')} ${hex}` : t('options.hueOwn');
    mine.setAttribute('aria-label', name);
    mine.setAttribute('data-tip', hex ? name : t('options.hueOwnHint'));
    mine.setAttribute('aria-pressed', String(!!hex));
    mineFace.style.background = hex ?? '';
  };
  nameOwn(own);
  mine.addEventListener('click', () => {
    pickColour(mine, ownStart, {
      take: async (hex) => {
        // The swatch follows the drag itself, since drawing the row again would
        // take away the button the picker hangs from.
        nameOwn(hex);
        for (const r of radios) r.setAttribute('aria-checked', 'false');
        await onMix(hex);
      },
      revert: () => onMix(was),
      onClose: () => void renderAppearance(),
    });
  });
  host.append(group, mine);
}
/** The reset badge, at the badge size the swatches follow. */
function resetBadge(onClick) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'glim-reset glim-btn-neutral';
  // Half the badge's box.
  b.appendChild(glimGlyph('IconRefresh', 16));
  b.setAttribute('data-tip', t('options.accentReset'));
  b.setAttribute('aria-label', t('options.accentReset'));
  b.addEventListener('click', onClick);
  return b;
}

/** The glyph each selector value wears, GlimStone's drawing for that meaning. */
const SEG_GLYPHS = {
  dark: 'IconMoon',
  light: 'IconSun',
  system: 'IconThemeSystem',
  round: 'IconCornerRound',
  soft: 'IconCornerSoft',
  square: 'IconCornerSquare',
  leaf: 'IconCornerLeaf',
  off: 'IconLightOff',
  edge: 'IconLightEdge',
  glow: 'IconLightGlow',
  stone: 'IconLightStone',
  filled: 'IconGlyphsFilled',
  line: 'IconGlyphsLine',
  cards: 'IconLayoutCards',
  flat: 'IconLayoutFlat',
};

/**
 * segment builds a "well" selector, the web UI's Tabs with variant="well".
 * aria-pressed marks the active segment for screen readers and the stylesheet
 * alike.
 */
function segment(host, options, current, onPick) {
  clearSegments(host);
  for (const o of options) {
    const b = document.createElement('button');
    b.type = 'button';
    const words = document.createElement('span');
    words.textContent = o.label;
    b.append(glimGlyph(o.glyph ?? SEG_GLYPHS[o.value], 16), words);
    b.setAttribute('aria-pressed', String(o.value === current));
    b.addEventListener('click', () => onPick(o.value));
    host.appendChild(b);
  }
  fitSegments(host);
  watchSegThumb(host);
}

/**
 * The rainbow palette as the swatches show it, updated on every drag frame: a
 * frame that read the palette back from storage could miss the frame before it
 * and write that colour back over its edit. renderAppearance reseeds it.
 */
let livePalette = [];

/**
 * editPaletteColour stores one position of the rainbow palette and paints it
 * while the picker is still open. A walking disco keeps a loop built from the
 * palette it started with, and its next frame would paint those colours back,
 * so it is applied again too.
 */
async function editPaletteColour(i, hex) {
  const palette = livePalette.slice();
  palette[i] = hex;
  livePalette = palette;
  await writeAppearance({ rainbowPalette: palette });
  const a = await readAppearance();
  applyRainbow(a.rainbow);
  applyDisco(a.disco);
}

async function renderAppearance() {
  const a = await readAppearance();
  livePalette = a.rainbow.palette.slice();

  segment(
    themeSeg,
    [
      { value: 'dark', label: t('options.themeDark') },
      { value: 'light', label: t('options.themeLight') },
      { value: 'system', label: t('options.themeSystem') },
    ],
    a.theme,
    async (v) => {
      await writeAppearance({ theme: v });
      applyTheme(v);
      await renderAppearance();
    },
  );

  // A leaf in force counts as found, so its segment stays until the page is
  // left, as disco's switch does.
  if (a.shape === 'leaf') leafFound = true;
  segment(
    shapeSeg,
    [
      { value: 'round', label: t('options.shapeRound') },
      { value: 'soft', label: t('options.shapeSlightlyRounded') },
      { value: 'square', label: t('options.shapeSquare') },
      ...(leafFound ? [{ value: 'leaf', label: t('options.shapeLeaf') }] : []),
    ],
    a.shape,
    async (v) => {
      // Taps on a chosen square count toward the hidden shape.
      const found = leafTap(leafTaps, v, a.shape);
      if (found) leafFound = true;
      const next = found ?? v;
      await writeAppearance({ shape: next });
      applyShape(next);
      await renderAppearance();
    },
  );

  if (a.light === 'stone') stoneFound = true;
  segment(
    lightSeg,
    [
      { value: 'off', label: t('options.lightOff') },
      { value: 'edge', label: t('options.lightEdge') },
      { value: 'glow', label: t('options.lightGlow') },
      ...(stoneFound ? [{ value: 'stone', label: t('options.lightStone') }] : []),
    ],
    a.light,
    async (v) => {
      // Taps on a chosen glow count toward the hidden level.
      const found = stoneTap(stoneTaps, v, a.light);
      if (found) stoneFound = true;
      const next = found ?? v;
      await writeAppearance({ light: next });
      applyLight(next);
      await renderAppearance();
    },
  );

  segment(
    glyphsSeg,
    [
      { value: 'filled', label: t('options.glyphsFilled') },
      { value: 'line', label: t('options.glyphsLine') },
    ],
    a.glyphs,
    async (v) => {
      await writeAppearance({ glyphs: v });
      applyGlyphs(v);
      await renderAppearance();
    },
  );

  segment(
    layoutSeg,
    [
      { value: 'cards', label: t('options.layoutCards') },
      { value: 'flat', label: t('options.layoutFlat') },
    ],
    a.layout,
    async (v) => {
      await writeAppearance({ layout: v });
      wipeColours();
      applyLayout(v);
      await renderAppearance();
    },
  );

  // OLED keeps its state while light shows, where it does nothing, so its
  // words rest dimmed then. With Light chosen it refuses and says why.
  oledEl.setAttribute('aria-checked', String(a.oled));
  setDimmed([labelWordsOf(document.getElementById('oledLabel'))], !darkShowing(a.theme));
  if (a.theme === 'light') {
    oledEl.setAttribute('aria-disabled', 'true');
    oledEl.setAttribute(
      'data-tip',
      t('options.oledLight', { dark: t('options.themeDark'), system: t('options.themeSystem'), light: t('options.themeLight') }),
    );
  } else {
    oledEl.removeAttribute('aria-disabled');
    oledEl.removeAttribute('data-tip');
  }

  // The system's colour, in Firefox and Safari, wears the wand before the
  // presets.
  const system = browserAccent();
  const pickAccent = async (v) => {
    await writeAppearance({ accent: v });
    applyAccent(v);
  };
  hueRow(accentChoice, {
    label: t('options.accentLabel'),
    choices: accentChoices(system),
    checked: accentChecked(a.accent, system),
    disc: (choice, b, face) => {
      if (choice !== SYSTEM_ACCENT) {
        face.style.background = choice;
        return presetName(choice);
      }
      b.classList.add('glim-accent-system');
      face.style.background = system;
      face.style.color = contrastOn(system);
      face.appendChild(glimGlyph('IconAccentSystem', 14));
      return t('options.accentSystem');
    },
    onChoose: async (v) => {
      await pickAccent(v);
      await renderAppearance();
    },
    own: ownColour(a.accent),
    ownStart: (a.accent === SYSTEM_ACCENT ? system : a.accent) || DEFAULT_ACCENT,
    was: a.accent,
    onMix: pickAccent,
  });

  // The ground tone follows the accent, drawn as a ring, until a colour of its
  // own is picked.
  const pickTone = async (v) => {
    await writeAppearance({ tone: v });
    applyTone(v);
  };
  hueRow(toneChoice, {
    label: t('options.toneLabel'),
    choices: toneChoices(),
    checked: toneChecked(a.tone),
    disc: (choice, b, face) => {
      if (choice) {
        face.style.background = choice;
        return presetName(choice);
      }
      b.classList.add('glim-tone-follow');
      return t('options.toneFollow');
    },
    onChoose: async (v) => {
      await pickTone(v);
      await renderAppearance();
    },
    own: ownColour(a.tone),
    ownStart: a.tone || DEFAULT_ACCENT,
    was: a.tone,
    onMix: pickTone,
  });

  segment(
    toneSeg,
    TONE_STRENGTHS.map((s) => ({ value: s, label: t(TONE_STRENGTH_WORDS[s]), glyph: TONE_STRENGTH_GLYPHS[s] })),
    a.toneStrength,
    async (v) => {
      await writeAppearance({ toneStrength: v });
      applyToneStrength(v);
      await renderAppearance();
    },
  );

  // The rainbow, with the same three switches in the same order as the web
  // UI's Look page.
  rainbowOnEl.setAttribute('aria-checked', String(a.rainbow.on));
  rainbowReactiveEl.setAttribute('aria-checked', String(a.rainbow.reactive));
  rainbowRotateEl.setAttribute('aria-checked', String(a.rainbow.rotate));
  rainbowDiscoEl.setAttribute('aria-checked', String(a.disco));
  // A switch that hid the value it is showing would be lying, so disco in
  // force counts as found, and the switch stays until the page is left.
  if (a.disco) discoFound = true;
  // The dimming for these rows and for the follow switch happens together at
  // the end, so two passes cannot overwrite each other.

  paletteSwatches.innerHTML = '';
  a.rainbow.palette.forEach((hex, i) => {
    // A click edits that position through the accent's popover.
    const b = swatch(hex, {
      label: t('options.palettePosition', { position: i + 1 }),
      onEdit: async (next) => {
        await editPaletteColour(i, next);
        b.style.backgroundColor = next;
        paintHues();
      },
      onEditClose: () => void renderAppearance(),
    });
    // Each swatch also wears its own position, so the row shows the mode.
    setHue(b, i);
    paletteSwatches.appendChild(b);
  });
  // Back to the shipped palette. Always shown, since an unreadable palette is
  // when the way back is hardest to find.
  paletteSwatches.appendChild(
    resetBadge(async () => {
      await writeAppearance({ rainbowPalette: null });
      const back = await readAppearance();
      wipeColours();
      applyRainbow(back.rainbow);
      await renderAppearance();
    }),
  );

  // `joined` comes from what is stored, not the roster, so an instance that is
  // briefly offline does not flip the switch. `&& joined` covers a stored
  // followInstance left over without a group.
  const joined = await inGroup();
  const following = a.followInstance && joined;
  followInstanceEl.setAttribute('aria-checked', String(following));

  // Reactive, rotation and the palette are hidden rather than dimmed while the
  // rainbow is off (GlimStone 1.10.0); the mode's own switch stays.
  const rainbowIsOff = !a.rainbow.on;
  rainbowReactiveRow.hidden = rainbowIsOff;
  rainbowRotateRow.hidden = rainbowIsOff;
  rainbowDiscoRow.hidden = rainbowIsOff || !discoFound;
  paletteRow.hidden = rainbowIsOff;

  // While the instance decides the look, its settings are shown but refused
  // through the controls' own `disabled`. The labels' words are dimmed so the
  // "(i)" stays readable.
  setRefused([themeSeg, shapeSeg, lightSeg, glyphsSeg, layoutSeg, toneSeg], following);
  for (const label of ['themeLabel', 'shapeLabel', 'lightLabel', 'glyphsLabel', 'layoutLabel', 'toneLabel', 'toneStrengthLabel']) {
    setDimmed([labelWordsOf(document.getElementById(label))], following);
  }
  setRefused([rainbowOnEl, rainbowReactiveEl, rainbowRotateEl], following);
  setRefused([paletteSwatches], following);
  setDimmed([labelWordsOf(rainbowLabelEl)], following);
  setDimmed([labelWordsOf(rainbowReactiveLabelEl)], following);
  setDimmed([labelWordsOf(rainbowRotateLabelEl)], following);
  setDimmed([labelWordsOf(paletteLabelEl)], following);

  // Under the rainbow the accent still paints the popup's tab strip and
  // collector buttons, so the row is dimmed but stays usable, and its bubble
  // says the rainbow is in charge (GlimStone 1.16.0), with the web UI's
  // sentence. Following the instance refuses it outright.
  setDimmed([labelWordsOf(accentLabelEl)], following || a.rainbow.on);
  setRefused([accentChoice, toneChoice], following);
  glimSetInfo(
    'accentLabel',
    a.rainbow.on ? `${t('options.accentHint')} ${t('options.accentRainbowOwns')}` : t('options.accentHint'),
  );

  // The report names the look, so it comes last. Disco before it: it walks on
  // from the stored palette, which the calls above have just applied.
  paintHues();
  applyDisco(a.disco);
  void renderReport();
}

// Problems: a report to paste into an issue, so it arrives with the version
// and the shape of the setup. It leaves out anything private: no instance
// address, no token, no relay key.

// The GlimStone version and repository come from appearance.js, beside the
// ports they describe, rather than from a number kept next to this card.
const REPO_URL = 'https://github.com/junkerderprovinz/knightloader';
const DISCORD_URL = 'https://discord.gg/2CTZyKaFb6';
// The widget page for the coffee handle in the README's donate row.
const COFFEE_WIDGET_URL = 'https://buymeacoffee.com/widget/page/junkerderprovinz?color=%23FFDD00';
// PayPal's hosted donation button, the same address the web UI's About card
// and the README's donate row use. GlimStone's PayPal window needs a PayPal
// app's client id and a plan per interval, which this project does not have.
const PAYPAL_URL = 'https://www.paypal.com/donate/?hosted_button_id=76FVV52TKXTUS';

/**
 * The number on a version card, as GlimStone's numberLink has it: plain text
 * that opens the newest release of its project. A build that is no release
 * says so and links nowhere.
 */
function versionNumber(el, repo, number) {
  const released = /^\d+(\.\d+)+$/.test(number);
  el.textContent = released ? number : t('options.versionCard.unreleased', { version: number });
  if (released) el.href = `${repo}/releases/latest`;
  else el.removeAttribute('href');
}

/** The add-on store this browser updates the extension from. */
function addonStore() {
  if (location.protocol === 'moz-extension:') return 'Firefox Add-ons';
  if (/Edg\//.test(navigator.userAgent)) return 'Microsoft Edge Add-ons';
  return 'Chrome Web Store';
}

/**
 * The Version and Components cards, then the Help and About cards: the
 * extension's version with where its updates come from, every other version
 * it carries, the ways to report something, then a thank-you and the ways to
 * give. The extension's version comes from the manifest.
 */
function renderAbout() {
  const text = document.getElementById('aboutText');
  const gh = document.getElementById('aboutGithub');
  const discord = document.getElementById('aboutDiscord');
  if (!text) return;
  document.getElementById('versionHeading').textContent = t('options.aboutVersion');
  glimSetInfo('versionHeading', t('options.versionCard.hint', { app: 'KnightLoader' }));
  // The extension carries KnightLoader's own number, so its release is the
  // main one.
  const own = chrome.runtime.getManifest().version;
  versionNumber(document.getElementById('versionNumber'), REPO_URL, own);
  document.getElementById('versionLine').textContent = t('options.versionCard.store', { store: addonStore() });
  const whatsNew = document.getElementById('versionWhatsNew');
  whatsNew.replaceChildren(glimGlyph('IconWhatsNew', 14), document.createTextNode(t('options.versionCard.whatsNew')));
  // The extension keeps no window of changes, so this version's notes open on
  // its release page.
  whatsNew.onclick = () => window.open(`${REPO_URL}/releases/tag/v${own}`, '_blank', 'noopener');

  document.getElementById('componentsHeading').textContent = t('options.componentsCard.title');
  glimSetInfo('componentsHeading', t('options.componentsCard.hint', { app: 'KnightLoader' }));
  // The extension brings no program of its own, so GlimStone is its one row.
  const row = document.createElement('li');
  row.className = 'glim-version-row';
  const name = document.createElement('span');
  name.className = 'glim-version-name';
  const part = document.createElement('span');
  part.className = 'glim-version-part';
  part.textContent = 'GlimStone';
  name.append(part, glimInfoIcon(t('options.componentsCard.design')));
  const number = document.createElement('a');
  number.className = 'glim-num glim-version-number';
  number.target = '_blank';
  number.rel = 'noreferrer noopener';
  versionNumber(number, GLIMSTONE_REPO, GLIMSTONE_VERSION);
  row.append(name, number);
  document.getElementById('componentRows').replaceChildren(row);

  text.textContent = t('options.aboutText');
  const coffeeText = document.getElementById('aboutCoffee');
  if (coffeeText) coffeeText.textContent = t('options.aboutCoffee');
  // The artwork carries the words, which are the button's name as well.
  readmeFace(coffeeBtn, { name: t('options.aboutCoffeeButton'), art: coffeeArt() });
  const paypalBtn = document.getElementById('aboutPaypalBtn');
  if (paypalBtn) {
    paypalBtn.href = PAYPAL_URL;
    readmeFace(paypalBtn, {
      name: t('options.aboutPaypal'),
      mark: glyph(D_PAYPAL, 14, '0 0 24 24'),
      markClass: 'glim-paypal-mark',
    });
  }
  // Bitcoin's letterform reads as "crypto" to somebody who has never held any;
  // the window then shows every coin on offer, so nobody takes it for the only
  // one.
  readmeFace(cryptoBtn, {
    name: t('options.aboutCrypto'),
    mark: glyph(BTC_LETTER.d, 14, BTC_LETTER.box),
    markClass: 'glim-bitcoin-mark',
  });
  const reportText = document.getElementById('aboutReport');
  if (reportText) reportText.textContent = t('options.aboutReport');
  gh.href = REPO_URL;
  readmeFace(gh, { name: t('options.aboutGithub'), mark: glyph(D_GITHUB, 14), markClass: 'glim-github-mark' });
  discord.href = DISCORD_URL;
  readmeFace(discord, {
    name: t('options.aboutDiscord'),
    mark: glyph(D_DISCORD, 14, '0 0 24 24'),
    markClass: 'glim-discord-mark',
  });
  for (const row of aboutRows) fitReadmeText(row);
}

const aboutRows = [document.getElementById('aboutGive'), document.getElementById('aboutReportRow')];
for (const row of aboutRows) new ResizeObserver(() => fitReadmeText(row)).observe(row);
void document.fonts?.ready.then(() => aboutRows.forEach(fitReadmeText));

// The coffee window: Buy Me a Coffee's widget in a window of our own, so a donor
// pays without leaving the page. The frame exists only while the window is open.

const coffeeBtn = document.getElementById('aboutCoffeeBtn');
const coffeeEl = document.getElementById('coffeeDonate');
const coffeeFrameEl = document.getElementById('coffeeFrame');
const coffeeCloseEl = document.getElementById('coffeeClose');

function openCoffee() {
  document.getElementById('coffeeTitle').textContent = t('options.aboutCoffeeButton');
  glimSetInfo('coffeeHeading', t('options.coffeeIntro'));
  document.getElementById('coffeeAppeal').textContent = t('options.donateAppeal');
  coffeeCloseEl.replaceChildren(glimGlyph('IconClose', 14), document.createTextNode(t('common.close')));
  const frame = document.createElement('iframe');
  frame.src = COFFEE_WIDGET_URL;
  frame.title = t('options.aboutCoffeeButton');
  frame.allow = 'payment';
  coffeeFrameEl.replaceChildren(frame);
  coffeeEl.hidden = false;
  coffeeCloseEl.focus();
  document.addEventListener('keydown', onCoffeeKey);
}

function closeCoffee() {
  coffeeEl.hidden = true;
  coffeeFrameEl.replaceChildren();
  document.removeEventListener('keydown', onCoffeeKey);
  coffeeBtn.focus();
}

// Tab is left alone: the frame's own fields are stops a trap would skip.
function onCoffeeKey(event) {
  if (event.key !== 'Escape') return;
  event.preventDefault();
  closeCoffee();
}

coffeeBtn.addEventListener('click', openCoffee);
coffeeCloseEl.addEventListener('click', closeCoffee);
// Only a press on the backdrop itself closes it.
coffeeEl.addEventListener('click', (event) => {
  if (event.target === coffeeEl) closeCoffee();
});

// The crypto window: pick a coin, then its chain, and get the address as a code,
// as text and through a copy button. Nothing leaves the browser, no account is
// needed at either end, and every chain on offer carries its own address
// (donate.js), so a coin cannot be sent where nobody receives it.

const cryptoBtn = document.getElementById('aboutCryptoBtn');
const cryptoEl = document.getElementById('cryptoDonate');
const cryptoTitleEl = document.getElementById('cryptoTitle');
const cryptoQrEl = document.getElementById('cryptoQr');
const cryptoAddressEl = document.getElementById('cryptoAddress');
const cryptoChainsEl = document.getElementById('cryptoChains');
const cryptoNoteEl = document.getElementById('cryptoNote');
const cryptoCopyEl = document.getElementById('cryptoCopy');
const cryptoCoinsEl = document.getElementById('cryptoCoins');
const cryptoCloseEl = document.getElementById('cryptoClose');

let cryptoCoin = CRYPTO_COINS[0];
let cryptoNetwork = cryptoCoin.networks[0];
let cryptoCopiedTimer = 0;

/**
 * qrSvg draws an address as a QR code, the module grid qrcode-generator makes
 * with the web UI's settings: the smallest version that fits, at level M, which
 * suits a screen. One path for all modules keeps the node count down, and
 * crispEdges keeps the modules square at any size.
 */
function qrSvg(value, size) {
  const qr = qrcode(0, 'M');
  qr.addData(value);
  qr.make();
  const n = qr.getModuleCount();
  let d = '';
  for (let y = 0; y < n; y++) {
    for (let x = 0; x < n; x++) if (qr.isDark(y, x)) d += `M${x} ${y}h1v1h-1z`;
  }
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${n} ${n}`);
  svg.setAttribute('width', String(size));
  svg.setAttribute('height', String(size));
  svg.setAttribute('shape-rendering', 'crispEdges');
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', value);
  const path = document.createElementNS(NS, 'path');
  path.setAttribute('fill', '#000000');
  path.setAttribute('d', d);
  svg.appendChild(path);
  return svg;
}

/** Everything that depends on the chosen coin and chain, drawn again on each
 *  pick. The positions follow each set's own order, so rainbow mode tells the
 *  tiles and the chips apart. */
function renderCrypto() {
  cryptoTitleEl.textContent = t('options.cryptoTitle');
  glimSetInfo('cryptoHeading', t('options.cryptoIntro'));
  document.getElementById('cryptoAppeal').textContent = t('options.donateAppealCrypto');
  cryptoQrEl.replaceChildren(qrSvg(cryptoNetwork.address, 216));
  cryptoAddressEl.textContent = cryptoNetwork.address;

  // Shown for a coin with one chain as well: it also says which network the
  // address belongs to, which must not come and go with the tile that is lit.
  cryptoChainsEl.setAttribute('aria-label', t('options.cryptoNetworks'));
  cryptoChainsEl.replaceChildren(
    ...cryptoCoin.networks.map((n, i) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'glim-crypto-chip';
      b.setAttribute('role', 'option');
      const on = n.id === cryptoNetwork.id;
      b.setAttribute('aria-selected', String(on));
      b.classList.toggle('glim-active', on);
      b.textContent = n.name;
      setHue(b, i);
      // The row is drawn again, so focus goes to the chip that replaced this one.
      b.addEventListener('click', () => {
        cryptoNetwork = n;
        renderCrypto();
        cryptoChainsEl.querySelectorAll('button')[i]?.focus();
      });
      return b;
    }),
  );

  cryptoNoteEl.hidden = !cryptoNetwork.noteKey;
  cryptoNoteEl.textContent = cryptoNetwork.noteKey ? t(cryptoNetwork.noteKey) : '';

  // The copy button takes the coin's position, so in rainbow mode it matches
  // the tile the address came from.
  setHue(cryptoCopyEl, CRYPTO_COINS.indexOf(cryptoCoin));
  paintCryptoCopy(false);

  cryptoCoinsEl.setAttribute('aria-label', t('options.cryptoTitle'));
  cryptoCoinsEl.replaceChildren(
    ...CRYPTO_COINS.map((c, i) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'glim-crypto-tile glim-hue-icon';
      b.setAttribute('role', 'option');
      const on = c.id === cryptoCoin.id;
      b.setAttribute('aria-selected', String(on));
      b.classList.toggle('glim-active', on);
      b.setAttribute('aria-label', `${c.symbol}, ${c.name}`);
      b.setAttribute('data-tip', c.name);
      const mark = COIN_MARKS[c.id];
      const ticker = document.createElement('span');
      ticker.textContent = c.symbol;
      b.append(glyph(mark.d, 24, mark.box, 'var(--mark-ink, currentColor)'), ticker);
      setHue(b, i);
      b.style.setProperty('--tile', c.tile.color);
      b.style.setProperty('--tile-ink', c.tile.ink);
      b.addEventListener('click', () => {
        // Always the new coin's first chain, never one carried over from the
        // last coin without being checked against this one.
        cryptoCoin = c;
        cryptoNetwork = c.networks[0];
        renderCrypto();
        cryptoCoinsEl.querySelectorAll('button')[i]?.focus();
      });
      return b;
    }),
  );
}

function paintCryptoCopy(copied) {
  cryptoCopyEl.replaceChildren(
    copied ? checkGlyph(14) : glimGlyph('IconCopy', 14),
    document.createTextNode(t(copied ? 'common.copied' : 'common.copy')),
  );
}

function openCrypto() {
  renderCrypto();
  cryptoCloseEl.replaceChildren(glimGlyph('IconClose', 14), document.createTextNode(t('common.close')));
  cryptoEl.hidden = false;
  cryptoCopyEl.focus();
  document.addEventListener('keydown', onCryptoKey);
}

function closeCrypto() {
  cryptoEl.hidden = true;
  clearTimeout(cryptoCopiedTimer);
  document.removeEventListener('keydown', onCryptoKey);
  cryptoBtn.focus();
}

/**
 * Escape closes the window, and Tab stays inside it, as aria-modal promises.
 * The stops include the (i) on the heading, which holds the window's
 * introduction and would otherwise open only under a mouse.
 */
function onCryptoKey(event) {
  if (event.key === 'Escape') {
    event.preventDefault();
    closeCrypto();
    return;
  }
  if (event.key !== 'Tab') return;
  const stops = [...cryptoEl.querySelectorAll('button, [tabindex="0"]')];
  const at = stops.indexOf(document.activeElement);
  event.preventDefault();
  const next = event.shiftKey ? (at <= 0 ? stops.length - 1 : at - 1) : at === stops.length - 1 ? 0 : at + 1;
  stops[next].focus();
}

cryptoBtn.addEventListener('click', openCrypto);
cryptoCloseEl.addEventListener('click', closeCrypto);
// Only a press on the backdrop itself closes it.
cryptoEl.addEventListener('click', (event) => {
  if (event.target === cryptoEl) closeCrypto();
});
cryptoCopyEl.addEventListener('click', async () => {
  try {
    await navigator.clipboard.writeText(cryptoNetwork.address);
  } catch {
    // The address stays on screen whole, to be selected by hand.
    shake(cryptoCopyEl);
    return;
  }
  // The label says it landed: a clipboard write is otherwise invisible, and the
  // page's status line is behind the window.
  paintCryptoCopy(true);
  confirmPulse(cryptoCopyEl);
  clearTimeout(cryptoCopiedTimer);
  cryptoCopiedTimer = setTimeout(() => paintCryptoCopy(false), 1500);
});

const reportEl = document.getElementById('report');
const copyReportBtn = document.getElementById('copyReport');
let reportCopiedTimer = 0;

/** The copy button says it landed, as the crypto window's does. */
function paintReportCopy(copied) {
  copyReportBtn.replaceChildren(
    copied ? checkGlyph(14) : glimGlyph('IconCopy', 14),
    document.createTextNode(t(copied ? 'common.copied' : 'options.problemsCopy')),
  );
}

async function buildReport() {
  // The relay is asked, so the report tells an unreachable group from a
  // healthy one.
  const joined = await inGroup();
  let reachable = 'not joined';
  if (joined) {
    try {
      reachable = `${(await groupInstances()).length} online`;
    } catch {
      reachable = 'the relay could not be reached';
    }
  }
  const cnl = await cnlState();
  const clip = await clipState();
  // A switched-off feature, a withheld access, missing or stale scripts and an
  // unloaded redirect rule all look the same from outside, so the report lists
  // each script with its world and fallback, and the enabled rulesets.
  let registered = '?';
  try {
    const s = await chrome.scripting.getRegisteredContentScripts();
    registered = s.length
      ? s.map((x) => `${x.id}/${x.world || 'ISOLATED'}${x.matchOriginAsFallback ? '+fallback' : ''}`).join(' ')
      : 'none';
  } catch (e) {
    registered = `unreadable (${e instanceof Error ? e.message : String(e)})`;
  }
  let rules = '?';
  try {
    const en = await chrome.declarativeNetRequest.getEnabledRulesets();
    rules = en.length ? en.join(' ') : 'none';
  } catch (e) {
    rules = `unavailable (${e instanceof Error ? e.message : String(e)})`;
  }
  const a = await readAppearance();
  const m = chrome.runtime.getManifest();
  return [
    `extension: ${m.version}`,
    `browser:   ${navigator.userAgent}`,
    `language:  ${currentLanguage()} (browser: ${navigator.language})`,
    `appearance: theme=${a.theme || 'system'} shape=${a.shape} accent=${a.accent || 'default'} rainbow=${a.rainbow?.on ? 'on' : 'off'}`,
    `group:     ${joined ? 'joined' : 'no phrase stored'} (${reachable})`,
    `relay:     ${(await readRelayAddress()) ? 'own' : 'project'}`,
    `default:   ${(await readDefaultTarget()) ? 'chosen' : 'first in the group'}`,
    `clicknload: ${cnl.on ? 'on' : cnl.wanted ? 'wanted, no site access' : 'off'}`,
    `clipboard: ${clip.on ? 'watching' : clip.wanted ? 'wanted, no clipboard permission' : 'off'}`,
    `  scripts: ${registered}`,
    `  rules:   ${rules}`,
  ].join('\n');
}

async function renderReport() {
  const text = await buildReport();
  // The report waits on the relay, so its first text fades in; the class stays
  // and later rewrites land without it.
  if (!reportEl.textContent) reportEl.classList.add('glim-content-fade');
  reportEl.textContent = text;
  paintReportCopy(false);
}

copyReportBtn.addEventListener('click', async () => {
  const text = await buildReport();
  try {
    await navigator.clipboard.writeText(text);
    // Said at the button: the page's status line sits in the group card,
    // usually out of view from here.
    paintReportCopy(true);
    confirmPulse(copyReportBtn);
    clearTimeout(reportCopiedTimer);
    reportCopiedTimer = setTimeout(() => paintReportCopy(false), 1500);
  } catch {
    // Not every browser allows the clipboard here; the report is on screen to
    // copy by hand.
    say(t('options.problemsCopyFailed'), false);
    shake(copyReportBtn);
  }
});

const madeInert = new Set();

/**
 * Everything beside the open window is inert, the page and any window under
 * it, so the pointer and a screen reader's own cursor stay in the window as
 * Tab does. Every window is a .glim-modal-backdrop on <body>, so watching
 * their `hidden` covers them all.
 */
function inertOutsideWindow() {
  for (const el of madeInert) el.inert = false;
  madeInert.clear();
  const top = [...document.querySelectorAll('body > .glim-modal-backdrop:not([hidden])')].pop();
  if (!top) return;
  for (const el of document.body.children) {
    if (el === top || el.inert || el instanceof HTMLScriptElement) continue;
    el.inert = true;
    madeInert.add(el);
  }
}

const windowWatch = new MutationObserver(inertOutsideWindow);
for (const backdrop of document.querySelectorAll('body > .glim-modal-backdrop')) {
  windowWatch.observe(backdrop, { attributeFilter: ['hidden'] });
}

// A field is invalid while its error line shows, so the fault wash and a
// screen reader follow the line wherever the page shows or hides it.
const errorWatch = new MutationObserver((records) => {
  for (const { target: line } of records) {
    const field = document.querySelector(`[aria-describedby~="${line.id}"]`);
    if (line.hidden) field?.removeAttribute('aria-invalid');
    else field?.setAttribute('aria-invalid', 'true');
  }
});
for (const line of document.querySelectorAll('.glim-field-error[id]')) {
  errorWatch.observe(line, { attributeFilter: ['hidden'] });
}

(async () => {
  await applyAppearance();
  listenForPageHue();
  await loadLanguage();
  // Before any data-tip is written, so the first hover finds the bubble.
  wireTooltips();
  applyStaticText();
  await renderLanguagePicker();
  await renderCnl();
  await renderClip();
  await renderAppearance();
  renderAbout();
  await renderPinHint();
  void renderReport();
  // Not awaited: the page stays usable while the relay answers.
  void renderGroup();
  void refreshFollowedLook().then((taken) => taken && renderAppearance());
  // Two frames after the stored shape is painted, so the first radii never
  // animate and every later change of shape does.
  requestAnimationFrame(() =>
    requestAnimationFrame(() => document.documentElement.classList.add('glim-shape-transitions')),
  );
})();

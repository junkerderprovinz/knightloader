// Primitives of the GlimStone design language. Everything is expressed through
// the shared tokens in index.css, so a sibling app inherits the look by adopting
// that file.
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import type { ConfirmVerb } from '@glimstone/core';
import { watchButtonRowFit } from '@glimstone/core/buttonRow';
import { componentText } from '@glimstone/core/componentTexts';
import { Checkbox } from '@glimstone/react/Checkbox';
import { ConfirmButton as GlimConfirmButton } from '@glimstone/react/ConfirmButton';
import { EmptyState as GlimEmptyState } from '@glimstone/react/EmptyState';
import { EmptyPicture, type EmptyKind } from './pictures/emptyArt';
import { WindowPicture } from './pictures/windowArt';
import type { WindowKind } from './pictures/windowDrawings';
import type { Brand } from './BrandPicker';
import { WindowLogo } from './WindowLogo';
import { createPortal } from 'react-dom';
import type { ButtonHTMLAttributes, CSSProperties, InputHTMLAttributes, ReactNode, Ref, RefObject } from 'react';
import { hueVars } from '../lib/appearance';
import { useLabelMode } from '../lib/labelModes';
import { useDialogMute, type DialogId } from '../lib/dialogmute';
import { followExternal } from '../lib/external';
import { usePhoneLayout } from '../lib/phoneLayout';
import { useT } from '../lib/i18n';
import { IconClose, IconExternalLink, IconEye, IconEyeOff, IconFault, IconRetry } from '../lib/icons';
import { openColorPickerPopover } from '../lib/colorPicker';
import { useConfirm, useShake } from '../lib/useShake';
import { isOnTop, openWindow } from '../lib/windowStack';

/**
 * There is no 'danger' kind. What warns is the question: an irreversible action
 * opens a window that states the stakes in words and counts, and red on every
 * delete teaches people to read past it by the third time. The variant is
 * deleted from the union rather than left unused, so tsc is the guard.
 */
type ButtonKind = 'primary' | 'secondary' | 'ghost';

/**
 * Every kind hovers by a colour step (GlimStone rule 21). The surface kinds
 * take the accent's `--hover`, the colour every row and menu entry takes too
 * (web/check-hover-ramp.mjs), and their glyph takes the accent (.glim-btn-subtle
 * and .glim-btn-bare in index.css). An accent fill steps toward the theme's
 * text colour through `--accent-hover`: opacity would let the card show
 * through, and a brightness step can only move one way while the two themes
 * need opposite directions.
 */
const kindClass: Record<ButtonKind, string> = {
  primary: 'bg-accent text-accentContrast hover:bg-accentHover',
  secondary: 'glim-btn-subtle bg-stone-surface2 text-stone-text hover:bg-hover',
  ghost: 'glim-btn-bare text-stone-textSub hover:bg-hover hover:text-stone-text',
};

/**
 * A pressed button shows a state that is in force, the way a chosen segment
 * does, so it is filled and has no hover step: pressing it again changes
 * nothing. `primary` is the accent, for a state that means running; the
 * surface kinds stand one tier above their rest.
 */
const pressedClass: Record<ButtonKind, string> = {
  primary: 'glim-active bg-accent text-accentContrast',
  secondary: 'bg-stone-surface3 text-stone-text',
  ghost: 'bg-hover text-stone-text',
};

/**
 * The answer a button that tests something shows on itself: green once the
 * test passed, red when it could not run, orange when it found something. It
 * reports a state the way a status badge does, which is why it is a table of
 * its own and not a kind: nothing here is for a button that deletes.
 */
export type ButtonVerdict = 'ok' | 'fail' | 'warn';

const verdictClass: Record<ButtonVerdict, string> = {
  ok: 'bg-statusOkWash text-statusOk hover:bg-statusOkWashHover',
  fail: 'bg-statusFailWash text-statusFail hover:bg-statusFailWashHover',
  warn: 'bg-statusWarnWash text-statusWarn hover:bg-statusWarnWashHover',
};

/**
 * The button heights (GlimStone rule 19). `--btn-h` (2rem) is what a text field
 * measures, so a button in a row of fields matches it, `--btn-h-key` (2.5rem,
 * `.glim-btn-key`) is the action a page exists for, and `--btn-h-transport`
 * (3rem, `.glim-btn-transport`) belongs to the head bar's transport squares
 * alone. All three live in index.css, so nothing here writes a height of its
 * own.
 */
const BTN_H = 'h-[var(--btn-h)]';
const BTN_SQUARE = 'h-[var(--btn-h)] w-[var(--btn-h)]';

/**
 * Every glyph in a button stands in a `.glim-btn-glyph` span, and index.css
 * sizes it from the button's classes: the size of the words beside it, 14px,
 * and half the box when it stands alone in a square (`.glim-btn-icon`). A CSS
 * rule beats the width and height written on the glyph itself, which are SVG
 * presentation attributes, so a call site passing its own number still gets
 * the house size.
 */
function Glyph({ children }: { children: ReactNode }) {
  return <span className="glim-btn-glyph">{children}</span>;
}

/** textOf is what children say when they are words alone, and undefined when they hold an element. */
function textOf(children: ReactNode): string | undefined {
  if (typeof children === 'string' || typeof children === 'number') return String(children);
  if (children === null || children === undefined || typeof children === 'boolean') return '';
  if (!Array.isArray(children)) return undefined;
  const parts = children.map(textOf);
  return parts.every((p) => p !== undefined) ? parts.join('') : undefined;
}

/**
 * hue overrides `kind`'s colour: the button becomes an accent-filled control
 * and `.glim-hue` rebinds `--accent` to this button's position colour under
 * rainbow mode. Inert when rainbow mode is off.
 */
export function Button({
  kind = 'primary',
  icon,
  children,
  className = '',
  hue,
  verdict,
  labelled,
  transport = false,
  keyHeight = false,
  pressed,
  title,
  hint,
  shake = 0,
  confirm = 0,
  label,
  ...rest
}: {
  kind?: ButtonKind;
  icon?: ReactNode;
  hue?: number;
  /** The answer of the test this button ran, which outranks `kind` and `hue`. */
  verdict?: ButtonVerdict;
  /**
   * Makes the button one of a set that shows which state is in force, such as
   * the head bar's Play and Pause. Left undefined everywhere else, so an
   * action button does not become a toggle for assistive tech.
   */
  pressed?: boolean;
  /**
   * Opts a glyph-only button into the Beschriftung setting; see IconBadge's own
   * `labelled`. Used by the windows' way out, which has a title and no
   * children.
   */
  labelled?: boolean;
  /**
   * The button's words where its children are more than words, such as a
   * count or a dot beside them. A button with a glyph follows the Beschriftung
   * setting: in glyph and hover mode it shows the glyph alone, and these words
   * become its name and its bubble. Plain text children need no label; they
   * are the words.
   */
  label?: string;
  /**
   * The transport height (`--btn-h-transport`), a glyph-only square for the head
   * bar's play, pause, stop and quick-settings controls and for nothing else.
   */
  transport?: boolean;
  /**
   * The key height (`--btn-h-key`), for the one action a page exists for;
   * PageActions is its caller.
   */
  keyHeight?: boolean;
  /**
   * What the button does beyond its label, as an (i) inside the button; see
   * HintSlot. A button showing its glyph alone has no room for one, so there
   * the explanation follows the name in the button's own bubble.
   */
  hint?: string;
  /** The caller's failure counter; each bump shakes the button once (lib/useShake.ts). */
  shake?: number;
  /** The caller's success counter; each bump pulses the button once. */
  confirm?: number;
} & ButtonHTMLAttributes<HTMLButtonElement>) {
  const shakeRef = useShake<HTMLButtonElement>(shake);
  const confirmRef = useConfirm<HTMLButtonElement>(confirm);
  const labelMode = useLabelMode('buttons');
  const wordy = labelMode === 'text' || labelMode === 'both';
  // Only fills in for a button that has no children of its own: a labelled
  // button already says what it does.
  const fallback = labelled && !children && title && wordy ? title : undefined;
  // Words beside a glyph follow the setting too, so that no button keeps its
  // words in glyph mode.
  const words = icon && children !== undefined ? (label ?? textOf(children)) : undefined;
  const body = words !== undefined ? (wordy ? children : undefined) : (children ?? fallback);
  const hideIcon = labelMode === 'text' && (words !== undefined || (labelled && !!fallback));
  const iconOnly = !!icon && !body;
  if (iconOnly && title === undefined) title = words;
  const hued = hue !== undefined && !verdict;
  const hueCss = hued ? (hueVars(hue) as CSSProperties) : undefined;
  const fill = verdict
    ? verdictClass[verdict]
    : hued
      ? 'glim-hue bg-accent text-accentContrast hover:bg-accentHover'
      : pressed
        ? pressedClass[kind]
        : kindClass[kind];
  const ink = verdict ? 'text-stone-ground' : hued ? 'text-accentContrast' : kindInk[kind];
  const slotted = !!hint && !iconOnly;
  // A disabled button takes no pointer events, so a square's name, which is all
  // it shows, is held by a box around it; see IconBadge.
  const boxed = iconOnly && !!title && !!rest.disabled;
  // One control, one tooltip mechanism: `title` is pulled out of the props so
  // it never reaches the element, and the house bubble is the only one left.
  // Passed through, it showed the operating system's own box at the pointer
  // while the badge beside it showed the bubble at the trigger.
  // A bubble only says what the button does not show: one that repeated the
  // words standing on the button would be noise under every pointer.
  const bubble = hint && !slotted ? <NamedHint name={title} hint={hint} /> : body === title ? undefined : title;
  const tip = useTooltip<HTMLButtonElement>(bubble, !!rest.disabled);
  // A <button> already has a role and a tab stop, and the "note" role would
  // tell a screen reader this is a description rather than a control.
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  const hover = bubble && !boxed ? tipHoverProps : undefined;
  const button = (
    <button
      className={`glim-btn inline-flex items-center justify-center gap-2 rounded-[var(--radius-pill)] text-sm font-medium
        transition select-none disabled:bg-off disabled:text-off disabled:pointer-events-none
        motion-safe:active:scale-[.97] ${
          transport
            ? 'glim-btn-transport'
            : `${keyHeight ? 'glim-btn-key' : BTN_H} ${iconOnly ? 'glim-btn-icon' : keyHeight ? 'px-4.5' : 'px-3.5'}`
        }
        ${fill} ${className}`}
      style={hueCss}
      // `title` never reaches the DOM, so a glyph-only button states its name
      // here. Before the spread, so a call site's own aria-label still wins.
      aria-label={iconOnly && title ? title : undefined}
      aria-pressed={pressed}
      {...hover}
      ref={(el) => {
        shakeRef.current = el;
        confirmRef.current = el;
        if (hover) tip.triggerProps.ref.current = el;
      }}
      {...rest}
    >
      {!hideIcon && icon && <Glyph>{icon}</Glyph>}
      {body}
      {slotted && HINT_SLOT}
    </button>
  );
  return (
    <>
      {slotted ? (
        <HintSlot tip={hint} ink={ink} end={keyHeight ? 'end-4.5' : 'end-3.5'} hueCss={hueCss}>
          {button}
        </HintSlot>
      ) : boxed ? (
        <TipBox tip={tip}>{button}</TipBox>
      ) : (
        button
      )}
      {bubble && tip.node}
    </>
  );
}

/** The ink of each kind, for the (i) HintSlot lays over the button. */
const kindInk: Record<ButtonKind, string> = {
  primary: 'text-accentContrast',
  secondary: 'text-stone-text',
  ghost: 'text-stone-textSub',
};

/** The empty end of a button that HintSlot lays its (i) over, as wide as the glyph. */
const HINT_SLOT = <span aria-hidden className="w-[15px] shrink-0" />;

/**
 * HintSlot puts a button's (i) inside the button's box but not inside the
 * <button>. Nested, it would be an interactive element inside another, a press
 * on it would press the button, and a disabled button takes no hover, which
 * would silence the explanation in the state that most needs it. Laid over the
 * slot the button keeps free at its end instead, it keeps its own tab stop and
 * its full strength while the button is dimmed.
 *
 * `ink` is the button's text colour and `hueCss` its palette position: the (i)
 * takes its colour from the button, which as a sibling it cannot inherit.
 */
function HintSlot({
  tip,
  ink,
  end,
  hueCss,
  children,
}: {
  tip: string;
  ink: string;
  /** The button's end padding, which the (i) sits inside. */
  end: string;
  hueCss?: CSSProperties;
  children: ReactNode;
}) {
  return (
    <span className={`relative inline-flex ${hueCss ? 'glim-hue' : ''}`} style={hueCss}>
      {children}
      <span className={`pointer-events-none absolute inset-y-0 flex items-center ${end} ${ink}`}>
        <InfoBubble tip={tip} onColor className="pointer-events-auto" />
      </span>
    </span>
  );
}

/**
 * TipBox holds the bubble of a disabled button, which fires no pointer events of
 * its own, and gives the keyboard a stop to read it from.
 */
function TipBox({ tip, children }: { tip: TooltipHandle<HTMLButtonElement>; children: ReactNode }) {
  return (
    <span
      {...tip.triggerProps}
      ref={tip.triggerProps.ref as unknown as RefObject<HTMLSpanElement | null>}
      className="inline-flex shrink-0 rounded-[var(--radius-pill)]"
    >
      {children}
    </span>
  );
}

/**
 * ConfirmButton is the button of an action that cannot be undone. Its first
 * press turns its words into GlimStone's question for the verb, such as
 * "Really delete?", in the app's language, and only the second press does it.
 * At rest it looks like the buttons beside it. Only the answer of a window
 * wears the accent.
 */
export function ConfirmButton({
  verb,
  question,
  label,
  icon,
  disabled,
  compact,
  tone = 'neutral',
  hue,
  shake = 0,
  onConfirm,
}: {
  verb?: ConfirmVerb;
  /** A question of the caller's own, where none of the verbs fits. */
  question?: string;
  label: string;
  icon: ReactNode;
  disabled?: boolean;
  /** Its glyph alone at rest, for a row short of room, and its question in words. */
  compact?: boolean;
  tone?: 'neutral' | 'accent';
  /** Its own palette position, as on IconBadge. */
  hue?: number;
  /** The caller's failure counter, as on Button. */
  shake?: number;
  onConfirm: () => void;
}) {
  const { lang } = useT();
  const text = useMemo(() => componentText(lang).confirmButton, [lang]);
  const box = useRef<HTMLSpanElement>(null);
  const shakeRef = useShake<HTMLButtonElement>(shake);
  // GlimStone's button hands out no ref, so the shake finds it in the box.
  useLayoutEffect(() => {
    shakeRef.current = box.current?.querySelector('button') ?? null;
  });
  return (
    <span ref={box} className={hue === undefined ? 'contents' : 'glim-hue contents'} style={hueStyle(hue)}>
      <GlimConfirmButton
        label={label}
        labelKey={null}
        glyph={icon}
        verb={verb}
        question={question}
        text={text}
        tone={tone}
        compact={compact}
        disabled={disabled}
        className={tone === 'neutral' ? 'glim-confirm-button--quiet' : undefined}
        onConfirm={onConfirm}
      />
    </span>
  );
}

/** The bubble of a glyph-only button with a hint: its name, then the explanation. */
export function NamedHint({ name, hint }: { name?: string; hint: string }) {
  return (
    <>
      {name && <span className="block font-medium">{name}</span>}
      <span className="block">{hint}</span>
    </>
  );
}

/**
 * A bin badge takes the colour its siblings take, for the same reason
 * ButtonKind has no 'danger'. Every delete badge passes `hue`, so the tile is
 * already in the colour engine, and a status-red variant painted over it:
 * .glim-tint-badge sets only the box-shadow, leaving a red glyph in a
 * hue-tinted tile.
 */
const iconBadgeClass =
  'glim-btn-subtle bg-stone-surface2 text-stone-textSub hover:bg-hover hover:text-stone-text';

/**
 * IconTile is IconBadge's inert twin: the same square, the same `--btn-h`
 * footprint, the same hue wash, but a `<span>`, because it marks a row rather
 * than doing anything when pressed. A bare glyph beside a list row reads as an
 * unfinished control, while an IconBadge there would be a button that ignores
 * clicks. Every square badge in the app shares one size regardless of role.
 *
 * A row that carries `glim-row` fills its tile with the accent while it is
 * hovered, focused or picked (`.glim-row-tile` in index.css).
 */
export function IconTile({
  icon,
  hue,
  className = '',
}: {
  icon: ReactNode;
  hue?: number;
  className?: string;
}) {
  const hued = hue !== undefined;
  return (
    <span
      aria-hidden
      className={`glim-btn-icon glim-row-tile flex ${BTN_SQUARE} shrink-0 items-center justify-center
        rounded-[var(--radius-pill)] bg-stone-surface2 text-stone-textSub transition-colors
        ${hued ? 'glim-tint-badge' : ''} ${className}`}
      style={hued ? (hueVars(hue) as CSSProperties) : undefined}
    >
      <Glyph>{icon}</Glyph>
    </span>
  );
}

type LabelTone = 'ok' | 'warn' | 'fail';

const LABEL_TONE: Record<LabelTone, string> = {
  ok: 'bg-statusOkBg text-statusOk',
  warn: 'bg-statusWarnBg text-statusWarn',
  fail: 'bg-statusFailBg text-statusFail',
};

const LABEL_TONE_HOVER: Record<LabelTone, string> = {
  ok: 'hover:bg-[color-mix(in_srgb,var(--status-ok-bg),var(--status-ok-text)_12%)]',
  warn: 'hover:bg-[color-mix(in_srgb,var(--status-warn-bg),var(--status-warn-text)_12%)]',
  fail: 'hover:bg-[color-mix(in_srgb,var(--status-fail-bg),var(--status-fail-text)_12%)]',
};

/**
 * LabelBadge is the text-carrying member of the same family: one line of label
 * at the shared badge height, with an optional `tip` the badge itself opens.
 * `hue` puts it in the rainbow engine; `tone` paints it in a status colour
 * instead, because running "up or down" through the rainbow would let the
 * palette decide what connected looks like. The status variant carries no dot,
 * being the indicator itself.
 */
export function LabelBadge({
  label,
  tip,
  hue,
  tone,
  onClick,
}: {
  label: string;
  tip?: ReactNode;
  hue?: number;
  tone?: LabelTone;
  onClick?: () => void;
}) {
  const hued = hue !== undefined && !tone;
  const toneClass = tone ? LABEL_TONE[tone] : 'bg-stone-surface2 text-stone-textSub';
  // A badge that is pressed hovers by a colour step, as a button does. A wash
  // mixes a little of its own ink into itself, so it keeps the state it
  // reports. The neutral badge takes the next tier of the ramp, and the hue
  // wash, an inset shadow, lies over that tier and moves with it.
  const hoverClass = tone ? LABEL_TONE_HOVER[tone] : 'hover:bg-hover';
  const hint = useTooltip<HTMLSpanElement & HTMLButtonElement>(tip);
  const Tag = onClick ? 'button' : 'span';
  return (
    <Tag
      {...(tip ? hint.triggerProps : {})}
      {...(onClick ? { type: 'button' as const, role: undefined, onClick } : {})}
      className={`glim-badge inline-flex ${BTN_H} shrink-0 items-center gap-1.5 rounded-[var(--radius-pill)] px-3
        text-meta font-medium transition
        ${hued ? 'glim-tint-badge bg-stone-surface2 text-stone-textSub' : toneClass}
        ${onClick ? `motion-safe:active:scale-[.97] ${hoverClass}` : tip ? 'cursor-help' : ''}`}
      style={hued ? (hueVars(hue) as CSSProperties) : undefined}
    >
      <span className="whitespace-nowrap">{label}</span>
      {hint.node}
    </Tag>
  );
}

/**
 * A small square colour tile around one glyph, the shape a cluster of icon-only
 * actions reads as, against `Button`'s icon-only mode, which stays transparent
 * until hovered. A one-shot badge takes `.glim-tint-badge`, the at-rest wash,
 * or it would show no colour at all; a toggle takes `.glim-hue` alone and
 * unconditionally, so the class is there before the pressed fill needs an
 * `--accent` to resolve. Never `.glim-hue-icon`: only the tile takes the hue.
 */
export function IconBadge({
  icon,
  hue,
  active,
  labelled,
  quiet,
  className = '',
  style,
  title,
  hint,
  shake = 0,
  confirm = 0,
  ...rest
}: {
  icon: ReactNode;
  hue?: number;
  /**
   * Marks a toggle badge as engaged. Left `undefined` by every other call site,
   * so `aria-pressed` is only rendered where a caller opts in and an action
   * button does not become a toggle button for assistive tech. Engaged is a
   * full fill, not a halo: `.glim-hue` has rebound `--accent`, so `bg-accent`
   * is the position colour and the tile loses no hue.
   */
  active?: boolean;
  /**
   * Opts this badge into the buttons' label setting (lib/labelModes.ts), the
   * one Button's own `labelled` follows. Opt-in is on its way out, not
   * a rule: from outside, a documented exemption and a control that ignores the
   * setting look identical. The end state is no prop at all, which first needs
   * the row layouts under the 45 call sites to hold three verbs per line. The
   * label is `title`, so no second string can disagree with it.
   */
  labelled?: boolean;
  /**
   * No tile at all, for a badge sitting on a list row and nowhere else: six
   * filled squares on every row over forty rows read as a wall of boxes rather
   * than as the row's own actions. Reached for, its glyph takes the colour
   * instead. See .glim-badge-quiet.
   */
  quiet?: boolean;
  /**
   * What the badge does beyond its name. Beside words it is an (i) inside the
   * badge, as on Button; a square has no room for one, so there it follows the
   * name in the badge's bubble.
   */
  hint?: string;
  /** The caller's failure counter; each bump shakes the badge once (lib/useShake.ts). */
  shake?: number;
  /** The caller's success counter; each bump pulses the badge once. */
  confirm?: number;
} & ButtonHTMLAttributes<HTMLButtonElement>) {
  const shakeRef = useShake<HTMLButtonElement>(shake);
  const confirmRef = useConfirm<HTMLButtonElement>(confirm);
  const hued = hue !== undefined;
  // Keyed on `active !== undefined` and not on the value, so an idle filter
  // does not wear the one-shot action's wash until it is first pressed.
  const toggle = active !== undefined;
  const labelMode = useLabelMode('buttons');
  const showText = labelled && !!title && (labelMode === 'text' || labelMode === 'both');
  // The glyph is only dropped where words arrive in its place. A badge that
  // opted in and carries no title would otherwise render as an empty box with
  // its accessible name intact.
  const showIcon = !(labelMode === 'text' && showText);
  const slotted = !!hint && showText;
  // The bubble of a disabled square that explains why it is disabled goes on
  // TipBox, since the button itself takes no pointer events.
  const boxed = !!hint && !showText && !!rest.disabled;
  // The house bubble rather than the native `title`, fixed at the root so the
  // call sites pick it up without changing.
  // Showing its words, the badge has nothing left for a bubble to add.
  const bubble = hint && !slotted ? <NamedHint name={title} hint={hint} /> : showText ? undefined : title;
  const tip = useTooltip<HTMLButtonElement>(bubble, !!rest.disabled);
  // triggerProps was built for InfoBubble's otherwise-inert <div>, which needs
  // a role and a tab stop to be reachable at all. A button has both already,
  // and the "note" role would take these badges' click semantics away from a
  // screen reader.
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  const hover = bubble && !boxed ? tipHoverProps : undefined;
  const button = (
    <button
      type="button"
      aria-pressed={active}
      // A badge showing text is not square: it keeps its height and
      // takes the width its words need, so the width, the padding and the
      // glyph size all fork on that.
      className={`flex ${BTN_H} shrink-0 items-center justify-center gap-1.5 rounded-[var(--radius-pill)]
        transition select-none disabled:bg-off disabled:text-off disabled:pointer-events-none
        motion-safe:active:scale-[.97]
        ${showText ? 'px-2.5 text-xs font-medium' : 'glim-btn-icon'}
        ${hued ? (toggle ? 'glim-hue' : 'glim-tint-badge') : ''} ${quiet ? 'glim-badge-quiet' : ''}
        ${toggle && active ? 'glim-active bg-accent text-accentContrast hover:bg-accentHover' : iconBadgeClass} ${className}`}
      style={hued ? { ...(hueVars(hue) as CSSProperties), ...style } : style}
      // `title` is pulled out for the bubble and never reaches the DOM, so it
      // cannot act as the accessible name the way a native tooltip does.
      // Before the spread, so a call site's own aria-label still wins.
      aria-label={!showText && title ? title : undefined}
      {...hover}
      ref={(el) => {
        shakeRef.current = el;
        confirmRef.current = el;
        if (hover) tip.triggerProps.ref.current = el;
      }}
      {...rest}
    >
      {showIcon && <Glyph>{icon}</Glyph>}
      {showText && <span className="whitespace-nowrap">{title}</span>}
      {slotted && HINT_SLOT}
    </button>
  );
  let shown: ReactNode = button;
  if (slotted) {
    // An engaged toggle is filled, so its (i) takes the fill's ink and, under
    // rainbow, the fill's palette position.
    const engaged = toggle && active;
    shown = (
      <HintSlot
        tip={hint}
        ink={engaged ? 'text-accentContrast' : 'text-stone-textSub'}
        end="end-2.5"
        hueCss={engaged && hued ? (hueVars(hue) as CSSProperties) : undefined}
      >
        {button}
      </HintSlot>
    );
  } else if (boxed) {
    shown = <TipBox tip={tip}>{button}</TipBox>;
  }
  return (
    <>
      {shown}
      {bubble && tip.node}
    </>
  );
}

/**
 * linkBadgeClass is the look of a badge that is a link rather than a button,
 * with its words beside the glyph or the glyph alone.
 */
export function linkBadgeClass(showText: boolean): string {
  return `flex ${BTN_H} shrink-0 items-center justify-center gap-1.5 rounded-[var(--radius-pill)]
    transition select-none motion-safe:active:scale-[.97]
    ${showText ? 'px-2.5 text-xs font-medium' : 'glim-btn-icon'} ${iconBadgeClass}`;
}

/**
 * LinkBadge is a labelled IconBadge that opens a website in a new tab, since a
 * link is clickable and everything clickable is a badge (GlimStone rule 13).
 */
export function LinkBadge({ href, title, className = '' }: { href: string; title: string; className?: string }) {
  const labelMode = useLabelMode('buttons');
  const showText = labelMode === 'text' || labelMode === 'both';
  const tip = useTooltip<HTMLAnchorElement>(showText ? undefined : title);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={showText ? undefined : title}
        {...(showText ? {} : tipHoverProps)}
        onClick={followExternal}
        className={`${linkBadgeClass(showText)} ${className}`}
      >
        {labelMode !== 'text' && (
          <Glyph>
            <IconExternalLink />
          </Glyph>
        )}
        {showText && <span className="whitespace-nowrap">{title}</span>}
      </a>
      {tip.node}
    </>
  );
}

// One caption, so a Field and a FieldGroup cannot drift apart: the same row of
// words with the same (i) beside it, and only the wrapping element differs.
const FIELD_SHELL = 'flex flex-col gap-1.5';
// The caption beside the control instead of above it. Opt-in, for a control
// that reads fine on one line; most captions are long enough, or their control
// wide enough, that stacking is still the right call.
const FIELD_SHELL_ROW = 'flex flex-wrap items-center gap-3';
// A text field's caption sits on the field's baseline rather than its middle,
// so a line the field grows under itself, such as PathInput's error, does not
// pull the caption down with it.
const FIELD_SHELL_ROW_TEXT = 'flex flex-wrap items-baseline gap-3';

/**
 * A caption's or a row's (i). Several strings are paragraphs of one bubble,
 * such as what a control does and what the current choice changes about it.
 */
type Hint = string | string[];

export function HintBubble({ hint, onColor = false }: { hint?: Hint; onColor?: boolean }) {
  const paragraphs = (typeof hint === 'string' ? [hint] : (hint ?? [])).filter(Boolean);
  if (paragraphs.length === 0) return null;
  return (
    <InfoBubble
      tip={
        paragraphs.length === 1 ? (
          paragraphs[0]
        ) : (
          <span className="flex flex-col gap-1.5">
            {paragraphs.map((p) => (
              <span key={p}>{p}</span>
            ))}
          </span>
        )
      }
      label={paragraphs.join(' ')}
      onColor={onColor}
    />
  );
}

/**
 * RowLabel is a row's name as running text with its (i) after the last word.
 * The two never break apart, so a name that wraps does not leave the (i) alone
 * on a line; a script without spaces holds its last character instead.
 * `dim` fades the words and leaves the (i) at full strength.
 */
export function RowLabel({ label, hint, dim = false }: { label: string; hint?: Hint; dim?: boolean }) {
  const chars = Array.from(label);
  const cut = label.lastIndexOf(' ');
  const head = cut >= 0 ? label.slice(0, cut + 1) : chars.slice(0, -1).join('');
  const tail = cut >= 0 ? label.slice(cut + 1) : chars.slice(-1).join('');
  const fade = dim ? 'opacity-40' : '';
  return (
    <>
      <span className={fade}>{head}</span>
      <span className="whitespace-nowrap">
        <span className={fade}>{tail}</span>
        <HintBubble hint={hint} />
      </span>
    </>
  );
}

function Caption({ label, hint }: { label: string; hint?: Hint }) {
  return (
    // data-glim-label is the settings search's anchor, here rather than at the
    // call sites because this one span is every Field and FieldGroup in the
    // app. The value is the translated caption, which is what the search
    // compares against; pages/settings/jump.ts reads the property rather than
    // building a `[data-glim-label="…"]` selector out of it, because a caption
    // may contain a quote in any of 42 languages.
    <span data-glim-label={label} className="flex max-w-full shrink-0 items-center text-xs text-stone-textSub">
      {label}
      <HintBubble hint={hint} />
    </span>
  );
}

/**
 * Field pairs a label with one control. The explanation lives behind the (i)
 * beside the label rather than under the control, where a settings page whose
 * every row carries two lines of grey prose pays that space forever.
 *
 * One control, and the word is load-bearing: a `<label>` hands its clicks and
 * its name to the first labelable thing inside it, so a caption over a corner
 * picker sets the app back to round corners. Use FieldGroup for a row of
 * swatches, a tab strip or a pair of buttons.
 */
export function Field({
  label,
  hint,
  layout = 'stack',
  children,
}: {
  label: string;
  hint?: Hint;
  /** `'row'` puts the caption and the control on one line instead of stacking
   *  them. The control fills the line, and moves under the caption where less
   *  than a readable field's width is left beside it. */
  layout?: 'stack' | 'row';
  children: ReactNode;
}) {
  return (
    <label className={layout === 'row' ? FIELD_SHELL_ROW_TEXT : FIELD_SHELL}>
      <Caption label={label} hint={hint} />
      {layout === 'row' ? <span className="min-w-0 flex-[1_1_16rem]">{children}</span> : children}
    </label>
  );
}

/**
 * FieldGroup is Field's caption over a set of controls: identical to look at,
 * and not a `<label>`.
 *
 * It adds no `role` and no `aria-labelledby` of its own, because the things
 * that go in it already name themselves. `Tabs` puts its `label` on the tablist
 * and `SwatchRow` is a `role="group"` with the same, so a second group around
 * them would announce the caption twice.
 */
export function FieldGroup({
  label,
  hint,
  layout = 'stack',
  children,
}: {
  label: string;
  hint?: Hint;
  /** `'row'` puts the caption beside the control set instead of above it.
   *  Unlike Field's row mode the children keep their natural width: a tab strip
   *  or a swatch row hugs its content rather than filling the line. */
  layout?: 'stack' | 'row';
  children: ReactNode;
}) {
  return (
    <div className={layout === 'row' ? FIELD_SHELL_ROW : FIELD_SHELL}>
      <Caption label={label} hint={hint} />
      {children}
    </div>
  );
}

/**
 * InfoBubble is the one way GlimStone explains something in place: a neutral
 * (i) that opens a bubble on hover or focus.
 *
 * The bubble is rendered into <body> rather than next to the icon, where one
 * `overflow: hidden` on any scroll container, card or table above it leaves a
 * sliver. The position is measured from the icon each time it opens. The icon
 * is never the accent colour: it is furniture, and the accent means activity.
 */
export function InfoBubble({
  tip,
  label,
  className = '',
  onColor = false,
}: {
  tip: ReactNode;
  /**
   * The accessible name for a `tip` of structured content, in the tip's own
   * words. A plain sentence is its own name.
   */
  label?: string;
  className?: string;
  /**
   * True when this bubble sits on a filled, coloured surface rather than the
   * page's neutral ground, where the fixed muted grey can be nearly invisible.
   * The trigger then takes `currentColor` and inherits whatever contrast ink
   * the surface resolved for its own text.
   */
  onColor?: boolean;
}) {
  const [shown, setShown] = useState(false);
  const [at, setAt] = useState<{ left: number; top: number } | null>(null);
  const ref = useRef<HTMLSpanElement>(null);
  const bubble = useRef<HTMLSpanElement>(null);
  useEffect(trackInputModality, []);

  // A layout effect rather than the mouse handler, because the bubble has no
  // rendered size until it is in the document and reading it after the paint
  // shows one frame in the wrong place.
  useLayoutEffect(() => {
    if (!shown) {
      setAt(null);
      return;
    }
    const r = ref.current?.getBoundingClientRect();
    const el = bubble.current;
    if (!r || !el) return;
    setAt(placeBubble(r, el.offsetWidth, el.offsetHeight));
  }, [shown]);

  // A bubble opened by keyboard has to be closable by keyboard without moving
  // focus first, and a pointerdown closes it because a press means somebody is
  // acting rather than reading. Escape is caught on the way down and goes no
  // further, so the first press closes the bubble alone and not the window
  // around it as well.
  useEffect(() => {
    if (!shown) return;
    const close = () => setShown(false);
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      e.stopPropagation();
      close();
    };
    const onScroll = () => close(); // a measured position goes stale the moment the page moves
    document.addEventListener('keydown', onKey, true);
    window.addEventListener('scroll', onScroll, true);
    document.addEventListener('pointerdown', close, true);
    return () => {
      document.removeEventListener('keydown', onKey, true);
      window.removeEventListener('scroll', onScroll, true);
      document.removeEventListener('pointerdown', close, true);
    };
  }, [shown]);

  return (
    <>
      <span
        ref={ref}
        role="note"
        tabIndex={0}
        aria-label={typeof tip === 'string' ? tip : label}
        onMouseEnter={() => setShown(true)}
        onMouseLeave={() => setShown(false)}
        onFocus={() => !pointerWasLast && setShown(true)}
        onBlur={() => setShown(false)}
        className={`glim-info-icon ms-1.5 align-middle ${onColor ? 'glim-info-icon--on-accent' : ''} ${className}`}
      >
        {/* GlimStone's mark: its box is the outline, so it follows the shape and the glyph style. */}
        <svg viewBox="0 0 16 16" width={15} height={15} fill="none" aria-hidden focusable="false">
          <path
            className="glim-glyph-filled"
            fill="currentColor"
            fillRule="evenodd"
            d="M0 0h16v16H0ZM8 3.5a1 1 0 1 0 0 2a1 1 0 1 0 0-2ZM7.2 7.6a.8.8 0 0 1 1.6 0v3.4a.8.8 0 0 1-1.6 0Z"
          />
          <g className="glim-glyph-line">
            <circle cx="8" cy="4.6" r="0.9" fill="currentColor" />
            <path d="M8 7v4.4" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" />
          </g>
        </svg>
      </span>
      {shown &&
        createPortal(
          <span
            ref={bubble}
            role="tooltip"
            dir="auto"
            className="glim-bubble glim-fade"
            // Hidden, not unrendered, until it has been measured: `visibility`
            // still lays the bubble out, which is what there is to measure.
            style={{
              left: at?.left ?? 0,
              top: at?.top ?? 0,
              visibility: at ? undefined : 'hidden',
              maxWidth: TOOLTIP_MAX_WIDTH,
            }}
          >
            {tip}
          </span>,
          document.body,
        )}
    </>
  );
}

// Whether the last input was a pointer rather than a key. Focus opens a bubble
// only after a key, because opening on focus is for keyboard users: a click
// focuses what it lands on, and a window hands focus back to its opener when
// it closes, so a bubble opened then stands where the pointer has left.
// Tracked for the whole page, since the focus often lands on one element after
// the press on another.
let pointerWasLast = false;
let tracking = false;

function trackInputModality() {
  if (tracking) return;
  tracking = true;
  document.addEventListener('pointerdown', () => (pointerWasLast = true), true);
  document.addEventListener('keydown', () => (pointerWasLast = false), true);
}

/**
 * .glim-bubble's own 280px, widened for the one caller that needs it: a row
 * tooltip stacks several labelled fields, and the extra 40px keeps a host name
 * or a short path off a second line. Passed as an inline style, which wins over
 * the class.
 */
const TOOLTIP_MAX_WIDTH = 320;

/**
 * placeBubble puts a bubble where the viewport cannot clip it. `w` and `h` are
 * its real rendered size, measured once it is in the document, because the
 * height depends on how many lines the tip wraps to and a constant is wrong in
 * both directions at once.
 *
 * Clamp, then flip, with an 8px margin, ported from the shared engine
 * (glimstone/reference/tooltip.ts). `left` is the bubble's centre, because
 * `.glim-bubble` carries `transform: translateX(-50%)`, and `width:
 * max-content` on that class is what makes measuring legitimate: without it a
 * fixed box with only `left` set resizes in response to the `left` computed
 * here.
 */
function placeBubble(r: DOMRect, w: number, h: number): { left: number; top: number } {
  const vw = document.documentElement.clientWidth || window.innerWidth;
  const vh = document.documentElement.clientHeight || window.innerHeight;
  const cx = r.left + r.width / 2;
  const left = Math.max(8 + w / 2, Math.min(vw - 8 - w / 2, cx));
  const above = r.bottom + 8 + h > vh && r.top - 8 - h >= 0;
  return { left, top: above ? r.top - 8 - h : r.bottom + 8 };
}

/** How long a hover has to hold still before the bubble opens. */
const TOOLTIP_DELAY_MS = 400;

export interface TooltipHandle<T extends Element> {
  /** Spread onto the element the tooltip is ABOUT. */
  triggerProps: {
    // RefObject<T | null>, matching what useRef<T>(null) returns under React
    // 19's types.
    ref: RefObject<T | null>;
    tabIndex: number;
    role: string;
    onMouseEnter: () => void;
    onMouseLeave: () => void;
    onFocus: () => void;
    onBlur: () => void;
    'aria-describedby': string | undefined;
  };
  /** Render once, anywhere in the tree - it portals to <body> on its own, and is null while closed. */
  node: ReactNode;
}

/**
 * useTooltip is InfoBubble's sibling for content that is already on screen for
 * its own reason, such as a file name in a table row. A pointer crosses dozens
 * of rows a second on the way down a list, so this opens after a short hold
 * rather than on arrival, takes a panel of content rather than one string, and
 * picks which side of the trigger to open on. It keeps InfoBubble's portal into
 * <body>, so a table's `overflow-x-auto` cannot clip it.
 *
 * `disabled` is whether the trigger is disabled; the bubble closes every time
 * it flips.
 */
export function useTooltip<T extends Element = HTMLElement>(
  content: ReactNode,
  disabled = false,
): TooltipHandle<T> {
  const id = useId();
  const ref = useRef<T>(null);
  const bubble = useRef<HTMLSpanElement>(null);
  const [shown, setShown] = useState(false);
  const [at, setAt] = useState<{ left: number; top: number } | null>(null);
  const openTimer = useRef<number | undefined>(undefined);
  useEffect(trackInputModality, []);

  // A disabled button takes no pointer events, so one that disables itself
  // under the pointer, as a pressed button often does, never sees the
  // mouseleave that would close its bubble. Closing during render keeps the
  // bubble from being painted even once, and the effect drops a hover still
  // waiting to open.
  const [seenDisabled, setSeenDisabled] = useState(disabled);
  if (seenDisabled !== disabled) {
    setSeenDisabled(disabled);
    setShown(false);
  }
  useEffect(() => window.clearTimeout(openTimer.current), [disabled]);

  // Measured, then placed; see placeBubble and InfoBubble's own copy.
  useLayoutEffect(() => {
    if (!shown) {
      setAt(null);
      return;
    }
    const r = ref.current?.getBoundingClientRect();
    const el = bubble.current;
    if (!r || !el) return;
    setAt(placeBubble(r, el.offsetWidth, el.offsetHeight));
  }, [shown]);

  const open = useCallback(() => {
    window.clearTimeout(openTimer.current);
    openTimer.current = window.setTimeout(() => setShown(true), TOOLTIP_DELAY_MS);
  }, []);

  const show = useCallback(() => {
    window.clearTimeout(openTimer.current);
    setShown(true);
  }, []);

  const close = useCallback(() => {
    window.clearTimeout(openTimer.current);
    setShown(false);
  }, []);

  // Focus opens at once rather than after the hold, which exists to filter a
  // pointer passing through on its way somewhere else.
  const showOnFocus = useCallback(() => {
    if (!pointerWasLast) show();
  }, [show]);

  // Unmounting mid-hold must not fire the timer into a row that is gone: the
  // table repaints on every websocket tick.
  useEffect(() => () => window.clearTimeout(openTimer.current), []);

  useEffect(() => {
    if (!shown) return;
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close();
    const onScroll = () => close(); // a measured position goes stale the moment the page moves
    window.addEventListener('keydown', onKey);
    window.addEventListener('scroll', onScroll, true);
    // A press means the person is acting, not reading; without this a click on
    // the trigger leaves its own tip standing over it.
    document.addEventListener('pointerdown', close, true);
    return () => {
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('scroll', onScroll, true);
      document.removeEventListener('pointerdown', close, true);
    };
  }, [shown, close]);

  return {
    triggerProps: {
      ref,
      tabIndex: 0,
      // A plain tabbable <div> with no role reads to a screen reader as a
      // mystery stop. This trigger wraps its own visible text, which supplies
      // the accessible name, so it needs no aria-label.
      role: 'note',
      onMouseEnter: open,
      onMouseLeave: close,
      onFocus: showOnFocus,
      onBlur: close,
      'aria-describedby': shown ? id : undefined,
    },
    node:
      shown && content
        ? createPortal(
            <span
              ref={bubble}
              id={id}
              role="tooltip"
              dir="auto"
              className="glim-bubble glim-fade"
              // Laid out but invisible until measured; see InfoBubble's copy.
              style={{
                left: at?.left ?? 0,
                top: at?.top ?? 0,
                visibility: at ? undefined : 'hidden',
                maxWidth: TOOLTIP_MAX_WIDTH,
              }}
            >
              {content}
            </span>,
            document.body,
          )
        : null,
  };
}

/**
 * A segmented control picks exactly one of a few. The chosen segment is filled
 * with the accent, the same treatment as the active nav item, so "this is the
 * one that is on" reads identically everywhere. Tabs.tsx is built from these
 * three strings, so a tab, a filter chip and a segment cannot drift apart.
 */
export const segBase = 'rounded-[var(--radius-pill)] font-medium transition-colors';
export const segOn = 'bg-accent text-accentContrast';
// bg-stone-surface2 at rest, not transparent: every tab is a badge, not just
// the selected one, or the strip reads as unfinished. See GlimStone's
// design-language.md.
export const segOff = 'bg-stone-surface2 text-stone-textMuted hover:bg-hover hover:text-stone-text';

/**
 * hueStyle is how one member of a set claims a palette position: the element
 * carries `glim-hue` and gets these inline properties, and keeping the two
 * together matters because `.glim-hue` with no `--item-hue` under it resolves
 * the accent to nothing. Pass the item's index; positions never come from a
 * hash of an id. The properties point at the root's palette, so a palette
 * change or disco's walk reaches the element without a render.
 */
export function hueStyle(index: number | undefined): CSSProperties {
  if (index === undefined) return {};
  return hueVars(index) as CSSProperties;
}

/**
 * The look every field shares: the text field, the number field, the dropdown
 * and the time picker's trigger. One fill and no border (GlimStone rule 14), so
 * two of them side by side cannot differ in anything but their content.
 * `glim-field` is how index.css finds them inside a well, where the fill moves
 * one step up the ramp to stay visible.
 */
const FIELD_LOOK =
  'glim-field rounded-[var(--radius-control)] bg-stone-surface2 text-stone-text outline-none transition-colors';

/**
 * A one-line field, or a control standing in for one, at `--btn-h`: the height
 * of every button beside it (rule 19), whatever it holds.
 */
export const FIELD_BOX = `${FIELD_LOOK} h-[var(--btn-h)]`;

/**
 * A field trigger opens something rather than taking text, so unlike a text
 * field it answers the pointer, with the accent's hover (rule 21). index.css
 * repeats it for a trigger inside a well.
 */
export const FIELD_TRIGGER = `${FIELD_BOX} cursor-pointer hover:bg-hover disabled:pointer-events-none disabled:bg-off disabled:text-off`;

/**
 * A field that takes text shows its focus by stepping its fill up the ramp,
 * with the caret, and without the ring (rule 14). A trigger keeps the ring,
 * since it has no caret to show where the keys go.
 */
const TYPED = 'glim-focus-drawn focus:bg-stone-surface3';

/** FIELD_INPUT is a one-line text field for an input that draws itself. */
export const FIELD_INPUT = `${FIELD_BOX} ${TYPED}`;

const inputClass = `${FIELD_LOOK} ${TYPED} w-full px-3 py-1.5 text-sm`;

// className is pulled out and merged rather than left in `props`: a JSX spread
// applies later props last, so a caller's own className would replace the base
// look (padding, background, focus ring) instead of extending it.
export function TextInput({
  className = '',
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { ref?: Ref<HTMLInputElement> }) {
  return <input className={`${inputClass} h-[var(--btn-h)] ${className}`} {...props} />;
}

// The padding gives a textarea its first line at a field's height and lets it
// grow from there, which a fixed height would not.
export function TextArea({
  autoGrow = false,
  className = '',
  ref,
  ...props
}: React.TextareaHTMLAttributes<HTMLTextAreaElement> & {
  /** Grows with its text instead of scrolling, for a value that has to stay visible whole. */
  autoGrow?: boolean;
  ref?: Ref<HTMLTextAreaElement>;
}) {
  const own = useRef<HTMLTextAreaElement | null>(null);
  useLayoutEffect(() => {
    const el = own.current;
    if (!autoGrow || !el) return;
    el.style.height = 'auto';
    el.style.height = `${el.scrollHeight}px`;
  }, [autoGrow, props.value]);
  return (
    <textarea
      ref={(el) => {
        own.current = el;
        if (typeof ref === 'function') ref(el);
        else if (ref) ref.current = el;
      }}
      className={`${inputClass} ${autoGrow ? 'resize-none overflow-hidden' : 'resize-y'} ${className}`}
      {...props}
    />
  );
}

/**
 * A stepper is part of the field, not a control beside it (GlimStone 1.6.0): no
 * ground of its own, only the ink taking the accent on hover, and greyed out at
 * its own end of the range. A hover background here would bring back the
 * property that got the native spinner removed, one layer down.
 */
const STEPPER =
  'flex h-3.5 w-4 items-center justify-center text-stone-textMuted transition-colors ' +
  'hover:text-accentGlyphLit disabled:text-off disabled:hover:text-off';

/**
 * Solid triangles with rounded corners, not two-stroke chevrons (GlimStone
 * 1.6.0): one outlined mark in a set of filled shapes reads as borrowed. The
 * rounding is a matched stroke plus stroke-linejoin rather than arcs in the
 * path, and the path is inset by the stroke's half-width so the painted result
 * lands where the sharp version did.
 */
function Stepper({ up = false }: { up?: boolean }) {
  return (
    <svg viewBox="0 0 10 6" width={10} height={6} aria-hidden>
      <path
        d={up ? 'M5 1.7 L8.6 4.6 L1.4 4.6 Z' : 'M5 4.3 L1.4 1.4 L8.6 1.4 Z'}
        fill="currentColor"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/**
 * useFocusWheel steps a field with the wheel, but only while the field has
 * focus: answering it on hover alone edits whatever a pointer passed over on
 * its way down the page. Only the sign of the delta is read, because a trackpad
 * reports fractions. A real listener with `{ passive: false }` rather than
 * React's `onWheel`, which React registers passive at the root, so without
 * preventDefault the page scrolls the field out from under the pointer.
 *
 * The listener is attached once and reaches the current `onStep` through a
 * ref rather than being torn down and rebuilt on every keystroke: a number
 * field re-renders on each character typed into it.
 */
export function useFocusWheel(field: RefObject<HTMLInputElement | null>, onStep: (up: boolean) => void) {
  const step = useRef(onStep);
  useEffect(() => {
    step.current = onStep;
  });
  useEffect(() => {
    const el = field.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      if (el.disabled || el.readOnly) return;
      if (document.activeElement !== el) return;
      if (e.deltaY === 0) return;
      e.preventDefault();
      step.current(e.deltaY < 0);
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, [field]);
}

/** The pair of in-field arrows NumberInput and UnitNumberInput share. */
function Steppers({
  className,
  onStep,
  upDisabled,
  downDisabled,
}: {
  className: string;
  onStep: (up: boolean) => void;
  upDisabled: boolean;
  downDisabled: boolean;
}) {
  return (
    <span className={`flex flex-col justify-center gap-0.5 ${className}`}>
      <button type="button" tabIndex={-1} aria-hidden disabled={upDisabled} onClick={() => onStep(true)} className={STEPPER}>
        <Stepper up />
      </button>
      <button type="button" tabIndex={-1} aria-hidden disabled={downDisabled} onClick={() => onStep(false)} className={STEPPER}>
        <Stepper />
      </button>
    </span>
  );
}

/**
 * Under `color-scheme: dark` the browser's own spinner is one native widget, a
 * themed box behind the arrows that `background-color` on
 * `::-webkit-inner-spin-button` cannot strip, because Chromium renders it as a
 * single image. It is hidden outright (glim-num-hide-spin in index.css) and
 * replaced with two arrows, and the wheel it answered is put back here rather
 * than at the call sites.
 */
export function NumberInput({
  value,
  onValue,
  onEmpty,
  min,
  max,
  step = 1,
  unit,
  className = '',
  ...rest
}: {
  /** undefined leaves the field empty, which needs `onEmpty`. */
  value: number | undefined;
  onValue: (n: number) => void;
  /** Takes the field being cleared. Without it an empty field counts as 0. */
  onEmpty?: () => void;
  min?: number;
  max?: number;
  step?: number;
  /** What the figure counts, shown inside the field after it as UnitNumberInput shows its own. */
  unit?: string;
  className?: string;
} & Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'className'>) {
  const field = useRef<HTMLInputElement>(null);

  /**
   * The field's own stepUp()/stepDown() rather than arithmetic beside them, so
   * the range is laid out once, in the attributes the field already carries.
   * The value is read back off the field rather than recomputed.
   */
  function nudge(up: boolean) {
    const el = field.current;
    if (!el) return;
    if (up) el.stepUp();
    else el.stepDown();
    if (Number.isNaN(el.valueAsNumber)) return;
    onValue(el.valueAsNumber);
  }

  useFocusWheel(field, (up) => {
    const next = (value ?? 0) + (up ? step : -step);
    const clamped = min !== undefined && next < min ? min : max !== undefined && next > max ? max : next;
    if (clamped !== value) onValue(clamped);
  });

  const upDisabled = value !== undefined && max !== undefined && value >= max;
  const downDisabled = value === undefined || (min !== undefined && value <= min);

  function type(text: string) {
    if (text === '' && onEmpty) onEmpty();
    else onValue(Number(text));
  }

  if (unit) {
    return (
      <UnitBox unit={unit} onStep={nudge} upDisabled={upDisabled} downDisabled={downDisabled}>
        <input
          ref={field}
          type="number"
          aria-valuetext={value === undefined ? undefined : `${value} ${unit}`}
          className={`${UNIT_FIGURE} glim-num-hide-spin ${className}`}
          value={value ?? ''}
          min={min}
          max={max}
          step={step}
          onChange={(e) => type(e.target.value)}
          {...rest}
        />
      </UnitBox>
    );
  }

  return (
    <span className="relative inline-block w-full">
      <input
        ref={field}
        type="number"
        className={`${inputClass} h-[var(--btn-h)] glim-num glim-num-hide-spin pe-7 ${className}`}
        value={value ?? ''}
        min={min}
        max={max}
        step={step}
        onChange={(e) => type(e.target.value)}
        {...rest}
      />
      <Steppers
        className="absolute inset-y-0 end-1.5"
        onStep={nudge}
        upDisabled={upDisabled}
        downDisabled={downDisabled}
      />
    </span>
  );
}

/** The input inside a UnitBox, which draws the field around it. */
const UNIT_FIGURE =
  'glim-focus-drawn glim-num h-full min-w-0 flex-1 bg-transparent ps-3 text-sm outline-none rtl:text-right';

/**
 * UnitBox is a number field with its unit inside, between the figure and the
 * arrows, which NumberInput and UnitNumberInput share so every such field in a
 * card reads alike.
 */
function UnitBox({
  unit,
  onStep,
  upDisabled,
  downDisabled,
  children,
}: {
  unit: string;
  onStep: (up: boolean) => void;
  upDisabled: boolean;
  downDisabled: boolean;
  children: ReactNode;
}) {
  return (
    <span
      data-glim="UnitField"
      className={`${FIELD_BOX} flex w-full items-center overflow-hidden has-[input:focus]:bg-stone-surface3`}
    >
      {/* The figure and its unit read left to right in every language, like
          every other figure with a unit, while the arrows keep the end of the
          field as NumberInput's do. */}
      <span dir="ltr" className="flex h-full min-w-0 flex-1 items-center">
        {children}
        <span className="shrink-0 ps-1.5 text-sm text-stone-textSub rtl:pe-3">{unit}</span>
      </span>
      <Steppers className="shrink-0 px-1.5" onStep={onStep} upDisabled={upDisabled} downDisabled={downDisabled} />
    </span>
  );
}

/** One unit a UnitNumberInput can show its value in. */
export interface FieldUnit {
  /** The symbol inside the field, such as `MB/s`. */
  label: string;
  /** How many of the value's own units one of this makes. */
  factor: number;
  /** What an arrow, a wheel notch or an arrow key moves, in the value's own units. */
  step: number;
}

/**
 * unitAt is the unit a value reads in, the largest it makes at least one of.
 * `below` asks about the values just under it, which is where a step down
 * lands: from 1 MB among the KB.
 */
function unitAt(units: readonly FieldUnit[], value: number, below = false): FieldUnit {
  let found = units[0];
  for (const u of units) if (below ? u.factor < value : u.factor <= value) found = u;
  return found;
}

/** stepFrom is the next whole step on that side, so a typed 1.3 MB/s steps to 2 or to 1. */
function stepFrom(units: readonly FieldUnit[], value: number, up: boolean): number {
  const u = unitAt(units, value, !up);
  return up ? (Math.floor(value / u.step) + 1) * u.step : (Math.ceil(value / u.step) - 1) * u.step;
}

/** A value in a unit, with at most two decimals and no trailing zeros. */
function inUnit(value: number, u: FieldUnit): string {
  return String(Math.round((value / u.factor) * 100) / 100);
}

/**
 * unitNamed is the unit a suffix typed after a number names, compared without
 * case or spaces. A suffix names a unit when either begins with the other, the
 * suffix also read without a binary "i", so a habit from another program still
 * lands: "k", "KiB" and "kb" all name KB, "m" and "minutes" name min.
 * Units are tried smallest first.
 */
function unitNamed(units: readonly FieldUnit[], suffix: string): FieldUnit | undefined {
  const typed = suffix.toLowerCase().replace(/\s+/g, '');
  return units.find((u) => {
    const label = u.label.toLowerCase();
    return [typed, typed.replace('i', '')].some((s) => label.startsWith(s) || s.startsWith(label));
  });
}

/**
 * readTyped reads a field's text as an amount and the unit it counts in: its
 * own suffix where it has one, `shown` where it has none. Null for anything
 * else, which the field then holds without sending.
 */
function readTyped(
  text: string,
  units: readonly FieldUnit[],
  shown: FieldUnit,
): { amount: number; unit: FieldUnit } | null {
  const parts = /^\s*([-+]?[\d.,]+)\s*(.*?)\s*$/.exec(text);
  if (!parts) return null;
  const amount = Number(parts[1].replace(',', '.'));
  const unit = parts[2] ? unitNamed(units, parts[2]) : shown;
  return Number.isFinite(amount) && unit ? { amount, unit } : null;
}

/**
 * UnitNumberInput edits a value kept in one unit, such as bytes per second, and
 * shows it in whichever of `units` reads best, with the symbol inside the
 * field. A number typed counts in the unit on show unless it names its own,
 * "500k" or "2 min", and goes out while it is typed; the field moves to another
 * unit only once it lets go, on Enter or when focus leaves, so the digits under
 * the caret never change. A step moves it at once. `snap` rounds a value to one
 * the caller can use.
 */
export function UnitNumberInput({
  value,
  onValue,
  units,
  min = 0,
  max = Infinity,
  snap = (v) => v,
}: {
  value: number;
  onValue: (n: number) => void;
  /** Smallest first. */
  units: readonly FieldUnit[];
  min?: number;
  max?: number;
  snap?: (n: number) => number;
}) {
  const field = useRef<HTMLInputElement>(null);
  // The text being typed and the unit on show when typing began; null shows
  // the value.
  const [draft, setDraft] = useState<{ text: string; unit: FieldUnit } | null>(null);
  const unit = draft?.unit ?? unitAt(units, value);
  const typed = draft ? readTyped(draft.text, units, draft.unit) : null;
  const text = draft?.text ?? inUnit(value, unit);
  // The symbol beside the digits follows a unit typed after them, so "2m"
  // reads as the MB/s it will be.
  const symbol = typed?.unit.label ?? unit.label;
  const settle = (n: number) => Math.min(max, Math.max(min, snap(n)));

  function type(next: string) {
    setDraft({ text: next, unit });
    const read = readTyped(next, units, unit);
    if (read) onValue(settle(Math.round(read.amount * read.unit.factor)));
  }

  function step(up: boolean) {
    setDraft(null);
    const next = settle(stepFrom(units, value, up));
    if (next !== value) onValue(next);
  }

  useFocusWheel(field, step);

  return (
    <UnitBox unit={symbol} onStep={step} upDisabled={value >= max} downDisabled={value <= min}>
      <input
        ref={field}
        type="text"
        inputMode="decimal"
        autoComplete="off"
        role="spinbutton"
        aria-valuenow={value}
        aria-valuemin={min}
        aria-valuemax={Number.isFinite(max) ? max : undefined}
        aria-valuetext={`${typed ? typed.amount : text} ${symbol}`}
        className={UNIT_FIGURE}
        value={text}
        onChange={(e) => type(e.target.value)}
        onBlur={() => setDraft(null)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') setDraft(null);
          if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
          e.preventDefault();
          step(e.key === 'ArrowUp');
        }}
      />
    </UnitBox>
  );
}

/**
 * A password field with a reveal-eye toggle, sharing NumberInput's `relative`
 * wrapper and overlay-button shape. The labels are caller-supplied because this
 * file has no i18n dependency of its own. `autoComplete` is required rather
 * than defaulted to "off", which suppresses a password manager's save, fill and
 * strength prompts.
 */
export function PasswordInput({
  value,
  onChange,
  autoComplete,
  showLabel,
  hideLabel,
  autoFocus,
  id,
  field,
  invalid,
  describedBy,
}: {
  value: string;
  onChange: (v: string) => void;
  autoComplete: InputHTMLAttributes<HTMLInputElement>['autoComplete'];
  showLabel: string;
  hideLabel: string;
  autoFocus?: boolean;
  id?: string;
  /** The sign-in card's name for the field, which a refusal focuses (lib/signIn.ts). */
  field?: string;
  /** The value cannot stand, which the line `describedBy` names says why. */
  invalid?: boolean;
  describedBy?: string;
}) {
  const [reveal, setReveal] = useState(false);
  const label = reveal ? hideLabel : showLabel;
  // The house bubble, not the `title` attribute: every other control in this
  // file explains itself through useTooltip.
  const tip = useTooltip<HTMLButtonElement>(label);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <div className="relative">
      <TextInput
        id={id}
        data-signin-field={field}
        type={reveal ? 'text' : 'password'}
        autoComplete={autoComplete}
        autoFocus={autoFocus}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={invalid || undefined}
        aria-describedby={describedBy}
        // Room for the reveal button, which is the field's own height wide, so
        // the box is square and its glyph is half of it (rule 13).
        className="pe-8"
      />
      {tip.node}
      <button
        type="button"
        // Stops the click from also moving the caret through the <label> a
        // Field wraps around it: the toggle is its own control.
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => setReveal((r) => !r)}
        aria-label={label}
        {...tipHoverProps}
        className="absolute inset-y-0 end-0 flex w-[var(--btn-h)] items-center justify-center text-stone-textMuted transition-colors hover:text-accentGlyphLit"
      >
        {reveal ? <IconEyeOff width={16} height={16} /> : <IconEye width={16} height={16} />}
      </button>
    </div>
  );
}

/**
 * A switch with its words beside it. Set `hideLabel` where the heading above it
 * already says the same thing; the words then survive as the accessible name,
 * so a screen reader announces something other than "switch". Never drop the
 * label itself.
 */
export function Toggle({
  checked,
  onChange,
  label,
  hideLabel = false,
  hue,
  refused,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label: string;
  hideLabel?: boolean;
  /**
   * This switch's position in a list of switches sharing one card. Without it a
   * card with three toggles on shows one flat accent for all three. Omit it for
   * a lone switch with no siblings to tell apart.
   */
  hue?: number;
  /**
   * Why the switch cannot be flipped right now, as OLED while Light is chosen.
   * It stays in the tab order with its track dimmed, says this in its bubble
   * and shakes when pressed, keeping its state for when it counts again.
   */
  refused?: string;
}) {
  const [shakes, setShakes] = useState(0);
  const shakeRef = useShake<HTMLButtonElement>(shakes);
  const tip = useTooltip<HTMLButtonElement>(refused);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-disabled={refused ? true : undefined}
        aria-label={hideLabel ? label : undefined}
        {...(refused ? tipHoverProps : {})}
        ref={(el) => {
          shakeRef.current = el;
          tip.triggerProps.ref.current = el;
        }}
        onClick={() => (refused ? setShakes((n) => n + 1) : onChange(!checked))}
        className={`${hue !== undefined ? 'glim-hue' : ''} flex items-center gap-3 text-start text-sm text-stone-text select-none`}
        style={hue !== undefined ? (hueVars(hue) as CSSProperties) : undefined}
      >
        <span
          className={`glim-toggle-track relative h-5 w-9 shrink-0 rounded-[var(--radius-pill)] transition-colors ${
            checked ? (refused ? 'bg-accent/50' : 'bg-accent') : refused ? 'bg-toggleOff/50' : 'bg-toggleOff'
          }`}
        >
          {/* start-0 is load-bearing: without it the knob starts from its static
              position, which a button's inherited text-align centres, and slides
              out past the pill. Tailwind v4 animates `translate` here, not
              `transform`. The knob keeps 3px of track on every side. Off, it is
              white on light and a dark stone on dark. On the accent it takes the
              fill's ink, which holds 3:1 on every preset. */}
          <span
            className={`glim-toggle-thumb absolute start-0 top-[3px] h-3.5 w-3.5 rounded-[var(--radius-pill)] shadow-[var(--toggle-knob-shadow)] transition-[translate] ${
              checked
                ? 'bg-accentContrast translate-x-[19px] rtl:-translate-x-[19px]'
                : 'bg-[var(--toggle-knob)] translate-x-[3px] rtl:-translate-x-[3px]'
            }`}
          />
        </span>
        {!hideLabel && <span>{label}</span>}
      </button>
      {refused && tip.node}
    </>
  );
}

/**
 * ToggleRow is a Toggle used as a whole card row: the caption flush left, the
 * switch flush right on the same line. Never the bare `Toggle`, which glues
 * track and label together at the left edge, and never a `FieldGroup` with the
 * caption on its own line above a hideLabel switch; both read as shifted
 * against every other left-started row on the card.
 */
export function ToggleRow({
  label,
  hint,
  checked,
  onChange,
  disabled = false,
  resting = false,
  refused,
  hue,
}: {
  label: string;
  /** The (i) text; see HintBubble. */
  hint?: Hint;
  checked: boolean;
  onChange: (v: boolean) => void;
  /**
   * Dims the label and the switch and blocks interaction. For a control that
   * reports its own state, not for a sub-switch: a switch dead because a switch
   * one row up is off is left out entirely, since dimmed it is something
   * somebody can see, read and reach for that answers nothing. What is left for
   * this prop is the row whose own state is the message, busy while a request
   * is in flight or a setting this build cannot offer.
   */
  disabled?: boolean;
  /**
   * Dims the label alone, for a switch that does nothing on screen right now
   * but keeps its state and stays switchable for when it does, as OLED while
   * light shows.
   */
  resting?: boolean;
  /** Why the switch cannot be flipped right now; see Toggle. */
  refused?: string;
  /** Passed straight through to the underlying Toggle. Omit for a lone switch
   *  with nothing beside it to distinguish. */
  hue?: number;
}) {
  return (
    <div className={`flex flex-wrap items-center justify-between gap-x-4 ${disabled ? 'pointer-events-none' : ''}`}>
      {/* The dimming is on the parts, never on the row: `opacity` composites a
          whole subtree, so the (i) inside a dimmed row would render at 40% too,
          in precisely the state it exists for. pointer-events-auto re-opens
          hit-testing for this span alone; the Toggle is a sibling and stays
          under the row's own pointer-events-none.
          data-glim-label for the reason Caption carries it: a ToggleRow draws
          its caption inline, so without this the settings search could find
          every switch but never scroll to it. */}
      <span data-glim-label={label} className="pointer-events-auto min-w-0 flex-1 text-sm text-stone-text">
        <RowLabel label={label} hint={hint} dim={disabled || resting} />
      </span>
      <span className={`flex ${disabled ? 'opacity-40' : ''}`}>
        <Toggle hideLabel label={label} checked={checked} onChange={onChange} hue={hue} refused={refused} />
      </span>
      {/* A finger has no bubble to show, so a touch screen reads the reason here. */}
      {refused && <span className="glim-refusal-line basis-full pt-1 text-xs text-stone-textSub">{refused}</span>}
    </div>
  );
}

// Card is the one raised surface. Never nest it inside another Card.
export function Card({
  children,
  className = '',
  hover = false,
  padding = 'normal',
  hue,
  'data-new': mark,
}: {
  children: ReactNode;
  className?: string;
  hover?: boolean;
  /**
   * This card's place in the palette (GlimStone 1.4.0: the position belongs on
   * the container, not on the one visible element inside it), so a card that
   * owns its position hands it to its badge, its buttons, its switch tracks and
   * its focus ring at once.
   */
  hue?: number;
  /**
   * 'none' drops the default p-5, because a caller's own `className="p-0"`
   * never can: Tailwind's stylesheet orders same-property utilities by their
   * scale value rather than by where they appear in a className string, so
   * `.p-5` comes last and wins the tie. The doubled padding that leaves shows
   * up in a per-group SectionTitle badge, which has no left of its own and
   * lands 20px right of where it should.
   */
  padding?: 'normal' | 'none';
  /** The change this card is marked as after an update (lib/whatsNew.ts). */
  'data-new'?: string;
}) {
  return (
    <div
      data-new={mark}
      // The trailing space lives inside the string, never after the
      // interpolation: an expression glued to the class before it fuses into
      // one nonsense name and drops both.
      className={`glim-card ${hue !== undefined ? 'glim-hue ' : ''}${padding === 'normal' ? 'p-5' : ''} ${
        hover ? 'transition-transform motion-safe:hover:-translate-y-0.5' : ''
      } ${className}`}
      style={hue !== undefined ? (hueVars(hue) as CSSProperties) : undefined}
    >
      {children}
    </div>
  );
}

/**
 * PageHeader is the page's accessible name. The sidebar shows the same word on
 * its highlighted entry, and on a phone the page's head carries it
 * (PhoneHead.tsx). sr-only takes the heading out of the flow, so it earns no
 * gap in the page's column.
 */
export function PageHeader({ title }: { title: string }) {
  if (usePhoneLayout()) return null;
  return (
    <header className="sr-only">
      <h1>{title}</h1>
    </header>
  );
}

// GlimStone's empty state, the one look of every list or card that holds
// nothing: a picture of what is missing in its picture slot over one line,
// with nothing to read beyond it. `nested` stands it inside a card, which
// already gives it a surface. `fill` is for a page whose list takes the rest
// of the window: standing in for that list, the card takes the same height,
// so the page keeps its shape. `action` is for a way out the page offers
// nowhere else.
export function EmptyState({
  art,
  title,
  action,
  nested,
  fill,
}: {
  art?: EmptyKind;
  title: string;
  action?: ReactNode;
  nested?: boolean;
  fill?: boolean;
}) {
  // The sleeping knight (docs/easter-eggs.md): left alone long enough, the
  // picture nods off. One CSS animation-delay, no timer and no state, and at
  // motion "off" or under reduced motion the rule is never reached. See .kl-doze.
  const picture = art && (
    <span className="glim-empty-art kl-doze">
      <EmptyPicture kind={art} />
    </span>
  );
  const empty = <GlimEmptyState glyph={picture} title={title} action={action} nested={nested} />;
  return fill ? <div className="glim-actions-room flex flex-1 flex-col *:flex-1 *:justify-center">{empty}</div> : empty;
}

/** CardFoot holds a card's own buttons, such as Add, at its bottom end (GlimStone, "Page actions"). */
export function CardFoot({ children }: { children: ReactNode }) {
  return (
    <div ref={watchButtonRowFit} className="glim-empty-foot">
      {children}
    </div>
  );
}

/**
 * UnavailableNotice is what a card shows where a control would be, when the
 * environment does not permit the thing the control would do (GlimStone
 * 1.15.0). A grey state about the thing the control touches dims the control
 * instead, and one about a decision taken elsewhere on the page leaves the
 * control out without owing any prose.
 *
 * Passkeys are the case that produced it: WebAuthn binds a credential to a
 * domain name, so a browser refuses the exchange on a bare IP address, which is
 * the default state of a self-hosted app opened over its LAN address.
 *
 * It does not translate and it does not take the server's sentence: the caller
 * passes UI copy in the reader's own language and the verdict travels as a
 * boolean, which web/check-passkey-reason.mjs keeps true.
 */
export function UnavailableNotice({
  title,
  reason,
  action,
}: {
  /** One line saying what is unavailable. Already translated. */
  title: string;
  /** Why, and ideally what would change it. Already translated. */
  reason: ReactNode;
  /**
   * Something the reader can do from here, never the control that was refused:
   * offering that again is the failing button this component exists to remove.
   */
  action?: ReactNode;
}) {
  return (
    <div className="rounded-[var(--radius-card)] bg-statusWarnBgSoft px-4 py-3">
      <p className="text-sm font-medium text-stone-text">{title}</p>
      <p className="mt-1 text-sm text-stone-textSub">{reason}</p>
      {action && <div className="mt-3">{action}</div>}
    </div>
  );
}

// A quiet placeholder while a page's data is still on the wire. It waits a
// moment before it shows (.glim-busy-wait), so a quick answer never flashes it.
// `nested`: see EmptyState above, where the same whole-page or inside-a-card
// split applies.
export function LoadingCard({ label, nested }: { label: string; nested?: boolean }) {
  return (
    <div className={`${nested ? 'glim-well' : 'glim-card'} glim-busy-wait p-10 text-center text-sm text-stone-textMuted`}>
      {label}
    </div>
  );
}

// A fault state that says what went wrong and offers a way to recover.
// `nested`: see EmptyState's own doc comment above.
export function ErrorCard({
  message,
  retry,
  retryLabel,
  retryIcon = <IconRetry />,
  nested,
}: {
  message: string;
  retry?: () => void;
  retryLabel?: string;
  retryIcon?: ReactNode;
  nested?: boolean;
}) {
  return (
    <div className={`${nested ? 'glim-well' : 'glim-card'} flex flex-col items-center gap-3 p-10 text-center`}>
      <div dir="auto" className="text-sm text-statusFail">
        {message}
      </div>
      {retry && (
        <Button kind="secondary" icon={retryIcon} onClick={retry}>
          {retryLabel}
        </Button>
      )}
    </div>
  );
}

/**
 * FieldError is the line under a field whose value cannot be taken, with the
 * fault mark. It is no toast and nothing shakes, since no action failed. The
 * field names the line in aria-describedby and carries aria-invalid, which
 * gives it the fault wash.
 */
export function FieldError({
  id,
  role,
  className = '',
  children,
}: {
  id?: string;
  /** "alert" for a refusal that answers a press, which the field's description would not read out. */
  role?: 'alert';
  className?: string;
  children: ReactNode;
}) {
  return (
    <span id={id} role={role} dir="auto" className={`flex items-center gap-1.5 text-xs text-statusFail ${className}`}>
      <IconFault width={14} height={14} />
      <span className="min-w-0">{children}</span>
    </span>
  );
}

/** The look of a badge in the notch on a card's or a sub-card's top edge. */
export const NOTCH_BADGE = `inline-flex items-center gap-1 [&_.glim-info-icon]:ms-0 rounded-[var(--radius-pill)] bg-accent px-3 py-[3.5px]
  text-[12px] font-medium uppercase leading-[15px] tracking-[1.2px] text-accentContrast shadow-[var(--elevation)]`;

// SectionTitle labels a group of content as a notch badge: a small filled pill
// sitting half over the card's own top edge. It needs its Card ancestor to be
// positioned (`.glim-card` is) so the badge anchors to the card's box.
//
// The badge anchors to the nearest positioned ancestor, so a second
// SectionTitle in the same Card lands on top of the first. Where a card is
// divided into titled sections, give each section's wrapper `relative`;
// Access.tsx's remote-access card is the worked example.
//
// `hint` renders inside the filled badge rather than beside it. A hint that is
// not a plain sentence, such as a list of steps, needs its words in `hintLabel`
// for a screen reader. `hue` opts the badge into a rainbow position; omit it for
// a card that is the only one of its kind on the page. `right` is for a far-right header action. `beside` holds badges next
// to the title, filled the same way, such as a count kept apart from the
// title's words; with them the h2 takes the notch's placement and lays them
// out in a row, so they centre on the card edge as one group (GlimStone's rule
// for a pair of heading badges).
export function SectionTitle({
  children,
  hint,
  hintLabel,
  hue,
  right,
  beside,
  id,
}: {
  children: ReactNode;
  hint?: ReactNode;
  hintLabel?: string;
  hue?: number;
  right?: ReactNode;
  /** Further badges in the title's look, beside it on the same notch. */
  beside?: { key: string; label: ReactNode; hint?: string }[];
  /**
   * Names the heading's words so a window can point `aria-labelledby` at
   * them. Modal is the one caller that has to say which element is its
   * accessible name, and pointing at the real heading beats copying the words
   * into an aria-label that could later disagree with them. The (i) stands
   * beside the h2, or its text would join the name.
   */
  id?: string;
}) {
  // The half-overlap is self-relative: `top-0` plus `-translate-y-1/2` resolves
  // against the positioned element's own rendered height, so it re-centres
  // whether the badge takes one line or two, which in 42 locales a long card
  // title has to be able to do. With badges beside it the group is positioned
  // and the badges are not, or all of them would land on the same spot.
  const notch = 'absolute top-0 z-10 -translate-y-1/2';
  const hued = hue !== undefined ? 'glim-hue ' : '';
  const hueStyle = hue !== undefined ? (hueVars(hue) as CSSProperties) : undefined;
  const grouped = beside !== undefined && beside.length > 0;
  const look = `glim-section-badge ${NOTCH_BADGE}`;
  // The position lives on the Card (GlimStone 1.4.0), so a badge carries only
  // its marker class and inherits --item-hue from there. `.glim-hue` is not
  // added unconditionally: a badge wearing the class over a card with no
  // position resolves --accent to nothing and disappears. index.css addresses
  // the badge through `.glim-card.glim-hue .glim-section-badge` instead, which
  // is true exactly when there is something to inherit. `hue` is for a title
  // with no hued card above it and sets the properties here.
  const title = (
    <div className="flex items-center">
      <div data-glim="Badge" className={`${hued}${grouped ? '' : `${notch} `}${look}`} style={hueStyle}>
        <h2 id={id}>{children}</h2>
        {hint && <InfoBubble tip={hint} label={hintLabel} onColor />}
      </div>
    </div>
  );
  return (
    <div className="flex items-center gap-3">
      {grouped ? (
        <div className={`${notch} flex items-center gap-2`}>
          {title}
          {beside.map((b) => (
            <span key={b.key} data-glim="Badge" className={`${hued}${look}`} style={hueStyle}>
              {b.label}
              {b.hint && <InfoBubble tip={b.hint} onColor />}
            </span>
          ))}
        </div>
      ) : (
        title
      )}
      {right && (
        <>
          <span className="flex-1" />
          {right}
        </>
      )}
    </div>
  );
}

const MODAL_WIDTH = { content: 'max-w-xl', screen: 'max-w-2xl', capped: 'max-w-2xl' } as const;
const MODAL_HEIGHT = {
  content: '',
  screen: 'h-[calc(100dvh-7rem)]',
  capped: 'max-h-[calc(100dvh-7rem)]',
} as const;

/** What a window's Tab trap moves between. */
const FOCUSABLE =
  'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

// Modal is the one overlay treatment: a dimmed page and a single raised panel.
// Escape and a click on the backdrop both close it, so nobody is held in it,
// while Tab keeps to its controls and closing it gives the focus back.
export function Modal({
  title,
  hint,
  art,
  logo,
  titleInLogo = false,
  sub,
  aside,
  onClose,
  closeOnBackdrop = true,
  children,
  footer,
  mute,
  hue,
  height = 'content',
  wide = false,
  widest = false,
  pick = false,
  framed = false,
}: {
  title: string;
  /** What the window is for, as the (i) beside its title rather than a lead paragraph. */
  hint?: string;
  /** The picture of what the window does, over its title. */
  art?: WindowKind;
  /** The logo of the service the window is about, in the picture's place. */
  logo?: Brand;
  /** The logo spells the title out in the brand's own lettering, so the heading is for screen readers alone. */
  titleInLogo?: boolean;
  /** The one line under the title that says what follows from the answer. */
  sub?: ReactNode;
  /** What stands at the start of the button row, such as an option of this one answer. */
  aside?: ReactNode;
  onClose: () => void;
  children?: ReactNode;
  /**
   * The palette position of the card that opened this window, as Card takes
   * it, so its badge and buttons wear that card's colour. A window rendered
   * inside a hued card inherits it without this; one rendered beside the
   * cards needs it said.
   */
  hue?: number;
  /** False while the window holds a form, so a press beside it does not throw away what was typed. */
  closeOnBackdrop?: boolean;
  /**
   * The answers, built by the caller: this window has no confirm/cancel pair of
   * its own. One of them is always the way out (GlimStone rule 15): a
   * `labelled` Button with the close glyph and Cancel, Close or whatever the
   * window means, so the label engine draws it like every other button. A
   * window whose only answer is to close keeps the row for that one button.
   * There is no corner X, which would offer the same answer twice.
   */
  footer?: ReactNode;
  /**
   * Turns this dialog into one somebody can silence; see lib/dialogmute.ts.
   * The switch writes the preference the moment it is flipped rather than on
   * confirm: it is a preference about this dialog, not part of the action, and
   * a person who flips it and then cancels still meant it.
   */
  mute?: DialogId;
  /**
   * `screen` makes the window as tall as the screen allows less a margin,
   * for a framed page that needs every pixel; `capped` lets it grow to that
   * and then scroll its body. Both are a step wider than a question window,
   * since what they hold was laid out by another site.
   */
  height?: 'content' | 'screen' | 'capped';
  /** Room for a grid beside a picture, such as the twelve words and their QR
   *  code, or for a form of several columns. */
  wide?: boolean;
  /** The step past wide, for a form row whose selector has to stay on one
   *  line beside its name in every language. */
  widest?: boolean;
  /** A picker of brands, with the form of the one picked in the same window:
   *  its width and its room round the tiles are the pick window's (index.css). */
  pick?: boolean;
  /**
   * Takes the page but a margin and rings the window in the accent, so another
   * instance's interface inside is never taken for this one. Its name is plain
   * text in a top bar, with Close at the bar's end, and it has no footer.
   */
  framed?: boolean;
}) {
  const { t } = useT();
  const dialogs = useDialogMute();
  const titleId = useId();
  // A ref, so the entry registered once always closes with the latest callback.
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  const backdrop = useRef<HTMLDivElement>(null);
  const card = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const me = backdrop.current;
    if (!me) return;
    return openWindow(me, () => closeRef.current());
  }, []);
  // Read during the first render, before a field inside the window takes the
  // focus with autoFocus.
  const [opener] = useState(() => (document.activeElement instanceof HTMLElement ? document.activeElement : null));
  useEffect(() => {
    // Tab stays among the top window's own controls, so focus never reaches
    // the page or a window underneath (GlimStone's useConfirm).
    const trap = (e: KeyboardEvent) => {
      const me = card.current;
      if (e.key !== 'Tab' || !me || !isOnTop(me)) return;
      const stops = [...me.querySelectorAll<HTMLElement>(FOCUSABLE)];
      if (stops.length === 0) return;
      const first = stops[0];
      const last = stops[stops.length - 1];
      const at = document.activeElement;
      const inside = at instanceof Node && me.contains(at);
      if (e.shiftKey ? !inside || at === first : !inside || at === last) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      }
    };
    document.addEventListener('keydown', trap);
    return () => {
      document.removeEventListener('keydown', trap);
      // Back to the control that opened the window, unless the focus has
      // already moved on to something that is still there.
      const at = document.activeElement;
      if (opener && opener !== document.body && opener.isConnected && (!at || at === document.body)) opener.focus();
    };
  }, [opener]);

  return (
    <div
      ref={backdrop}
      // glim-modal-backdrop, not a number typed here: the darkening and the
      // blur behind a window are tokens (index.css), so every window in the
      // app changes with them.
      // A list row opens its windows in place, so the row's truncation and its
      // unselectable text stop here.
      className="glim-modal-backdrop glim-modal-sheet fixed inset-0 z-50 grid place-items-center p-6 whitespace-normal select-text"
      onMouseDown={(e) => {
        if (closeOnBackdrop && e.target === e.currentTarget) onClose();
      }}
    >
      {/* glim-modal-card carries the window's arrival: index.css's motion engine
          holds the keyframe and the intensity steps, so the rise settles with
          every other animation in the app and stops with them under reduced
          motion. Two windows in one app must not arrive in two ways. */}
      <div
        ref={card}
        className={`glim-card ${hue !== undefined ? 'glim-hue ' : ''}glim-modal-card w-full flex flex-col ${
          framed
            ? 'h-[calc(100dvh-3rem)] max-w-none gap-4 p-4 ring-4 ring-accent'
            : `kl-window gap-5 md:gap-6 ${pick ? 'glim-pick-window' : widest ? 'max-w-5xl' : wide ? 'max-w-3xl' : MODAL_WIDTH[height]} ${MODAL_HEIGHT[height]}`
        }`}
        style={{
          ...(hue !== undefined ? (hueVars(hue) as CSSProperties) : {}),
        }}
        role="dialog"
        aria-modal="true"
        // The heading IS the window's name, so it is pointed at rather than
        // copied into an aria-label that could disagree with it later.
        aria-labelledby={titleId}
      >
        {framed ? (
          <div className="flex items-center justify-between gap-3">
            <h2 id={titleId} className="min-w-0 truncate font-semibold text-stone-text">
              {title}
            </h2>
            <Button kind="secondary" labelled icon={<IconClose />} title={t('common.close')} onClick={onClose} />
          </div>
        ) : (
          <>
            {(logo || art) && (
              <div className="kl-window-stage">
                {logo ? <WindowLogo key={logo.id} brand={logo} /> : art && <WindowPicture key={art} kind={art} />}
              </div>
            )}
            <div className="kl-window-lead">
              <div className={`kl-window-head ${titleInLogo ? 'kl-window-head--in-logo' : ''}`}>
                <h2 id={titleId}>{title}</h2>
                {hint && <InfoBubble tip={hint} />}
              </div>
              {sub && (
                <p className="kl-window-sub glim-num" aria-live="polite">
                  {sub}
                </p>
              )}
            </div>
          </>
        )}
        {framed ? (
          <div className="flex min-h-0 flex-1 flex-col">{children}</div>
        ) : !children ? null : height === 'content' ? (
          // No box of its own in a wide window, where the children are the
          // card's rows. As a bottom sheet it is the part that scrolls
          // (.glim-modal-body in index.css).
          <div className="glim-modal-body">{children}</div>
        ) : (
          // The inset keeps focus rings clear of the scroll edge.
          <div className={`-m-1 flex min-h-0 flex-1 flex-col gap-5 p-1 md:gap-6 ${height === 'capped' ? 'overflow-y-auto' : ''}`}>
            {children}
          </div>
        )}
        {/* justify-end, so the pair ends the line: 1.14.0 puts the advancing
            button on the right, which only holds if the row reaches the edge.
            The window owns the alignment, so anything that belongs left of the
            pair has to be written before it. */}
        {footer && (
          <div
            ref={watchButtonRowFit}
            className="glim-modal-foot glim-window-actions flex flex-wrap items-center justify-end gap-3 data-[row-fit=tight]:gap-2 data-[row-fit=words]:gap-2"
          >
            {(aside || mute) && (
              <span className="kl-window-aside">
                {aside}
                {mute && (
                  <>
                    <Checkbox
                      className="text-sm text-stone-textSub"
                      label={t('dialog.dontShowAgain')}
                      checked={dialogs.isMuted(mute)}
                      onChange={(v) => dialogs.setMuted(mute, v)}
                    />
                    <InfoBubble tip={t('dialog.dontShowAgainHint')} />
                  </>
                )}
              </span>
            )}
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}

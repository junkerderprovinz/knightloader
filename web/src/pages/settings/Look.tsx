import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type CSSProperties, type ReactNode } from 'react';
import { SYSTEM_ACCENT, dismissedNoticeCount, regionFlag, regionOptions, restoreNotices, subscribeNotices } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { AccentChoice } from '@glimstone/react/AccentChoice';
import { ColorChoice } from '@glimstone/react/ColorChoice';
import { Select } from '@glimstone/react/Select';
import { ToneChoice } from '@glimstone/react/ToneChoice';
import {
  Button,
  Card,
  ErrorCard,
  InfoBubble,
  Modal,
  SectionTitle,
  Toggle,
  ToggleRow,
  useTooltip,
} from '../../components/ui';
import { Tabs } from '../../components/Tabs';
import { openColorPickerPopover, type ColorPickerText } from '../../lib/colorPicker';
import { setHidden } from '../../lib/sidebarPrefs';
import {
  type DeploymentInfo,
  fetchDeploymentInfo,
  requestQuit,
  requestRestart,
} from '../../lib/api';
import {
  IconClose,
  IconConfirm,
  IconCornerLeaf,
  IconCornerRound,
  IconCornerSoft,
  IconCornerSquare,
  IconGlyphsFilled,
  IconGlyphsLine,
  IconLabelGlyph,
  IconLabelReactive,
  IconLabelText,
  IconLabelTextGlyph,
  IconLayoutCards,
  IconLayoutFlat,
  IconLightEdge,
  IconLightGlow,
  IconLightOff,
  IconLightStone,
  IconEye,
  IconMoon,
  IconMotionOff,
  IconMotionStorm,
  IconMotionSubtle,
  IconMotionWild,
  IconRefresh,
  IconRetry,
  IconRowComfortable,
  IconShadeModerate,
  IconShadeOff,
  IconShadeStrong,
  IconRowCompact,
  IconRowMedium,
  IconSignOut,
  IconSun,
  IconThemeSystem,
  IconToneNeutral,
  IconToneSoft,
  IconToneStrong,
} from '../../lib/icons';
import type { GlyphProps } from '../../lib/glyphs';
import { useToast } from '../../lib/toast';
import { MUTABLE_DIALOGS, useDialogMute } from '../../lib/dialogmute';
import {
  applyOled,
  darkShowing,
  getTheme,
  onThemeChange,
  setTheme,
  storedOled,
  watchDarkShowing,
  type Theme,
} from '../../lib/theme';
import { isDesktop } from '../../lib/desktop';
import { LABEL_AXES, LABEL_MODES, LABEL_SETTING, asLabelMode, setLabelMode, useLabelMode, type LabelAxis, type LabelMode } from '../../lib/labelModes';
import { useT, type TranslationKey } from '../../lib/i18n';
import { ROW_HEIGHTS, setRowHeight, useRowHeight, type RowHeight } from '../../lib/rowHeight';
import { LIST_SHADES, setListShade, useListShade, type ListShade } from '../../lib/listShade';
import { useResource } from '../../lib/useResource';
import {
  DEFAULT_ACCENT,
  GLYPH_STYLES,
  LAYOUTS,
  LIGHT_LEVELS,
  MOTION_LEVELS,
  RAINBOW,
  SHAPES,
  TONE_STRENGTHS,
  SHAPES_STORED,
  type GlyphStyle,
  type Layout,
  type Light,
  type Motion,
  type Shape,
  type ToneStrength,
  applyAccent,
  applyGlyphs,
  applyLayout,
  applyLight,
  applyMotion,
  applyRainbow,
  applyShape,
  applyTone,
  applyToneStrength,
  cacheAppearance,
  cacheDisco,
  cacheMotionIntensity,
  followsSystemAccent,
  hueVars,
  leafTap,
  rainbowFromSettings,
  readCachedDisco,
  readCachedMotionIntensity,
  setFollowsSystemAccent,
  stoneTap,
  stormTap,
  subscribeSystemAccent,
  systemAccent,
} from '../../lib/appearance';
import { applyDisco, discoTap } from '../../lib/disco';
import { applySpeedLines, lineColours, linesFromSettings } from '../../lib/speedLines';
import { useDraft } from './context';
import { SettingRow, SubHead } from './controls';
import { TileOrderRow } from './TileOrderRow';
import { same } from './paths';
import { NotificationsCard } from './look/Notifications';
import { BrowserWindowCard, WindowCard } from './appearance/WindowCard';
import { SettingsTransfer } from './look/SettingsTransfer';
import { AutoBackupsCard } from './look/AutoBackups';
import { JDImportCard } from './look/JDImport';

/** The appearance fields this page saves on every change. */
const LOOK_KEYS = [
  'shape',
  'accent',
  'light',
  'glyphs',
  'layout',
  'tone',
  'toneStrength',
  'rainbow',
  'rainbowReactive',
  'rainbowRotate',
  'rainbowSeed',
  'rainbowPalette',
  'downloadLine',
  'seedingLine',
] as const;

/** The shape picker's words. Soft's key says what the shape is rather than
 *  repeating the English word, so a translation starts from the meaning. */
const SHAPE_LABELS: Record<Shape, TranslationKey> = {
  round: 'settings.shape.round',
  soft: 'settings.shape.slightlyRounded',
  square: 'settings.shape.square',
  leaf: 'settings.shape.leaf',
};

const SHAPE_GLYPHS: Record<Shape, (p: GlyphProps) => ReactNode> = {
  round: IconCornerRound,
  soft: IconCornerSoft,
  square: IconCornerSquare,
  leaf: IconCornerLeaf,
};

const MOTION_GLYPHS: Record<Motion, (p: GlyphProps) => ReactNode> = {
  off: IconMotionOff,
  subtle: IconMotionSubtle,
  wild: IconMotionWild,
  storm: IconMotionStorm,
};

const LIGHT_GLYPHS: Record<Light, (p: GlyphProps) => ReactNode> = {
  off: IconLightOff,
  edge: IconLightEdge,
  glow: IconLightGlow,
  stone: IconLightStone,
};

const GLYPH_STYLE_GLYPHS: Record<GlyphStyle, (p: GlyphProps) => ReactNode> = {
  filled: IconGlyphsFilled,
  line: IconGlyphsLine,
};

const LAYOUT_GLYPHS: Record<Layout, (p: GlyphProps) => ReactNode> = {
  cards: IconLayoutCards,
  flat: IconLayoutFlat,
};

const TONE_STRENGTH_GLYPHS: Record<ToneStrength, (p: GlyphProps) => ReactNode> = {
  neutral: IconToneNeutral,
  soft: IconToneSoft,
  strong: IconToneStrong,
};

const TONE_STRENGTH_NAMES: Record<ToneStrength, TranslationKey> = {
  neutral: 'settings.toneNeutral',
  soft: 'settings.toneSoft',
  strong: 'settings.toneStrong',
};

const ROW_GLYPHS: Record<RowHeight, (p: GlyphProps) => ReactNode> = {
  compact: IconRowCompact,
  medium: IconRowMedium,
  comfortable: IconRowComfortable,
};

const SHADE_GLYPHS: Record<ListShade, (p: GlyphProps) => ReactNode> = {
  off: IconShadeOff,
  moderate: IconShadeModerate,
  strong: IconShadeStrong,
};

const LABEL_AXIS_NAMES: Record<LabelAxis, TranslationKey> = {
  buttons: 'settings.labels.buttons',
  sidebar: 'settings.labels.sidebar',
  tabs: 'settings.labels.tabs',
  bottombar: 'settings.labels.bottombar',
};

const LABEL_MODE_NAMES: Record<LabelMode, TranslationKey> = {
  text: 'settings.labels.mode.text',
  both: 'settings.labels.mode.textGlyph',
  glyph: 'settings.labels.mode.glyph',
  hover: 'settings.labels.mode.reactive',
};

const LABEL_MODE_GLYPHS: Record<LabelMode, (p: GlyphProps) => ReactNode> = {
  text: IconLabelText,
  both: IconLabelTextGlyph,
  glyph: IconLabelGlyph,
  hover: IconLabelReactive,
};

/**
 * PaletteSwatch is one rainbow palette position, opening the picker on its
 * colour. A component, because the tooltip is a hook.
 */
/** The picker's square and hue bar are sliders, and a screen reader names them in the reader's language. */
function pickerText(t: (key: TranslationKey) => string): ColorPickerText {
  return { area: t('settings.picker.area'), hue: t('settings.picker.hue') };
}

function PaletteSwatch({ color, name, onEdit }: { color: string; name: string; onEdit: (el: HTMLElement) => void }) {
  // `name`, not `label`: an accessible name, not a caption the settings search
  // jumps to.
  const tip = useTooltip<HTMLButtonElement>(name);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <button
        type="button"
        aria-label={name}
        // The app's one square size, as on the reset badge.
        className="relative h-[var(--btn-h)] w-[var(--btn-h)] shrink-0 cursor-pointer overflow-hidden rounded-[var(--radius-pill)]"
        style={{ backgroundColor: color }}
        onClick={(e) => onEdit(e.currentTarget)}
        {...tipHoverProps}
      />
      {tip.node}
    </>
  );
}

/** ResetBadge puts a colour row back; both rows use it so they stay alike. */
function ResetBadge({ label, dim, onClick }: { label: string; dim?: boolean; onClick: () => void }) {
  const tip = useTooltip<HTMLButtonElement>(label);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <button
        type="button"
        aria-label={label}
        onClick={onClick}
        className={`inline-flex h-[var(--btn-h)] w-[var(--btn-h)] shrink-0 items-center justify-center rounded-[var(--radius-pill)] bg-stone-surface2 text-stone-textSub transition-colors hover:text-stone-text ${
          dim ? 'opacity-45' : ''
        }`}
        {...tipHoverProps}
      >
        <IconRefresh width={16} height={16} />
      </button>
      {tip.node}
    </>
  );
}

/** LineRow picks the colour of one line of the speed graphs, away from the default that follows the accent. */
function LineRow({
  label,
  hint,
  value,
  fallback,
  onChange,
}: {
  label: string;
  hint: string;
  /** The colour stored, '' for the default. */
  value: string | undefined;
  fallback: string;
  /** Stores a colour, or '' for the default. */
  onChange: (hex: string) => void;
}) {
  const { lang } = useT();
  return (
    <SettingRow label={label} hint={hint}>
      <ColorChoice
        label={label}
        value={value || undefined}
        defaultValue={fallback}
        text={componentText(lang).colorChoice}
        onChange={(next) => onChange(next ?? '')}
      />
    </SettingRow>
  );
}

/**
 * Which half of the page is drawn: the General tab or the Aussehen tab. One
 * component, because both halves share the draft, the accent memory, the
 * palette and the save error.
 */
type LookSection = 'general' | 'appearance';

export function Look({ section = 'general' }: { section?: LookSection } = {}) {
  const appearance = section === 'appearance';
  const general = section === 'general';
  const { t, lang } = useT();
  const words = componentText(lang);
  const { cfg, saved, patch, patchNow } = useDraft();
  const { toast } = useToast();

  // Language and theme are per-browser (lib/theme.ts, LanguagePicker.tsx) and
  // save themselves.
  const [theme, setThemeState] = useState(getTheme);
  useEffect(() => onThemeChange(setThemeState), []);
  // OLED is kept in this browser too, and rests while light shows.
  const [oled, setOled] = useState(storedOled);
  const [dark, setDark] = useState(darkShowing);
  useEffect(() => watchDarkShowing(setDark), []);

  // From the store, so each selector shows what its controls draw.
  const labelModes: Record<LabelAxis, LabelMode> = {
    buttons: useLabelMode('buttons'),
    sidebar: useLabelMode('sidebar'),
    tabs: useLabelMode('tabs'),
    bottombar: useLabelMode('bottombar'),
  };
  // The desktop app's window is never narrow enough for the phone layout
  // (desktop/main.go), so the bottom bar's row would set something it never
  // draws there.
  const labelAxes = isDesktop() ? LABEL_AXES.filter((a) => a !== 'bottombar') : LABEL_AXES;

  // Motion intensity is per-browser too, and so is the list's row height.
  const [motion, setMotion] = useState<Motion>(readCachedMotionIntensity);
  const rowHeight = useRowHeight();
  const listShade = useListShade();

  // The hidden fourth level (lib/appearance.ts's stormTap). Finding it is state
  // of this screen and never stored, so leaving with another level selected
  // hides it again; the chosen value is stored like any other. It starts found
  // while it is the level in force.
  const [stormFound, setStormFound] = useState(() => motion === 'storm');
  // Counting, not rendering; any tap off the top level resets it.
  const stormTaps = useRef({ taps: 0 });

  // The hidden fourth shape (lib/appearance.ts's leafTap), found and offered
  // by the storm's rule. The shape arrives with the settings rather than from
  // this browser, so an effect marks it found once it is the one in force.
  const [leafFound, setLeafFound] = useState(false);
  useEffect(() => {
    if (cfg.shape === 'leaf') setLeafFound(true);
  }, [cfg.shape]);
  const leafTaps = useRef({ taps: 0 });

  // The stone, the light's hidden level, is found and offered by the storm's
  // rule. Like the leaf it arrives with the settings.
  const [stoneFound, setStoneFound] = useState(false);
  useEffect(() => {
    if (cfg.light === 'stone') setStoneFound(true);
  }, [cfg.light]);
  const stoneTaps = useRef({ taps: 0 });

  // Disco, the colour engine's egg (lib/disco.ts's discoTap), found by
  // turning rainbow mode on five times in quick succession. The switch is
  // stored per browser; having found it is state of this screen, like the
  // storm, and it starts found while disco is on.
  const [disco, setDisco] = useState(readCachedDisco);
  const [discoFound, setDiscoFound] = useState(disco);
  const discoTaps = useRef({ taps: 0, last: 0 });

  // The saved palette when complete, else the built-in hues, so "reset" and
  // "never customised" look alike.
  const palette =
    cfg.rainbowPalette && cfg.rainbowPalette.length === RAINBOW.length ? cfg.rainbowPalette : RAINBOW;

  // Every pick is applied to the document root at once as a live preview;
  // Layout.tsx applies the saved look at boot. Disco comes after the rainbow,
  // since it starts from the rainbow state and walks the new palette on.
  useEffect(() => {
    const rainbow = rainbowFromSettings(cfg);
    applyShape(cfg.shape);
    applyAccent(cfg.accent);
    applySpeedLines(linesFromSettings(cfg), cfg.accent);
    applyRainbow(rainbow);
    applyDisco(disco);
    applyMotion(motion);
    applyLight(cfg.light);
    applyGlyphs(cfg.glyphs);
    applyLayout(cfg.layout);
    applyToneStrength(cfg.toneStrength);
    applyTone(cfg.tone);
    cacheAppearance(cfg.shape, cfg.accent, rainbow, undefined, cfg.light, cfg.glyphs, cfg.layout, cfg.tone, cfg.toneStrength);
  }, [
    cfg.shape,
    cfg.accent,
    cfg.light,
    cfg.glyphs,
    cfg.layout,
    cfg.tone,
    cfg.toneStrength,
    cfg.rainbow,
    cfg.rainbowReactive,
    cfg.rainbowRotate,
    cfg.rainbowSeed,
    // The palette is an array, so the effect depends on its contents.
    cfg.rainbowPalette?.join(),
    cfg.downloadLine,
    cfg.seedingLine,
    motion,
    disco,
  ]);

  // This page saves every change at once, debounced like Advanced's search, so
  // dragging a colour sends one PATCH. The first run is skipped, since it only
  // sees the value loaded from the server.
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    // A value another tab saved arrives in both the draft and `saved`; sending
    // it back would only echo it, and could land after a newer one.
    if (LOOK_KEYS.every((k) => same(cfg[k], saved[k]))) return;
    const id = setTimeout(() => {
      patchNow({
        shape: cfg.shape,
        accent: cfg.accent,
        light: cfg.light,
        glyphs: cfg.glyphs,
        layout: cfg.layout,
        tone: cfg.tone,
        toneStrength: cfg.toneStrength,
        rainbow: cfg.rainbow,
        rainbowReactive: cfg.rainbowReactive,
        rainbowRotate: cfg.rainbowRotate,
        rainbowSeed: cfg.rainbowSeed,
        rainbowPalette: cfg.rainbowPalette,
        downloadLine: cfg.downloadLine,
        seedingLine: cfg.seedingLine,
      })
        .then(() => toast(t('settings.saved'), 'ok'))
        // Only a toast: the debounced save has no button to shake.
        .catch((e) =>
          toast(t('settings.look.saveFailed', { error: String(e).replace(/^(Error|ApiError):\s*/, '') }), 'fail'),
        );
    }, 400);
    return () => clearTimeout(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    cfg.shape,
    cfg.accent,
    cfg.light,
    cfg.glyphs,
    cfg.layout,
    cfg.tone,
    cfg.toneStrength,
    cfg.rainbow,
    cfg.rainbowReactive,
    cfg.rainbowRotate,
    cfg.rainbowSeed,
    cfg.rainbowPalette?.join(),
    cfg.downloadLine,
    cfg.seedingLine,
  ]);

  // The device's colour, and whether this browser wears it instead of the
  // instance's accent (lib/appearance.ts). The wand shows only with a source.
  const system = useSyncExternalStore(subscribeSystemAccent, systemAccent);
  const wearsSystem = useSyncExternalStore(subscribeSystemAccent, followsSystemAccent) && system !== undefined;

  // The wand is chosen in this browser alone, so the instance's accent, which
  // every other client wears, stays as it is.
  const chooseAccent = (next: string) => {
    setFollowsSystemAccent(next === SYSTEM_ACCENT);
    if (next !== SYSTEM_ACCENT) patch({ accent: next });
  };

  const lineDefaults = lineColours({}, cfg.accent);

  return (
    <div className="flex flex-col gap-10">
      {/* What decides how the app looks to the person using it, one row each
          with its selector at the row's end. The language comes first. */}
      {appearance && (
      <Card hue={0} data-new="display-card" className="flex flex-col gap-4">
        <SectionTitle>{t('settings.look.displayTitle')}</SectionTitle>
        <SettingRow label={t('lang.label')}>
          <LanguageField />
        </SettingRow>
        <div data-new="region">
          <SettingRow label={t('settings.region')} hint={t('settings.regionHint')}>
            <RegionField />
          </SettingRow>
        </div>
        {/* One group, so theme, shape and motion share one dot for what
            changed in them. */}
        <div data-new="look-glyphs" className="flex flex-col gap-4">
          <SettingRow label={t('settings.theme')} hint={t('settings.themeHint', { system: t('theme.system') })}>
            <Tabs
              label={t('settings.theme')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={theme}
              onSelect={(id) => setTheme(id as Theme)}
              items={[
                { id: 'dark', label: t('theme.dark'), icon: <IconMoon width={16} height={16} /> },
                { id: 'light', label: t('theme.light'), icon: <IconSun width={16} height={16} /> },
                { id: 'system', label: t('theme.system'), icon: <IconThemeSystem width={16} height={16} /> },
              ]}
            />
          </SettingRow>
          {/* A switch under the theme rather than a fourth theme, so somebody
              who follows the device gets black at night without touching it
              again (GlimStone's rule 43). */}
          <div data-new="oled">
            <ToggleRow
              label={t('settings.oled')}
              hint={t('settings.oledHint')}
              checked={oled}
              resting={!dark}
              refused={
                theme === 'light'
                  ? t('settings.oledLight', { dark: t('theme.dark'), system: t('theme.system'), light: t('theme.light') })
                  : undefined
              }
              onChange={(v) => {
                setOled(v);
                applyOled(v);
              }}
            />
          </div>
          {/* The leaf joins the shapes only while it has just been found or is
              in force. */}
          <SettingRow label={t('settings.shape')} hint={t('settings.shapeHint')}>
            <Tabs
              label={t('settings.shape')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={cfg.shape}
              onSelect={(id) => {
                // Taps on a chosen square count toward the hidden shape.
                const found = leafTap(leafTaps.current, id, cfg.shape);
                if (found) setLeafFound(true);
                patch({ shape: found ?? (id as Shape) });
              }}
              items={(leafFound || cfg.shape === 'leaf' ? SHAPES_STORED : SHAPES).map((s) => {
                const Glyph = SHAPE_GLYPHS[s];
                return { id: s, label: t(SHAPE_LABELS[s]), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
          {/* Motion intensity (index.css, lib/appearance.ts). The hidden fourth
              level joins the list only while it has just been found or is in
              force. */}
          <SettingRow label={t('settings.motion.title')} hint={t('settings.motion.hint')}>
            <Tabs
              label={t('settings.motion.title')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={motion}
              onSelect={(id) => {
                // A tap on the active segment, which a picker would otherwise
                // swallow, counts toward the hidden level.
                const found = stormTap(stormTaps.current, id, motion);
                const next = found ?? (id as Motion);
                if (found) setStormFound(true);
                setMotion(next);
                applyMotion(next);
                cacheMotionIntensity(next);
              }}
              items={(stormFound || motion === 'storm' ? [...MOTION_LEVELS, 'storm' as Motion] : MOTION_LEVELS).map((m) => {
                const Glyph = MOTION_GLYPHS[m];
                return { id: m, label: t(`settings.motion.${m}` as never), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
        </div>
        <div className="flex flex-col gap-4">
          <SettingRow label={t('settings.light.title')} hint={t('settings.light.hint')}>
            <Tabs
              label={t('settings.light.title')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={cfg.light}
              onSelect={(id) => {
                const found = stoneTap(stoneTaps.current, id, cfg.light);
                if (found) setStoneFound(true);
                patch({ light: found ?? (id as Light) });
              }}
              items={(stoneFound || cfg.light === 'stone' ? [...LIGHT_LEVELS, 'stone' as Light] : LIGHT_LEVELS).map((l) => {
                const Glyph = LIGHT_GLYPHS[l];
                return { id: l, label: t(`settings.light.${l}` as TranslationKey), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
          <SettingRow label={t('settings.glyphs.title')} hint={t('settings.glyphs.hint')}>
            <Tabs
              label={t('settings.glyphs.title')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={cfg.glyphs}
              onSelect={(id) => patch({ glyphs: id as GlyphStyle })}
              items={GLYPH_STYLES.map((g) => {
                const Glyph = GLYPH_STYLE_GLYPHS[g];
                return { id: g, label: t(`settings.glyphs.${g}` as TranslationKey), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
          <SettingRow label={t('settings.layout.title')} hint={t('settings.layout.hint')}>
            <Tabs
              label={t('settings.layout.title')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={cfg.layout}
              onSelect={(id) => patch({ layout: id as Layout })}
              items={LAYOUTS.map((g) => {
                const Glyph = LAYOUT_GLYPHS[g];
                return { id: g, label: t(`settings.layout.${g}` as TranslationKey), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
        </div>
        <TileOrderRow />
        {/* How tall a row of the download and collector lists is, per browser
            like the motion level (lib/rowHeight.ts). */}
        <SettingRow label={t('settings.rowHeight.title')} hint={t('settings.rowHeight.hint')}>
          <Tabs
            label={t('settings.rowHeight.title')}
            variant="well"
            size="sm"
            inline
            hug
            labelled
            active={rowHeight}
            onSelect={(id) => setRowHeight(id as RowHeight)}
            items={ROW_HEIGHTS.map((h) => {
              const Glyph = ROW_GLYPHS[h];
              return { id: h, label: t(`settings.rowHeight.${h}` as TranslationKey), icon: <Glyph width={16} height={16} /> };
            })}
          />
        </SettingRow>
        <div data-new="list-shade">
          <SettingRow label={t('settings.listShade.title')} hint={t('settings.listShade.hint')}>
            <Tabs
              label={t('settings.listShade.title')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={listShade}
              onSelect={(id) => setListShade(id as ListShade)}
              items={LIST_SHADES.map((s) => {
                const Glyph = SHADE_GLYPHS[s];
                return { id: s, label: t(`settings.listShade.${s}` as TranslationKey), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
        </div>
      </Card>
      )}

      {/* How much of each kind of control is drawn, one selector per kind. It
          writes through the store as well as the draft, since the sidebar
          renders outside this page's provider (lib/labelModes.ts). The sidebar
          draws as the rail or as the bar, never both, so each of those two
          rows does nothing at the other width and says so. */}
      {appearance && (
      <Card hue={1} data-new="button-labels" className="flex flex-col gap-4">
        <SectionTitle hint={t('settings.labelsHint')}>
          {t('settings.labels')}
        </SectionTitle>
        {labelAxes.map((axis) => (
          <SettingRow
            key={axis}
            label={t(LABEL_AXIS_NAMES[axis])}
            hint={
              axis === 'sidebar'
                ? t('settings.axisSidebarHint')
                : axis === 'bottombar'
                  ? t('settings.axisBottombarHint')
                  : undefined
            }
          >
            <Tabs
              label={t(LABEL_AXIS_NAMES[axis])}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={labelModes[axis]}
              onSelect={(id) => {
                const next = asLabelMode(id);
                setLabelMode(axis, next);
                patch({ [LABEL_SETTING[axis]]: next });
              }}
              items={LABEL_MODES.map((m) => {
                const Glyph = LABEL_MODE_GLYPHS[m];
                return { id: m, label: t(LABEL_MODE_NAMES[m]), icon: <Glyph width={16} height={16} /> };
              })}
            />
          </SettingRow>
        ))}
      </Card>
      )}

      {/* Which pages stand in the sidebar besides Settings, where they are
          set up either way. The sidebar follows at once instead of after the
          autosave. */}
      {appearance && (
        <Card hue={2} data-new="sidebar-card" className="flex flex-col gap-4">
          <SectionTitle>{t('settings.sidebar.title')}</SectionTitle>
          <ToggleRow
            hue={0}
            label={t('settings.sidebar.overview')}
            hint={t('settings.sidebar.overviewHint')}
            checked={!cfg.hideOverviewFromSidebar}
            onChange={(v) => {
              patch({ hideOverviewFromSidebar: !v });
              setHidden('overview', !v);
            }}
          />
          <ToggleRow
            hue={1}
            label={t('settings.sidebar.accounts')}
            hint={t('settings.sidebar.accountsHint')}
            checked={!cfg.hideAccountsFromSidebar}
            onChange={(v) => {
              patch({ hideAccountsFromSidebar: !v });
              setHidden('accounts', !v);
            }}
          />
          <ToggleRow
            hue={2}
            label={t('settings.sidebar.instances')}
            hint={t('settings.sidebar.instancesHint')}
            checked={!cfg.hideInstancesFromSidebar}
            onChange={(v) => {
              patch({ hideInstancesFromSidebar: !v });
              setHidden('instances', !v);
            }}
          />
        </Card>
      )}

      {appearance && (
      <Card hue={3} className="flex flex-col gap-4">
        <SectionTitle>{t('settings.colours')}</SectionTitle>

        {/* While rainbow mode is on the accent still paints controls outside
            any palette position, so the row stays and its (i) says who is in
            charge. */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="flex shrink-0 items-center gap-1.5 text-sm text-stone-text">
            {t('settings.accent')}
            <InfoBubble
              tip={
                cfg.rainbow
                  ? `${t('settings.accentHint')} ${t('settings.accentRainbowOwns')}`
                  : t('settings.accentHint')
              }
            />
          </span>
          <div data-new="system-accent">
            <AccentChoice
              label={t('settings.accent')}
              text={words.accentChoice}
              value={wearsSystem ? SYSTEM_ACCENT : cfg.accent || undefined}
              onChange={chooseAccent}
            />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="flex shrink-0 items-center gap-1.5 text-sm text-stone-text">
            {t('settings.tone')}
            <InfoBubble tip={t('settings.toneHint')} />
          </span>
          <ToneChoice
            label={t('settings.tone')}
            text={words.toneChoice}
            value={cfg.tone || undefined}
            onChange={(next) => patch({ tone: next ?? '' })}
          />
        </div>
        <SettingRow label={t('settings.toneStrength')}>
          <Tabs
            label={t('settings.toneStrength')}
            variant="well"
            size="sm"
            inline
            hug
            labelled
            active={cfg.toneStrength}
            onSelect={(id) => patch({ toneStrength: id as ToneStrength })}
            items={TONE_STRENGTHS.map((level) => {
              const Glyph = TONE_STRENGTH_GLYPHS[level];
              return { id: level, label: t(TONE_STRENGTH_NAMES[level]), icon: <Glyph width={16} height={16} /> };
            })}
          />
        </SettingRow>

        <div className="flex flex-col gap-3">
          {/* The master switch and its two sub-switches form their own hue
              sequence. */}
          <div className="glim-hue flex items-start justify-between gap-4" style={hueVars(0) as CSSProperties}>
            <span className="flex items-center gap-1.5 text-sm text-stone-text">
              {t('settings.rainbow')}
              <InfoBubble tip={t('settings.rainbowHint')} />
            </span>
            <Toggle
              hideLabel
              label={t('settings.rainbowOn')}
              checked={cfg.rainbow}
              onChange={(v) => {
                patch({ rainbow: v });
                // The fifth quick turn-on unlocks disco and starts it, since
                // the gesture ends with the rainbow on and the walk visible.
                if (discoTap(discoTaps.current, v, { now: Date.now() })) {
                  setDiscoFound(true);
                  setDisco(true);
                  cacheDisco(true);
                }
              }}
            />
          </div>

          {/* Absent while rainbow mode is off, since the palette does nothing
              then. */}
          {cfg.rainbow && (
          <div className="flex flex-col gap-3">
            <div className="glim-hue flex items-start justify-between gap-4" style={hueVars(1) as CSSProperties}>
              <span className="flex items-center gap-1.5 text-sm text-stone-text">
                {t('settings.rainbowReactive')}
                <InfoBubble tip={t('settings.rainbowReactiveHint')} />
              </span>
              <Toggle
                hideLabel
                label={t('settings.rainbowReactive')}
                checked={cfg.rainbowReactive}
                onChange={(v) => patch({ rainbowReactive: v })}
              />
            </div>
            <div className="glim-hue flex items-start justify-between gap-4" style={hueVars(2) as CSSProperties}>
              <span className="flex items-center gap-1.5 text-sm text-stone-text">
                {t('settings.rainbowRotate')}
                <InfoBubble tip={t('settings.rainbowRotateHint')} />
              </span>
              <Toggle
                hideLabel
                label={t('settings.rainbowRotate')}
                checked={cfg.rainbowRotate}
                onChange={(v) =>
                  // A fresh offset, so switching rotation on changes something.
                  patch({
                    rainbowRotate: v,
                    rainbowSeed: v ? 1 + Math.floor(Math.random() * (RAINBOW.length - 1)) : 0,
                  })
                }
              />
            </div>
            {/* Offered while it is on or has just been found, and gone once
                this screen closes with it off. */}
            {(discoFound || disco) && (
              <div className="glim-hue flex items-start justify-between gap-4" style={hueVars(3) as CSSProperties}>
                <span className="flex items-center gap-1.5 text-sm text-stone-text">
                  {t('settings.rainbowDisco')}
                  <InfoBubble tip={t('settings.rainbowDiscoGlideHint')} />
                </span>
                <Toggle
                  hideLabel
                  label={t('settings.rainbowDisco')}
                  checked={disco}
                  onChange={(v) => {
                    setDisco(v);
                    cacheDisco(v);
                  }}
                />
              </div>
            )}

            {/* Label on the left, eight squares and a reset on the right, like
                the accent row. */}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <span className="flex shrink-0 items-center gap-1.5 text-sm text-stone-text">
                {t('settings.rainbowPaletteLabel')}
                <InfoBubble tip={t('settings.rainbowPaletteHint')} />
              </span>
              <div className="flex flex-wrap items-center gap-2">
                {palette.map((hex, i) => (
                  // A button with its own accessible name, opening the app's picker.
                  <PaletteSwatch
                    key={i}
                    color={hex}
                    name={`${t('settings.rainbowPalette')} ${i + 1}`}
                    onEdit={(el) =>
                      openColorPickerPopover(
                        el,
                        hex,
                        (next) => {
                          const list = palette.slice();
                          list[i] = next;
                          patch({ rainbowPalette: list });
                        },
                        pickerText(t),
                      )
                    }
                  />
                ))}
                <ResetBadge label={t('settings.accentReset')} onClick={() => patch({ rainbowPalette: null })} />
              </div>
            </div>
          </div>
          )}
        </div>

        {/* The speed graphs' two lines, under a heading of their own: they
            colour one picture, not the app. */}
        <section data-new="line-section" className="flex flex-col gap-3 pt-2">
          <SubHead label={t('settings.lines.title')} />
          <LineRow
            label={t('settings.lines.download')}
            hint={t('settings.lines.downloadHint')}
            value={cfg.downloadLine}
            fallback={lineDefaults.download}
            onChange={(hex) => patch({ downloadLine: hex })}
          />
          <LineRow
            label={t('settings.lines.seeding')}
            hint={t('settings.lines.seedingHint')}
            value={cfg.seedingLine}
            fallback={lineDefaults.seeding}
            onChange={(hex) => patch({ seedingLine: hex })}
          />
        </section>
      </Card>
      )}

      {/* A browser tab has no window or tray icon of its own to set. */}
      {appearance && (isDesktop() ? <WindowCard hue={4} /> : <BrowserWindowCard hue={4} />)}

      {general && <NotificationsCard hue={0} />}

      {general && <MutedDialogsCard hue={1} />}
      {general && <SystemCards hue={2} />}
      {general && <JDImportCard hue={5} />}
    </div>
  );
}

/**
 * MutedDialogsCard brings back dialogs silenced with "do not show this again",
 * one switch each. It is absent while nothing is silenced.
 */
function MutedDialogsCard({ hue }: { hue: number }) {
  const { t, lang } = useT();
  const dialogs = useDialogMute();
  const hiddenNotices = useSyncExternalStore(subscribeNotices, dismissedNoticeCount);
  if (dialogs.muted.length === 0 && hiddenNotices === 0) return null;

  return (
    <Card hue={hue} data-new="silenced-list" className="flex flex-col gap-3">
      <SectionTitle hint={t('settings.dialogs.hint')}>{t('settings.dialogs.title')}</SectionTitle>
      {MUTABLE_DIALOGS.filter((d) => dialogs.isMuted(d.id)).map((d) => (
        <ToggleRow
          key={d.id}
          hue={0}
          label={t(d.label)}
          checked={false}
          onChange={() => dialogs.setMuted(d.id, false)}
        />
      ))}
      {hiddenNotices > 0 && (
        <div>
          <Button kind="secondary" icon={<IconEye width={16} height={16} />} onClick={restoreNotices}>
            {componentText(lang).notice.restore}
          </Button>
        </div>
      )}
    </Card>
  );
}

/**
 * LanguageField picks the app's language, kept in this browser like the
 * region below it, and drawn as the same select so the two rows match.
 */
function LanguageField() {
  const { t, lang, setLang, languages } = useT();
  // The flag sheet is loaded lazily, as the sidebar's language menu does.
  useEffect(() => {
    void import('../../flags.css');
  }, []);
  const options = useMemo(
    () =>
      languages.map((l) => ({
        value: l.code,
        label: l.label,
        glyph: <span className={`fi fi-${l.flag} glim-flag h-[1em] w-[calc(4em/3)]`} aria-hidden />,
      })),
    [languages],
  );
  return <Select value={lang} onChange={setLang} options={options} label={t('lang.label')} hideLabel width="hug" />;
}

/**
 * RegionField picks the country dates, times and numbers follow. It builds
 * GlimStone's region list itself, since RegionPicker takes no width and both
 * selects here are as wide as the value they show.
 */
function RegionField() {
  const { t, lang, region, setRegion } = useT();
  useEffect(() => {
    void import('@glimstone/core/flags.css');
  }, []);
  const auto = componentText(lang).region.auto;
  const options = useMemo(
    () =>
      regionOptions(lang, auto).map(({ flag, ...option }) => {
        if (!flag) return option;
        const glyph = regionFlag(flag);
        return {
          ...option,
          glyph: (
            <span className="glim-flag" data-flag={glyph.flag} aria-hidden>
              {glyph.text}
            </span>
          ),
        };
      }),
    [lang, auto],
  );
  return (
    <Select
      data-glim="RegionPicker"
      value={region}
      onChange={setRegion}
      options={options}
      label={t('settings.region')}
      hideLabel
      width="hug"
    />
  );
}

/**
 * SystemCards holds the card to quit and restart, the transfer card and the
 * automatic backups, on `hue` and the two after it. Lifecycle does the
 * deployment fetch alone, so a slow /api/deployment hides no card; it and the
 * transfer card share `shuttingDown`, since a restore can restart the server.
 */
function SystemCards({ hue }: { hue: number }) {
  const [shuttingDown, setShuttingDown] = useState(false);
  return (
    <>
      <Card hue={hue} className="flex flex-col gap-4">
        <Lifecycle shuttingDown={shuttingDown} onShutdown={() => setShuttingDown(true)} />
      </Card>
      <SettingsTransfer hue={hue + 1} onShutdown={() => setShuttingDown(true)} />
      <AutoBackupsCard hue={hue + 2} />
    </>
  );
}

/**
 * Lifecycle is the inside of the card to quit and restart. It loads on its
 * own, so a failed deployment fetch drops only this card's buttons.
 */
function Lifecycle({ shuttingDown, onShutdown }: { shuttingDown: boolean; onShutdown: () => void }) {
  const { t } = useT();
  const { toast } = useToast();
  const { data, failed, loading, reload } = useResource<DeploymentInfo>(fetchDeploymentInfo);

  const [confirmAction, setConfirmAction] = useState<'quit' | 'restart' | null>(null);
  const [acting, setActing] = useState(false);

  // The failure counter of the confirm button, so a repeated refusal shakes it again.
  const [actShake, setActShake] = useState(0);

  async function confirmLifecycle() {
    if (!confirmAction) return;
    setActing(true);
    try {
      const res = confirmAction === 'quit' ? await requestQuit() : await requestRestart();
      onShutdown();
      setConfirmAction(null);
      void res;
    } catch (e) {
      // The window stays open so the pressed button can shake.
      toast(t('settings.system.actionFailed', { error: String(e).replace(/^Error:\s*/, '') }), 'fail');
      setActShake((n) => n + 1);
    } finally {
      setActing(false);
    }
  }

  // The heading alone while loading; its hint depends on the answer.
  if (loading) return <SectionTitle>{t('settings.system.lifecycleTitle')}</SectionTitle>;
  if (failed || !data) {
    return (
      <>
        <SectionTitle>{t('settings.system.lifecycleTitle')}</SectionTitle>
        <ErrorCard nested message={t('settings.system.loadFailed')} retry={reload} retryLabel={t('common.retry')} />
      </>
    );
  }

  if (shuttingDown) {
    return (
      <>
        <SectionTitle>{t('settings.system.shuttingDownTitle')}</SectionTitle>
        <p className="text-sm text-stone-text">{t('settings.system.shuttingDown')}</p>
      </>
    );
  }

  return (
    <>
      {/* The note comes from translated keys by deployment, since the server
          sends it in English; an unavailable reason wins. */}
      <SectionTitle
        hint={
          !data.canQuit || !data.canRestart
            ? t('settings.system.unavailable')
            : t(data.deployment === 'desktop' ? 'settings.system.lifecycleNoteDesktop' : 'settings.system.lifecycleNoteContainer')
        }
      >
        {t('settings.system.lifecycleTitle')}
      </SectionTitle>
      <div className="flex flex-wrap items-center gap-3">
        <Button
          kind="secondary"
          icon={<IconSignOut width={16} height={16} />}
          disabled={!data.canQuit || acting}
          onClick={() => setConfirmAction('quit')}
        >
          {t('settings.system.quit')}
        </Button>
        <Button
          kind="secondary"
          icon={<IconRetry width={16} height={16} />}
          disabled={!data.canRestart || acting}
          onClick={() => setConfirmAction('restart')}
        >
          {t('settings.system.restart')}
        </Button>
      </div>

      {confirmAction && (
        <Modal
          title={t(confirmAction === 'quit' ? 'settings.system.quitConfirmTitle' : 'settings.system.restartConfirmTitle')}
          onClose={() => (acting ? undefined : setConfirmAction(null))}
          footer={
            <>
              <span className="flex-1" />
              <Button
                kind="secondary"
                labelled
                icon={<IconClose />}
                title={t('settings.system.confirmCancel')}
                onClick={() => setConfirmAction(null)}
                disabled={acting}
              />
              <Button
                icon={<IconConfirm />}
                shake={actShake}
                kind="secondary"
                onClick={() => void confirmLifecycle()}
                disabled={acting}
              >
                {acting ? t('settings.system.acting') : t('settings.system.confirmProceed')}
              </Button>
            </>
          }
        >
          <p className="text-sm text-stone-text">{t('settings.system.quitConfirmBody', { note: data.note })}</p>
        </Modal>
      )}
    </>
  );
}

/**
 * live returns the accent in force, lower-cased, with an empty setting meaning
 * the built-in one. It is the fallback when no stored slot choice applies.
 */
function live(accent: string | undefined): string {
  return (accent || DEFAULT_ACCENT).toLowerCase();
}

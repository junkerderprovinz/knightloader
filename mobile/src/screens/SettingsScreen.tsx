import { useCallback, useEffect, useRef, useState } from 'react';
import { Animated, Linking, Platform, StyleSheet, View } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import Constants from 'expo-constants';
import * as Clipboard from 'expo-clipboard';
import { useT, type TranslationKey } from '../i18n/I18nContext';
import { languageOf } from '../i18n/catalogue';
import { getLanguageOverride } from '../storage/languagePreference';
import { listConnections, removeAllConnections } from '../storage/connections';
import type { ServerConnection } from '../api/types';
import { chosenDeviceName, modelName, setDeviceName } from '../api/deviceName';
import { ownFingerprint } from '../storage/relayIdentity';
import { useAppearance } from '../theme/AppearanceContext';
import { useConfirm, useMotion, useShake } from '../theme/MotionContext';
import { MOTION_LEVELS, stormTap, type Motion } from '../theme/motion';
import {
  ACCENTS,
  GLYPH_STYLES,
  LAYOUTS,
  LIGHT_LEVELS,
  LIGHT_STORED,
  SHAPES,
  SHAPES_STORED,
  accentSlot,
  discoTap,
  leafTap,
  stoneTap,
  type Light,
  type Shape,
} from '../theme/appearance';
import { TYPE } from '../theme/tokens';
import { GLIMSTONE_REPO, GLIMSTONE_VERSION } from '../theme/version';
import { installSource } from '../installStore';
import {
  CardButton,
  GlimButton,
  GlimRow,
  GlimToggle,
  NotchCard,
  ReadmeButton,
  Swatch,
  SwatchReset,
  UnavailableNotice,
  WellSelector,
} from '../components/glim';
import IconBadge, {
  AccentSystem,
  AppleMark,
  Back,
  BitcoinLetter,
  BraveMark,
  ChromeMark,
  CoffeeArt,
  Copy,
  CornerLeaf,
  CornerRound,
  CornerSoft,
  CornerSquare,
  Discord,
  DockerMark,
  EdgeMark,
  FirefoxMark,
  Github,
  LinuxMark,
  Moon,
  MotionOff,
  MotionStorm,
  MotionSubtle,
  MotionWild,
  OperaMark,
  ParleyPortMark,
  PayPal,
  Sun,
  ThemeSystem,
  Trash,
  UnraidMark,
  VivaldiMark,
  WhatsNew,
  WindowsMark,
  ZipMark,
} from '../components/IconBadge';
import { InfoTip } from '../components/InfoTip';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { CryptoDonate } from '../components/CryptoDonate';
import ColorPicker from '../components/ColorPicker';
import { Text, TextInput } from '../components/Text';
import { MovingScroll } from '../components/Moving';
import { NotificationsCard } from '../components/NotificationsCard';
import { SubscriptionsCard } from '../components/SubscriptionsCard';

const GITHUB_URL = 'https://github.com/junkerderprovinz/knightloader';
const REPO_URL = GITHUB_URL;
const DISCORD_URL = 'https://discord.gg/2CTZyKaFb6';
// PayPal's hosted donation button, the address the web UI's About card and the
// README's donate row use.
const PAYPAL_URL = 'https://www.paypal.com/donate/?hosted_button_id=76FVV52TKXTUS';
const COFFEE_URL = 'https://buymeacoffee.com/junkerderprovinz';
const PRIVACY_URL = `${REPO_URL}/blob/main/mobile/PRIVACY.md`;

// The README's download links (scripts/download_buttons.py). A file under
// /releases/latest/download/ is always the newest release's. Brave, Opera and
// Vivaldi install the extension from its Chrome Web Store listing.
const RELEASE = `${REPO_URL}/releases/latest/download/knightloader-`;
const APP_URLS = {
  windows: `${RELEASE}windows-amd64-installer.exe`,
  windowsArm: `${RELEASE}windows-arm64-installer.exe`,
  macos: `${RELEASE}macos-universal.zip`,
  linux: `${RELEASE}linux-amd64.zip`,
  linuxArm: `${RELEASE}linux-arm64.zip`,
  chromeWebStore: 'https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf',
  edgeAddons: 'https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl',
  firefoxAddons: 'https://addons.mozilla.org/addon/knightloader/',
};

/** The source of this app's version where it is a release, the newest
 *  otherwise, as the web's server card offers it. */
function sourceZip(version: string): string {
  return /^\d+\.\d+\.\d+$/.test(version)
    ? `${REPO_URL}/archive/refs/tags/v${version}.zip`
    : `${REPO_URL}/archive/refs/heads/main.zip`;
}

// The web RelayCard's RELAY_RUN_COMMAND, which starts ParleyPort for a reverse
// proxy in front.
const RELAY_RUN_COMMAND =
  'docker run -d --name parleyport -p 8760:8760 --restart unless-stopped junkerderprovinz/parleyport:latest';

/** The web's server card's docker run on one line, in the phone's time zone. */
function dockerRun(): string {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return (
    'docker run -d --name knightloader --restart unless-stopped -p 8749:8749 ' +
    '-v /path/to/appdata:/data -v /path/to/downloads:/data/downloads -v /path/to/watch:/watch ' +
    `-e TZ=${zone} ghcr.io/junkerderprovinz/knightloader:latest`
  );
}

/** The shape picker's words. Soft's key says what the shape is rather than
 *  repeating the English word, so a translation starts from the meaning. */
const SHAPE_LABELS: Record<Shape, TranslationKey> = {
  round: 'settings.corners.round',
  soft: 'settings.corners.slightlyRounded',
  square: 'settings.corners.square',
  leaf: 'settings.corners.leaf',
};

const LIGHT_LABELS: Record<Light, TranslationKey> = {
  off: 'settings.light.off',
  edge: 'settings.light.edge',
  glow: 'settings.light.glow',
  stone: 'settings.light.stone',
};

const SHAPE_GLYPHS: Record<Shape, typeof CornerRound> = {
  round: CornerRound,
  soft: CornerSoft,
  square: CornerSquare,
  leaf: CornerLeaf,
};

const MOTION_GLYPHS: Record<Motion, typeof MotionOff> = {
  off: MotionOff,
  subtle: MotionSubtle,
  wild: MotionWild,
  storm: MotionStorm,
};

/**
 * The settings, drawn in the same language as the product they configure:
 * notch-titled cards instead of grey captions, well selectors instead of
 * bordered chips, a real switch for following the instance, and no drawn border
 * anywhere on the page.
 */
/**
 * VersionNumber is a number as GlimStone's numberLink has it: plain text that
 * opens the newest release of its project. A build that is no release says so
 * and opens nothing.
 */
function VersionNumber({ version, repo, ink }: { version: string; repo: string; ink: string }) {
  const { t } = useT();
  if (!/^\d+(\.\d+)+$/.test(version)) {
    return <Text style={[styles.versionNumber, { color: ink }]}>{t('versionCard.unreleased', { version })}</Text>;
  }
  return (
    <Text
      accessibilityRole="link"
      style={[styles.versionNumber, { color: ink }]}
      onPress={() => Linking.openURL(`${repo}/releases/latest`)}
    >
      {version}
    </Text>
  );
}

export default function SettingsScreen({
  onBack,
  onOpenLanguagePicker,
  onRemovedAllConnections,
  onRefreshAppearance,
  onSetPalette,
  onOpenSubscriptions,
}: {
  onBack: () => void;
  onOpenLanguagePicker: () => void;
  onOpenSubscriptions: (conn: ServerConnection) => void;
  onRemovedAllConnections: () => void;
  onRefreshAppearance?: () => void;
  /** Write the rainbow palette back to the connected instance. Absent when
   *  there is no connection to write to, and that absence removes the row
   *  rather than dimming it: a control with nothing behind it is furniture
   *  (GlimStone 1.16.0), and a capability the environment withholds owes the
   *  reader a sentence in its place (1.15.0). */
  onSetPalette?: (palette: string[] | null) => Promise<void>;
}) {
  const { t, lang } = useT();
  const appVersion = Constants.expoConfig?.version ?? '';
  const {
    c,
    accent,
    accentInk,
    corners,
    shape,
    dark,
    rainbow,
    overridden,
    setAccent,
    accentCustoms,
    accentSlotChosen,
    chooseAccentSlot,
    setAccentCustom,
    clearAccentCustoms,
    systemAccent,
    wearsSystemAccent,
    chooseSystemAccent,
    setShape,
    setTheme,
    setRainbow,
    disco,
    setDisco,
    oled,
    setOled,
    light,
    setLight,
    glyphs,
    setGlyphs,
    layout,
    setLayout,
    followInstance,
    snapshotAsLocal,
  } = useAppearance();

  /** The hidden stone light, found and offered by the leaf's rule. */
  const [stoneFound, setStoneFound] = useState(false);
  useEffect(() => {
    if (light === 'stone') setStoneFound(true);
  }, [light]);
  const stoneTaps = useRef({ taps: 0 });
  const { chosen: motion, reduced: motionReduced, setMotion } = useMotion();
  // The system is in charge of every level but the storm, which a request
  // outranks (GlimStone 2.1.0), so the note saying so goes with it.
  const systemInCharge = motionReduced && motion !== 'storm';
  const [override, setOverride] = useState<string | null>(null);
  // The theme is left out: it is the phone's own, and choosing one takes nothing
  // over from the instance.
  const anyOverride = overridden.accent || overridden.shape || overridden.rainbow;
  const following = !anyOverride;
  const [nameDraft, setNameDraft] = useState(chosenDeviceName);
  const nameRef = useRef(nameDraft);
  nameRef.current = nameDraft;
  // The name is kept when the screen goes as well as when the field lets go.
  // Android's back key first closes the keyboard without taking the focus from
  // the field, so a second press leaves the screen with the field still
  // focused, and neither its blur nor its end of editing ever fires.
  useFocusEffect(
    useCallback(() => () => void setDeviceName(nameRef.current), [])
  );
  // The owner compares it with the key an instance shows beside this phone
  // while it waits for approval there.
  const [keyPrint, setKeyPrint] = useState<string | null>(null);
  useEffect(() => {
    void ownFingerprint().then(setKeyPrint);
  }, []);

  /**
   * The hidden fourth motion level (GlimStone 1.17.0; theme/motion.ts's
   * stormTap carries the rule).
   *
   * `stormFound` is a fact about this screen, so it is state and never storage:
   * leave the settings with something else selected and the segment is gone
   * until somebody makes the gesture again. The chosen value goes to
   * AsyncStorage like every other one, so a storm survives the app being closed
   * without putting a fourth entry in anybody's picker.
   *
   * It turns true whenever the level is in force, which measures "found"
   * rather than reading it. Opening the settings on a stored storm and then
   * picking the quiet level would otherwise make the segment vanish under the
   * finger mid-screen, and the rule asks for it to go once somebody has chosen
   * something else and left.
   *
   * An effect rather than a lazy useState initialiser, because the stored level
   * is read out of AsyncStorage asynchronously and at first render this value
   * is still the default.
   */
  const [stormFound, setStormFound] = useState(false);
  useEffect(() => {
    if (motion === 'storm') setStormFound(true);
  }, [motion]);
  // A ref rather than state: five taps are counting, not rendering, and any tap
  // that is not on the top level resets the count.
  const stormTaps = useRef({ taps: 0 });

  /**
   * Disco, the colour engine's hidden switch (theme/appearance.ts's discoTap
   * carries the gesture): five turn-ons of the rainbow, each within three
   * seconds of the last. Found is this screen's state for the storm's reason,
   * and in force counts as found, so the switch never hides the value it is
   * showing.
   */
  const [discoFound, setDiscoFound] = useState(false);
  useEffect(() => {
    if (disco) setDiscoFound(true);
  }, [disco]);
  const discoTaps = useRef({ taps: 0, last: 0 });

  /** The hidden fourth shape (theme/appearance.ts's leafTap), found and offered
   *  by the storm's rule, and marked found by an effect for the storm's reason. */
  const [leafFound, setLeafFound] = useState(false);
  useEffect(() => {
    if (shape === 'leaf') setLeafFound(true);
  }, [shape]);
  const leafTaps = useRef({ taps: 0 });

  /**
   * What the picker offers: MOTION_LEVELS, the list without the hidden level.
   * `storm` joins it while it has just been found or while it is the value in
   * force, because a picker that hid the value it is showing would lie about
   * the interface.
   */
  const motionOptions = (stormFound || motion === 'storm' ? [...MOTION_LEVELS, 'storm' as Motion] : MOTION_LEVELS).map(
    (m) => ({ value: m, label: t(`settings.motion.${m}`), glyph: MOTION_GLYPHS[m] }),
  );
  /** Which colour the picker is open on, or null. One piece of state for both
   *  rows: only one picker can be open, so only one of them can be the subject
   *  of it. */
  // `hex` rides along so the picker opens on the colour of the swatch that was
  // pressed. Reading the accent instead shows another slot's colour as soon as
  // two of them differ, and the first drag then writes that colour into this
  // slot.
  const [picking, setPicking] = useState<
    { kind: 'accent'; slot: number; hex: string } | { kind: 'palette'; index: number } | null
  >(null);
  /** Why a palette edit did not reach the instance. Shown rather than
   *  swallowed: this is the one control on the page that goes over the wire. */
  const [paletteError, setPaletteError] = useState('');
  /** The colour a palette drag has arrived at, held until the picker closes. A
   *  ref rather than state, because nothing renders from it and re-rendering
   *  the whole page on every frame of a drag is what holding it avoids. */
  const draft = useRef<string | null>(null);
  /**
   * The palette row shakes when the instance refuses a write, because a failed
   * action is said by the control that was pressed. A grey sentence under the
   * row leaves a refused press and a press that worked looking identical for as
   * long as it takes to read.
   *
   * It sits on the palette's control group rather than on one swatch: editing a
   * position and resetting all eight are one write of one object to one
   * instance, and they fail together for the same reason.
   *
   * The routine lives in theme/MotionContext's useShake, since a shake spends
   * the motion table, and the numbers follow the chosen level: at the quietest
   * one there is no travel and the group dips in opacity instead.
   */
  const { style: paletteZitterStil, shake: paletteZittern } = useShake();
  /** OLED refuses while Light is chosen: there is no dark to put on black. */
  const { style: oledZitterStil, shake: oledZittern } = useShake();
  const oledRefused =
    overridden.theme && !dark
      ? t('settings.oledLight', {
          dark: t('settings.theme.dark'),
          system: t('settings.theme.system'),
          light: t('settings.theme.light'),
        })
      : undefined;
  /** The same group swells when the instance took the write, and the copy
   *  button below when the report reached the clipboard. */
  const { style: paletteBestaetigtStil, confirm: paletteBestaetigen } = useConfirm();
  const { style: kopiertStil, confirm: kopiertBestaetigen } = useConfirm();
  /** True for a moment after the report reached the clipboard, so the button
   *  can say so in its own label.
   *
   *  A clipboard write is invisible, and this screen has no toast, snackbar or
   *  status line of its own; paletteError is the one message it owns and it
   *  belongs to the colour rows. Without the label swap the button looks dead
   *  on every press. */
  const [copied, setCopied] = useState(false);
  const copiedTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // The timer has to die with the screen: its callback calls setCopied, and a
  // press followed straight away by a back tap would otherwise land that call
  // on a component that is gone.
  useEffect(
    () => () => {
      if (copiedTimer.current) clearTimeout(copiedTimer.current);
    },
    [],
  );

  // What a bug report needs and nothing more. No address and no token: an
  // address is somebody's home network and a token is a credential, and both
  // would be pasted into a public issue by anybody who trusted this button.
  const report = [
    `app:      ${Constants.expoConfig?.version ?? '?'} (versionCode ${Constants.expoConfig?.android?.versionCode ?? '?'})`,
    `platform: ${Platform.OS} ${Platform.Version}`,
    `language: ${lang}`,
    `look:     theme=${dark ? 'dark' : 'light'}${overridden.theme ? '' : ' (device)'} accent=${anyOverride ? 'local' : 'instance'} rainbow=${rainbow.on ? 'on' : 'off'}`,
  ].join(String.fromCharCode(10));

  // useFocusEffect rather than a mount-only effect: this screen stays mounted
  // underneath LanguagePickerScreen, so coming back from it with a changed
  // override needs a re-read on every return.
  const [connections, setConnections] = useState<ServerConnection[]>([]);
  useFocusEffect(
    useCallback(() => {
      getLanguageOverride().then(setOverride);
      void listConnections().then(setConnections);
    }, [])
  );

  // Named after the language actually in effect, never after the act of
  // resolving one (GlimStone 1.4.0).
  const current = languageOf(override ?? lang);

  /** Whether the window asking before every connection goes is open. Removing
   *  them cannot be undone, so it asks, and the question states the stakes. */
  const [confirmingRemoveAll, setConfirmingRemoveAll] = useState(false);
  /** Whether the crypto window is open. */
  const [donating, setDonating] = useState(false);
  /** True for a moment after the docker run command reached the clipboard,
   *  which the Docker button's second line says. */
  const [dockerCopied, setDockerCopied] = useState(false);
  useEffect(() => {
    if (!dockerCopied) return;
    const id = setTimeout(() => setDockerCopied(false), 1800);
    return () => clearTimeout(id);
  }, [dockerCopied]);
  const [relayCopied, setRelayCopied] = useState(false);
  useEffect(() => {
    if (!relayCopied) return;
    const id = setTimeout(() => setRelayCopied(false), 1800);
    return () => clearTimeout(id);
  }, [relayCopied]);

  return (
    <MovingScroll style={{ backgroundColor: c.bg }} contentContainerStyle={styles.container}>
      <View style={styles.topBar}>
        {/* A square badge, the one the overview's top bar uses, rather than a
            bare chevron: a single glyph makes the touchable about 12 by 22
            points against the 44 both platforms' guidelines call the minimum.
            hitSlop is not the fix, since it widens the target invisibly while
            the thing on screen stays a hairline. */}
        <IconBadge icon={<Back color={c.textSub} />} onPress={onBack} accessibilityLabel={t('settings.back')} />
        <Text style={[styles.title, { color: c.text }]}>{t('settings.title')}</Text>
      </View>

      {/* Each card owns a rainbow position, 0-based in page order, the same
          equal-member set the web UI's settings cards form. Without the mode
          they all resolve to the single accent. */}
      <NotchCard title={t('settings.language')} hue={0}>
        {/* A button rather than a row: forty languages want a page of their
            own. The notch names the setting, so the button shows only the
            language in use, on a button's ground with a chevron towards the
            page it opens. */}
        <CardButton
          style={[styles.language, { backgroundColor: c.surface2, ...corners.control }]}
          onPress={onOpenLanguagePicker}
          accessibilityLabel={`${t('settings.language')}: ${current.label}`}
        >
          <Text style={styles.flag}>{current.flag}</Text>
          <Text style={[styles.languageName, { color: c.text }]} numberOfLines={1}>
            {current.label}
          </Text>
          <View style={styles.chevron}>
            <Back color={c.textMuted} size={14} />
          </View>
        </CardButton>
      </NotchCard>

      {/* hue={4} is the free position; the cards below keep their colours. */}
      <NotchCard title={t('settings.device')} hue={4} info={t('settings.deviceHint')}>
        <TextInput
          style={[styles.input, { backgroundColor: c.field, boxShadow: c.fieldSink, color: c.text, ...corners.control }]}
          value={nameDraft}
          onChangeText={setNameDraft}
          onBlur={() => void setDeviceName(nameDraft)}
          placeholder={modelName()}
          placeholderTextColor={c.fieldPlaceholder}
          accessibilityLabel={t('settings.deviceName')}
          autoCorrect={false}
          returnKeyType="done"
        />
        {keyPrint && (
          <View style={[styles.axisLabelGroup, styles.afterControls]}>
            <Text style={[styles.aboutVersions, { color: c.textMuted }]}>{t('settings.deviceKey', { fingerprint: keyPrint })}</Text>
            <InfoTip text={t('settings.deviceKeyHint')} />
          </View>
        )}
      </NotchCard>

      <NotchCard title={t('settings.appearance')} hue={1}>
        {/* Above the switch and never dimmed by it: no instance carries a
            theme, so following one leaves this choice alone. */}
        <View style={styles.options}>
          <Text style={[styles.axisLabel, styles.firstAxisLabel, { color: c.textSub }]}>{t('settings.theme')}</Text>
          {/* "System" is no choice of this phone's: the theme then follows the
              device, and changes with it while the app is open. */}
          <WellSelector
            options={[
              { value: 'light', label: t('settings.theme.light'), glyph: Sun },
              { value: 'dark', label: t('settings.theme.dark'), glyph: Moon },
              { value: 'system', label: t('settings.theme.system'), glyph: ThemeSystem },
            ]}
            value={overridden.theme ? (dark ? 'dark' : 'light') : 'system'}
            onPick={(v) => setTheme(v === 'system' ? undefined : v)}
            hue={0}
          />
        </View>

        {/* A switch under the theme rather than a fourth theme, so somebody who
            follows the phone gets black at night without touching it again
            (GlimStone's rule 43). The phone keeps it, never the instance. */}
        <GlimRow
          label={t('settings.oled')}
          info={t('settings.oledHint')}
          sub={oledRefused}
          control={
            <Animated.View style={oledZitterStil}>
              <GlimToggle
                value={oled}
                onChange={setOled}
                label={t('settings.oled')}
                refused={oledRefused}
                onRefuse={oledZittern}
              />
            </Animated.View>
          }
        />

        {/* Light, glyphs and layout belong to this phone, as the theme and
            OLED do, so following the instance leaves them alone. */}
        <View style={styles.options}>
          <View style={[styles.axisLabelGroup, styles.axisLabelLine]}>
            <Text style={[styles.axisLabel, styles.axisLabelInline, { color: c.textSub }]}>{t('settings.light')}</Text>
            <InfoTip text={t('settings.lightHint')} />
          </View>
          <WellSelector
            options={(stoneFound ? LIGHT_STORED : LIGHT_LEVELS).map((l) => ({ value: l, label: t(LIGHT_LABELS[l]) }))}
            value={light}
            hue={3}
            onPick={(v) => {
              // Taps on a chosen glow count toward the hidden stone.
              const found = stoneTap(stoneTaps.current, v, light);
              if (found) setStoneFound(true);
              setLight(found ?? v);
            }}
          />
          <View style={[styles.axisLabelGroup, styles.axisLabelLine]}>
            <Text style={[styles.axisLabel, styles.axisLabelInline, { color: c.textSub }]}>{t('settings.glyphs')}</Text>
            <InfoTip text={t('settings.glyphsHint')} />
          </View>
          <WellSelector
            options={GLYPH_STYLES.map((g) => ({ value: g, label: t(g === 'line' ? 'settings.glyphs.line' : 'settings.glyphs.filled') }))}
            value={glyphs}
            hue={4}
            onPick={setGlyphs}
          />
          <View style={[styles.axisLabelGroup, styles.axisLabelLine]}>
            <Text style={[styles.axisLabel, styles.axisLabelInline, { color: c.textSub }]}>{t('settings.layout')}</Text>
            <InfoTip text={t('settings.layoutHint')} />
          </View>
          <WellSelector
            options={LAYOUTS.map((l) => ({ value: l, label: t(l === 'flat' ? 'settings.layout.flat' : 'settings.layout.cards') }))}
            value={layout}
            hue={5}
            onPick={setLayout}
          />
        </View>

        {/* A switch rather than a link that appears once something is
            overridden: following the instance is a state, and a state gets the
            control every state in this family gets. Off snapshots the current
            look as local so nothing jumps; on clears the local overrides and
            refetches, since adopting the instance's look while showing last
            week's colours is not adopting it. */}
        <GlimRow
          label={t('settings.followInstance')}
          sub={anyOverride ? t('settings.appearanceOverridden') : t('settings.appearanceFollows')}
          control={
            <GlimToggle
              hue={0}
              value={!anyOverride}
              onChange={(follow) => {
                if (follow) {
                  followInstance();
                  onRefreshAppearance?.();
                } else {
                  snapshotAsLocal();
                }
              }}
            />
          }
        />

        {/* Dimmed while the look follows the instance: the options show the
            instance's look, and a press takes it over on this phone, which
            flips the switch above off. */}
        <View style={[styles.options, following && styles.dimmed]}>
          <Text style={[styles.axisLabel, { color: c.textSub }]}>{t('settings.corners')}</Text>
          <WellSelector
            options={(leafFound || shape === 'leaf' ? SHAPES_STORED : SHAPES).map((s) => ({
              value: s,
              label: t(SHAPE_LABELS[s]),
              glyph: SHAPE_GLYPHS[s],
            }))}
            value={shape}
            hue={1}
            onPick={(v) => {
              // Taps on a chosen square count toward the hidden shape.
              const found = leafTap(leafTaps.current, v, shape);
              if (found) setLeafFound(true);
              setShape(found ?? v);
            }}
          />

          {/* Label left, swatches right, one row, the shape the web interface's
              Farben card takes and the shape every GlimRow on this page has. A
              caption on its own line above a left-aligned row reads as a heading
              over a group rather than as one setting with its answer beside it. */}
          <View style={styles.axisRow}>
            {/* Normal row text rather than the small axis caption: a label beside
                its control is a row label, and every other row label on this page
                is body text in the ordinary ink.

                The other half of 1.16.0's answer below: dim it and say who is in
                charge, or a row that goes pale reads as broken. The saying is an
                (i) that exists exactly while the rainbow owns the colours
                (GlimStone 1.9.0), with the web UI's own accentRainbowOwns, so the
                same state reads the same way in a browser. It sits beside the
                label and outside the dimmed circles: the one element that still
                has something to say must not fade with the ones gone quiet. */}
            <View style={styles.axisLabelGroup}>
              <Text style={[styles.rowLabel, { color: rainbow.on ? c.textMuted : c.text }]}>{t('settings.accent')}</Text>
              {rainbow.on && <InfoTip text={t('settings.accentRainbowOwns')} />}
            </View>
            {/* The row rainbow mode takes over, and the case GlimStone 1.16.0
                answers: does the control still do anything?

                The rainbow recolours only what is one member of a set, cards,
                rows and the segments of a selector, because those are the things
                that ask hueAt for a position. Anything that is the only one of
                its kind reads `accent` straight: DownloadsScreen's floating
                action button, SpeedGraph's curve, the Add screen and the QR
                scanner's frame all still paint the picked colour while the mode
                is on. The value is still doing work, so removing the row would
                hide a setting that is in effect.

                So it dims and stays pressable. Making it inert as well would take
                away the ability to change the colour of the controls it still
                paints without switching the whole mode off first. The dimming
                carries the signal and the (i) beside the label carries the
                reason. pointerEvents is also worse here than on the web: on
                Android it takes the subtree out of TalkBack's reach along with
                the finger's.

                If the rainbow is ever made total, with every control taking its
                colour from a position, this value stops acting and the absence
                rule takes over.

                The dimming sits on the circles and never on the row: opacity
                composites the whole subtree in React Native as it does in CSS, so
                on the row the label would fade with the swatches. */}
            <View style={[styles.swatches, rainbow.on && styles.dimmed]}>
              {/* The phone's own colour, first where Android has one. It is a
                  local choice like any other on this row, so the instance's
                  accent stays as every other client sees it. */}
              {systemAccent && (
                <Swatch
                  hex={systemAccent}
                  label={t('settings.accentSystem')}
                  hint={t('settings.accentSystemHint')}
                  glyph={(ink) => <AccentSystem color={ink} size={14} />}
                  selected={wearsSystemAccent}
                  onPress={chooseSystemAccent}
                />
              )}
              {ACCENTS.map((a, i) => {
                // Each slot wears whatever it was last mixed to and keeps it. The
                // live accent drawn over its nearest preset would let the row
                // hold one mixed colour at a time. The remembered colour lives in
                // the override layer, so it survives the app being closed as well
                // as the next swatch being pressed.
                const shown = accentCustoms[String(i)] ?? a.hex;
                // Which slot is chosen is a stored fact rather than arithmetic on
                // the colour. Nearest preset works only while every swatch holds
                // a different colour: mix two of them to the same red and both
                // match, so two swatches light up and a press on either opens the
                // picker instead of choosing.
                //
                // The arithmetic stays as the fallback for a fresh install, where
                // nobody has chosen anything yet.
                const mine =
                  !wearsSystemAccent &&
                  (accentSlotChosen !== undefined ? accentSlotChosen === i : i === accentSlot(accent));
                return (
                  <Swatch
                    key={a.hex}
                    hex={shown}
                    label={shown.toLowerCase() !== a.hex.toLowerCase() ? shown.toUpperCase() : a.name}
                    selected={mine}
                    // One press chooses; a second press on the one already chosen
                    // opens the picker on it. The pairing is what lets every
                    // colour be editable without a ninth control beside the
                    // eight, as in the extension's own row.
                    onPress={() =>
                      mine ? setPicking({ kind: 'accent', slot: i, hex: shown }) : chooseAccentSlot(i, shown)
                    }
                  />
                );
              })}
              {/* Always rendered rather than only once the accent has moved. A
                  control that is sometimes there is one nobody learns the
                  position of, and somebody checks whether a reset exists before
                  deciding to experiment. Same rule and same place as the
                  extension's own row. */}
              <SwatchReset onPress={clearAccentCustoms} label={t('settings.accentReset')} />
            </View>
          </View>

          {/* A switch rather than a read-only line. Only on and off are local:
              the palette and the seed come from the instance either way, so two
              clients never disagree about which colour a position is. hue={1}
              puts this switch second in this card's set, after "follow the
              instance".

              No caption of its own, because the switch at the top of this card
              already says whether the look is following the instance or set here,
              and flipping this one flips that one.

              The fifth quick turn-on unlocks disco and switches it on, so the
              gesture ends on a palette that is already walking. */}
          <GlimRow
            label={t('settings.rainbow')}
            control={
              <GlimToggle
                hue={1}
                value={rainbow.on}
                onChange={(on) => {
                  setRainbow(on);
                  if (discoTap(discoTaps.current, on, Date.now())) {
                    setDisco(true);
                    setDiscoFound(true);
                  }
                }}
              />
            }
          />

          {/* Disco hangs off the rainbow, so it is absent while the rainbow is
              off (GlimStone 1.10.0), and hidden until found. Its value is this
              phone's own, like the motion level: following the instance leaves
              it alone. */}
          {rainbow.on && discoFound && (
            <GlimRow
              label={t('settings.disco')}
              info={t('settings.discoGlideHint')}
              control={<GlimToggle hue={2} value={disco} onChange={setDisco} />}
            />
          )}

          {/* The mode is on and there is no instance to write a palette to.
              GlimStone 1.16.0's test: a grey state says something about the thing
              the control touches (dim it), about a decision taken elsewhere on
              the page (leave it out), or about the environment not permitting the
              thing at all, and only that third case is left out and owes prose.

              This is the third. The palette lives on the instance and there is
              none, so nothing a finger does here reaches anything. The eight
              colours in force are still worth knowing, which is what the notice
              says instead of a row that lies about being editable, under the
              row's own name so it is plain which setting it stands for.

              The mode's own switch stays: a mode whose switch disappears when it
              cannot be configured is a mode nobody can turn back on. */}
          {rainbow.on && !onSetPalette && (
            <UnavailableNotice title={t('settings.rainbowPalette')} reason={t('settings.rainbowPaletteNoInstance')} />
          )}

          {/* The eight colours the mode hands out by position, shown only where a
              press can land. They belong to the instance rather than to this
              phone, and editing one writes it back (POST /api/appearance),
              because colours are handed out by position and a palette kept
              locally would make the same card teal in a browser and pink here.

              Absent while the mode is off rather than dimmed (GlimStone 1.10.0):
              a palette editor under a rainbow that is not running is eight
              swatches nobody can open beside a reset nobody can press, with the
              reason one row up, where nobody looks.

              The accent row above does not go with it. That one stays pressable
              while the rainbow is on, because it is still in force on everything
              that owns no position. */}
          {rainbow.on && onSetPalette && (
            <View style={styles.axisRow}>
              <Text style={[styles.rowLabel, { color: c.text }]}>{t('settings.rainbowPalette')}</Text>
              {/* Nothing here is dimmed or inert: the row exists only in the
                  state where every swatch on it works. The container carries the
                  refusal shake, which belongs to the group rather than to one
                  swatch, since editing a position and resetting all eight are one
                  write of one object to one instance. */}
              <Animated.View
                style={[
                  styles.swatches,
                  paletteZitterStil,
                  { transform: [...paletteZitterStil.transform, ...paletteBestaetigtStil.transform] },
                ]}
              >
                {rainbow.palette.map((hex, i) => (
                  <Swatch
                    key={i}
                    hex={hex}
                    // Every position is editable and none is selected: all eight
                    // are in force at once, so a press can only mean "change this
                    // one".
                    selected={false}
                    label={t('settings.rainbowPalettePosition', { position: i + 1 })}
                    onPress={() => setPicking({ kind: 'palette', index: i })}
                  />
                ))}
                {/* Back to the eight the language ships with. `null` is the reset
                    the instance understands: it clears the stored list rather
                    than writing the defaults as if somebody had chosen them. */}
                <SwatchReset
                  onPress={() => {
                    setPaletteError('');
                    if (onSetPalette) {
                      void onSetPalette(null).then(paletteBestaetigen, (e: unknown) => {
                        setPaletteError(e instanceof Error ? e.message : String(e));
                        paletteZittern();
                      });
                    }
                  }}
                  label={t('settings.accentReset')}
                />
              </Animated.View>
            </View>
          )}
          {/* Goes with the row it belongs to: a failure message left standing
              under a row that is no longer there explains a control nobody can
              see. */}
          {rainbow.on && onSetPalette && paletteError !== '' && (
            <Text style={[styles.hint, { color: c.statusFailSolid }]}>{paletteError}</Text>
          )}
        </View>
      </NotchCard>

      {/* Motion gets a card of its own rather than a fourth axis inside
          Appearance. GlimStone 1.15.0's test for that split is whether somebody
          can want one and not the other, and somebody who wants a quieter
          interface has said nothing about colour. The web UI's Look page is
          shaped the same way.

          hue={5} rather than 2, although the card sits second in reading order:
          the four cards below carry fixed positions in this page's 0-based
          sequence, and renumbering them to place one card would re-colour four. */}
      {/* What the three levels do lives in the notch's (i). The sentence names
          three levels while the picker sometimes shows four: a hidden level
          gets no entry in the text that explains the visible ones.

          While the system asks for less motion the same bubble says so, the
          one thing the phone can say here that a browser cannot. Without it,
          somebody whose system is set to reduce motion picks the liveliest
          level, sees nothing change and reports a bug, which is the failure
          "say who is in charge" exists to prevent, arriving from the operating
          system instead of from another row. Not while the storm is chosen,
          which the system does not stop.

          The picker is neither dimmed nor removed while this is true. It is not
          the environment-refusal case: the value is stored, it is real, and it
          takes effect again the moment the system setting changes, so a
          control that vanished here would hide a preference that is still
          somebody's. */}
      <NotchCard
        title={t('settings.motion')}
        hue={5}
        info={systemInCharge ? `${t('settings.motionHint')} ${t('settings.motionReduced')}` : t('settings.motionHint')}
      >
        <WellSelector
          options={motionOptions}
          value={motion}
          hue={2}
          onPick={(v) => {
            // The gesture first, because it is a press on the segment that is
            // already active, the one press a picker would otherwise swallow as
            // a no-op. The count lives in a ref: five taps are counting rather
            // than rendering.
            const gefunden = stormTap(stormTaps.current, v, motion);
            setMotion(gefunden ?? v);
          }}
        />
      </NotchCard>

      {/* Position 9 is the next free one, so no other card changes colour. */}
      <NotificationsCard hue={9} />

      <SubscriptionsCard hue={11} connections={connections} onOpen={onOpenSubscriptions} />

      {/* The other ways to run KnightLoader, as the web interface's Apps page
          offers them, under its card names and hints and in the README's
          order. This app is one of them and is not offered here. Positions 6
          to 8 are the next free ones, so the cards around them keep their
          colours. Unraid waits for KnightLoader's listing in Community
          Applications, whose address becomes its onPress. */}
      <NotchCard title={t('settings.appsServer')} hue={6} info={t('settings.appsServerHint')}>
        <View style={styles.readmeRow}>
          <ReadmeButton
            brand="unraid"
            label="Unraid"
            sub={t('settings.appsUnraidSub')}
            soon={t('settings.appsSoon')}
            mark={() => <UnraidMark />}
          />
          <ReadmeButton
            brand="docker"
            label="Docker"
            sub={dockerCopied ? t('settings.appsCopied') : t('settings.appsDockerSub')}
            hint={`${t('settings.appsDockerHint')} ${dockerRun()}`}
            mark={({ mark }) => <DockerMark color={mark} />}
            // A failed write leaves the label as it was; the command is still
            // in the (i).
            onPress={() =>
              void Clipboard.setStringAsync(dockerRun())
                .then(() => setDockerCopied(true))
                .catch(() => undefined)
            }
          />
          <ReadmeButton
            brand="zip"
            label={t('settings.appsSource')}
            sub={t('settings.appsZip')}
            mark={({ mark }) => <ZipMark color={mark} />}
            onPress={() => Linking.openURL(sourceZip(Constants.expoConfig?.version ?? ''))}
          />
          <ReadmeButton
            brand="parleyport"
            label="ParleyPort"
            sub={relayCopied ? t('settings.appsCopied') : t('settings.appsParleyportSub')}
            hint={`${t('settings.appsParleyportHint')} ${RELAY_RUN_COMMAND}`}
            mark={({ mark, lit }) => <ParleyPortMark lit={lit} color={mark} />}
            onPress={() =>
              void Clipboard.setStringAsync(RELAY_RUN_COMMAND)
                .then(() => setRelayCopied(true))
                .catch(() => undefined)
            }
          />
        </View>
      </NotchCard>

      <NotchCard title={t('settings.appsDesktop')} hue={7} info={t('settings.appsDesktopHint')}>
        <View style={styles.readmeRow}>
          <ReadmeButton
            brand="windows"
            label="Windows"
            sub="x64"
            mark={({ mark }) => <WindowsMark color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.windows)}
          />
          <ReadmeButton
            brand="windows"
            label="Windows"
            sub="ARM64"
            mark={({ mark }) => <WindowsMark color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.windowsArm)}
          />
          <ReadmeButton
            brand="apple"
            label="macOS"
            sub="Universal"
            mark={({ mark }) => <AppleMark color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.macos)}
          />
          <ReadmeButton
            brand="linux"
            label="Linux"
            sub="x64"
            mark={({ mark }) => <LinuxMark color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.linux)}
          />
          <ReadmeButton
            brand="linux"
            label="Linux"
            sub="ARM64"
            mark={({ mark }) => <LinuxMark color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.linuxArm)}
          />
        </View>
      </NotchCard>

      {/* One button per browser, as on the README and the web's Apps page.
          Brave, Opera and Vivaldi open Chrome's listing. Firefox takes only an
          add-on Mozilla has signed, which comes with its listing. */}
      <NotchCard title={t('settings.appsExtension')} hue={8} info={t('settings.appsExtensionHint')}>
        <View style={styles.readmeRow}>
          <ReadmeButton
            brand="chrome"
            label="Chrome"
            sub={t('settings.appsExtensionSub')}
            mark={({ mark, lit }) => <ChromeMark lit={lit} color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.chromeWebStore)}
          />
          <ReadmeButton
            brand="edge"
            label="Edge"
            sub={t('settings.appsExtensionSub')}
            mark={({ mark, lit }) => <EdgeMark lit={lit} color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.edgeAddons)}
          />
          <ReadmeButton
            brand="brave"
            label="Brave"
            sub={t('settings.appsExtensionSub')}
            mark={({ mark, lit }) => <BraveMark lit={lit} color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.chromeWebStore)}
          />
          <ReadmeButton
            brand="opera"
            label="Opera"
            sub={t('settings.appsExtensionSub')}
            mark={({ mark, lit }) => <OperaMark lit={lit} color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.chromeWebStore)}
          />
          <ReadmeButton
            brand="vivaldi"
            label="Vivaldi"
            sub={t('settings.appsExtensionSub')}
            mark={({ mark, lit }) => <VivaldiMark lit={lit} color={mark} />}
            onPress={() => Linking.openURL(APP_URLS.chromeWebStore)}
          />
          <ReadmeButton
            brand="firefox"
            label="Firefox"
            sub={t('settings.appsExtensionSub')}
            mark={() => <FirefoxMark />}
            onPress={() => Linking.openURL(APP_URLS.firefoxAddons)}
          />
        </View>
      </NotchCard>

      {/* The Info tile's four cards in their order: Version, Components, Help
          and About. The store the app came from updates it, so the Version
          card checks nothing and names that store. */}
      <NotchCard title={t('settings.aboutVersion')} hue={9} info={t('versionCard.hint', { app: 'KnightLoader' })}>
        <View style={styles.versionHead}>
          <Text style={[styles.versionApp, { color: c.text }]}>KnightLoader</Text>
          <VersionNumber version={appVersion} repo={REPO_URL} ink={c.text} />
        </View>
        <View style={styles.versionFoot}>
          <Text style={[styles.versionLine, { color: c.textSub }]}>{installSource.kind === 'direct'
              ? t('versionCard.direct')
              : installSource.store
                ? t('versionCard.store', { store: installSource.store })
                : t('versionCard.anyStore')}</Text>
          {/* The app keeps no window of changes, so this version's notes
              open on its release page. */}
          <GlimButton
            tone="quiet"
            label={t('versionCard.whatsNew')}
            icon={(ink) => <WhatsNew color={ink} />}
            onPress={() => Linking.openURL(`${REPO_URL}/releases/tag/v${appVersion}`)}
          />
        </View>
      </NotchCard>

      <NotchCard title={t('componentsCard.title')} hue={10} info={t('componentsCard.hint', { app: 'KnightLoader' })}>
        {/* The app brings no program of its own, so GlimStone is its one row. */}
        <View style={styles.versionRow}>
          <View style={styles.versionName}>
            <Text style={[styles.versionPart, { color: c.text }]}>GlimStone</Text>
            <InfoTip text={t('componentsCard.design')} />
          </View>
          <VersionNumber version={GLIMSTONE_VERSION} repo={GLIMSTONE_REPO} ink={c.textSub} />
        </View>
      </NotchCard>

      <NotchCard title={t('settings.help')} hue={2} info={t('settings.problemsHint')}>
        <Text style={[styles.aboutText, { color: c.textSub }]}>{t('settings.aboutReport')}</Text>
        <View style={styles.readmeRow}>
          <ReadmeButton
            brand="github"
            label={t('settings.aboutGithub')}
            mark={({ mark }) => <Github color={mark} />}
            onPress={() => Linking.openURL(GITHUB_URL)}
          />
          <ReadmeButton
            brand="discord"
            label={t('settings.aboutDiscord')}
            mark={({ mark }) => <Discord color={mark} />}
            onPress={() => Linking.openURL(DISCORD_URL)}
          />
        </View>
        <View style={[styles.report, styles.afterControls, { backgroundColor: c.surface2, ...corners.control }]}>
          <Text style={[styles.reportText, { color: c.textSub }]} selectable>
            {report}
          </Text>
        </View>
        {/* One button, and it copies. Share.share opens the system share sheet
            and asks the person to pick a target app for a block of plain text
            they are about to paste into a GitHub issue or a mail anyway; the
            clipboard is that target. The extension has copied since it shipped,
            so the three surfaces agree on the verb, the label and the glyph.

            GitHub and Discord stand above, so a third door here hard-wired to
            one of them would be a second answer to the same question.

            GlimStone's copy glyph, two sheets, as on the web's copy buttons:
            the clipboard means the opposite direction and stays with the relay
            screen's Paste. */}
        <View style={styles.buttonRow}>
          <Animated.View style={kopiertStil}>
            <GlimButton
              hue={0}
              label={copied ? t('settings.problemsCopied') : t('settings.problemsCopy')}
              icon={(ink) => <Copy color={ink} />}
              onPress={() => {
                // Confirm only once the write has landed, so the label never
                // claims a copy that did not happen.
                void Clipboard.setStringAsync(report)
                  .then(() => {
                    setCopied(true);
                    kopiertBestaetigen();
                    if (copiedTimer.current) clearTimeout(copiedTimer.current);
                    copiedTimer.current = setTimeout(() => setCopied(false), 2000);
                  })
                  // Swallowed, and the label stays as it was: the report sits
                  // selectable in the box above this button, so a failed
                  // clipboard write leaves the person where an error message
                  // would have sent them. Left unhandled it would be a red
                  // unhandled-rejection warning over the screen.
                  .catch(() => undefined);
              }}
            />
          </Animated.View>
        </View>
      </NotchCard>

      {/* The About card says who made the app and offers the ways to give. It
          is the one card in the family whose body is prose rather than an info
          bubble, because it has no control to explain and the sentence is the
          content; GlimStone 1.7.0 names it as an exception. */}
      <NotchCard title={t('settings.about')} hue={3}>
        <Text style={[styles.aboutText, { color: c.textSub }]}>{t('settings.aboutBody')}</Text>
        {/* Each sentence with the thing it asks for under it: what this is,
            then the coffee. A sentence with its own button beneath it reads as
            one offer, while sentences over one row of buttons read as a form. */}
        <Text style={[styles.aboutText, { color: c.textSub }]}>{t('settings.aboutCoffee')}</Text>
        {/* The give buttons, hosted pages first as on every card in the
            family, all in the one row under the one sentence that asks: a
            second row would read as a second, unrelated offer. The row wraps,
            because two README buttons side by side need more than a narrow
            phone has.

            Each wears its brand's own mark in the brand's colour on a neutral
            ground rather than a rainbow fill, since a vendor's mark may not
            follow somebody's accent or palette. Buy Me a Coffee's is the
            vendor's own artwork, lettering included, as on the README. */}
        <View style={[styles.readmeRow, styles.give]}>
          <ReadmeButton
            brand="coffee"
            art
            label={t('settings.aboutCoffeeButton')}
            mark={({ mark, words }) => <CoffeeArt cup={mark} words={words} />}
            onPress={() => Linking.openURL(COFFEE_URL)}
          />
          <ReadmeButton
            brand="paypal"
            label={t('settings.aboutPaypal')}
            mark={({ mark }) => <PayPal color={mark} />}
            onPress={() => Linking.openURL(PAYPAL_URL)}
          />
          {/* The wallet route last. Bitcoin's letterform reads as "crypto" to
              somebody who has never held any, and the window it opens shows
              every coin on offer, so nobody takes it for the only one. */}
          <ReadmeButton
            brand="bitcoin"
            label={t('settings.aboutCrypto')}
            mark={({ mark }) => <BitcoinLetter color={mark} />}
            onPress={() => setDonating(true)}
          />
        </View>
        {/* The privacy policy under the give row, as a line of its own. */}
        <Text
          style={[styles.aboutVersions, styles.afterControls, styles.privacy, { color: accentInk }]}
          accessibilityRole="link"
          onPress={() => Linking.openURL(PRIVACY_URL)}
        >
          {t('settings.privacyPolicy')}
        </Text>
      </NotchCard>

      <NotchCard title={t('settings.dangerZone')} hue={4}>
        {/* Quiet, in the ink every other quiet control on the page takes.
            GlimStone 1.12.0 keeps the status colour off a destructive control:
            what warns is the question below, which names what is about to be
            gone, and a button that is red before the question is asked says it
            twice and weaker each time. The card's notch still carries its
            rainbow position, so the heading above is coloured like every
            other. The bin says what it does in every language. */}
        <GlimButton
          tone="quiet"
          label={t('settings.removeAllConnections')}
          icon={(ink) => <Trash color={ink} />}
          onPress={() => setConfirmingRemoveAll(true)}
        />
      </NotchCard>

      <CryptoDonate visible={donating} onClose={() => setDonating(false)} />

      <ConfirmDialog
        visible={confirmingRemoveAll}
        title={t('settings.removeAllConfirmTitle')}
        message={t('settings.removeAllConfirmMessage')}
        cancelLabel={t('settings.cancel')}
        confirmLabel={t('settings.removeAllConfirmButton')}
        confirmIcon={(ink) => <Trash color={ink} />}
        onCancel={() => setConfirmingRemoveAll(false)}
        onConfirm={async () => {
          setConfirmingRemoveAll(false);
          await removeAllConnections();
          onRemovedAllConnections();
        }}
      />

      {/* No version footer: it would say what the About card above says, in
          smaller type outside every card, and page chrome reads as something
          nobody put there. GlimStone 1.7.0 replaces its version-footer rule
          with the About card for the whole family. */}

      {/* One picker for both colour rows. Mounted here rather than inside
          either row: a Modal is a whole-screen thing, and hanging it off a row
          would make its lifetime depend on that row still being rendered. */}
      <ColorPicker
        visible={picking !== null}
        /* The colour of the swatch that was pressed, never the accent. Opening
           on the accent shows another slot's colour as soon as two of them
           differ, and the first drag then writes that colour into this slot. */
        initial={picking?.kind === 'palette' ? (rainbow.palette[picking.index] ?? accent) : (picking?.hex ?? accent)}
        onPick={(hex) => {
          if (!picking) return;
          if (picking.kind === 'accent') {
            // Local and immediate: the accent is this app's own choice, so
            // there is nothing to wait for and the whole page follows the drag.
            // Written against the slot it was opened on, so the mixed colour is
            // still there after another swatch has been chosen.
            setAccentCustom(picking.slot, hex);
            return;
          }
          // A palette position goes to the instance, so it is held rather than
          // sent on every frame of a drag, which would be one request per
          // pixel. The picker shows the colour live in its own preview and the
          // write happens once, when it closes.
          draft.current = hex;
        }}
        onClose={() => {
          const open = picking;
          const hex = draft.current;
          draft.current = null;
          setPicking(null);
          if (!open || open.kind !== 'palette' || !onSetPalette || !hex) return;
          const next = rainbow.palette.slice();
          next[open.index] = hex;
          setPaletteError('');
          void onSetPalette(next).then(paletteBestaetigen, (e: unknown) => {
            setPaletteError(e instanceof Error ? e.message : String(e));
            paletteZittern();
          });
        }}
      />
    </MovingScroll>
  );
}

// Colours and radii are applied inline from the resolved tokens rather than
// baked in here: a stylesheet is built once and cannot follow a theme change.
//
// One column stretched across a tablet is a card 900 points wide with its text
// at one edge and its badge at the other. A cap plus centring costs a phone
// nothing, since 640 is wider than every phone, and makes a tablet readable.
const capped = { width: '100%' as const, maxWidth: 640, alignSelf: 'center' as const };

const styles = StyleSheet.create({
  container: { ...capped, paddingHorizontal: 16, paddingBottom: 32 },
  topBar: { paddingTop: 56, paddingBottom: 4, flexDirection: 'row', alignItems: 'center', gap: 12 },
  title: { fontSize: TYPE.status, fontWeight: '600' },
  // Half-muted and centred: something to look for rather than something that
  // competes for attention.
  aboutText: { fontSize: TYPE.body, lineHeight: 20, marginBottom: 8 },
  /* The blank line over a sentence that follows controls.
   *
   * 10 is the step the button row above already carries under itself, so the
   * gap between a control row and the next sentence doubles while the gap
   * between a sentence and its own controls stays. Two to one is what makes
   * the pair read as a pair; the extension's About card reaches the same ratio
   * with 20 against 8.
   *
   * The card's own padding is still the space under the last line, which is why
   * nothing here adds a bottom margin. */
  afterControls: { marginTop: 10 },
  aboutVersions: { fontSize: TYPE.meta },
  // The Version and Components cards: a name at the start and its number at
  // the end, and on the Version card a last row with where updates come from
  // and What's new, which drops under the words on a narrow phone.
  versionHead: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', justifyContent: 'space-between', columnGap: 16, rowGap: 4 },
  versionApp: { flexShrink: 1, fontSize: TYPE.body, fontWeight: '600' },
  versionFoot: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 12, marginTop: 16 },
  versionLine: { flexGrow: 1, flexShrink: 1, flexBasis: 128, fontSize: TYPE.body, lineHeight: 20 },
  versionRow: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', columnGap: 16, rowGap: 4 },
  versionName: { flexDirection: 'row', alignItems: 'center', gap: 4, flexShrink: 1 },
  versionPart: { fontSize: TYPE.body },
  // Tabular numerals, so a number that changes with every release keeps its
  // width, and 2px more above and below for a finger, given back by the margin.
  versionNumber: { fontSize: TYPE.body, fontVariant: ['tabular-nums'], paddingVertical: 2, marginVertical: -2 },
  privacy: { marginTop: 6, alignSelf: 'flex-start' },
  language: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 48, paddingHorizontal: 14 },
  // The size and column the language page's own flags take, so the two read
  // as the same entry.
  flag: { fontSize: 20, width: 30 },
  languageName: { flex: 1, fontSize: TYPE.body, fontWeight: '600' },
  // The back triangle turned round in either direction, since Android already
  // mirrors its border triangle in a right-to-left layout.
  chevron: { transform: [{ scaleX: -1 }] },
  hint: { fontSize: TYPE.subline, lineHeight: 18, marginBottom: 8 },
  axisLabel: { fontSize: TYPE.meta, marginTop: 12, marginBottom: 6 },
  // A caption with its (i) beside it: the line carries the spacing instead.
  axisLabelLine: { marginTop: 12, marginBottom: 6 },
  // The card's own padding is the space over its first line.
  firstAxisLabel: { marginTop: 0 },
  // The inline variant drops the stacked spacing: in a row the label is beside
  // its control, not above it.
  axisRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12, marginTop: 12, marginBottom: 2 },
  axisLabelInline: { marginTop: 0, marginBottom: 0, flexShrink: 0 },
  // The same size GlimRow's own label takes, off the scale in theme/tokens.ts.
  rowLabel: { fontSize: TYPE.body, flexShrink: 0 },
  // One line, always. No wrapping: the children divide what the row has (see
  // Swatch's own note), so nine of them fit whatever the phone is. `flex: 1`
  // here rather than flexShrink, because the row has to CLAIM the space left
  // over by the label instead of only agreeing to give some back.
  /* 2, not 4 (jdp, 2026-09-01: "die farbfelder können näher zusammen"). Nine
     circles and eight gaps share whatever the label leaves of one line, so the
     gap is the only number that decides whether they read as one row of colours
     or as nine separate controls. Halving it also hands each circle two more
     points of its own, which is where the size actually went. */
  swatches: { flexDirection: 'row', gap: 2, alignItems: 'center', justifyContent: 'flex-end', flex: 1 },
  // A row that is shown and not offered, for the one reason that still earns
  // it: the control is REPORTING something about its own subject - the accent
  // is not in force under the rainbow, the palette has no instance to be
  // written to - rather than refusing because of a switch one row up. That
  // second case is absent now and not dimmed, so this style no longer has the
  // job it was written for. It stands on a CONTROL GROUP and never on a row
  // that also carries a label, because opacity composites the subtree.
  dimmed: { opacity: 0.4 },
  options: { gap: 4 },
  input: { paddingHorizontal: 14, paddingVertical: 12, fontSize: TYPE.body },
  report: { padding: 12, marginBottom: 10 },
  reportText: { fontSize: TYPE.meta, lineHeight: 17, fontFamily: Platform.OS === 'ios' ? 'Menlo' : 'monospace' },
  buttonRow: { flexDirection: 'row', gap: 8, marginBottom: 10 },
  // The README's own gap between its buttons, 13 on its 16.
  readmeRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 13, marginBottom: 10 },
  /* The give row stands a blank line apart from the sentences on both sides,
   * one line of the card's text, 1.5 times its size. Three brand buttons are
   * the loudest row on the card, and at the ordinary steps they read as one
   * block with the sentence above and the report sentence below. The line
   * comes on top of those steps: the 8 a sentence keeps under itself above the
   * row, and the 10 every button row keeps under itself below it. */
  give: { marginTop: TYPE.body * 1.5, marginBottom: 10 + TYPE.body * 1.5 },
  // The accent row's label and its conditional (i), side by side.
  axisLabelGroup: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 0 },
  // A row, so the glyph and the label sit together rather than stacking.
  button: { flexDirection: 'row', gap: 8, paddingVertical: 11, paddingHorizontal: 16, alignItems: 'center', justifyContent: 'center', flexShrink: 1 },
});

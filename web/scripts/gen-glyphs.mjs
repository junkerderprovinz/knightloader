// Regenerates src/lib/glyphs.tsx from scripts/glyphs.json, GlimStone's
// glyphs.json copied unchanged: one drawing per meaning, the same in every
// GlimStone app. scripts/glyphs-line.json is its line set, keyed by the same
// names. Refresh both copies from GlimStone instead of editing them here, or
// the apps that share the set drift apart.
//
//   node scripts/gen-glyphs.mjs
//
// Using another glyph from the list means adding its name to USED and running
// this again. Drawings for meanings the list does not have stay in
// src/lib/icons.tsx.
import { readFile, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const source = join(here, 'glyphs.json');
const lineSource = join(here, 'glyphs-line.json');
const out = join(here, '..', 'src', 'lib', 'glyphs.tsx');

// In the order the list has them.
const USED = [
  'IconEye', 'IconEyeOff', 'IconRefresh', 'IconRetry', 'IconUpload', 'IconImport',
  'IconDownload', 'IconExport', 'IconSearch', 'IconPlay', 'IconPause', 'IconStop',
  'IconPower', 'IconSleep', 'IconTrash', 'IconTrashFiles', 'IconEmpty', 'IconAdd', 'IconClose',
  'IconWindowMinimise', 'IconWindowMaximise', 'IconWindowRestore',
  'IconPencil', 'IconCopy', 'IconCheck', 'IconConfirm', 'IconReject', 'IconApply',
  'IconUndo', 'IconLink', 'IconUnlink', 'IconKey', 'IconPasskey', 'IconKeyRevoke', 'IconUnlock', 'IconForgotPassword', 'IconSignIn',
  'IconSignOut', 'IconInfo', 'IconHelp', 'IconMore', 'IconMenu', 'IconSave', 'IconCompact',
  'IconBack', 'IconForward', 'IconLatest', 'IconFirst', 'IconMoveUp', 'IconMoveDown',
  'IconMove', 'IconExpand', 'IconCollapse', 'IconSelectAll', 'IconClearSelection',
  'IconConflict', 'IconKeepBoth',
  'IconMerge', 'IconFilter', 'IconPin', 'IconPriority', 'IconGrip', 'IconExternalLink',
  'IconWarning', 'IconBolt', 'IconSendTest', 'IconShieldOn', 'IconShieldOff',
  'IconCompressAuto', 'IconCode', 'IconMoon', 'IconSun', 'IconThemeSystem',
  'IconCornerRound', 'IconCornerSoft', 'IconCornerSquare', 'IconCornerLeaf',
  'IconMotionOff', 'IconMotionSubtle', 'IconMotionWild', 'IconMotionStorm',
  'IconLabelText', 'IconLabelTextGlyph', 'IconLabelGlyph', 'IconLabelReactive',
  'IconGlyphsFilled', 'IconGlyphsLine', 'IconLayoutCards', 'IconLayoutFlat',
  'IconLightOff', 'IconLightEdge', 'IconLightGlow', 'IconLightStone',
  'IconToneNeutral', 'IconToneSoft', 'IconToneStrong',
  'IconRowCompact', 'IconRowMedium', 'IconRowComfortable', 'IconAccentSystem', 'IconGear', 'IconDashboard',
  'IconFolder', 'IconFolderOpen', 'IconFolderAdd', 'IconArchive',
  'IconFileVideo', 'IconFileAudio', 'IconFileImage', 'IconFileSubtitles', 'IconFileText', 'IconFile',
  'IconFileRaw', 'IconFileDesign', 'IconFilePlaylist', 'IconFilePdf', 'IconFileDoc', 'IconFileSheet',
  'IconFileSlides', 'IconBook', 'IconDisc', 'IconFileProgram', 'IconFont', 'IconHash', 'IconMagnet', 'IconCube',
  'IconFleet',
  'IconAccounts', 'IconNetwork', 'IconPhone', 'IconLaptop', 'IconBrowser', 'IconApp',
  'IconModules', 'IconCaptcha', 'IconCloud', 'IconRestore', 'IconSync', 'IconGithub', 'IconDiscord', 'IconTabGeneral',
  'IconTabLook', 'IconTabSecurity', 'IconTabAdvanced', 'IconTabApp', 'IconSchedules',
  'IconNotifications', 'IconSliders', 'IconDiagnostics', 'IconKeyboard', 'IconPaste',
  'IconSort', 'IconFolderUp', 'IconHealth', 'IconQueued', 'IconCaptchaTimer',
  'IconResolvers', 'IconWhatsNew', 'IconStopAsking', 'IconCookies', 'IconLog',
  'IconInstall', 'IconUpdate', 'IconUpToDate', 'IconUpdateAvailable',
];

// The centre line IconCheckDrawn traces through IconCheck, in IconCheck's
// coordinates. Each end runs past the round cap and the stroke is wider than
// the bar, so the finished trace uncovers the whole check.
const CHECK_TRACE = 'M0.54 6.54 5.3 11.3 13.39 2.07';
const CHECK_TRACE_WIDTH = '3.2';

const LICENCES = [
  [/^Streamline/, 'Streamline, free Core Solid (https://streamlinehq.com), CC BY 4.0'],
  [/^Font Awesome/, 'Font Awesome Free (https://fontawesome.com), CC BY 4.0'],
  [/^Tabler/, 'Tabler Icons (https://tabler.io/icons), MIT'],
  [/^Material Design Icons/, 'Material Design Icons (https://pictogrammers.com/library/mdi/), Apache 2.0'],
  [/^Simple Icons/, 'Simple Icons (https://simpleicons.org), CC0; the marks are trademarks, used only to name their owner'],
  [/^reCAPTCHA/, "reCAPTCHA's mark, a trademark used only where a captcha is the subject"],
  [/^Lucide/, 'Lucide (https://lucide.dev), ISC, scripts/LICENSE-lucide.txt'],
];

const SHAPES = new Set(['path', 'rect', 'circle', 'ellipse', 'line', 'polyline', 'polygon']);
const CAMEL = { 'fill-rule': 'fillRule', 'clip-rule': 'clipRule' };

// The list spells markup the SVG way, wrapped in plain <g>s and with paint the
// <svg> already sets; this turns it into one JSX element per line. A line
// drawing's group paints nothing, so a dot in it keeps its own fill.
function toJsx(markup, indent, keepFill = false) {
  const lines = [];
  const kept = [];
  for (const [, close, tag, attrs] of markup.matchAll(/<(\/?)(\w+)([^>]*?)\s*\/?>/g)) {
    if (close) {
      if (!SHAPES.has(tag) && kept.pop()) lines.push(`${' '.repeat(indent + 2 * kept.filter(Boolean).length)}</${tag}>`);
      continue;
    }
    const props = [...attrs.matchAll(/([\w:-]+)="([^"]*)"/g)]
      .filter(([, name, value]) => !(!keepFill && name === 'fill' && value === 'currentColor') && name !== 'stroke-width')
      .map(([, name, value]) => `${CAMEL[name] ?? name}="${value}"`);
    if (tag === 'g' && props.length === 0) {
      kept.push(false);
      continue;
    }
    const pad = ' '.repeat(indent + 2 * kept.filter(Boolean).length);
    const shape = SHAPES.has(tag);
    lines.push(`${pad}<${[tag, ...props].join(' ')}${shape ? ' />' : '>'}`);
    if (!shape) kept.push(true);
  }
  return lines.join('\n');
}

const list = JSON.parse(await readFile(source, 'utf8'));
const lines = new Map(JSON.parse(await readFile(lineSource, 'utf8')).map((g) => [g.name, g]));
const byName = new Map(list.map((g) => [g.name, g]));
const glyphs = USED.map((name) => {
  const g = byName.get(name);
  if (!g) throw new Error(`${name} is not in ${source}`);
  return g;
});

const sources = [...glyphs.map((g) => g.source), ...glyphs.flatMap((g) => (lines.has(g.name) ? [lines.get(g.name).source] : []))];
const licences = LICENCES.filter(([pattern]) => sources.some((s) => pattern.test(s))).map(([, text]) => text);

const parts = [
  `// Generated by scripts/gen-glyphs.mjs from scripts/glyphs.json, GlimStone's
// list of one drawing per meaning. Change the generator or the list, not this
// file.
//
// Every glyph is a filled shape in the current colour, its gaps carved with
// evenodd. One with a line drawing carries both on the line set's 24-unit
// grid, the filled one moved onto it, and the stylesheet shows the one the
// root's data-glyphs asks for, so a switch needs no render. The drawings
// come from:
${licences.map((l) => `//   ${l}`).join('\n')}
// and the rest were drawn for GlimStone or KnightLoader.
import { useId, type SVGProps } from 'react';

/** The ink a drawing covers on its own grid: x, y, width and height. */
export type Ink = readonly [number, number, number, number];

/** The share of its box a glyph's ink spans; the rest is the air around it. */
const INK_SHARE = 0.75;

const round = (n: number) => Math.round(n * 1000) / 1000;

/** What a glyph takes: its <svg>'s own props, and \`tight\` to drop the air around the ink. */
export type GlyphProps = SVGProps<SVGSVGElement> & { tight?: boolean };

/**
 * glyph returns what every glyph's <svg> takes: 22px, the current colour and a
 * square viewBox around the centre of the ink, sized so that the ink's longer
 * side spans INK_SHARE of it. Glyphs drawn on different grids then read as one
 * size in one box. A \`tight\` glyph fills its box, for a slot that is sized
 * for the mark alone, as a README button's is for a vendor's logo.
 */
export function glyph([x, y, w, h]: Ink, { tight, ...p }: GlyphProps, lined = false) {
  const side = Math.max(w, h) / (tight ? 1 : INK_SHARE);
  return {
    width: 22,
    height: 22,
    viewBox: lined ? '0 0 24 24' : [x + (w - side) / 2, y + (h - side) / 2, side, side].map(round).join(' '),
    fill: 'currentColor',
    className: 'shrink-0',
    'aria-hidden': true,
    ...p,
  };
}

// A drawing on a large grid shrinks a long way onto the line set's, so the
// factor keeps six figures where a viewBox needs three decimals.
const fit = (n: number) => Number(n.toPrecision(6));

/** The transform that puts a filled drawing where glyph() would frame it, on the line set's grid. */
function onGrid([x, y, w, h]: Ink, tight?: boolean) {
  const side = Math.max(w, h) / (tight ? 1 : INK_SHARE);
  const s = 24 / side;
  return \`matrix(\${fit(s)} 0 0 \${fit(s)} \${fit(-(x + (w - side) / 2) * s)} \${fit(-(y + (h - side) / 2) * s)})\`;
}
`,
];

for (const g of glyphs) {
  const ink = `[${g.ink.join(', ')}]`;
  const line = lines.get(g.name);
  if (line) {
    parts.push(`/** ${g.means}: ${g.source}, and ${line.source}. */
export const ${g.name} = (p: GlyphProps) => (
  <svg {...glyph(${ink}, p, true)}>
    <g className="glim-glyph-filled" transform={onGrid(${ink}, p.tight)}>
${toJsx(g.svg, 6)}
    </g>
    <g className="glim-glyph-line" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
${toJsx(line.svg, 6, true)}
    </g>
  </svg>
);
`);
  } else {
    parts.push(`/** ${g.means}: ${g.source}. */
export const ${g.name} = (p: GlyphProps) => (
  <svg {...glyph(${ink}, p)}>
${toJsx(g.svg, 4)}
  </svg>
);
`);
  }
  if (g.name === 'IconCheck') {
    parts.push(`/**
 * IconCheckDrawn is IconCheck drawing itself in, for a copy button's "Copied".
 * glim-check-draw animates a stroke, so the stroke runs along the check inside
 * a mask and uncovers the filled glyph as it goes. pathLength="1" lets the dash
 * offset run from 1 to 0 whatever the path's real length.
 */
export function IconCheckDrawn(p: GlyphProps) {
  // useId has colons, which a url(#...) reference does not take in every browser.
  const mask = \`check\${useId().replace(/[^\\w-]/g, '')}\`;
  return (
    <svg {...glyph(${ink}, p)}>
      <mask id={mask}>
        <path
          className="glim-check-draw"
          pathLength="1"
          d="${CHECK_TRACE}"
          fill="none"
          stroke="white"
          strokeWidth="${CHECK_TRACE_WIDTH}"
          strokeLinejoin="round"
        />
      </mask>
      <g mask={\`url(#\${mask})\`}>
${toJsx(g.svg, 8)}
      </g>
    </svg>
  );
}
`);
  }
}

await writeFile(out, parts.join('\n'));
console.log(`wrote ${glyphs.length} glyphs to ${out}`);

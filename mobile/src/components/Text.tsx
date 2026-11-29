import { createContext, useContext, useState } from 'react';
import {
  StyleSheet,
  Text as NativeText,
  TextInput as NativeTextInput,
  View,
  type StyleProp,
  type TextInputProps,
  type TextProps,
  type TextStyle,
  type ViewStyle,
} from 'react-native';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { familyFor } from '../theme/font';
import { TRACKING, type Palette } from '../theme/tokens';

/**
 * Whether the house font has loaded. App provides it once expo-font settles;
 * until then, and for good if loading failed, text keeps the system font and
 * its own fontWeight, which is better than a family nobody registered.
 */
export const HouseFontReady = createContext(false);

/** True inside a Text, so a nested run knows it inherits a cut. */
const InsideText = createContext(false);

/**
 * The style with its fontWeight swapped for the house font's cut of that
 * weight, in the language's script, and the tracking of its size on the type
 * scale where it sets none of its own.
 *
 * A nested run without a weight of its own keeps whatever cut it inherits,
 * since naming the regular one would undo a bold parent. An explicit family,
 * such as the monospace of an address, is left alone.
 *
 * includeFontPadding goes off because Android pads a line to the font's whole
 * glyph box by default, which for Noto's Devanagari marks reaches far below
 * the descender and sets every label high in its control.
 */
function houseFont(style: StyleProp<TextStyle>, nested: boolean, lang: string): StyleProp<TextStyle> {
  const flat = StyleSheet.flatten(style) ?? {};
  if (flat.fontFamily || (nested && flat.fontWeight === undefined)) return style;
  const { fontWeight, ...rest } = flat;
  const em = flat.fontSize === undefined ? undefined : TRACKING[flat.fontSize];
  const tracking = flat.letterSpacing === undefined && em !== undefined ? { letterSpacing: em * flat.fontSize! } : null;
  return { includeFontPadding: false, ...tracking, ...rest, fontFamily: familyFor(fontWeight, lang) };
}

/** React Native's Text, set in the house font. Every screen imports this one. */
export function Text(props: TextProps) {
  const ready = useContext(HouseFontReady);
  const nested = useContext(InsideText);
  const { lang } = useT();
  const text = <NativeText {...props} style={ready ? houseFont(props.style, nested, lang) : props.style} />;
  return nested ? text : <InsideText value>{text}</InsideText>;
}

/**
 * React Native's TextInput, set in the house font, placeholder included.
 *
 * Focus moves the field's wash to the focus step rather than drawing a ring
 * (GlimStone's rule 14): the caret already says where the typing goes, and a
 * ring is a line this language does not draw.
 */
export function TextInput(props: TextInputProps) {
  const ready = useContext(HouseFontReady);
  const { lang } = useT();
  const { c } = useAppearance();
  const [focused, setFocused] = useState(false);
  const style = ready ? houseFont(props.style, false, lang) : props.style;
  const { shell, field } = splitField(StyleSheet.flatten(style) ?? {});
  const input = (
    <NativeTextInput
      {...props}
      style={field}
      onFocus={(e) => {
        setFocused(true);
        props.onFocus?.(e);
      }}
      onBlur={(e) => {
        setFocused(false);
        props.onBlur?.(e);
      }}
    />
  );
  if (!shell) return input;
  const raised = focused ? stepUp(c, shell.backgroundColor) : undefined;
  return <View style={raised ? [shell, { backgroundColor: raised }] : shell}>{input}</View>;
}

/** What places the field and what it stands on, left to the view round a field that has a ground. */
const SHELL = /^(margin|flex|alignSelf|width|minWidth|maxWidth|position|top|bottom|left|right|start|end|backgroundColor|boxShadow|border.*Radius)/;

/**
 * Splits a field's style between the view it stands in and the input itself.
 *
 * Android gives an input its theme's own padding back whenever its ground
 * changes after it is drawn, as a theme or a focus step changes it, and the
 * text then sits against the edge. The ground therefore lies on a view round
 * the input, which keeps its own padding.
 */
function splitField(style: TextStyle): { shell: ViewStyle | null; field: TextStyle } {
  if (style.backgroundColor === undefined && style.boxShadow === undefined) return { shell: null, field: style };
  const shell: Record<string, unknown> = {};
  const field: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(style)) (SHELL.test(k) ? shell : field)[k] = v;
  return { shell: shell as ViewStyle, field: field as TextStyle };
}

/** The focus step of the field's wash, or for a field on a surface of its own the next surface up. */
function stepUp(c: Palette, ground: unknown): string | undefined {
  if (ground === c.field) return c.fieldFocus;
  if (ground === c.surface) return c.surface2;
  if (ground === c.surface2) return c.surface3;
  if (ground === c.surface3) return c.hoverRaised;
  return undefined;
}

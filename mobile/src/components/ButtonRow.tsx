import { createContext, useCallback, useContext, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react';
import { StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { ROW_GAP, buttonRowFit, questionCovers, type ButtonParts, type RowFit } from './buttonFit';

interface InRow {
  fit: RowFit;
  /** The button whose question takes the whole row, and how tall the row is. */
  over: { id: string; height: number } | null;
  /** Takes what a button shows, or null once it is gone. */
  report: (id: string, parts: ButtonParts | null, asking: boolean) => void;
}

export const ButtonRowContext = createContext<InRow | null>(null);

const same = (a: ButtonParts | undefined, b: ButtonParts) => a?.word === b.word && a.glyph === b.glyph && a.hint === b.hint;

/**
 * GlimStone's row of buttons at the end of a card: each as wide as its words,
 * on one line while it can be. Short of room they move closer together, then
 * drop their glyphs, and only then wrap. A question without room beside the
 * others takes the whole row, so the second press lands where the first did.
 */
export function ButtonRow({ style, children }: { style?: StyleProp<ViewStyle>; children: ReactNode }) {
  const height = useRef(0);
  const [room, setRoom] = useState(0);
  const [parts, setParts] = useState<Record<string, ButtonParts>>({});
  const [question, setQuestion] = useState<{ id: string; parts: ButtonParts } | null>(null);

  const report = useCallback((id: string, next: ButtonParts | null, asking: boolean) => {
    if (next && asking) {
      setQuestion((was) => (was?.id === id && same(was.parts, next) ? was : { id, parts: next }));
      return;
    }
    setQuestion((was) => (was?.id === id ? null : was));
    setParts((was) => {
      if (next ? same(was[id], next) : !was[id]) return was;
      const { [id]: _, ...others } = was;
      return next ? { ...others, [id]: next } : others;
    });
  }, []);

  const value = useMemo(() => {
    const fit = buttonRowFit(Object.values(parts), room);
    const others = Object.entries(parts).flatMap(([id, p]) => (id === question?.id ? [] : [p]));
    const covers = question !== null && questionCovers(others, question.parts, room, fit);
    return { fit, over: covers ? { id: question.id, height: height.current } : null, report };
  }, [parts, question, room, report]);

  return (
    <ButtonRowContext.Provider value={value}>
      <View
        onLayout={(e) => {
          setRoom(e.nativeEvent.layout.width);
          if (!value.over) height.current = e.nativeEvent.layout.height;
        }}
        style={[styles.row, style]}
      >
        {children}
      </View>
    </ButtonRowContext.Provider>
  );
}

/**
 * A button's place in its row, or null on its own. `parts` is what the button
 * shows, null until its word is measured. `hidden` is a button that gives its
 * place to another one's question, and `cover` the height of the row that this
 * one's question takes.
 */
export function usePlaceInRow(parts: ButtonParts | null, asking: boolean): { fit: RowFit; hidden: boolean; cover?: number } | null {
  const row = useContext(ButtonRowContext);
  const id = useId();
  const report = row?.report;
  const { word, glyph, hint } = parts ?? {};
  useEffect(() => {
    if (word !== undefined && glyph !== undefined) report?.(id, { word, glyph, hint }, asking);
  }, [report, id, word, glyph, hint, asking]);
  useEffect(() => () => report?.(id, null, false), [report, id]);
  if (!row) return null;
  const { fit, over } = row;
  return { fit, hidden: over !== null && over.id !== id, cover: over?.id === id ? over.height : undefined };
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'flex-end', gap: ROW_GAP },
});

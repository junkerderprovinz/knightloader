/** How a row of buttons fits its line: at its normal size, moved together, or without the glyphs. */
export type RowFit = 'roomy' | 'tight' | 'words';

/** What a button shows, by width. */
export interface ButtonParts {
  word: number;
  glyph: number;
  /** An (i) stands after the word. */
  hint?: boolean;
}

/** The room between the buttons of a row. */
export const ROW_GAP = 8;

/** A button's padding and the gap between its parts at each fit. */
export const BUTTON_FIT: Record<RowFit, { pad: number; gap: number }> = {
  roomy: { pad: 16, gap: 8 },
  tight: { pad: 8, gap: 6 },
  words: { pad: 8, gap: 6 },
};

export const BUTTON_HINT = 15;

export function buttonWidth({ word, glyph, hint }: ButtonParts, fit: RowFit): number {
  const { pad, gap } = BUTTON_FIT[fit];
  return 2 * pad + word + (glyph && fit !== 'words' ? glyph + gap : 0) + (hint ? BUTTON_HINT + gap : 0);
}

function rowWidth(buttons: ButtonParts[], fit: RowFit): number {
  return buttons.reduce((sum, b) => sum + buttonWidth(b, fit) + ROW_GAP, -ROW_GAP);
}

/** The first fit that keeps the buttons on one line. A row that none of them helps wraps at its normal size. */
export function buttonRowFit(buttons: ButtonParts[], room: number): RowFit {
  if (!room) return 'roomy';
  return (['roomy', 'tight', 'words'] as const).find((fit) => rowWidth(buttons, fit) <= room) ?? 'roomy';
}

/** Whether a button's question has no room beside the others, so it takes the whole row. */
export function questionCovers(others: ButtonParts[], question: ButtonParts, room: number, fit: RowFit): boolean {
  return rowWidth([...others, question], fit) > room;
}

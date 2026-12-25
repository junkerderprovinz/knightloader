/** The least room between a field's name and its box. */
export const FIELD_GAP = 12;

/**
 * Whether the fields of a card stand under their names, all of them as soon
 * as one name has no room beside a box of the shared width. `room` is the
 * row's width, 0 until it is measured.
 */
export function fieldsBelow(room: number, names: number[], box: number): boolean {
  return room > 0 && names.some((name) => name + FIELD_GAP + box > room);
}

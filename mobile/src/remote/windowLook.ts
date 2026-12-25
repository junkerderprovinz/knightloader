// Kept free of imports so check-remote-window.mjs runs it.

/** How the page in a window looks, as the app itself does. */
export interface WindowLook {
  dark: boolean;
  oled: boolean;
  lang: string;
}

/**
 * lookFragment is the end of a window's address that names the look its page
 * opens in, as the web interface reads it (web/src/lib/windowLook.ts).
 */
export function lookFragment({ dark, oled, lang }: WindowLook): string {
  return `#theme=${dark ? 'dark' : 'light'}&lang=${lang}${oled ? '&oled=1' : ''}`;
}

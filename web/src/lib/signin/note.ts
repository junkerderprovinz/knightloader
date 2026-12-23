// The line the sign-in page shows after a sign-out, carried over the reload.
import { signIn } from './kit';

const KEY = 'kl-signin-note';

/** signOut ends this browser's session and reloads into the sign-in page, which says goodbye. */
export async function signOut(): Promise<void> {
  await signIn.logout();
  try {
    sessionStorage.setItem(KEY, 'bye');
  } catch {
    // Without storage the page just has no goodbye.
  }
  location.reload();
}

/** takeSignInNote reports, once, whether the page comes after a sign-out. */
export function takeSignInNote(): boolean {
  try {
    const note = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    return note === 'bye';
  } catch {
    return false;
  }
}

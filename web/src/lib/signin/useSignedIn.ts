import { useEffect, useState } from 'react';
import { signIn } from './kit';

/**
 * useSignedIn reports whether this browser came in through the sign-in, so it
 * has something to sign out of. With the sign-in turned off everyone counts as
 * signed in.
 */
export function useSignedIn(): boolean {
  const [signedIn, setSignedIn] = useState(false);
  useEffect(() => {
    const read = async () => {
      const [options, settings] = await Promise.all([signIn.options(), signIn.settings()]);
      const came = options.ok && !options.value.open && options.value.signedIn;
      setSignedIn(came && !(settings.ok && settings.value.signIn === false));
    };
    void read();
    return signIn.subscribe(() => void read());
  }, []);
  return signedIn;
}

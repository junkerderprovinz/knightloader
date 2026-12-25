import { useEffect } from 'react';
import { componentText } from '@glimstone/core';
import { PageHead } from '@glimstone/react/PageHead';
import { useLocation, useNavigate } from 'react-router-dom';
import { withBase } from '../lib/basePath';
import { useT, type TranslationKey } from '../lib/i18n';
import { IconGear } from '../lib/icons';
import { lastPlace, rememberPlace, usePhonePlaces } from '../lib/phonePlaces';
import { usePhoneLayout } from '../lib/phoneLayout';
import { EventBell } from './EventBell';
import { LogoMark } from './LogoMark';

const TITLES: Record<string, TranslationKey> = {
  '/': 'overview.title',
  '/downloads': 'downloads.title',
  '/collector': 'nav.collector',
  '/instances': 'instances.title',
  '/accounts': 'accounts.title',
};

/**
 * PhoneHead names the page where no rail does, and holds the event list and
 * the way to the settings. A page the bar has no place for leads back to the
 * place it was opened from. The settings pass their own `title`, and `back`
 * where that is another address.
 */
export function PhoneHead({ title, back }: { title?: string; back?: string }) {
  const { t, lang } = useT();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const phone = usePhoneLayout();
  const places = usePhonePlaces();
  const place = places.includes(pathname);
  useEffect(() => {
    if (place) rememberPlace(pathname);
  }, [place, pathname]);
  if (!phone) return null;

  const to = back ?? lastPlace(places);
  const way = place
    ? { logo: <LogoMark className="h-full w-full text-accent" />, settingsHref: withBase('/settings'), onSettings: () => navigate('/settings') }
    : { backHref: withBase(to), onBack: () => navigate(to) };
  return (
    <div className="mb-6 shrink-0">
      <PageHead
        title={title ?? t(TITLES[pathname] ?? 'overview.title')}
        sidebar={false}
        settingsGlyph={<IconGear />}
        text={componentText(lang).pageHead}
        {...way}
      >
        <EventBell head />
      </PageHead>
    </div>
  );
}

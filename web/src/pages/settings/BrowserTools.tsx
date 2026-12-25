import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { buildBookmarklet } from '../../lib/browserTools';
import { appAddress, withBase } from '../../lib/basePath';
import { ARCH_LABEL, desktopSlug, visitorArch, type Arch, type DesktopOS, type DesktopSlug } from '../../lib/desktopBuild';
import { fetchDeploymentInfo, fetchExtensionVersion, fetchHealth } from '../../lib/api';
import { copyToClipboard } from '../../lib/clipboard';
import { useInstallPrompt } from '../../lib/pwaInstall';
import { followExternal, openExternal } from '../../lib/external';
import { useT } from '../../lib/i18n';
import { qrMatrix } from '../../lib/qrmatrix';
import { openWindow } from '../../lib/windowStack';
import {
  ANDROID_SVG,
  FDROID_SVG,
  APPLE_SVG,
  DOCKER_SVG,
  FLATPAK_SVG,
  KNIGHTLOADER_LIT_SVG,
  KNIGHTLOADER_SVG,
  LINUX_SVG,
  PARLEYPORT_LIT_SVG,
  PARLEYPORT_SVG,
  PLAY_SVG,
  TRUENAS_SVG,
  UNRAID_SVG,
  WINDOWS_SVG,
  ZIP_SVG,
} from '../../lib/appMarks';
import { BrandMark, ReadmeButton, type ReadmePart } from '../../components/ReadmeButton';
import { QRCode } from '../../components/QRCode';
import { Button, Card, InfoBubble, SectionTitle } from '../../components/ui';
import { releaseTag } from '../../lib/versionCards';
import { RELAY_RUN_COMMAND } from './pairing/RelayCard';
import { IconInstall } from '../../lib/icons';

/**
 * BrowserTools is the Apps page (GlimStone's "The App tab"): every way to get
 * KnightLoader that the reader is not already using, as the download buttons
 * of the README and in their order: server or desktop, phone, extension. The
 * first card offers the form this build is not: the desktop app in a
 * container, a server in the desktop app. The bookmarklet, which the README
 * has no row for, comes last. The extension download is byte-identical
 * to the source, since it is set up with the connection phrase and holds no
 * address. The bookmarklet and the PWA share target land on /quickadd.
 */
export function BrowserTools() {
  const { t } = useT();
  const bookmarklet = buildBookmarklet(appAddress());
  const [copied, setCopied] = useState(false);
  const [copies, setCopies] = useState(0);
  useEffect(() => {
    if (!copied) return;
    const id = setTimeout(() => setCopied(false), 1800);
    return () => clearTimeout(id);
  }, [copied]);
  const [extensionVersion, setExtensionVersion] = useState<string | null>(null);
  const [deployment, setDeployment] = useState<string | null>(null);
  useEffect(() => {
    void fetchExtensionVersion()
      .then((v) => setExtensionVersion(v.version))
      .catch(() => {});
    void fetchDeploymentInfo()
      .then((d) => setDeployment(d.deployment))
      .catch(() => {});
  }, []);

  // A Chromium browser installs from its store listing where there is one,
  // else from the package, which each loads on its own extensions page with
  // the developer mode switch in its own place. Either way each gets a new
  // extension onto the toolbar its own way; one that stays off the toolbar
  // otherwise reads as a failed install. Brave's help does not say where its
  // switch is, so its step does not either.
  const chromiumHint = (store: Store, add: ReactNode, page: string, devMode: ReactNode, pin: ReactNode) =>
    STORE_URLS[store] ? (
      <ol className="list-decimal space-y-1 ps-4">
        <li>
          {store === 'Edge'
            ? t('settings.browsertools.installStoreOpenEdge')
            : t('settings.browsertools.installStoreOpenChrome')}
        </li>
        <li>{add}</li>
        <li>{pin}</li>
      </ol>
    ) : (
      <ol className="list-decimal space-y-1 ps-4">
        <li>{t('settings.browsertools.installChromiumStep1')}</li>
        <li>{t('settings.browsertools.installOpenPage', { page })}</li>
        <li>{devMode}</li>
        <li>{t('settings.browsertools.installChromiumStep4')}</li>
        <li>{pin}</li>
      </ol>
    );
  const topRight = t('settings.browsertools.installDevModeTopRight');
  const addTo = (browser: string) => t('settings.browsertools.installStoreAddChrome', { browser });
  const hints = {
    chrome: chromiumHint(
      'Chrome',
      addTo('Chrome'),
      'chrome://extensions',
      topRight,
      t('settings.browsertools.installPinPuzzle', { browser: 'Chrome' }),
    ),
    edge: chromiumHint(
      'Edge',
      t('settings.browsertools.installStoreGetEdge'),
      'edge://extensions',
      t('settings.browsertools.installDevModeLeft'),
      t('settings.browsertools.installPinEdge'),
    ),
    brave: chromiumHint(
      'Chrome',
      addTo('Brave'),
      'brave://extensions',
      t('settings.browsertools.installChromiumStep3'),
      t('settings.browsertools.installPinPuzzle', { browser: 'Brave' }),
    ),
    opera: chromiumHint(
      'Chrome',
      t('settings.browsertools.installStoreOpera'),
      'opera://extensions',
      topRight,
      t('settings.browsertools.installPinOpera'),
    ),
    vivaldi: chromiumHint(
      'Chrome',
      addTo('Vivaldi'),
      'vivaldi://extensions',
      topRight,
      t('settings.browsertools.installPinVivaldi'),
    ),
  };
  const firefoxHint = STORE_URLS.Firefox ? (
    <ol className="list-decimal space-y-1 ps-4">
      <li>{t('settings.browsertools.installStoreOpenFirefox')}</li>
      <li>{addTo('Firefox')}</li>
      <li>{t('settings.browsertools.installPinPuzzle', { browser: 'Firefox' })}</li>
    </ol>
  ) : (
    <ol className="list-decimal space-y-1 ps-4">
      <li>{t('settings.browsertools.installFirefoxStep1')}</li>
      <li>{t('settings.browsertools.installFirefoxStep2')}</li>
      <li>{t('settings.browsertools.installFirefoxStep3')}</li>
    </ol>
  );
  const installLabel = t('settings.browsertools.installLabel');
  const soon = t('settings.browsertools.soon');

  return (
    <div className="flex flex-col gap-10">
      {/* Nothing until the build is known, so the card for the other form
          never flashes up first. */}
      {deployment === 'desktop' ? <ServerCard /> : deployment !== null && <DesktopCard />}
      <PhoneCard />

      <Card hue={2} className="flex flex-col gap-4">
        {extensionVersion && <ReleaseVersion version={extensionVersion} />}
        <SectionTitle>{t('settings.browsertools.extensionTitle')}</SectionTitle>
        {/* A button for every browser, though Brave, Opera and Vivaldi share
            Chrome's listing. Each (i) holds the steps that install it. */}
        <div className="glim-readme-btn-rows">
          <ReadmeButton
            brand="chrome"
            parts={[chromiumPart('Chrome', 'Chrome')]}
            mark={<BrandMark svg={CHROME_SVG} lit={CHROME_LIT_SVG} />}
            hint={hints.chrome}
            hintLabel={installLabel}
            soonLabel={soon}
          />
          <ReadmeButton
            brand="edge"
            parts={[chromiumPart('Edge', 'Edge')]}
            mark={<BrandMark svg={EDGE_SVG} lit={EDGE_LIT_SVG} />}
            hint={hints.edge}
            hintLabel={installLabel}
            soonLabel={soon}
          />
          <ReadmeButton
            brand="brave"
            parts={[chromiumPart('Brave', 'Chrome')]}
            mark={<BrandMark svg={BRAVE_SVG} lit={BRAVE_LIT_SVG} />}
            hint={hints.brave}
            hintLabel={installLabel}
            soonLabel={soon}
          />
          <ReadmeButton
            brand="opera"
            parts={[chromiumPart('Opera', 'Chrome')]}
            mark={<BrandMark svg={OPERA_SVG} lit={OPERA_LIT_SVG} />}
            hint={hints.opera}
            hintLabel={installLabel}
            soonLabel={soon}
          />
          <ReadmeButton
            brand="vivaldi"
            parts={[chromiumPart('Vivaldi', 'Chrome')]}
            mark={<BrandMark svg={VIVALDI_SVG} lit={VIVALDI_LIT_SVG} />}
            hint={hints.vivaldi}
            hintLabel={installLabel}
            soonLabel={soon}
          />
          <ReadmeButton
            brand="firefox"
            parts={[
              {
                name: 'Firefox',
                sub: STORE_URLS.Firefox ? undefined : t('settings.browsertools.firefoxSub'),
                onClick: storeOr('Firefox', downloadXpi),
              },
            ]}
            mark={<BrandMark svg={FIREFOX_SVG} lit={FIREFOX_LIT_SVG} />}
            hint={firefoxHint}
            hintLabel={installLabel}
            soonLabel={soon}
          />
        </div>
      </Card>

      <Card hue={3} className="flex flex-col gap-4">
        <SectionTitle
          hint={
            <ol className="list-decimal space-y-1 ps-4">
              <li>{t('settings.browsertools.bookmarkletStep1')}</li>
              <li>{t('settings.browsertools.bookmarkletStep2')}</li>
              <li>{t('settings.browsertools.bookmarkletStep3')}</li>
            </ol>
          }
          hintLabel={[
            t('settings.browsertools.bookmarkletStep1'),
            t('settings.browsertools.bookmarkletStep2'),
            t('settings.browsertools.bookmarkletStep3'),
          ].join(' ')}
        >
          {t('settings.browsertools.bookmarkletTitle')}
        </SectionTitle>
        {/* A javascript: link, since only that can be dragged into a bookmarks
            bar. Its text becomes the bookmark's name, so it has no second line, and
            the logo is inline SVG because a drag that starts on an <img> takes
            the picture instead of the link. */}
        <div className="glim-readme-btn-rows">
          <ReadmeButton
            brand="knightloader"
            parts={[
              { name: 'KnightLoader', bookmarklet },
              {
                name: copied ? t('common.copied') : t('common.copy'),
                onClick: () =>
                  void copyToClipboard(bookmarklet).then((ok) => {
                    if (!ok) return;
                    setCopied(true);
                    setCopies((n) => n + 1);
                  }),
              },
            ]}
            mark={<BrandMark svg={KNIGHTLOADER_SVG} lit={KNIGHTLOADER_LIT_SVG} />}
            confirm={copies}
          />
        </div>
      </Card>
    </div>
  );
}

/**
 * PhoneCard offers the Android app, and installing this page as a web app as
 * the smaller second option. There is no iPhone build, so there is no App
 * Store button.
 */
function PhoneCard() {
  const { t } = useT();
  const { available: canInstall, promptInstall } = useInstallPrompt();
  // Safari never fires beforeinstallprompt, so iOS gets the Share-sheet steps.
  const iOS = /iphone|ipad|ipod/i.test(navigator.userAgent);
  const soon = t('settings.browsertools.soon');

  return (
    <Card hue={1} className="flex flex-col gap-4">
      <ReleaseVersion version={APP_VERSION} />
      <SectionTitle hint={t('settings.browsertools.phoneHint')}>{t('settings.browsertools.phoneTitle')}</SectionTitle>
      <div className="glim-readme-btn-rows">
        <ReadmeButton
          brand="play"
          parts={[{ name: t('settings.browsertools.storeAndroid'), href: APP_URLS.play }]}
          mark={<BrandMark svg={PLAY_SVG} />}
          soonLabel={soon}
        />
        <ReadmeButton
          brand="fdroid"
          data-new="fdroid"
          parts={[{ name: 'F-Droid', href: APP_URLS.fdroid }]}
          mark={<BrandMark svg={FDROID_SVG} />}
          soonLabel={soon}
        />
        <ApkButton />
      </div>
      {(canInstall || iOS) && (
        <div className="flex flex-col gap-2 pt-1">
          {/* The iOS steps sit in a bubble on the caption, shown only where the
              browser offers no Install button. */}
          <span className="flex items-center gap-1.5 text-xs font-semibold text-stone-textSub">
            {t('settings.browsertools.installPwaLabel')}
            {!canInstall && iOS && <InfoBubble tip={t('settings.browsertools.installIOS')} />}
          </span>
          {canInstall && (
            <div>
              <Button kind="secondary" icon={<IconInstall />} onClick={() => void promptInstall()}>
                {t('settings.browsertools.install')}
              </Button>
            </div>
          )}
        </div>
      )}
    </Card>
  );
}

/**
 * ApkButton is the APK with its QR code as a segment. The page is usually open
 * on a computer and the file is wanted on the phone, but a code cannot be
 * scanned inside a button this height, so the segment opens it in a window
 * over the button.
 */
function ApkButton() {
  const { t } = useT();
  const [qr, setQr] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const close = useCallback(() => setQr(false), []);
  const matrix = useMemo(() => qrMatrix(APP_URLS.apk), []);
  const label = t('settings.browsertools.qrCode');
  return (
    <div ref={box} className="inline-flex">
      <ReadmeButton
        brand="android"
        parts={[
          { name: 'Android', sub: 'APK', href: APP_URLS.apk },
          { name: label, label: `${label} APK`, onClick: () => setQr((open) => !open) },
        ]}
        mark={<BrandMark svg={ANDROID_SVG} />}
        markClass="glim-android-mark"
      />
      {qr && (
        <QrWindow anchor={box} label={label} onClose={close}>
          <QRCode matrix={matrix} label={APP_URLS.apk} size={168} />
        </QrWindow>
      )}
    </div>
  );
}

/**
 * QrWindow holds the code in a small window of its own, drawn into the body
 * because the button's unit clips everything inside its edge. It stands above
 * the button where there is room and below it where there is not. Escape, a
 * press elsewhere, a scroll and a resize close it, since the last two carry
 * the button away from it.
 */
function QrWindow({
  anchor,
  label,
  onClose,
  children,
}: {
  anchor: RefObject<HTMLDivElement | null>;
  label: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const win = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<{ left: number; top: number } | null>(null);

  useLayoutEffect(() => {
    const box = anchor.current?.getBoundingClientRect();
    const own = win.current;
    if (!box || !own) return;
    const margin = 8;
    const { offsetWidth: width, offsetHeight: height } = own;
    const above = box.top - margin - height >= margin;
    const left = Math.max(margin, Math.min(window.innerWidth - margin - width, box.right - width));
    setAt({ left, top: above ? box.top - margin - height : box.bottom + margin });
  }, [anchor]);

  useEffect(() => {
    const own = win.current;
    if (!own) return;
    const leave = openWindow(own, onClose);
    // A press on the segment is left to its own click, which closes the window.
    const onDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (own.contains(target) || anchor.current?.contains(target)) return;
      onClose();
    };
    document.addEventListener('pointerdown', onDown);
    window.addEventListener('scroll', onClose, true);
    window.addEventListener('resize', onClose);
    return () => {
      leave();
      document.removeEventListener('pointerdown', onDown);
      window.removeEventListener('scroll', onClose, true);
      window.removeEventListener('resize', onClose);
    };
  }, [anchor, onClose]);

  return createPortal(
    <div
      ref={win}
      role="dialog"
      aria-label={label}
      className="glim-fade fixed z-50 rounded-[var(--radius-card)] shadow-[var(--elevation)]"
      style={{ left: at?.left ?? 0, top: at?.top ?? 0, visibility: at ? 'visible' : 'hidden' }}
    >
      {children}
    </div>,
    document.body,
  );
}

/**
 * DesktopCard offers the desktop app to a reader in a container or a browser.
 * The Windows and Linux buttons give the build for this computer's
 * architecture, x64 where the browser does not tell, and the segment beside
 * each the other one. Where this instance runs a release, the buttons give the
 * desktop app of that release and the card names it; a build between two
 * releases offers the newest, whose number it cannot know.
 */
function DesktopCard() {
  const { t } = useT();
  const [arch, setArch] = useState<Arch>('x64');
  const [version, setVersion] = useState('');
  useEffect(() => {
    void visitorArch().then((found) => found && setArch(found));
    void fetchHealth()
      .then((h) => setVersion(h.version))
      .catch(() => {});
  }, []);
  const other: Arch = arch === 'x64' ? 'arm64' : 'x64';
  const tag = releaseTag(version);
  const release = RELEASE.test(tag) ? tag : '';
  // The build for this computer first, the other architecture as its segment,
  // which names only the architecture.
  const pair = (name: string, href: (a: Arch) => string): [ReadmePart, ReadmePart] => [
    { name, sub: ARCH_LABEL[arch], href: href(arch) },
    { name: ARCH_LABEL[other], label: `${name} ${ARCH_LABEL[other]}`, href: href(other) },
  ];
  const parts = (os: DesktopOS, name: string) => pair(name, (a) => desktopDownload(desktopSlug(os, a), release));

  return (
    <Card hue={0} className="flex flex-col gap-4">
      <SectionTitle
        hint={
          <>
            <span className="block">{t('settings.browsertools.desktopHint')}</span>
            <span className="mt-1.5 block">{t('settings.browsertools.desktopArchHint')}</span>
          </>
        }
        hintLabel={`${t('settings.browsertools.desktopHint')} ${t('settings.browsertools.desktopArchHint')}`}
      >
        {t('settings.browsertools.desktopTitle')}
      </SectionTitle>
      {release && <ReleaseVersion version={release.slice(1)} />}
      <div className="glim-readme-btn-rows">
        <ReadmeButton
          brand="windows"
          data-new="desktop-installers"
          parts={parts('windows', 'Windows')}
          mark={<BrandMark svg={WINDOWS_SVG} />}
          markClass="glim-windows-mark"
        />
        <ReadmeButton
          brand="apple"
          parts={[{ name: 'macOS', sub: t('settings.browsertools.macosSub'), href: desktopDownload('macos-universal', release) }]}
          mark={<BrandMark svg={APPLE_SVG} />}
        />
        <ReadmeButton brand="linux" parts={parts('linux', 'Linux')} mark={<BrandMark svg={LINUX_SVG} />} />
        <ReadmeButton
          brand="linux"
          data-new="appimage"
          parts={pair('AppImage', (a) => linuxPackage(a, release, 'AppImage'))}
          mark={<BrandMark svg={LINUX_SVG} />}
        />
        <ReadmeButton
          brand="flatpak"
          data-new="flatpak"
          parts={pair('Flatpak', (a) => linuxPackage(a, release, 'flatpak'))}
          mark={<BrandMark svg={FLATPAK_SVG} />}
          markClass="glim-flatpak-mark"
        />
      </div>
    </Card>
  );
}

/**
 * ServerCard offers the desktop app's reader a server install: Unraid's
 * Community Applications, the TrueNAS app catalog, the container image and the
 * source code, and ParleyPort for those who run their own relay.
 */
function ServerCard() {
  const { t } = useT();
  const soon = t('settings.browsertools.soon');
  const [version, setVersion] = useState('');
  useEffect(() => {
    void fetchHealth()
      .then((h) => setVersion(h.version))
      .catch(() => {});
  }, []);

  const command = dockerRun();
  const docker = useCopy(command);
  const relay = useCopy(RELAY_RUN_COMMAND);
  // The source of the running version where it is a release, the newest
  // otherwise.
  const tag = releaseTag(version);
  const zip = RELEASE.test(tag)
    ? `${REPO_URL}/archive/refs/tags/${tag}.zip`
    : `${REPO_URL}/archive/refs/heads/main.zip`;

  return (
    <Card hue={0} className="flex flex-col gap-4">
      <SectionTitle hint={t('settings.browsertools.serverHint')}>{t('settings.browsertools.serverTitle')}</SectionTitle>
      <div className="glim-readme-btn-rows">
        <ReadmeButton
          brand="unraid"
          parts={[{ name: 'Unraid', sub: t('settings.browsertools.unraidSub'), href: UNRAID_CA_URL }]}
          mark={<BrandMark svg={UNRAID_SVG} />}
          soonLabel={soon}
        />
        <ReadmeButton
          brand="truenas"
          parts={[{ name: 'TrueNAS', sub: t('settings.browsertools.truenasSub'), href: TRUENAS_CATALOG_URL }]}
          mark={<BrandMark svg={TRUENAS_SVG} />}
          markClass="glim-truenas-mark"
        />
        {/* The second line says what a click does, and says "Copied" for a
            moment after one. */}
        <ReadmeButton
          brand="docker"
          parts={[
            {
              name: 'Docker',
              sub: docker.copied ? t('common.copied') : t('settings.browsertools.dockerSub'),
              onClick: docker.copy,
            },
          ]}
          mark={<BrandMark svg={DOCKER_SVG} />}
          markClass="glim-docker-mark"
          note={docker.copied}
          confirm={docker.copies}
          hint={
            <>
              <span className="block">{t('settings.browsertools.dockerHint')}</span>
              <code dir="ltr" className="mt-1.5 block font-mono text-meta [overflow-wrap:anywhere]">
                {command}
              </code>
            </>
          }
          hintLabel={t('settings.browsertools.dockerHint')}
        />
        <ReadmeButton
          brand="zip"
          parts={[{ name: t('settings.browsertools.sourceCode'), sub: t('settings.browsertools.zipArchive'), href: zip }]}
          mark={<BrandMark svg={ZIP_SVG} />}
        />
        <ReadmeButton
          brand="parleyport"
          parts={[
            {
              name: 'ParleyPort',
              sub: relay.copied ? t('common.copied') : t('settings.browsertools.parleyportSub'),
              onClick: relay.copy,
            },
          ]}
          mark={<BrandMark svg={PARLEYPORT_SVG} lit={PARLEYPORT_LIT_SVG} />}
          note={relay.copied}
          confirm={relay.copies}
          hint={
            <>
              <span className="block">{t('settings.browsertools.parleyportHint')}</span>
              <code dir="ltr" className="mt-1.5 block font-mono text-meta [overflow-wrap:anywhere]">
                {RELAY_RUN_COMMAND}
              </code>
            </>
          }
          hintLabel={t('settings.browsertools.parleyportHint')}
        />
      </div>
    </Card>
  );
}

/**
 * useCopy copies a command on a click and says "Copied" on the button's second
 * line for a moment after one; `copies` pulses the unit once per copy.
 */
function useCopy(text: string) {
  const [copied, setCopied] = useState(false);
  const [copies, setCopies] = useState(0);
  useEffect(() => {
    if (!copied) return;
    const id = setTimeout(() => setCopied(false), 1800);
    return () => clearTimeout(id);
  }, [copied]);
  const copy = () =>
    void copyToClipboard(text).then((ok) => {
      if (!ok) return;
      setCopied(true);
      setCopies((n) => n + 1);
    });
  return { copied, copies, copy };
}

const REPO_URL = 'https://github.com/junkerderprovinz/knightloader';

// The app this build offers is the version mobile/app.json names when the page
// is built (vite.config.ts), and the APK tile fetches exactly that release's
// file, so the card's number is the app the tile gives. /releases/latest/ is
// whatever was released last, which this build cannot know.
// check-version-sources.mjs holds both ends. An empty listing URL turns its
// tile into one that is still to come.
const APP_VERSION = __MOBILE_VERSION__;

const APP_URLS = {
  play: '',
  fdroid: 'https://f-droid.org/packages/knightloader.halleluja.design/',
  apk: `${REPO_URL}/releases/download/v${APP_VERSION}/knightloader-v${APP_VERSION}-android.apk`,
};

const UNRAID_CA_URL = '';
const TRUENAS_CATALOG_URL = 'https://apps.truenas.com/catalog/knightloader_community/';

/** A tag that names a published release, as against a preview or branch stamp. */
const RELEASE = /^v\d+\.\d+\.\d+$/;

/**
 * desktopDownload is the file the README's button for slug leads to, which
 * release.yml attaches to every release under a name without a version: the
 * installer, or the zipped app for macOS, which has none. It is that of the
 * release tagged `release`, or of the newest one where there is no tag to name.
 * The Windows and Linux zips stay in the release for the updater.
 */
function desktopDownload(slug: DesktopSlug, release: string): string {
  const from = release ? `download/${release}` : 'latest/download';
  const file =
    slug === 'macos-universal' ? `${slug}.zip` : slug.startsWith('windows') ? `${slug}-installer.exe` : `${slug}-installer`;
  return `${REPO_URL}/releases/${from}/knightloader-${file}`;
}

/** The Flatpak or the AppImage of the release tagged `release`, or of the newest one. */
function linuxPackage(arch: Arch, release: string, ext: 'flatpak' | 'AppImage'): string {
  const from = release ? `download/${release}` : 'latest/download';
  return `${REPO_URL}/releases/${from}/knightloader-${desktopSlug('linux', arch)}.${ext}`;
}

/** The README's docker run on one line, in the reader's own time zone. */
function dockerRun(): string {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return (
    'docker run -d --name knightloader --restart unless-stopped -p 8749:8749 ' +
    '-v /path/to/appdata:/data -v /path/to/downloads:/data/downloads -v /path/to/watch:/watch ' +
    `-e TZ=${zone} ghcr.io/junkerderprovinz/knightloader:latest`
  );
}

/**
 * ReleaseVersion links a version to its release page, in the card's top corner
 * opposite the title, so a card with a version keeps its buttons where every
 * other card has them. A stamp that is not a plain three-part version shows
 * without a link.
 */
function ReleaseVersion({ version }: { version: string }) {
  const corner = 'glim-num absolute end-5 top-1 text-meta leading-[15px] text-stone-textMuted';
  if (!/^\d+\.\d+\.\d+$/.test(version)) return <span className={corner}>{version}</span>;
  return (
    <a
      href={`${REPO_URL}/releases/tag/v${version}`}
      target="_blank"
      rel="noreferrer noopener"
      onClick={followExternal}
      className={`${corner} no-underline hover:text-stone-text`}
    >
      {version}
    </a>
  );
}

type Store = 'Chrome' | 'Edge' | 'Firefox';

/** Store listings. Brave, Opera and Vivaldi install from the Chrome Web Store. */
const STORE_URLS: Record<Store, string> = {
  Chrome: 'https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf',
  Edge: 'https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl',
  Firefox: 'https://addons.mozilla.org/addon/knightloader/',
};

/** storeOr opens the store listing once one exists, else downloads the package. */
function storeOr(store: Store, fallback: () => void): () => void {
  const url = STORE_URLS[store];
  return url ? () => openExternal(url) : fallback;
}

/**
 * chromiumPart is a Chromium browser's button: its store listing once there is
 * one, else the ZIP that every Chromium browser loads.
 */
function chromiumPart(name: string, store: Store): ReadmePart {
  return { name, sub: STORE_URLS[store] ? undefined : 'ZIP', onClick: storeOr(store, downloadZip) };
}

function downloadZip() {
  window.location.href = withBase('/api/browser-extension.zip');
}

function downloadXpi() {
  window.location.href = withBase('/api/browser-extension.xpi');
}

// The browsers' marks carry kl-<name>- ids, apart from the glim- ids of the
// marks in lib/appMarks.ts.
const CHROME_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 190 190"><linearGradient id="kl-chrome-d" x1="28.3" x2="80.8" y1="75" y2="44.4" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#a52714" stop-opacity=".6"/><stop offset=".7" stop-color="#a52714" stop-opacity="0"/></linearGradient><linearGradient id="kl-chrome-f" x1="109.9" x2="51.5" y1="164.5" y2="130.3" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#055524" stop-opacity=".4"/><stop offset=".3" stop-color="#055524" stop-opacity="0"/></linearGradient><linearGradient id="kl-chrome-h" x1="121.9" x2="136.6" y1="49.8" y2="114.1" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#ea6100" stop-opacity=".3"/><stop offset=".7" stop-color="#ea6100" stop-opacity="0"/></linearGradient><radialGradient id="kl-chrome-a" cx="91.2" cy="55" r="84.1" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#3e2723" stop-opacity=".2"/><stop offset="1" stop-color="#3e2723" stop-opacity="0"/></radialGradient><radialGradient href="#kl-chrome-a" id="kl-chrome-i" cx="20.9" cy="47.5" r="78"/><radialGradient id="kl-chrome-j" cx="94.8" cy="95.1" r="87.9" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#263238" stop-opacity=".2"/><stop offset="1" stop-color="#263238" stop-opacity="0"/></radialGradient><radialGradient id="kl-chrome-k" cx="33.3" cy="31" r="176.8" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity=".1"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></radialGradient><clipPath id="kl-chrome-b"><circle cx="95" cy="95" r="88"/></clipPath><g clip-path="url(#kl-chrome-b)"><use href="#kl-chrome-c" fill="#db4437"/><use href="#kl-chrome-c" fill="url(#kl-chrome-d)"/><use href="#kl-chrome-e" fill="#0f9d58"/><use href="#kl-chrome-e" fill="url(#kl-chrome-f)"/><use href="#kl-chrome-g" fill="#ffcd40"/><use href="#kl-chrome-g" fill="url(#kl-chrome-h)"/><g fill-opacity=".1"><path fill="#3e2723" d="M61.3 114.7 21 47.4l39 67.8z"/><path fill="#263238" d="m128.8 116.3-.8-.4-37.3 67 38.3-67z"/></g><path id="kl-chrome-e" d="M7 183h83.8l39-39v-29H60.2L7 23.5z"/><path id="kl-chrome-g" d="m95 55 34.6 60L91 183h92V55z"/><path id="kl-chrome-c" d="M21 7v108h39.4L95 55h88V7z"/><path fill="url(#kl-chrome-a)" d="M95 55v21l78.4-21z"/><path fill="url(#kl-chrome-i)" d="m21 47.5 57.2 57.2L60.4 115z"/><path fill="url(#kl-chrome-j)" d="m90.8 183 21-78.3 17.8 10.3z"/><circle cx="95" cy="95" r="40" fill="#f1f1f1"/><circle cx="95" cy="95" r="32" fill="#4285f4"/><circle cx="95" cy="95" r="88" fill="url(#kl-chrome-k)"/><g fill="#3e2723" fill-opacity=".1"><path fill="#fff" d="M129.6 115a40 40 0 0 1-69.2 0L7 24.5 60.4 116a40 40 0 0 0 69.2 0z"/><path d="M96 55h-.5a40 40 0 1 1 0 80h.5c22 0 40-18 40-40s-18-40-40-40m-1 127a88 88 0 0 0 88-87.5v.5A88 88 0 0 1 7 95v-.5A88 88 0 0 0 95 182"/><g fill-opacity=".2"><path fill="#fff" d="M130 116.3a39.3 39.3 0 0 0 3.4-32 38 38 0 0 1-3.8 30.7L92 183l38.2-66.5zM95 8a88 88 0 0 1 88 87.5V95A88 88 0 0 0 7 95v.5A88 88 0 0 1 95 8"/><path d="M95 54c-22 0-40 18-40 40v1c0-22 18-40 40-40h88v-1z"/></g></g></g></svg>';

const EDGE_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="1000 1000 25599.6 25600"><linearGradient id="kl-edge-a" gradientUnits="userSpaceOnUse"/><linearGradient href="#kl-edge-a" id="kl-edge-d" x1="6870" x2="24704" y1="18705" y2="18705"><stop offset="0" stop-color="#0c59a4"/><stop offset="1" stop-color="#114a8b"/></linearGradient><linearGradient href="#kl-edge-a" id="kl-edge-g" x1="16272" x2="5133" y1="10968" y2="23102"><stop offset="0" stop-color="#1b9de2"/><stop offset=".16" stop-color="#1595df"/><stop offset=".67" stop-color="#0680d7"/><stop offset="1" stop-color="#0078d4"/></linearGradient><radialGradient href="#kl-edge-a" id="kl-edge-e" cx="16720" cy="18747" r="9538"><stop offset=".72" stop-opacity="0"/><stop offset=".95" stop-opacity=".53"/><stop offset="1"/></radialGradient><radialGradient href="#kl-edge-a" id="kl-edge-h" cx="7130" cy="19866" r="14324" gradientTransform="matrix(.14843 -.98892 .79688 .1196 -8759 25542)"><stop offset=".76" stop-opacity="0"/><stop offset=".95" stop-opacity=".5"/><stop offset="1"/></radialGradient><radialGradient href="#kl-edge-a" id="kl-edge-j" cx="2523" cy="4680" r="20243" gradientTransform="matrix(-.03715 .99931 -2.12836 -.07913 13579 3530)"><stop offset="0" stop-color="#35c1f1"/><stop offset=".11" stop-color="#34c1ed"/><stop offset=".23" stop-color="#2fc2df"/><stop offset=".31" stop-color="#2bc3d2"/><stop offset=".67" stop-color="#36c752"/></radialGradient><radialGradient href="#kl-edge-a" id="kl-edge-k" cx="24247" cy="7758" r="9734" gradientTransform="matrix(.28109 .95968 -.78353 .22949 24510 -16292)"><stop offset="0" stop-color="#66eb6e"/><stop offset="1" stop-color="#66eb6e" stop-opacity="0"/></radialGradient><path id="kl-edge-b" d="M24105 20053a9345 9345 0 0 1-1053 472 10202 10202 0 0 1-3590 646c-4732 0-8855-3255-8855-7432 0-1175 680-2193 1643-2729-4280 180-5380 4640-5380 7253 0 7387 6810 8137 8276 8137 791 0 1984-230 2704-456l130-44a12834 12834 0 0 0 6660-5282c220-350-168-757-535-565"/><path id="kl-edge-f" d="M11571 25141a7913 7913 0 0 1-2273-2137 8145 8145 0 0 1-1514-4740 8093 8093 0 0 1 3093-6395 8082 8082 0 0 1 1373-859c312-148 846-414 1554-404a3236 3236 0 0 1 2569 1297 3184 3184 0 0 1 636 1866c0-21 2446-7960-8005-7960-4390 0-8004 4166-8004 7820 0 2319 538 4170 1212 5604a12833 12833 0 0 0 7684 6757 12795 12795 0 0 0 3908 610c1414 0 2774-233 4045-656a7575 7575 0 0 1-6278-803"/><path id="kl-edge-i" d="M16231 15886c-80 105-330 250-330 566 0 260 170 512 472 723 1438 1003 4149 868 4156 868a5954 5954 0 0 0 3027-839 6147 6147 0 0 0 1133-850 6180 6180 0 0 0 1910-4437c26-2242-796-3732-1133-4392-2120-4141-6694-6525-11668-6525-7011 0-12703 5635-12798 12620 47-3654 3679-6605 7996-6605 350 0 2346 34 4200 1007 1634 858 2490 1894 3086 2921 618 1067 728 2415 728 2952s-271 1333-780 1990z"/><use href="#kl-edge-b" fill="url(#kl-edge-d)"/><use href="#kl-edge-b" fill="url(#kl-edge-e)" opacity=".35"/><use href="#kl-edge-f" fill="url(#kl-edge-g)"/><use href="#kl-edge-f" fill="url(#kl-edge-h)" opacity=".4"/><use href="#kl-edge-i" fill="url(#kl-edge-j)"/><use href="#kl-edge-i" fill="url(#kl-edge-k)"/></svg>';

const BRAVE_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" id="kl-brave-Layer_1" x="0" y="0" viewBox="37.6 0 436.7 511.9"><linearGradient id="kl-brave-SVGID_1_" x1="206.078" x2="642.662" y1="128.75" y2="128.75" gradientTransform="matrix(1 0 0 -1 -168.37 384.75)" gradientUnits="userSpaceOnUse"><stop offset="0" style="stop-color:#f1562b"/><stop offset=".3" style="stop-color:#f1542b"/><stop offset=".41" style="stop-color:#f04d2a"/><stop offset=".49" style="stop-color:#ef4229"/><stop offset=".5" style="stop-color:#ef4029"/><stop offset=".56" style="stop-color:#e83e28"/><stop offset=".67" style="stop-color:#e13c26"/><stop offset="1" style="stop-color:#df3c26"/></linearGradient><path d="m474.3 165.6-15.8-42.9 11-24.6c1.4-3.2.7-6.9-1.7-9.4l-29.9-30.2c-13.1-13.3-32.6-17.8-50.2-11.7l-8.4 2.9L333.7.4 256.3 0h-.5L178 .6l-45.6 49.8-8.1-2.9c-17.7-6.2-37.4-1.6-50.6 11.8L43.3 90.1c-2 2-2.5 4.9-1.4 7.5l11.4 25.5-15.7 42.8 10.2 38.6 46.3 176.1c5.3 20.3 17.6 38.1 34.7 50.2 0 0 56.2 39.7 111.7 75.7 9 7.2 21.9 7.2 30.9 0 62.3-40.8 111.6-75.8 111.6-75.8 17.1-12.2 29.3-30 34.7-50.2l46.1-176.2z" style="fill:url(#kl-brave-SVGID_1_)"/><path d="M268.8 317.4c-3-1.3-6-2.4-9.1-3.3h-5.5c-3.1.9-6.2 2-9.1 3.3l-13.8 5.7c-4.4 1.8-11.4 5.1-15.6 7.2l-25.4 13.2c-2.5.8-3.9 3.6-3.1 6.1.4 1.3 1.3 2.3 2.5 2.9l22.1 15.6c3.9 2.7 10 7.5 13.6 10.8l6.2 5.3c3.6 3.1 9.4 8.2 13 11.4l5.9 5.2c3.8 3.1 9.2 3.1 13 0l6.2-5.4 13-11.3 6.2-5.5c3.6-3.1 9.7-7.9 13.5-10.8l22.1-15.8c2.4-1.1 3.4-4 2.3-6.4-.6-1.2-1.6-2.1-2.9-2.5l-25.4-12.9c-4.2-2.2-11.3-5.4-15.7-7.2z" fill="#fff"/><path d="m425.2 175.2.7-2.3c0-3.1-.1-6.1-.6-9.2-2.1-5.4-4.9-10.6-8.2-15.4l-14.4-21.1c-2.7-3.9-7.2-10.2-10.2-13.9l-19.2-24.1c-1.8-2.3-3.7-4.6-5.7-6.7h-.4s-3.9.7-8.5 1.6l-29.4 5.7-12.9 2.5c-4.3.2-8.6-.4-12.6-1.8L280.6 83c-4.5-1.5-12-3.6-16.6-4.6q-7.35-.75-14.7 0c-4.6 1.1-12.1 3.2-16.6 4.6l-23.2 7.5c-4 1.4-8.3 2-12.6 1.8L184 90l-29.4-5.6c-4.7-.9-8.5-1.6-8.5-1.6h-.4c-2 2.1-4 4.3-5.7 6.7l-19.2 24.1c-2.9 3.6-7.6 10-10.2 13.9l-14.4 21.1c-2.5 3.6-4.7 7.4-6.8 11.3-1.2 4.3-1.9 8.8-1.9 13.3l.7 2.3c.3 1.5.8 2.9 1.3 4.3 3 3.6 8.1 9.5 11.3 13l50.2 53.4c3.4 4 4.4 9.5 2.5 14.4l-8.2 19.5c-1.9 5.2-2 10.8-.4 16l1.7 4.5c2.7 7.3 7.3 13.8 13.4 18.8l7.9 6.4c4.2 3 9.6 3.7 14.4 1.7l28.1-13.4c5.2-2.6 10-5.8 14.4-9.5l22.5-20.3c3.7-3.3 4-9 .6-12.7l-.2-.2-50.7-34.2c-4-2.8-5.3-8.1-3.1-12.5l19.7-37c2.3-4.6 2.6-9.8 1-14.7-2.4-4.6-6.4-8.1-11.2-10.1l-61.6-23.3c-4.4-1.7-4.2-3.6.5-3.9l36.2-3.6c5.7-.4 11.4.1 16.9 1.5l31.5 8.8c4.6 1.4 7.5 6 6.7 10.8l-12.4 67.6c-.8 3.7-1 7.6-.6 11.4.5 1.6 4.7 3.6 9.4 4.7l19.2 4.1c5.6 1 11.3 1 16.9 0l17.3-3.9c4.6-1 8.8-3.2 9.4-4.8.4-3.8.2-7.7-.6-11.4l-12.5-67.6c-.8-4.8 2.1-9.4 6.7-10.8l31.5-8.8c5.5-1.4 11.2-1.9 16.9-1.5l36.2 3.4c4.7.4 5 2.2.5 3.9l-61.6 23.4c-4.8 2-8.7 5.6-11.2 10.1-1.6 4.8-1.3 10.1 1 14.7l19.7 37c2.2 4.3.9 9.6-3.1 12.5l-50.7 34.2c-3.4 3.6-3.3 9.3.3 12.7l.2.2 22.5 20.3c4.4 3.7 9.2 6.9 14.4 9.5l28.1 13.3c4.8 1.9 10.2 1.3 14.4-1.8l7.9-6.5c6.1-5 10.7-11.4 13.4-18.8l1.7-4.5c1.6-5.2 1.5-10.9-.4-16l-8.3-19.5c-1.8-4.9-.8-10.4 2.5-14.4l50.2-53.5c3.3-3.6 8.3-9.3 11.3-13 .5-1.3 1-2.7 1.4-4.2" fill="#fff"/></svg>';

const OPERA_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512"><g transform="scale(.048)"><linearGradient id="kl-opera-a" x1="112824.305" x2="112824.305" y1="-50348.805" y2="-60686.363" gradientTransform="matrix(.048 0 0 -.048 -971.833 -2242.833)" gradientUnits="userSpaceOnUse"><stop offset=".3" style="stop-color:#ff1b2d"/><stop offset=".438" style="stop-color:#fa1a2c"/><stop offset=".594" style="stop-color:#ed1528"/><stop offset=".758" style="stop-color:#d60e21"/><stop offset=".927" style="stop-color:#b70519"/><stop offset="1" style="stop-color:#a70014"/></linearGradient><path d="M3577.6 8339.2c-589.9-696.5-971.7-1724.8-997.3-2880v-251.7c25.6-1155.2 407.5-2183.5 997.3-2880C4343.5 1334.4 5480.5 704 6749.9 704c780.8 0 1512.5 238.9 2137.6 653.9C7948.8 517.3 6711.5 5.3 5353.6 0h-20.3C2388.3 0 0 2388.3 0 5333.3c0 2860.8 2251.7 5194.7 5079.5 5326.9 84.3 4.3 168.5 6.4 253.9 6.4 1365.3 0 2611.2-513.1 3554.1-1356.8-625.1 413.9-1355.7 652.8-2137.6 652.8-1269.4.1-2406.4-630.3-3172.3-1623.4" style="fill:url(#kl-opera-a)"/><linearGradient id="kl-opera-b" x1="168624.297" x2="168624.297" y1="-63042.582" y2="-72185.563" gradientTransform="matrix(.048 0 0 -.048 -971.833 -2242.833)" gradientUnits="userSpaceOnUse"><stop offset="0" style="stop-color:#9c0000"/><stop offset=".7" style="stop-color:#ff4b4b"/></linearGradient><path d="M3577.6 2327.5c489.6-578.1 1121.1-925.9 1812.3-925.9 1553.1 0 2810.7 1760 2810.7 3931.7S6941.9 9265.1 5389.9 9265.1c-690.1 0-1322.7-348.8-1812.3-925.9 765.9 993.1 1902.9 1623.5 3172.3 1623.5 780.8 0 1512.5-238.9 2137.6-652.8 1092.3-977.1 1779.2-2396.8 1779.2-3976.5s-686.9-2999.5-1779.2-3975.5C8262.4 942.9 7531.7 704 6749.9 704c-1269.4 0-2406.4 630.4-3172.3 1623.5" style="fill:url(#kl-opera-b)"/></g></svg>';

const VIVALDI_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1900 1900"><path fill="#ef3939" d="M944 1830c386 0 600 0 740-140s140-354 140-740 0-600-140-740S1330 70 944 70s-600 0-740 140S64 564 64 950s0 600 140 740 354 140 740 140"/><linearGradient id="kl-vivaldi-a" x1="61.24" x2="145.33" y1="37.94" y2="183.58" gradientUnits="userSpaceOnUse"><stop offset="0" stop-opacity=".2"/><stop offset=".79" stop-opacity=".05"/></linearGradient><path fill="url(#kl-vivaldi-a)" d="M151.6 62.4A66 66 0 0 0 30.5 78a65.57 65.57 0 0 0 6.8 50.4c.1.2.2.4.4.6l31 53.8 25.5.2c17.1 0 30.9 0 42.2-1.2 14-1.5 24.1-5 31.9-12.8 11.3-11.3 13.5-27.6 13.9-53.8z" transform="scale(10)"/><path fill="#fff" d="M1407 484a657.9 657.9 0 0 0-932 0 660.9 660.9 0 0 0 0 933 657.9 657.9 0 0 0 932 0 660.9 660.9 0 0 0 0-933m-39 304-326 567c-20 35-49 56-90 59-45 3-80-16-103-55L519 786c-42-73 5-162 89-166 44-2 78 18 101 57 31 52 61 105 91 158l66 114c33 55 80 85 144 89 90 5 174-60 185-156 1-7 1-14 2-18 0-31-6-57-19-82-34-68 2-143 75-160 60-13 121 31 129 91 4 27-1 52-14 75"/></svg>';

const FIREFOX_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="8.06 -0.07 495.87 512.11"><g transform="translate(.697 .72)scale(.98198)"><linearGradient id="kl-firefox-a" x1="470.559" x2="50.986" y1="438.589" y2="33.772" gradientTransform="matrix(.982 0 0 -.982 -1.496 510.756)" gradientUnits="userSpaceOnUse"><stop offset=".048" style="stop-color:#fff44f"/><stop offset=".111" style="stop-color:#ffe847"/><stop offset=".225" style="stop-color:#ffc830"/><stop offset=".368" style="stop-color:#ff980e"/><stop offset=".401" style="stop-color:#ff8b16"/><stop offset=".462" style="stop-color:#ff672a"/><stop offset=".534" style="stop-color:#ff3647"/><stop offset=".705" style="stop-color:#e31587"/></linearGradient><path d="M494.1 174.3c-11-26.4-33.3-55-50.7-64 12.4 24.1 21.1 50 25.6 76.7v.4c-28.6-71.2-77-100-116.6-162.5-2-3.2-4-6.3-6-9.7-1.1-1.9-2-3.6-2.8-5.2-1.6-3.2-2.9-6.5-3.8-10 0-.3-.2-.6-.6-.7h-.5l-.1.1s-.1.1-.2.1l.1-.2c-63.5 37.2-85 106-87 140.4-25.4 1.7-49.6 11.1-69.6 26.8-2.1-1.8-4.3-3.4-6.5-4.9-5.8-20.2-6-41.5-.7-61.8-23.3 11.3-44 27.3-60.8 47h-.1c-10-12.7-9.3-54.6-8.7-63.3q-4.5 1.8-8.4 4.5c-8.8 6.3-17.1 13.4-24.7 21.2-8.7 8.8-16.6 18.3-23.6 28.3-16.2 23-27.8 49-33.9 76.6l-.3 1.7c-.5 2.2-2.2 13.4-2.5 15.8 0 .2 0 .4-.1.6C9.4 243.7 8 255.3 7.5 267v1.3c.2 139.6 113.6 252.5 253.2 252.3 122.8-.2 227.7-88.6 248.6-209.6.4-3.3.8-6.5 1.1-9.8 5.3-43-.3-86.6-16.3-126.9M202.8 372.2c1.2.6 2.3 1.2 3.5 1.7l.2.1c-1.2-.6-2.4-1.2-3.7-1.8m266.3-184.6v-.2z" style="fill:url(#kl-firefox-a)"/><radialGradient id="kl-firefox-b" cx="-7667.514" cy="9141.38" r="526.888" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".129" style="stop-color:#ffbd4f"/><stop offset=".186" style="stop-color:#ffac31"/><stop offset=".247" style="stop-color:#ff9d17"/><stop offset=".283" style="stop-color:#ff980e"/><stop offset=".403" style="stop-color:#ff563b"/><stop offset=".467" style="stop-color:#ff3750"/><stop offset=".71" style="stop-color:#f5156c"/><stop offset=".782" style="stop-color:#eb0878"/><stop offset=".86" style="stop-color:#e50080"/></radialGradient><path d="M494.1 174.3c-11-26.4-33.3-55-50.7-64 12.4 24.1 21.1 50 25.6 76.7v.5c19.5 55.7 16.7 116.9-7.9 170.6-29 62.2-99.1 125.9-208.8 122.7-118.5-3.4-223-91.4-242.5-206.6-3.6-18.2 0-27.4 1.8-42.2-2.4 11.5-3.8 23.1-4.1 34.9v1.3c.2 139.6 113.6 252.5 253.2 252.3 122.9-.1 227.7-88.5 248.7-209.5.4-3.3.8-6.5 1.1-9.8 5.2-43-.4-86.6-16.4-126.9" style="fill:url(#kl-firefox-b)"/><radialGradient id="kl-firefox-c" cx="-7866.73" cy="8922.242" r="526.888" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".3" style="stop-color:#960e18"/><stop offset=".351" style="stop-color:#b11927;stop-opacity:.74"/><stop offset=".435" style="stop-color:#db293d;stop-opacity:.343"/><stop offset=".497" style="stop-color:#f5334b;stop-opacity:9.400000e-02"/><stop offset=".53" style="stop-color:#ff3750;stop-opacity:0"/></radialGradient><path d="M494.1 174.3c-11-26.4-33.3-55-50.7-64 12.4 24.1 21.1 50 25.6 76.7v.5c19.5 55.7 16.7 116.9-7.9 170.6-29 62.2-99.1 125.9-208.8 122.7-118.5-3.4-223-91.4-242.5-206.6-3.6-18.2 0-27.4 1.8-42.2-2.4 11.5-3.8 23.1-4.1 34.9v1.3c.2 139.6 113.6 252.5 253.2 252.3 122.9-.1 227.7-88.5 248.7-209.5.4-3.3.8-6.5 1.1-9.8 5.2-43-.4-86.6-16.4-126.9" style="fill:url(#kl-firefox-c)"/><radialGradient id="kl-firefox-d" cx="-7800.325" cy="9260.909" r="381.667" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".132" style="stop-color:#fff44f"/><stop offset=".252" style="stop-color:#ffdc3e"/><stop offset=".506" style="stop-color:#ff9d12"/><stop offset=".526" style="stop-color:#ff980e"/></radialGradient><path d="M371.3 204c.5.4 1.1.8 1.6 1.2-6.3-11.3-14.3-21.6-23.5-30.6C270.8 96 328.8 4.2 338.5-.5l.1-.1c-63.5 37.2-85 106-87 140.4 2.9-.2 5.9-.4 8.9-.4 45.9 0 88.2 24.7 110.8 64.6" style="fill:url(#kl-firefox-d)"/><radialGradient id="kl-firefox-e" cx="-7926.495" cy="8782.792" r="250.858" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".353" style="stop-color:#3a8ee6"/><stop offset=".472" style="stop-color:#5c79f0"/><stop offset=".669" style="stop-color:#9059ff"/><stop offset="1" style="stop-color:#c139e6"/></radialGradient><path d="M260.7 219.7c-.4 6.3-22.6 28-30.4 28-71.9 0-83.5 43.5-83.5 43.5 3.2 36.6 28.7 66.8 59.5 82.7 1.4.7 2.8 1.4 4.3 2 2.5 1.1 4.9 2.1 7.4 3 10.6 3.7 21.7 5.9 32.9 6.3 126 5.9 150.4-150.6 59.5-196.1 21.4-2.8 43.2 2.5 60.9 14.8-22.6-39.9-64.9-64.6-110.7-64.7-3 0-5.9.2-8.9.4-25.4 1.7-49.6 11.1-69.6 26.8 3.9 3.3 8.2 7.6 17.4 16.6 17.1 17.1 61.1 34.6 61.2 36.7" style="fill:url(#kl-firefox-e)"/><radialGradient id="kl-firefox-f" cx="-7931.817" cy="8971.409" r="133.026" gradientTransform="matrix(.9545 -.2308 -.27 -1.1175 10267.805 8423.169)" gradientUnits="userSpaceOnUse"><stop offset=".206" style="stop-color:#9059ff;stop-opacity:0"/><stop offset=".278" style="stop-color:#8c4ff3;stop-opacity:6.400000e-02"/><stop offset=".747" style="stop-color:#7716a8;stop-opacity:.45"/><stop offset=".975" style="stop-color:#6e008b;stop-opacity:.6"/></radialGradient><path d="M260.7 219.7c-.4 6.3-22.6 28-30.4 28-71.9 0-83.5 43.5-83.5 43.5 3.2 36.6 28.7 66.8 59.5 82.7 1.4.7 2.8 1.4 4.3 2 2.5 1.1 4.9 2.1 7.4 3 10.6 3.7 21.7 5.9 32.9 6.3 126 5.9 150.4-150.6 59.5-196.1 21.4-2.8 43.2 2.5 60.9 14.8-22.6-39.9-64.9-64.6-110.7-64.7-3 0-5.9.2-8.9.4-25.4 1.7-49.6 11.1-69.6 26.8 3.9 3.3 8.2 7.6 17.4 16.6 17.1 17.1 61.1 34.6 61.2 36.7" style="fill:url(#kl-firefox-f)"/><radialGradient id="kl-firefox-g" cx="-7873.37" cy="9161.301" r="180.498" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset="0" style="stop-color:#ffe226"/><stop offset=".121" style="stop-color:#ffdb27"/><stop offset=".295" style="stop-color:#ffc82a"/><stop offset=".502" style="stop-color:#ffa930"/><stop offset=".732" style="stop-color:#ff7e37"/><stop offset=".792" style="stop-color:#ff7139"/></radialGradient><path d="M170.3 158.2c2 1.3 3.7 2.4 5.2 3.5-5.8-20.2-6-41.5-.7-61.8-23.3 11.3-44 27.3-60.8 47 1.2 0 37.9-.7 56.3 11.3" style="fill:url(#kl-firefox-g)"/><radialGradient id="kl-firefox-h" cx="-7727.279" cy="9280.831" r="770.116" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".113" style="stop-color:#fff44f"/><stop offset=".456" style="stop-color:#ff980e"/><stop offset=".622" style="stop-color:#ff5634"/><stop offset=".716" style="stop-color:#ff3647"/><stop offset=".904" style="stop-color:#e31587"/></radialGradient><path d="M9.8 274.3c19.5 115.2 124 203.3 242.5 206.6C362 484 432.1 420.3 461.1 358.2c24.5-53.7 27.3-114.8 7.9-170.6v-.4.4c9 58.5-20.8 115.2-67.4 153.6l-.1.3c-90.7 73.9-177.5 44.6-195 32.6-1.2-.6-2.5-1.2-3.7-1.8-52.9-25.3-74.7-73.4-70-114.8-25.6.4-49.1-14.4-59.9-37.7 28.2-17.3 63.4-18.7 92.9-3.7 29.9 13.6 64 14.9 94.9 3.7-.1-2.1-44.1-19.6-61.2-36.5-9.2-9-13.5-13.4-17.4-16.6-2.1-1.8-4.3-3.4-6.5-4.9-1.5-1-3.2-2.1-5.2-3.5-18.4-12-55.1-11.3-56.3-11.3h-.1c-10-12.7-9.3-54.6-8.7-63.3q-4.5 1.8-8.4 4.5c-8.8 6.3-17.1 13.4-24.7 21.2-8.7 8.7-16.6 18.2-23.7 28.3-16.2 23-27.8 49-33.9 76.6-.3.4-9.2 39.7-4.8 60" style="fill:url(#kl-firefox-h)"/><radialGradient id="kl-firefox-i" cx="-7976.017" cy="9823.985" r="564.057" gradientTransform="matrix(.1031 .9771 .6412 -.06776 -5155.366 8422.637)" gradientUnits="userSpaceOnUse"><stop offset="0" style="stop-color:#fff44f"/><stop offset=".06" style="stop-color:#ffe847"/><stop offset=".168" style="stop-color:#ffc830"/><stop offset=".304" style="stop-color:#ff980e"/><stop offset=".356" style="stop-color:#ff8b16"/><stop offset=".455" style="stop-color:#ff672a"/><stop offset=".57" style="stop-color:#ff3647"/><stop offset=".737" style="stop-color:#e31587"/></radialGradient><path d="M349.4 174.5c9.2 9.1 17.1 19.4 23.5 30.6 1.4 1 2.7 2.1 3.8 3.1C434 261 404 335.7 401.7 341c46.5-38.3 76.3-95 67.3-153.6-28.6-71.3-77.1-100-116.6-162.6-2-3.2-4-6.3-6-9.7-1.1-1.9-2-3.6-2.8-5.2-1.6-3.2-2.9-6.5-3.8-10 0-.3-.2-.6-.6-.7h-.5l-.1.1s-.1.1-.2.1c-9.8 4.6-67.8 96.4 10.8 175z" style="fill:url(#kl-firefox-i)"/><radialGradient id="kl-firefox-j" cx="-7873.37" cy="9094.897" r="480.72" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".137" style="stop-color:#fff44f"/><stop offset=".48" style="stop-color:#ff980e"/><stop offset=".592" style="stop-color:#ff5634"/><stop offset=".655" style="stop-color:#ff3647"/><stop offset=".904" style="stop-color:#e31587"/></radialGradient><path d="M376.6 208.3c-1.1-1-2.4-2.1-3.8-3.1-.5-.4-1-.8-1.6-1.2-17.8-12.3-39.5-17.6-60.9-14.8 90.9 45.5 66.5 202-59.5 196.1-11.2-.5-22.3-2.6-32.9-6.3-2.5-.9-4.9-1.9-7.4-3-1.4-.7-2.9-1.3-4.3-2l.2.1c17.6 12 104.3 41.3 195-32.6l.1-.3c2.4-5.4 32.4-80-24.9-132.9" style="fill:url(#kl-firefox-j)"/><radialGradient id="kl-firefox-k" cx="-7747.201" cy="9068.334" r="526.17" gradientTransform="matrix(.982 0 0 -.982 7973.807 9034.763)" gradientUnits="userSpaceOnUse"><stop offset=".094" style="stop-color:#fff44f"/><stop offset=".231" style="stop-color:#ffe141"/><stop offset=".509" style="stop-color:#ffaf1e"/><stop offset=".626" style="stop-color:#ff980e"/></radialGradient><path d="M146.7 291.1s11.7-43.5 83.5-43.5c7.8 0 30-21.7 30.4-28-30.9 11.2-65 9.9-94.9-3.7-29.5-15-64.7-13.6-92.9 3.7 10.8 23.3 34.2 38 59.9 37.7-4.7 41.3 17.2 89.5 70 114.8 1.2.6 2.3 1.2 3.5 1.7-30.8-15.9-56.3-46.1-59.5-82.7" style="fill:url(#kl-firefox-k)"/><linearGradient id="kl-firefox-l" x1="465.416" x2="108.463" y1="440.741" y2="83.722" gradientTransform="matrix(.982 0 0 -.982 -1.496 510.756)" gradientUnits="userSpaceOnUse"><stop offset=".167" style="stop-color:#fff44f;stop-opacity:.8"/><stop offset=".266" style="stop-color:#fff44f;stop-opacity:.634"/><stop offset=".489" style="stop-color:#fff44f;stop-opacity:.217"/><stop offset=".6" style="stop-color:#fff44f;stop-opacity:0"/></linearGradient><path d="M494.1 174.3c-11-26.4-33.3-55-50.7-64 12.4 24.1 21.1 50 25.6 76.7v.4c-28.6-71.2-77-100-116.6-162.5-2-3.2-4-6.3-6-9.7-1.1-1.9-2-3.6-2.8-5.2-1.6-3.2-2.9-6.5-3.8-10 0-.3-.2-.6-.6-.7h-.5l-.1.1s-.1.1-.2.1l.1-.2c-63.5 37.2-85 106-87 140.4 2.9-.2 5.9-.4 8.9-.4 45.8.1 88.1 24.8 110.7 64.7-17.8-12.3-39.5-17.6-60.9-14.8 90.9 45.5 66.5 202-59.5 196.1-11.2-.5-22.3-2.6-32.9-6.3-2.5-.9-4.9-1.9-7.4-3-1.4-.7-2.9-1.3-4.3-2l.2.1c-1.2-.6-2.5-1.2-3.7-1.8 1.2.6 2.3 1.2 3.5 1.7-30.9-16-56.3-46.1-59.5-82.7 0 0 11.7-43.5 83.5-43.5 7.8 0 30-21.7 30.4-28-.1-2.1-44.1-19.6-61.2-36.5-9.2-9-13.5-13.4-17.4-16.6-2.1-1.8-4.3-3.4-6.5-4.9-5.8-20.2-6-41.5-.7-61.8-23.3 11.3-44 27.3-60.8 47h.1c-10-12.7-9.3-54.6-8.7-63.3q-4.5 1.8-8.4 4.5c-8.8 6.3-17.1 13.4-24.7 21.2-8.7 8.8-16.6 18.3-23.6 28.3-16.2 23-27.8 49-33.9 76.6l-.3 1.7c-.5 2.2-2.6 13.5-2.9 15.9-2 11.7-3.2 23.4-3.7 35.2v1.3C8 408 121.4 520.9 261 520.7c122.8-.2 227.6-88.6 248.6-209.6.4-3.3.8-6.5 1.1-9.8 5-43-.6-86.7-16.6-127m-25.1 13v.3z" style="fill:url(#kl-firefox-l)"/></g></svg>';

// The browsers' single-colour marks for the lit button, from Simple Icons: CC0
// 1.0, Vivaldi's CC BY 4.0. Their colour marks overlap in gradients and
// shading that flatten to a blot in one ink.
const CHROME_LIT_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="var(--mark-ink, currentColor)" d="M12 0C8.21 0 4.831 1.757 2.632 4.501l3.953 6.848A5.454 5.454 0 0 1 12 6.545h10.691A12 12 0 0 0 12 0zM1.931 5.47A11.943 11.943 0 0 0 0 12c0 6.012 4.42 10.991 10.189 11.864l3.953-6.847a5.45 5.45 0 0 1-6.865-2.29zm13.342 2.166a5.446 5.446 0 0 1 1.45 7.09l.002.001h-.002l-5.344 9.257c.206.01.413.016.621.016 6.627 0 12-5.373 12-12 0-1.54-.29-3.011-.818-4.364zM12 16.364a4.364 4.364 0 1 1 0-8.728 4.364 4.364 0 0 1 0 8.728Z"/></svg>';

const EDGE_LIT_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="var(--mark-ink, currentColor)" d="M21.86 17.86q.14 0 .25.12.1.13.1.25t-.11.33l-.32.46-.43.53-.44.5q-.21.25-.38.42l-.22.23q-.58.53-1.34 1.04-.76.51-1.6.91-.86.4-1.74.64t-1.67.24q-.9 0-1.69-.28-.8-.28-1.48-.78-.68-.5-1.22-1.17-.53-.66-.92-1.44-.38-.77-.58-1.6-.2-.83-.2-1.67 0-1 .32-1.96.33-.97.87-1.8.14.95.55 1.77.41.82 1.02 1.5.6.68 1.38 1.21.78.54 1.64.9.86.36 1.77.56.92.2 1.8.2 1.12 0 2.18-.24 1.06-.23 2.06-.72l.2-.1.2-.05zm-15.5-1.27q0 1.1.27 2.15.27 1.06.78 2.03.51.96 1.24 1.77.74.82 1.66 1.4-1.47-.2-2.8-.74-1.33-.55-2.48-1.37-1.15-.83-2.08-1.9-.92-1.07-1.58-2.33T.36 14.94Q0 13.54 0 12.06q0-.81.32-1.49.31-.68.83-1.23.53-.55 1.2-.96.66-.4 1.35-.66.74-.27 1.5-.39.78-.12 1.55-.12.7 0 1.42.1.72.12 1.4.35.68.23 1.32.57.63.35 1.16.83-.35 0-.7.07-.33.07-.65.23v-.02q-.63.28-1.2.74-.57.46-1.05 1.04-.48.58-.87 1.26-.38.67-.65 1.39-.27.71-.42 1.44-.15.72-.15 1.38zM11.96.06q1.7 0 3.33.39 1.63.38 3.07 1.15 1.43.77 2.62 1.93 1.18 1.16 1.98 2.7.49.94.76 1.96.28 1 .28 2.08 0 .89-.23 1.7-.24.8-.69 1.48-.45.68-1.1 1.22-.64.53-1.45.88-.54.24-1.11.36-.58.13-1.16.13-.42 0-.97-.03-.54-.03-1.1-.12-.55-.1-1.05-.28-.5-.19-.84-.5-.12-.09-.23-.24-.1-.16-.1-.33 0-.15.16-.35.16-.2.35-.5.2-.28.36-.68.16-.4.16-.95 0-1.06-.4-1.96-.4-.91-1.06-1.64-.66-.74-1.52-1.28-.86-.55-1.79-.89-.84-.3-1.72-.44-.87-.14-1.76-.14-1.55 0-3.06.45T.94 7.55q.71-1.74 1.81-3.13 1.1-1.38 2.52-2.35Q6.68 1.1 8.37.58q1.7-.52 3.58-.52Z"/></svg>';

const BRAVE_LIT_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="var(--mark-ink, currentColor)" d="M15.68 0l2.096 2.38s1.84-.512 2.709.358c.868.87 1.584 1.638 1.584 1.638l-.562 1.381.715 2.047s-2.104 7.98-2.35 8.955c-.486 1.919-.818 2.66-2.198 3.633-1.38.972-3.884 2.66-4.293 2.916-.409.256-.92.692-1.38.692-.46 0-.97-.436-1.38-.692a185.796 185.796 0 01-4.293-2.916c-1.38-.973-1.712-1.714-2.197-3.633-.247-.975-2.351-8.955-2.351-8.955l.715-2.047-.562-1.381s.716-.768 1.585-1.638c.868-.87 2.708-.358 2.708-.358L8.321 0h7.36zm-3.679 14.936c-.14 0-1.038.317-1.758.69-.72.373-1.242.637-1.409.742-.167.104-.065.301.087.409.152.107 2.194 1.69 2.393 1.866.198.175.489.464.687.464.198 0 .49-.29.688-.464.198-.175 2.24-1.759 2.392-1.866.152-.108.254-.305.087-.41-.167-.104-.689-.368-1.41-.741-.72-.373-1.617-.69-1.757-.69zm0-11.278s-.409.001-1.022.206-1.278.46-1.584.46c-.307 0-2.581-.434-2.581-.434S4.119 7.152 4.119 7.849c0 .697.339.881.68 1.243l2.02 2.149c.192.203.59.511.356 1.066-.235.555-.58 1.26-.196 1.977.384.716 1.042 1.194 1.464 1.115.421-.08 1.412-.598 1.776-.834.364-.237 1.518-1.19 1.518-1.554 0-.365-1.193-1.02-1.413-1.168-.22-.15-1.226-.725-1.247-.95-.02-.227-.012-.293.284-.851.297-.559.831-1.304.742-1.8-.089-.495-.95-.753-1.565-.986-.615-.232-1.799-.671-1.947-.74-.148-.068-.11-.133.339-.175.448-.043 1.719-.212 2.292-.052.573.16 1.552.403 1.632.532.079.13.149.134.067.579-.081.445-.5 2.581-.541 2.96-.04.38-.12.63.288.724.409.094 1.097.256 1.333.256s.924-.162 1.333-.256c.408-.093.329-.344.288-.723-.04-.38-.46-2.516-.541-2.961-.082-.445-.012-.45.067-.579.08-.129 1.059-.372 1.632-.532.573-.16 1.845.009 2.292.052.449.042.487.107.339.175-.148.069-1.332.508-1.947.74-.615.233-1.476.49-1.565.986-.09.496.445 1.241.742 1.8.297.558.304.624.284.85-.02.226-1.026.802-1.247.95-.22.15-1.413.804-1.413 1.169 0 .364 1.154 1.317 1.518 1.554.364.236 1.355.755 1.776.834.422.079 1.08-.4 1.464-1.115.384-.716.039-1.422-.195-1.977-.235-.555.163-.863.355-1.066l2.02-2.149c.341-.362.68-.546.68-1.243 0-.697-2.695-3.96-2.695-3.96s-2.274.436-2.58.436c-.307 0-.972-.256-1.585-.461-.613-.205-1.022-.206-1.022-.206z"/></svg>';

const OPERA_LIT_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="var(--mark-ink, currentColor)" d="M8.051 5.238c-1.328 1.566-2.186 3.883-2.246 6.48v.564c.061 2.598.918 4.912 2.246 6.479 1.721 2.236 4.279 3.654 7.139 3.654 1.756 0 3.4-.537 4.807-1.471C17.879 22.846 15.074 24 12 24c-.192 0-.383-.004-.57-.014C5.064 23.689 0 18.436 0 12 0 5.371 5.373 0 12 0h.045c3.055.012 5.84 1.166 7.953 3.055-1.408-.93-3.051-1.471-4.81-1.471-2.858 0-5.417 1.42-7.14 3.654h.003zM24 12c0 3.556-1.545 6.748-4.002 8.945-3.078 1.5-5.946.451-6.896-.205 3.023-.664 5.307-4.32 5.307-8.74 0-4.422-2.283-8.075-5.307-8.74.949-.654 3.818-1.703 6.896-.205C22.455 5.25 24 8.445 24 12z"/></svg>';

const VIVALDI_LIT_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="var(--mark-ink, currentColor)" d="M12 0C6.75 0 3.817 0 1.912 1.904.007 3.81 0 6.75 0 12s0 8.175 1.912 10.08C3.825 23.985 6.75 24 12 24c5.25 0 8.183 0 10.088-1.904C23.993 20.19 24 17.25 24 12s0-8.175-1.912-10.08C20.175.015 17.25 0 12 0zm-.168 3a9 9 0 016.49 2.648 9 9 0 010 12.704A9 9 0 1111.832 3zM7.568 7.496a1.433 1.433 0 00-.142.004A1.5 1.5 0 006.21 9.75l1.701 3c.93 1.582 1.839 3.202 2.791 4.822a1.417 1.417 0 001.41.75 1.5 1.5 0 001.223-.81l4.447-7.762A1.56 1.56 0 0018 8.768a1.5 1.5 0 10-2.828.914 2.513 2.513 0 01.256 1.119v.246a2.393 2.393 0 01-2.52 2.13 2.348 2.348 0 01-1.965-1.214c-.307-.51-.6-1.035-.9-1.553-.42-.72-.826-1.41-1.246-2.16a1.433 1.433 0 00-1.229-.754Z"/></svg>';

const FIREFOX_LIT_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="var(--mark-ink, currentColor)" d="M8.824 7.287c.008 0 .004 0 0 0zm-2.8-1.4c.006 0 .003 0 0 0zm16.754 2.161c-.505-1.215-1.53-2.528-2.333-2.943.654 1.283 1.033 2.57 1.177 3.53l.002.02c-1.314-3.278-3.544-4.6-5.366-7.477-.091-.147-.184-.292-.273-.446a3.545 3.545 0 01-.13-.24 2.118 2.118 0 01-.172-.46.03.03 0 00-.027-.03.038.038 0 00-.021 0l-.006.001a.037.037 0 00-.01.005L15.624 0c-2.585 1.515-3.657 4.168-3.932 5.856a6.197 6.197 0 00-2.305.587.297.297 0 00-.147.37c.057.162.24.24.396.17a5.622 5.622 0 012.008-.523l.067-.005a5.847 5.847 0 011.957.222l.095.03a5.816 5.816 0 01.616.228c.08.036.16.073.238.112l.107.055a5.835 5.835 0 01.368.211 5.953 5.953 0 012.034 2.104c-.62-.437-1.733-.868-2.803-.681 4.183 2.09 3.06 9.292-2.737 9.02a5.164 5.164 0 01-1.513-.292 4.42 4.42 0 01-.538-.232c-1.42-.735-2.593-2.121-2.74-3.806 0 0 .537-2 3.845-2 .357 0 1.38-.998 1.398-1.287-.005-.095-2.029-.9-2.817-1.677-.422-.416-.622-.616-.8-.767a3.47 3.47 0 00-.301-.227 5.388 5.388 0 01-.032-2.842c-1.195.544-2.124 1.403-2.8 2.163h-.006c-.46-.584-.428-2.51-.402-2.913-.006-.025-.343.176-.389.206-.406.29-.787.616-1.136.974-.397.403-.76.839-1.085 1.303a9.816 9.816 0 00-1.562 3.52c-.003.013-.11.487-.19 1.073-.013.09-.026.181-.037.272a7.8 7.8 0 00-.069.667l-.002.034-.023.387-.001.06C.386 18.795 5.593 24 12.016 24c5.752 0 10.527-4.176 11.463-9.661.02-.149.035-.298.052-.448.232-1.994-.025-4.09-.753-5.844z"/></svg>';

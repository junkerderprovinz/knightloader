// What each release changed, and what the interface remembers about it
// (GlimStone, "First start and what's new"). After an update a glowing dot
// marks each change of every release since the one the instance ran before, at
// the place itself and on every link that leads there. A click hides a dot, and
// what was seen is kept in the stored interface state, so it follows the user
// between browsers.
import type { TranslationKey } from './i18n';
import { pageId } from '../pages/settings/folded';

/** A change on a page, marked on its element and on the way there. */
interface Placed {
  /** The value of the `data-new` attribute the changed element carries, and what "seen" remembers. */
  id: string;
  /**
   * Where the element is drawn. Several when a page has more than one address,
   * in the order a way there is looked for; "Go there" takes the first. The
   * address of a section stands for every page in it.
   */
  to: string[];
  text: TranslationKey;
  /** Labels the sentence quotes, read from the labels themselves so the two cannot disagree. */
  names?: Record<string, TranslationKey>;
}

/** A change no page shows, such as how downloads behave. Its dot stands in the window's list only. */
interface Unplaced {
  id: string;
  to?: undefined;
  text: TranslationKey;
  names?: Record<string, TranslationKey>;
}

export interface Release {
  /** The release that brings these changes, as x.y.z. */
  version: string;
  changes: (Placed | Unplaced)[];
}

export type Change = (Placed | Unplaced) & { since: string };
export type PlacedChange = Placed & { since: string };

export function placed(change: Change): change is PlacedChange {
  return change.to !== undefined;
}

const ACCOUNTS = ['/accounts', '/settings/accounts'];
const INSTANCES = ['/instances', '/settings/instances'];
const LISTS = ['/downloads', '/collector'];
const INTEGRATIONS = ['/settings/integrations'];
const SECURITY = ['/settings/access'];

/** Every release that brought something new, newest first. */
export const RELEASES: Release[] = [
  {
    version: '3.2.8',
    changes: [{ id: 'lock-picture', text: 'whatsnew.change.lockPicture', names: { name: 'settings.signInScene' } }],
  },
  {
    version: '3.2.7',
    changes: [
      { id: 'signin-scene', to: ['/settings/appearance'], text: 'whatsnew.change.signInScene', names: { name: 'settings.signInScene' } },
    ],
  },
  {
    version: '3.2.6',
    changes: [
      { id: 'remove-choice', text: 'whatsnew.change.removeChoice' },
      // The switch is drawn in the Linux desktop app only, so any other shows no way there.
      { id: 'system-programs', text: 'whatsnew.change.systemPrograms', names: { name: 'componentsCard.system' } },
      { id: 'torrents-off', text: 'whatsnew.change.torrentsOff' },
      { id: 'vidara', text: 'whatsnew.change.vidara' },
      { id: 'terabytez', text: 'whatsnew.change.terabytez' },
      {
        id: 'unpack-events',
        to: ['/settings/automation'],
        text: 'whatsnew.change.unpackEvents',
        names: { name: 'settings.scripts.trigger.extractEvent' },
      },
      { id: 'extract-folder', text: 'whatsnew.change.extractFolder', names: { name: 'menu.setExtractFolder' } },
      { id: 'phone-give', text: 'whatsnew.change.phoneGive' },
    ],
  },
  {
    version: '3.2.5',
    changes: [
      { id: 'speed-unit', to: ['/settings/appearance'], text: 'whatsnew.change.speedUnit', names: { name: 'settings.speedUnit' } },
      {
        id: 'channel-tiles',
        to: ['/settings/automation'],
        text: 'whatsnew.change.channelTiles',
        names: { name: 'settings.module.eventtargets' },
      },
      { id: 'codes-without-sign-in', to: SECURITY, text: 'whatsnew.change.codesWithoutSignIn' },
      { id: 'volume-back', text: 'whatsnew.change.volumeBack' },
      { id: 'no-free-captchas', text: 'whatsnew.change.noFreeCaptchas', names: { name: 'settings.accounts.allowFree' } },
      {
        id: 'free-in-order',
        to: ACCOUNTS,
        text: 'whatsnew.change.freeInOrder',
        names: { name: 'settings.accounts.allowFree', download: 'accounts.routing.priorityTitle' },
      },
      {
        id: 'test-captcha',
        to: ['/settings/health'],
        text: 'whatsnew.change.testCaptchaCard',
        names: { name: 'settings.captcha.testTitle', page: 'settings.nav.health' },
      },
      { id: 'phone-head', text: 'whatsnew.change.phoneHead' },
      {
        id: 'overview-line',
        text: 'whatsnew.change.overviewLine',
        names: { overview: 'nav.overview', instances: 'nav.instances' },
      },
    ],
  },
  {
    version: '3.2.2',
    changes: [{ id: 'archive-org', text: 'whatsnew.change.archiveOrg', names: { name: 'accounts.hoster.title' } }],
  },
  {
    version: '3.2.1',
    changes: [
      { id: 'encryption', to: SECURITY, text: 'whatsnew.change.encryption', names: { page: 'settings.nav.access' } },
      { id: 'recovery-codes', to: SECURITY, text: 'whatsnew.change.recoveryCodes' },
      { id: 'locked-start', text: 'whatsnew.change.lockedStart' },
      { id: 'unseal', text: 'whatsnew.change.unseal' },
      { id: 'sign-in-switch', text: 'whatsnew.change.signInSwitch' },
      { id: 'one-password-backups', text: 'whatsnew.change.onePasswordBackups' },
      // The card is drawn in the desktop app only, so a server shows no way there.
      { id: 'desktop-password', text: 'whatsnew.change.desktopPassword' },
    ],
  },
  {
    version: '3.2.0',
    changes: [
      {
        id: 'remote-window',
        to: INSTANCES,
        text: 'whatsnew.change.remoteWindow',
        names: { name: 'instances.title', open: 'instances.open' },
      },
      { id: 'instance-route', to: INSTANCES, text: 'whatsnew.change.instanceRoute', names: { name: 'instances.title' } },
      { id: 'vpn-configs', to: INTEGRATIONS, text: 'whatsnew.change.vpnConfigs', names: { name: 'settings.vpn.title' } },
      { id: 'debrid-fallback', text: 'whatsnew.change.debridFallback' },
      { id: 'phone-window', text: 'whatsnew.change.phoneWindow' },
      { id: 'phone-backups', text: 'whatsnew.change.phoneBackups' },
      { id: 'ask-again', text: 'whatsnew.change.askAgain' },
      { id: 'remove-files', text: 'whatsnew.change.removeFiles' },
      { id: 'own-hosters', text: 'whatsnew.change.ownHosters' },
      { id: 'captcha-desk', text: 'whatsnew.change.captchaDesk' },
      { id: 'protector-pages', text: 'whatsnew.change.protectorPages' },
      { id: 'more-debrid', text: 'whatsnew.change.moreDebrid' },
      { id: 'video-hosters', text: 'whatsnew.change.videoHosters' },
      { id: 'kvs-sites', text: 'whatsnew.change.kvsSites' },
      { id: 'browser-check', text: 'whatsnew.change.browserCheck' },
      { id: 'overview-tiles', text: 'whatsnew.change.overviewTiles' },
      { id: 'backup-schedule', text: 'whatsnew.change.backupSchedule' },
      { id: 'ask-overwrite', text: 'whatsnew.change.askOverwrite', names: { ask: 'conflict.policyAsk' } },
      { id: 'binary-sizes', text: 'whatsnew.change.binarySizes' },
      { id: 'phone-cnl', text: 'whatsnew.change.phoneCnl' },
      { id: 'link-protectors', text: 'whatsnew.change.linkProtectors' },
      { id: 'protector-browser', text: 'whatsnew.change.protectorBrowser' },
      {
        id: 'indexer-search',
        to: ACCOUNTS,
        text: 'whatsnew.change.indexerSearch',
        names: { name: 'indexers.title', search: 'indexerSearch.open' },
      },
      {
        id: 'feed-opml',
        to: ['/settings/downloads'],
        text: 'whatsnew.change.feedOpml',
        names: { name: 'settings.module.feeds', import: 'settings.feeds.import', export: 'settings.feeds.export' },
      },
      // Drawn only while the subscriptions module is on.
      { id: 'feed-discovery', to: ['/settings/downloads'], text: 'whatsnew.change.feedDiscovery', names: { add: 'settings.feeds.add' } },
      // The card is drawn in the desktop app only, so a server shows no way there.
      { id: 'master-password', text: 'whatsnew.change.masterPassword', names: { name: 'signin.password', page: 'settings.nav.access' } },
      { id: 'picture-style', text: 'whatsnew.change.pictureStyle' },
      { id: 'app-lock', text: 'whatsnew.change.appLock' },
    ],
  },
  {
    version: '3.1.0',
    changes: [
      { id: 'region', to: ['/settings/appearance'], text: 'whatsnew.change.regionFormat', names: { name: 'settings.region' } },
      // Drawn only while no login password is set.
      {
        id: 'notices-dismiss',
        to: ['/settings/pairing'],
        text: 'whatsnew.change.noticesDismiss',
        names: { name: 'settings.dialogs.title' },
      },
      { id: 'fortress-tools', text: 'whatsnew.change.fortressTools', names: { name: 'pairing.fortressAction.mcpAct' } },
      { id: 'component-licences', to: ['/settings/help'], text: 'whatsnew.change.componentLicences', names: { name: 'componentsCard.title' } },
      { id: 'own-relay-run', to: ['/settings/pairing'], text: 'whatsnew.change.ownRelayRun', names: { name: 'relay.own' } },
      { id: 'batch-priority-inherit', to: ['/collector'], text: 'whatsnew.change.batchPriorityInherit', names: { name: 'props.inherit' } },
      { id: 'project-relay-yggdrasil', text: 'whatsnew.change.projectRelayYggdrasil' },
      {
        id: 'crypto-lightning',
        to: ['/settings/help'],
        text: 'whatsnew.change.cryptoLightning',
        names: { name: 'settings.about.cryptoTitle' },
      },
      { id: 'yggdrasil-links', text: 'whatsnew.change.yggdrasilLinks' },
      { id: 'relay-yggdrasil', text: 'whatsnew.change.relayYggdrasil', names: { name: 'relay.serve' } },
      {
        id: 'kit-components',
        to: ['/settings/help'],
        text: 'whatsnew.change.kitComponents',
        names: { name: 'componentsCard.title' },
      },
    ],
  },
  {
    version: '3.0.0',
    changes: [
      {
        id: 'light-icons-layout',
        text: 'whatsnew.change.lightIconsLayout',
        names: { page: 'settings.nav.appearance', light: 'settings.light.title', icons: 'settings.glyphs.title', layout: 'settings.layout.title' },
      },
      {
        id: 'collector-schedule',
        text: 'whatsnew.change.collectorSchedule',
        names: { action: 'settings.schedule.action.confirm', startAll: 'collector.startAll' },
      },
      { id: 'keep2share-traffic', text: 'whatsnew.change.keep2shareTraffic' },
      {
        id: 'start-questions',
        to: ['/settings/collector'],
        text: 'whatsnew.change.startQuestions',
        names: {
          offline: 'settings.downloads.offlineOnStart',
          dupes: 'settings.downloads.dupesOnStart',
          page: 'settings.nav.collector',
        },
      },
      {
        id: 'phone-app-update',
        text: 'whatsnew.change.phoneAppUpdate',
        names: { page: 'nav.overview', notice: 'notice.appUpdate.title' },
      },
      { id: 'captcha-keys-jd', text: 'whatsnew.change.captchaKeysJD' },
      { id: 'channel-subscriptions', text: 'whatsnew.change.channelSubscriptions', names: { downloads: 'settings.nav.downloads' } },
      { id: 'mediathek-subscriptions', text: 'whatsnew.change.mediathekSubscriptions', names: { search: 'settings.feeds.subscribeSearch' } },
      { id: 'subscription-downloads', text: 'whatsnew.change.subscriptionDownloads', names: { start: 'settings.feeds.autoStart' } },
      { id: 'subscription-filters', text: 'whatsnew.change.subscriptionFilters' },
      { id: 'subscription-library', text: 'whatsnew.change.subscriptionLibrary', names: { library: 'settings.feeds.library' } },
      {
        id: 'sponsorblock',
        text: 'whatsnew.change.sponsorBlock',
        names: { sponsorBlock: 'settings.resolvers.sponsorBlock', page: 'settings.nav.resolvers' },
      },
      { id: 'media-repeats', text: 'whatsnew.change.mediaRepeats', names: { anyway: 'collector.filtered.downloadAnyway' } },
      { id: 'app-subscriptions', text: 'whatsnew.change.appSubscriptions' },
      { id: 'extension-relay', text: 'whatsnew.change.extensionRelay', names: { relay: 'relay.title' } },
      { id: 'app-relay', text: 'whatsnew.change.appRelay', names: { relay: 'relay.title' } },
      { id: 'app-actions', text: 'whatsnew.change.appActions', names: { more: 'menu.more' } },
      { id: 'app-properties', text: 'whatsnew.change.appProperties', names: { name: 'props.title' } },
      { id: 'app-add-options', text: 'whatsnew.change.appAddOptions' },
      { id: 'app-containers', text: 'whatsnew.change.appContainers' },
      { id: 'app-views', text: 'whatsnew.change.appViews', names: { views: 'views.label' } },
      { id: 'app-quick-settings', text: 'whatsnew.change.appQuickSettings', names: { name: 'quick.title' } },
      { id: 'app-save-file', text: 'whatsnew.change.appSaveFile' },
      { id: 'app-video-format', text: 'whatsnew.change.appVideoFormat' },
      { id: 'app-notifications', text: 'whatsnew.change.appNotifications' },
      { id: 'app-routes', text: 'whatsnew.change.appRoutes' },
      { id: 'signin-service', text: 'whatsnew.change.signInService', names: { page: 'settings.nav.access' } },
      { id: 'account-ends', text: 'whatsnew.change.accountEnds' },
      { id: 'phrase-rotates', text: 'whatsnew.change.phraseRotates' },
      { id: 'sessions-card', text: 'whatsnew.change.sessionsCard' },
      { id: 'password-check', text: 'whatsnew.change.passwordCheck' },
      { id: 'fortress-join', text: 'whatsnew.change.fortressJoin', names: { page: 'settings.nav.pairing' } },
      { id: 'left-behind', text: 'whatsnew.change.leftBehind', names: { page: 'settings.nav.pairing' } },
      { id: 'own-logo', text: 'whatsnew.change.ownLogo' },
      { id: 'open-apps', text: 'whatsnew.change.openApps' },
      { id: 'app-permissions', text: 'whatsnew.change.appPermissions' },
      { id: 'fortress-phrase', text: 'whatsnew.change.fortressPhrase' },
      { id: 'missed-phrase', text: 'whatsnew.change.missedPhrase', names: { page: 'settings.nav.pairing' } },
      { id: 'remove-app', text: 'whatsnew.change.removeApp' },
      { id: 'arrowloop-job', text: 'whatsnew.change.arrowLoopJob' },
      { id: 'backup-app', text: 'whatsnew.change.backupApp' },
      { id: 'dashboards', text: 'whatsnew.change.dashboards' },
      { id: 'more-event-targets', text: 'whatsnew.change.moreEventTargets' },
      { id: 'version-card', text: 'whatsnew.change.versionCard', names: { name: 'versionCard.title' } },
      { id: 'appimage', to: ['/settings/browsertools'], text: 'whatsnew.change.appImage' },
      {
        id: 'connection-rows',
        text: 'whatsnew.change.connectionRows',
        names: { signIn: 'signInBrowser.signInHere', test: 'siteLogins.test', edit: 'siteLogins.edit', remove: 'accounts.remove' },
      },
      { id: 'parked-band', text: 'whatsnew.change.parkedBand' },
      // Drawn in the VPN and MCP client windows.
      { id: 'picker-look', to: INTEGRATIONS, text: 'whatsnew.change.pickerLook' },
      // Drawn in the folder window, on a share the container cannot follow.
      { id: 'exclusive-shares', to: ['/settings/look'], text: 'whatsnew.change.exclusiveShares' },
      {
        id: 'qbittorrent',
        to: ['/settings/help'],
        text: 'whatsnew.change.qbittorrent',
        names: { version: 'settings.info.qbitVersion' },
      },
      {
        id: 'cross-seed',
        to: ['/settings/torrents'],
        text: 'whatsnew.change.crossSeed',
        names: { name: 'settings.torrents.crossSeedTitle' },
      },
      { id: 'torrent-pieces', text: 'whatsnew.change.torrentPieces' },
      { id: 'torrent-vpn', text: 'whatsnew.change.torrentVpn' },
    ],
  },
  {
    version: '2.9.0',
    changes: [
      {
        id: 'site-logins',
        to: ACCOUNTS,
        text: 'whatsnew.change.siteLogins',
        names: { name: 'accounts.hoster.title', remove: 'accounts.remove' },
      },
      // Drawn in the windows a site's row and an XFS hoster's login open, where
      // this computer can start a sign-in browser.
      { id: 'sign-in-here', to: ACCOUNTS, text: 'whatsnew.change.signInHere', names: { name: 'signInBrowser.signInHere' } },
      // Drawn in a site's sign-in window, where a sign-in made in the user's
      // own browser can be read back.
      {
        id: 'open-in-browser',
        to: ACCOUNTS,
        text: 'whatsnew.change.openInBrowser',
        names: { name: 'signInBrowser.openInBrowser' },
      },
      // Drawn only while a hoster waits for a code.
      { id: 'hoster-code', to: ACCOUNTS, text: 'whatsnew.change.hosterCode', names: { name: 'accounts.hoster.codeField' } },
      // Drawn in the hoster login window once it has tested a login.
      {
        id: 'login-test',
        to: ACCOUNTS,
        text: 'whatsnew.change.loginTest',
        names: { save: 'accounts.save', connected: 'accounts.hoster.connected' },
      },
      // Drawn only on a login that waits for a code or a sign-in.
      {
        id: 'login-waits',
        to: ACCOUNTS,
        text: 'whatsnew.change.loginWaits',
        names: { code: 'accounts.hoster.status.needsCode', signIn: 'accounts.hoster.status.needsSignIn' },
      },
      {
        id: 'components-switch',
        to: ['/settings/help'],
        text: 'whatsnew.change.componentsSwitch',
        names: { name: 'componentsCard.title', auto: 'componentsCard.auto', now: 'componentsCard.update' },
      },
      {
        id: 'update-switch',
        to: ['/settings/help'],
        text: 'whatsnew.change.updateSwitch',
        names: { name: 'versionCard.auto' },
      },
      { id: 'debrid-declined', text: 'whatsnew.change.debridDeclined' },
      {
        id: 'desktop-installers',
        to: ['/settings/browsertools'],
        text: 'whatsnew.change.desktopInstallers',
        names: { name: 'settings.browsertools.desktopTitle', page: 'settings.nav.browsertools' },
      },
      {
        id: 'refused-reason',
        text: 'whatsnew.change.refusedReason',
        names: { feeds: 'settings.module.feeds', targets: 'settings.module.eventtargets' },
      },
      {
        id: 'list-shade',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.listShade',
        names: { name: 'settings.listShade.title' },
      },
      // Drawn on every account card that has an account to switch.
      {
        id: 'account-switches',
        to: ACCOUNTS,
        text: 'whatsnew.change.accountSwitches',
        names: { name: 'accounts.enableTitle' },
      },
      // Drawn in the window the Host head's filter opens.
      {
        id: 'collector-host-select',
        to: ['/collector'],
        text: 'whatsnew.change.hostSelect',
        names: { name: 'columns.host' },
      },
      {
        id: 'jd-default-rules',
        text: 'whatsnew.change.jdDefaultRules',
        names: { name: 'settings.rules.action.linkEnabled', switch: 'settings.subfolderByPackage' },
      },
      { id: 'package-name-guess', text: 'whatsnew.change.packageNameGuess' },
      { id: 'video-any-site', text: 'whatsnew.change.videoAnySite' },
      { id: 'video-add-sites', text: 'whatsnew.change.videoAddSites' },
      { id: 'video-ytdlp', text: 'whatsnew.change.videoYtdlp' },
    ],
  },
  {
    version: '2.8.0',
    changes: [
      {
        id: 'category',
        text: 'whatsnew.change.category',
        names: {
          collector: 'nav.collector',
          downloads: 'nav.downloads',
          menu: 'menu.category',
          none: 'menu.categoryNone',
          options: 'collector.options',
          field: 'collector.category',
        },
      },
      {
        id: 'remove-unpacked',
        text: 'whatsnew.change.removeUnpacked',
        names: { withFiles: 'task.removeWithFiles', remove: 'task.remove' },
      },
      { id: 'backend-marks', text: 'whatsnew.change.backendMarks', names: { name: 'columns.resolver' } },
      { id: 'service-speed', text: 'whatsnew.change.serviceSpeed', names: { speed: 'columns.speed' } },
      { id: 'video-button', text: 'whatsnew.change.videoButton' },
      { id: 'signin-label', text: 'whatsnew.change.signInLabel' },
      { id: 'plain-file', text: 'whatsnew.change.plainFile' },
      {
        id: 'usenet-tiles',
        to: ACCOUNTS,
        text: 'whatsnew.change.usenetTiles',
        names: { add: 'accounts.usenet.add', title: 'accounts.usenet.title', other: 'accounts.usenet.other' },
      },
      {
        id: 'flatpak',
        to: ['/settings/browsertools'],
        text: 'whatsnew.change.flatpak',
        names: { name: 'settings.browsertools.desktopTitle' },
      },
      { id: 'fichier-native', text: 'whatsnew.change.fichierNative' },
      { id: 'rapidgator-native', text: 'whatsnew.change.rapidgatorNative' },
      { id: 'k2s-nitroflare-native', text: 'whatsnew.change.k2sNitroflareNative' },
      { id: 'ddownload-native', text: 'whatsnew.change.ddownloadNative' },
      { id: 'xfs-hosters', text: 'whatsnew.change.xfsHosters' },
      { id: 'filehosts-native', text: 'whatsnew.change.filehostsNative' },
      { id: 'cloud-native', text: 'whatsnew.change.cloudNative' },
      { id: 'filer-native', text: 'whatsnew.change.filerNative' },
      { id: 'free-hosters-native', text: 'whatsnew.change.freeHostersNative' },
      { id: 'free-filehosts-native', text: 'whatsnew.change.freeFilehostsNative' },
      { id: 'captcha-always-on', text: 'whatsnew.change.captchaAlwaysOn' },
      {
        id: 'category-extract-folder',
        to: ['/settings/rules'],
        text: 'whatsnew.change.categoryExtractFolder',
        names: { name: 'settings.categories.extractTo' },
      },
      { id: 'deepbrid-torrents-usenet', text: 'whatsnew.change.deepbridTorrentsUsenet' },
    ],
  },
  {
    version: '2.7.0',
    changes: [
      {
        id: 'oled',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.oled',
        names: { oled: 'settings.oled', theme: 'settings.theme' },
      },
      // The marker sits on the whole accent row: the wand inside it is drawn
      // only where the device has a colour, and the sentence says so.
      {
        id: 'system-accent',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.systemAccent',
        names: { accent: 'settings.accent' },
      },
      { id: 'file-kinds-more', text: 'whatsnew.change.fileKindsMore' },
      { id: 'toast-width', text: 'whatsnew.change.toastWidth' },
      { id: 'field-focus', text: 'whatsnew.change.fieldFocus' },
      { id: 'switch-off', text: 'whatsnew.change.switchOff' },
      { id: 'picker-keys', text: 'whatsnew.change.pickerKeys' },
      { id: 'window-foot', text: 'whatsnew.change.windowFoot' },
      { id: 'mega-native', text: 'whatsnew.change.megaNative' },
    ],
  },
  {
    version: '2.6.0',
    changes: [
      { id: 'hoster-names', text: 'whatsnew.change.hosterNames' },
      { id: 'java-updates', text: 'whatsnew.change.javaUpdates' },
    ],
  },
  {
    version: '2.5.0',
    changes: [
      { id: 'list-heads', to: LISTS, text: 'whatsnew.change.listHeads' },
      { id: 'totals', to: ['/downloads'], text: 'whatsnew.change.totals', names: { name: 'downloads.stats.label' } },
      { id: 'quality-names', text: 'whatsnew.change.qualityNames' },
      { id: 'check-all', text: 'whatsnew.change.checkAll', names: { name: 'settings.info.checkAll' } },
      {
        id: 'jd-check',
        text: 'whatsnew.change.jdSwitches',
        names: { check: 'settings.look.updatesAuto', update: 'versionCard.auto' },
      },
      { id: 'unrar', text: 'whatsnew.change.unrar' },
      { id: 'own-java', text: 'whatsnew.change.ownJava' },
      { id: 'fdroid-listing', text: 'whatsnew.change.fdroidListing' },
      // In the right-click menu, which only the desktop app fills with it.
      { id: 'open-folder', text: 'whatsnew.change.openFolder' },
      { id: 'cnl-takeover', text: 'whatsnew.change.cnlTakeover' },
    ],
  },
  {
    version: '2.4.0',
    changes: [
      { id: 'file-kinds', to: LISTS, text: 'whatsnew.change.fileKinds' },
      { id: 'row-buttons', to: LISTS, text: 'whatsnew.change.rowButtons' },
      {
        id: 'button-labels',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.buttonLabels',
        names: { name: 'settings.labels' },
      },
      // Drawn only once something has been switched off.
      {
        id: 'silenced-list',
        to: ['/settings/look'],
        text: 'whatsnew.change.silencedList',
        names: { name: 'settings.dialogs.title' },
      },
      // Drawn only in the desktop app with the clipboard watch on.
      {
        id: 'clipboard-popup',
        to: ['/settings/collector'],
        text: 'whatsnew.change.clipboardPopup',
        names: { name: 'intake.clipboardPopup' },
      },
      // Drawn only while an account is paused.
      { id: 'volume-used', to: ACCOUNTS, text: 'whatsnew.change.volumeUsed', names: { name: 'nav.accounts' } },
      { id: 'bundled-tools', text: 'whatsnew.change.bundledTools' },
      { id: 'title-bar', text: 'whatsnew.change.titleBar' },
      // The service's tile is drawn from the catalogue, so no element carries a mark.
      { id: 'solvecha', text: 'whatsnew.change.solvecha', names: { name: 'accounts.captcha.title' } },
      {
        id: 'inactive-state',
        to: INSTANCES,
        text: 'whatsnew.change.inactiveMember',
        names: { name: 'instances.title', inactive: 'instances.notReachable' },
      },
      {
        id: 'checking-state',
        to: INSTANCES,
        text: 'whatsnew.change.checkingState',
        names: { name: 'instances.title', checking: 'instances.checking', notConnected: 'instances.notReachable' },
      },
      { id: 'card-names', text: 'whatsnew.change.cardNames', names: { name: 'instances.title' } },
      { id: 'card-size', to: INSTANCES, text: 'whatsnew.change.cardSize', names: { name: 'instances.title' } },
      { id: 'card-logo', to: INSTANCES, text: 'whatsnew.change.cardLogo', names: { name: 'instances.title' } },
      { id: 'net-shields', to: [...INSTANCES, '/settings/pairing'], text: 'whatsnew.change.netShields' },
      { id: 'net-labels', to: [...INSTANCES, '/settings/pairing'], text: 'whatsnew.change.netLabels' },
    ],
  },
  {
    version: '2.2.0',
    changes: [
      {
        id: 'auto-backups',
        to: ['/settings/look'],
        text: 'whatsnew.change.autoBackups',
        names: { name: 'settings.autoBackup.title', card: 'settings.autoBackup.title' },
      },
      {
        id: 'backup-everything',
        to: ['/settings/look'],
        text: 'whatsnew.change.backupEverything',
        names: { download: 'settings.system.backupButton', upload: 'settings.system.restoreButton' },
      },
      // Drawn only while the event targets module is on.
      {
        id: 'discord-target',
        to: ['/settings/eventtargets'],
        text: 'whatsnew.change.discordTarget',
        names: { name: 'settings.eventTargets.add', card: 'settings.module.eventtargets' },
      },
      { id: 'lost-torrent', text: 'whatsnew.change.lostTorrent' },
      { id: 'folder-back', to: ['/settings/downloads'], text: 'whatsnew.change.folderBack' },
      { id: 'jd-auto-update', text: 'whatsnew.change.jdAutoUpdate', names: { updates: 'componentsCard.title' } },
      { id: 'brand-hover-logos', to: ['/settings/accounts', '/accounts'], text: 'whatsnew.change.brandHoverLogos' },
      {
        id: 'work-dir-optional',
        to: ['/settings/downloads'],
        text: 'whatsnew.change.workDirOptional',
        names: { name: 'settings.downloads.workDir' },
      },
      { id: 'release-cards', text: 'whatsnew.change.releaseCards' },
      {
        id: 'bug-report-speed',
        to: ['/settings/health'],
        text: 'whatsnew.change.bugReportSpeed',
        names: { name: 'settings.diagnostics.download' },
      },
      {
        id: 'quiet-playback',
        to: ['/settings/automation'],
        text: 'whatsnew.change.quietPlayback',
        names: { name: 'settings.quietmode.title', servers: 'settings.playback.serversTitle' },
      },
      {
        id: 'quiet-upload',
        to: ['/settings/automation'],
        text: 'whatsnew.change.quietUpload',
        names: { name: 'settings.quietmode.uploadLimit', quiet: 'settings.quietmode.title' },
      },
      // This one and the next are drawn only while the playback module is on.
      {
        id: 'quiet-unpack',
        to: ['/settings/automation'],
        text: 'whatsnew.change.quietUnpack',
        names: { name: 'settings.playback.holdExtraction' },
      },
      {
        id: 'quiet-waive',
        to: ['/settings/automation'],
        text: 'whatsnew.change.quietWaive',
        names: { name: 'settings.playback.waive' },
      },
      {
        id: 'puid-pgid',
        to: ['/settings/health'],
        text: 'whatsnew.change.puidPgid',
        names: { name: 'settings.owner.identityTitle' },
      },
      { id: 'compose-file', text: 'whatsnew.change.composeFile' },
    ],
  },
  {
    version: '2.1.0',
    changes: [
      { id: 'vpn', to: INTEGRATIONS, text: 'whatsnew.change.vpn', names: { name: 'settings.vpn.title' } },
      { id: 'vpn-wait', text: 'whatsnew.change.vpnWait' },
      // Drawn only once a VPN is set up.
      {
        id: 'vpn-ports',
        to: INTEGRATIONS,
        text: 'whatsnew.change.vpnPorts',
        names: { name: 'settings.vpn.col.port' },
      },
      { id: 'mcp', to: INTEGRATIONS, text: 'whatsnew.change.mcp', names: { name: 'settings.access.mcp.title' } },
      { id: 'accounts-card-add', to: ACCOUNTS, text: 'whatsnew.change.accountsCardAdd' },
      {
        id: 'integrations-page',
        to: ['/settings/integrations'],
        text: 'whatsnew.change.integrationsPage',
        names: { name: 'settings.nav.integrations', accounts: 'settings.nav.accounts' },
      },
      {
        id: 'drive-integrations',
        to: ['/settings/integrations'],
        text: 'whatsnew.change.driveIntegrations',
        names: { name: 'settings.module.debriddrive', page: 'settings.nav.integrations' },
      },
      { id: 'health-diagnostics', to: ['/settings/health'], text: 'whatsnew.change.healthDiagnostics' },
      {
        id: 'proxy-check-moved',
        to: ['/settings/network'],
        text: 'whatsnew.change.proxyCheckMoved',
        names: { name: 'settings.selftest.proxy.title' },
      },
      {
        id: 'advanced-upkeep',
        to: ['/settings/advanced'],
        text: 'whatsnew.change.advancedUpkeep',
        names: { maintenance: 'settings.dbmaint.title', metrics: 'settings.module.metrics' },
      },
      // Drawn on every module's switch, across the settings pages.
      { id: 'module-switches', to: ['/settings'], text: 'whatsnew.change.moduleSwitches' },
      {
        id: 'jd-tool',
        text: 'whatsnew.change.jdTool',
        names: { name: 'componentsCard.title' },
      },
      {
        id: 'ytdlp-updates',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.ytdlpUpdates',
        names: { name: 'componentsCard.title', page: 'settings.nav.help' },
      },
      {
        id: 'video-format',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.videoFormat',
        names: { name: 'columns.variant.video', audio: 'settings.resolvers.audioTitle' },
      },
      {
        id: 'track-tiles',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.trackTiles',
        names: { name: 'settings.resolvers.embedTitle' },
      },
      {
        id: 'files-merged',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.filesMerged',
        names: {
          name: 'settings.resolvers.filesCard',
          files: 'settings.resolvers.filesTitle',
          check: 'settings.resolvers.measureTitle',
          live: 'settings.resolvers.liveTitle',
        },
      },
      // Drawn only once a VPN is set up.
      {
        id: 'vpn-routes',
        to: ['/settings/integrations'],
        text: 'whatsnew.change.vpnRoutes',
        names: { name: 'settings.vpn.routesTitle', vpn: 'settings.vpn.title' },
      },
    ],
  },
  {
    version: '2.0.0',
    changes: [
      { id: 'overview-head', to: ['/'], text: 'whatsnew.change.overviewHead', names: { name: 'nav.overview' } },
      {
        id: 'overview-needs',
        text: 'whatsnew.change.overviewNeeds',
        names: { name: 'overview.needs.title' },
      },
      {
        id: 'overview-customize',
        to: ['/'],
        text: 'whatsnew.change.overviewCustomize',
        names: { name: 'overview.customize' },
      },
      { id: 'folder-vessel', to: ['/'], text: 'whatsnew.change.vessel', names: { name: 'disk.title' } },
      {
        id: 'fill-surface',
        to: ['/'],
        text: 'whatsnew.change.fillSurface',
        names: { name: 'disk.title', volume: 'volume.meter' },
      },
      {
        id: 'transfer-flow',
        to: ['/'],
        text: 'whatsnew.change.transferFlow',
        names: { name: 'overview.flow.title' },
      },
      {
        id: 'arrival-splash',
        to: ['/'],
        text: 'whatsnew.change.arrivalSplash',
        names: { name: 'overview.flow.title' },
      },
      {
        id: 'volume-controls',
        to: ['/'],
        text: 'whatsnew.change.volumeControls',
        names: { name: 'volume.title' },
      },
      { id: 'piece-map', to: ['/downloads'], text: 'whatsnew.change.pieceMap' },
      { id: 'seeding-line', to: ['/'], text: 'whatsnew.change.seedingLine' },
      { id: 'seeding-always', to: ['/', '/downloads'], text: 'whatsnew.change.seedingAlways' },
      { id: 'limit-markers', to: ['/', '/downloads'], text: 'whatsnew.change.limitMarkers' },
      { id: 'decimal-units', to: ['/settings/downloads'], text: 'whatsnew.change.decimalUnits' },
      {
        id: 'seed-rate',
        to: ['/downloads'],
        text: 'whatsnew.change.seedRate',
        names: { name: 'downloads.torrentsTitle', column: 'columns.speed' },
      },
      {
        id: 'line-section',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.lineSection',
        names: { name: 'settings.colours', section: 'settings.lines.title' },
      },
      // Drawn on every page of a narrow window, and listed with the first of them.
      { id: 'phone-bar', to: ['/'], text: 'whatsnew.change.phoneBar' },
      { id: 'page-actions', to: ['/'], text: 'whatsnew.change.pageActions' },
      {
        id: 'queue-state',
        to: ['/downloads'],
        text: 'whatsnew.change.queueState',
        names: { play: 'queue.play', pause: 'queue.pause' },
      },
      {
        id: 'quick-rows',
        to: ['/downloads'],
        text: 'whatsnew.change.quickRows',
        names: { name: 'quick.title' },
      },
      {
        id: 'list-bar',
        text: 'whatsnew.change.listBar',
        names: { filter: 'list.filter', sort: 'list.sort', search: 'search.toggle' },
      },
      { id: 'list-rows', to: LISTS, text: 'whatsnew.change.listRows' },
      { id: 'row-pick', to: LISTS, text: 'whatsnew.change.rowPick' },
      {
        id: 'collector-options',
        to: ['/collector'],
        text: 'whatsnew.change.collectorOptions',
        names: { cnl: 'settings.module.cnl', watch: 'intake.clipboardWatch', name: 'collector.options' },
      },
      {
        id: 'intake-glyphs',
        to: ['/collector'],
        text: 'whatsnew.change.intakeGlyphs',
        names: { cnl: 'settings.module.cnl', watch: 'intake.clipboardWatch', intake: 'settings.sectionLinkIntake' },
      },
      {
        id: 'add-links-home',
        to: ['/collector'],
        text: 'whatsnew.change.addLinksHome',
        names: { name: 'collector.add' },
      },
      {
        id: 'collector-filter',
        to: ['/collector'],
        text: 'whatsnew.change.collectorFilter',
        names: { filter: 'list.filter' },
      },
      { id: 'instance-cards', to: INSTANCES, text: 'whatsnew.change.instanceCards' },
      { id: 'net-handover', to: INSTANCES, text: 'whatsnew.change.handover' },
      { id: 'instance-kind', text: 'whatsnew.change.instanceKind', names: { name: 'instances.title' } },
      {
        id: 'instance-badges',
        to: INSTANCES,
        text: 'whatsnew.change.instanceBadges',
        names: { name: 'instances.title' },
      },
      { id: 'app-logo', to: INSTANCES, text: 'whatsnew.change.appLogo', names: { name: 'instances.title' } },
      { id: 'account-picker', to: ACCOUNTS, text: 'whatsnew.change.accountPicker' },
      { id: 'hoster-logos', to: ACCOUNTS, text: 'whatsnew.change.hosterLogos' },
      { id: 'account-rows', to: ACCOUNTS, text: 'whatsnew.change.accountRows' },
      { id: 'import-gone', to: ACCOUNTS, text: 'whatsnew.change.importGone', names: { name: 'accounts.debrid.title' } },
      {
        id: 'priority-flow',
        to: ACCOUNTS,
        text: 'whatsnew.change.priorityFlow',
        names: { name: 'accounts.routing.priorityTitle' },
      },
      {
        id: 'priority-tips',
        to: ACCOUNTS,
        text: 'whatsnew.change.priorityTips',
        names: { name: 'accounts.routing.priorityTitle' },
      },
      {
        id: 'captcha-priority',
        to: ACCOUNTS,
        text: 'whatsnew.change.captchaPriority',
        names: { name: 'settings.captcha.orderTitle', download: 'accounts.routing.priorityTitle' },
      },
      {
        id: 'priority-names',
        to: ACCOUNTS,
        text: 'whatsnew.change.priorityNames',
        names: { download: 'accounts.routing.priorityTitle', captcha: 'settings.captcha.orderTitle' },
      },
      {
        id: 'priority-start-names',
        to: ACCOUNTS,
        text: 'whatsnew.change.priorityStartNames',
        names: {
          download: 'accounts.routing.priorityTitle',
          link: 'accounts.routing.priorityEntry',
          captcha: 'settings.captcha.orderTitle',
          newCaptcha: 'settings.captcha.orderEntry',
        },
      },
      {
        id: 'priority-accounts',
        to: ACCOUNTS,
        text: 'whatsnew.change.priorityAccounts',
        names: { download: 'accounts.routing.priorityTitle', captcha: 'settings.captcha.orderTitle' },
      },
      { id: 'settings-search', to: ['/settings'], text: 'whatsnew.change.settingsSearch' },
      // Drawn in every window and list that is searched, and listed with the
      // first page that has one in view.
      { id: 'search-box', to: ['/settings', ...LISTS, ...ACCOUNTS], text: 'whatsnew.change.searchBox' },
      {
        id: 'search-button',
        to: ['/settings/advanced', '/settings/diagnostics'],
        text: 'whatsnew.change.searchButton',
        names: {
          search: 'search.toggle',
          downloads: 'nav.downloads',
          collector: 'nav.collector',
          advanced: 'settings.nav.advanced',
          log: 'settings.diagnostics.logTitle',
        },
      },
      { id: 'picker-search-field', text: 'whatsnew.change.pickerSearch' },
      { id: 'picker-form', to: ACCOUNTS, text: 'whatsnew.change.pickerForm' },
      {
        id: 'display-card',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.displayCard',
        names: {
          name: 'settings.look.displayTitle',
          lang: 'lang.label',
          theme: 'settings.theme',
          shape: 'settings.shape',
          motion: 'settings.motion.title',
          rows: 'settings.rowHeight.title',
        },
      },
      {
        id: 'look-glyphs',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.lookGlyphs',
        names: { theme: 'settings.theme', shape: 'settings.shape', motion: 'settings.motion.title' },
      },
      {
        id: 'sidebar-card',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.sidebarCard',
        names: { name: 'settings.sidebar.title', accounts: 'nav.accounts', instances: 'nav.instances' },
      },
      // The next two are drawn only in the desktop app.
      {
        id: 'window-card',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.windowCard',
        names: { name: 'settings.window.title' },
      },
      {
        id: 'desktop-card',
        to: ['/settings/appearance'],
        text: 'whatsnew.change.desktopCard',
        names: { awake: 'settings.module.keepawake', name: 'settings.window.title', modules: 'settings.nav.modules' },
      },
      {
        id: 'updates-card',
        to: ['/settings/help'],
        text: 'whatsnew.change.updatesCard',
        names: { name: 'componentsCard.title' },
      },
      {
        id: 'built-in',
        to: ['/settings/help'],
        text: 'whatsnew.change.builtIn',
        names: { name: 'componentsCard.title', updates: 'componentsCard.title' },
      },
      { id: 'jd-update', text: 'whatsnew.change.jdUpdate', names: { updates: 'componentsCard.title' } },
      { id: 'row-window', to: ['/settings/rules'], text: 'whatsnew.change.rowWindow' },
      { id: 'pairing-steps', to: ['/settings/pairing'], text: 'whatsnew.change.pairingSteps' },
      { id: 'pairing-group', to: ['/settings/pairing'], text: 'whatsnew.change.pairingGroup' },
      {
        id: 'relay-serve',
        to: ['/settings/pairing'],
        text: 'whatsnew.change.relayServe',
        names: { name: 'relay.serve' },
      },
      { id: 'after-download', to: ['/settings/archives'], text: 'whatsnew.change.afterDownload' },
      {
        id: 'week-band',
        to: ['/settings/schedule'],
        text: 'whatsnew.change.weekBand',
        names: { name: 'settings.module.scheduler' },
      },
      {
        id: 'day-curve',
        to: ['/settings/schedule'],
        text: 'whatsnew.change.dayCurve',
        names: { name: 'settings.module.scheduler' },
      },
      {
        id: 'routes',
        to: ['/settings/connections'],
        text: 'whatsnew.change.routes',
        names: { name: 'settings.module.connections' },
      },
      { id: 'reconnect-scene', to: ['/settings/reconnect'], text: 'whatsnew.change.reconnectScene' },
      {
        id: 'ways-in',
        to: ['/settings/collector'],
        text: 'whatsnew.change.waysIn',
        names: { rainbow: 'settings.rainbow' },
      },
      // Every settings page has such rows, and the crawler's depth is the one shown.
      { id: 'setting-rows', to: ['/settings/collector'], text: 'whatsnew.change.settingRows' },
      { id: 'settings-width', to: ['/settings'], text: 'whatsnew.change.settingsWidth' },
      {
        id: 'mirror-policy',
        to: ['/settings/collector'],
        text: 'whatsnew.change.mirrorPolicy',
        names: { name: 'settings.advanced.mirrorsTitle' },
      },
      { id: 'seed-ring', to: ['/settings/torrents'], text: 'whatsnew.change.seedRing' },
      { id: 'rule-switch', to: ['/settings/rules'], text: 'whatsnew.change.ruleSwitch' },
      {
        id: 'merge-files',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.mergeFiles',
        names: { name: 'settings.resolvers.mergeFiles' },
      },
      {
        id: 'audio-best',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.audioBest',
        names: {
          best: 'settings.resolvers.quality.best',
          name: 'settings.resolvers.audioTitle',
          defaults: 'settings.resolvers.variantDefaults',
        },
      },
      {
        id: 'variant-blocks',
        to: ['/settings/resolvers'],
        text: 'whatsnew.change.variantBlocks',
        names: { name: 'settings.resolvers.variantDefaults' },
      },
      { id: 'selftest-pulse', to: ['/settings/health'], text: 'whatsnew.change.selftestPulse' },
      {
        id: 'health-reason',
        to: ['/settings/health'],
        text: 'whatsnew.change.healthReason',
        names: { name: 'settings.health.parts' },
      },
      {
        id: 'jd-state',
        text: 'whatsnew.change.jdState',
        names: {
          free: 'settings.accounts.freeTitle',
          parts: 'settings.health.parts',
          health: 'settings.nav.health',
          updates: 'componentsCard.title',
        },
      },
      {
        id: 'health-parts',
        to: ['/settings/health'],
        text: 'whatsnew.change.healthParts',
        names: { name: 'settings.health.parts' },
      },
      { id: 'test-button', to: ['/accounts'], text: 'whatsnew.change.testButton' },
      // Drawn in the captcha window, which a test captcha on the Accounts page opens.
      {
        id: 'captcha-refresh',
        to: ACCOUNTS,
        text: 'whatsnew.change.captchaRefresh',
        names: { name: 'captcha.title', refresh: 'captcha.refresh' },
      },
      {
        id: 'fdroid',
        to: ['/settings/browsertools'],
        text: 'whatsnew.change.fdroid',
        names: { soon: 'settings.browsertools.soon' },
      },
      {
        id: 'info-tile',
        to: ['/settings/help'],
        text: 'whatsnew.change.infoTile',
        names: { name: 'settings.nav.help' },
      },
      {
        id: 'news-button',
        to: ['/settings/help'],
        text: 'whatsnew.change.newsButton',
        names: { name: 'componentsCard.title' },
      },
      // Drawn in the window the Components card's button opens.
      { id: 'news-toggle', to: ['/settings/help'], text: 'whatsnew.change.newsToggle' },
      {
        id: 'manual-button',
        to: ['/settings/help'],
        text: 'whatsnew.change.manualButton',
        names: { name: 'settings.info.manual' },
      },
    ],
  },
];

export const CHANGES: Change[] = RELEASES.flatMap((release) =>
  release.changes.map((change) => ({ ...change, since: release.version })),
);

type Translate = (key: TranslationKey, vars?: Record<string, string | number>) => string;

/** sentenceOf is what a change says, with the labels it quotes in the reader's language. */
export function sentenceOf(t: Translate, change: Change): string {
  const names = Object.entries(change.names ?? {}).map(([name, key]) => [name, t(key)]);
  return t(change.text, Object.fromEntries(names));
}

type Version = [number, number, number];

function parse(version: string): Version | null {
  const m = /^v?(\d+)\.(\d+)\.(\d+)$/.exec(version.split('+')[0].trim());
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}

/** releaseOf is a version stamp's release number without its `v`, or '' for a preview or branch build. */
export function releaseOf(version: string): string {
  const v = parse(version);
  return v ? v.join('.') : '';
}

/** newer tells whether release a came after release b. */
export function newer(a: string, b: string): boolean {
  const x = parse(a);
  const y = parse(b);
  if (!x || !y) return false;
  return (x[0] - y[0] || x[1] - y[1] || x[2] - y[2]) > 0;
}

/** What the interface state keeps under the field NEWS_FIELD. */
export interface NewsRecord {
  /** The version the record was last settled for. */
  version: string;
  /** The release the instance ran before the last update, '' when it is not known. */
  from: string;
  /** Every change clicked away, of whichever release. */
  seen: string[];
  /** The window has opened by itself for this version. */
  notes: boolean;
}

/** The record older versions kept: the changes of one release, named by the release before it. */
interface OneRelease {
  version: string;
  after: string;
  seen: string[];
  notes: boolean;
}

export const NEWS_FIELD = 'whatsNew';

function isRecord(v: unknown): v is NewsRecord | OneRelease {
  const r = v as NewsRecord | null;
  return !!r && typeof r === 'object' && typeof r.version === 'string' && Array.isArray(r.seen);
}

/**
 * takeOver reads a record in the form older versions kept. They marked only
 * the release after `after`, so every other change up to the version it ran
 * counts as seen, and of that release the ones clicked away.
 */
function takeOver(old: OneRelease): NewsRecord {
  const marked = [...RELEASES].reverse().find((r) => newer(r.version, old.after))?.version;
  const ran = releaseOf(old.version);
  const clicked = new Set(old.seen);
  const seen = CHANGES.filter(
    (c) => (ran === '' || !newer(c.since, ran)) && (c.since !== marked || clicked.has(c.id)),
  ).map((c) => c.id);
  return { version: old.version, from: '', seen, notes: old.notes === true };
}

/**
 * recordFor is what to keep for the running version given what was kept last.
 * The same version keeps its record. After an update every change not seen yet
 * is new, what was seen stays, and the window is still to open. Nothing kept is a first install, which
 * marks nothing, unless `settled` says the instance was in use before it kept
 * such a record.
 */
export function recordFor(stored: unknown, running: string, settled: boolean): NewsRecord {
  let kept: NewsRecord | null = null;
  if (isRecord(stored)) kept = 'from' in stored && typeof stored.from === 'string' ? stored : takeOver(stored as OneRelease);
  if (kept && kept.version === running) return kept;
  if (!kept && !settled) return { version: running, from: '', seen: CHANGES.map((c) => c.id), notes: true };
  const from = kept ? releaseOf(kept.version) : '';
  // A change seen once stays seen, also when the patch release it came with
  // was folded into a later one and its change moved there.
  return { version: running, from, seen: kept?.seen ?? [], notes: false };
}

/** changesOf is every change up to the running release; a build without a release number has them all. */
export function changesOf(record: NewsRecord): Change[] {
  const running = releaseOf(record.version);
  return running ? CHANGES.filter((c) => !newer(c.since, running)) : CHANGES;
}

/**
 * releasesShown is what the window shows a card for, newest first: every
 * release since the one left at the last update, any release with a change
 * still unseen, and the running one. The release notes this build carries
 * name the releases that brought no change of their own.
 */
export function releasesShown(record: NewsRecord, unseen: Change[], notes: Record<string, string> = __RELEASE_NOTES__): string[] {
  const running = releaseOf(record.version);
  const shown = new Set(unseen.map((c) => c.since));
  if (running) shown.add(running);
  if (record.from) {
    for (const version of [...Object.keys(notes), ...RELEASES.map((r) => r.version)]) {
      if (newer(version, record.from) && (!running || !newer(version, running))) shown.add(version);
    }
  }
  return [...shown].sort((a, b) => (newer(a, b) ? -1 : newer(b, a) ? 1 : 0));
}

/** routeOf is a route as the app draws it: a folded settings page stands for the page holding its cards. */
export function routeOf(to: string): string {
  const m = /^\/settings\/([^/]+)$/.exec(to);
  return m ? `/settings/${pageId(m[1])}` : to;
}

/** isAt reports whether `here` is one of the addresses a change is drawn at, or a page of a section it is drawn in. */
export function isAt(change: PlacedChange, here: string): boolean {
  return change.to.some((to) => {
    const route = routeOf(to);
    return route === here || here.startsWith(`${route}/`);
  });
}

/**
 * trail lists the addresses whose links lead from `here` towards `to`: the
 * page itself and the section above it. A link to where the reader already is,
 * or to a section they are inside, leads nowhere new and is left out.
 */
export function trail(to: string, here: string): string[] {
  const route = routeOf(to);
  const parts = route.split('/').filter(Boolean);
  const steps = parts.length === 0 ? ['/'] : parts.map((_, i) => `/${parts.slice(0, i + 1).join('/')}`);
  return steps.filter((step) => step !== here && !here.startsWith(`${step}/`));
}

const REPO_URL = 'https://github.com/junkerderprovinz/knightloader';

/** releaseNotesPage is where GitHub shows a version's release notes, or every release for a build without a tag. */
export function releaseNotesPage(version: string): string {
  const release = releaseOf(version);
  return release ? `${REPO_URL}/releases/tag/v${release}` : `${REPO_URL}/releases`;
}

/** bundledNotes is the release notes this build carries for a version, '' when it has none. */
export function bundledNotes(version: string, bundle: Record<string, string> = __RELEASE_NOTES__): string {
  return (bundle[releaseOf(version)] ?? '').trim();
}

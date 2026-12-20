// What the settings search knows about: every page, every card on it, and the
// caption and (i) text of every row, as translation keys. The search resolves
// them through `t`, so the index is in the reader's language.
//
// It is written by hand rather than derived, because settings pages reach the
// catalogue through several helpers, keep keys in other files, share files
// between rail entries and do not map key prefixes to pages.
// web/check-settings-search.mjs keeps it in step with the pages; `--dump`
// prints what the pages draw.
//
// The import is type-only, since the check script reads this file as text.
import type { TranslationKey } from '../../lib/i18n';

/** One control's caption and its (i) text; the caption is what a result shows and where it jumps. */
export interface SettingsRow {
  /** The key passed as `label`, which Caption emits as `data-glim-label` for the jump. */
  key: TranslationKey;
  /** The exact key passed to its `hint`, when it has one. */
  hint?: TranslationKey;
}

/** One Card; `title` is its SectionTitle key, unique within the card. */
export interface SettingsCard {
  title: TranslationKey;
  /** SectionTitle's own optional `hint`. */
  hint?: TranslationKey;
  rows: SettingsRow[];
  /**
   * Short names on the card that are not rows, such as a badge, a caption
   * beside a bare Toggle or an aria-label. They show as results and jump to the
   * card, since there is no caption to scroll to.
   */
  also?: TranslationKey[];
  /** Prose on the card; searched, never shown as a result's text. */
  body?: TranslationKey[];
  /** A card only the desktop app draws, so a browser tab does not offer it. */
  desktop?: true;
}

/**
 * SETTINGS_INDEX is keyed by the page id from featurePages, with the cards in
 * the order the page draws them. Only pages the server sends are offered.
 *
 * A module switch is a row keyed settings.module.<id>, except on a card titled
 * by that module: there the switch's caption is the title, so it has no row of
 * its own and its (i) goes in `body`. ModuleSwitchBadge finds the switch
 * either way.
 */
export const SETTINGS_INDEX: Record<string, SettingsCard[]> = {
  collector: [
    {
      title: 'settings.sectionLinkIntake',
      hint: 'settings.linkIntakeHint',
      rows: [
        { key: 'settings.module.cnl', hint: 'settings.linkIntake.cnlHint' },
        { key: 'intake.clipboardWatch', hint: 'intake.clipboardWatchHint' },
        { key: 'intake.clipboardPopup', hint: 'intake.clipboardPopupHint' },
        { key: 'intake.clipboardPopupTime', hint: 'intake.clipboardPopupTimeHint' },
        { key: 'intake.clipboardPopupPlace', hint: 'intake.clipboardPopupPlaceHint' },
        { key: 'intake.clipboardWatchTarget', hint: 'intake.clipboardWatchTargetHint' },
        { key: 'settings.autoStart', hint: 'settings.autoStartHint' },
        { key: 'settings.module.watch', hint: 'settings.watchDirFilesHint' },
        { key: 'task.folder' },
      ],
    },
    {
      title: 'settings.downloads.collectorTitle',
      rows: [
        { key: 'settings.downloads.autoConfirmDelay', hint: 'settings.downloads.autoConfirmDelayHint' },
        { key: 'settings.downloads.dupesOnStart', hint: 'settings.downloads.dupesOnStartHint' },
        { key: 'settings.downloads.offlineOnStart', hint: 'settings.downloads.offlineOnStartHint' },
        { key: 'settings.downloads.addAtTop', hint: 'settings.downloads.addAtTopHint' },
      ],
      // What the countdown row reads while its switch is off.
      body: ['settings.downloads.autoConfirmOff'],
    },
    {
      title: 'settings.module.crawler',
      rows: [
        { key: 'settings.crawl.depth', hint: 'settings.crawl.depthHint' },
        { key: 'settings.crawl.maxPages', hint: 'settings.crawl.maxPagesHint' },
        { key: 'settings.crawl.sameHost', hint: 'settings.crawl.sameHostHint' },
        { key: 'settings.crawl.include', hint: 'settings.crawl.includeHint' },
        { key: 'settings.crawl.exclude', hint: 'settings.crawl.excludeHint' },
      ],
      body: ['settings.crawl'],
    },
    {
      title: 'settings.advanced.mirrorsTitle',
      rows: [
        { key: 'settings.advanced.mirrorPolicy', hint: 'settings.advanced.mirrorPolicyHint' },
        { key: 'settings.advanced.keepMirrors', hint: 'settings.advanced.keepMirrorsHint' },
        { key: 'settings.advanced.mirrorFailover', hint: 'settings.advanced.mirrorFailoverHint' },
        { key: 'settings.advanced.rejectDownloaded', hint: 'settings.advanced.rejectDownloadedHint' },
      ],
    },
  ],

  downloads: [
    {
      title: 'settings.downloads.locationTitle',
      // The folder check is the card's second group, under a heading of its own.
      rows: [
        { key: 'settings.downloadDir', hint: 'settings.downloadDirHint' },
        { key: 'settings.subfolderByPackage' },
        { key: 'settings.downloads.workDir', hint: 'settings.downloads.workDirHint' },
        { key: 'settings.owner.checkTitle', hint: 'settings.owner.checkHint' },
      ],
      // The check draws no captioned rows, so its button and the role names go here.
      also: [
        'settings.owner.run',
        'settings.owner.role.downloads',
        'settings.owner.role.work',
        'settings.owner.role.category',
        'settings.owner.role.watch',
      ],
      // The download folder's hint is two keys glued together at the call
      // site. The check's sentences are where words like "chown" live.
      body: [
        'settings.pathVars',
        'settings.owner.never',
        'settings.owner.checkedAt',
        'settings.owner.checkFailed',
        'settings.owner.v.ok',
        'settings.owner.v.ownerMismatch',
        'settings.owner.v.groupUnreadable',
        'settings.owner.v.dirUnreadable',
        'settings.owner.v.notWritable',
        'settings.owner.v.missing',
        'settings.owner.v.unknown',
        'settings.owner.fix.user',
        'settings.owner.fix.chown',
        'settings.owner.fix.mask',
        'settings.owner.fix.recreate',
        'settings.owner.fix.past',
      ],
    },
    {
      title: 'settings.advanced.reclaimTitle',
      rows: [
        { key: 'settings.downloads.collision', hint: 'settings.downloads.collisionHint' },
        { key: 'settings.downloads.collisionAttempts', hint: 'settings.downloads.collisionAttemptsHint' },
        { key: 'settings.advanced.reclaimTrust', hint: 'settings.advanced.reclaimTrustHint' },
      ],
    },
    {
      title: 'settings.downloads.limitsTitle',
      rows: [
        { key: 'settings.maxConcurrent', hint: 'settings.maxConcurrentHint' },
        { key: 'settings.maxPerHost', hint: 'settings.maxPerHostHint' },
        { key: 'settings.chunks', hint: 'settings.chunksHint' },
        { key: 'settings.multiSource', hint: 'settings.multiSourceHint' },
        { key: 'settings.globalSpeedLimit', hint: 'settings.speedHint' },
        { key: 'settings.maxRetries', hint: 'settings.maxRetriesHint' },
        { key: 'settings.resumeOnStart', hint: 'settings.resumeOnStartHint' },
        { key: 'settings.keepFinishedDays', hint: 'settings.keepFinishedDaysHint' },
        { key: 'settings.historyMax', hint: 'settings.historyMaxHint' },
        { key: 'settings.module.checksums', hint: 'settings.verifyChecksums' },
        { key: 'settings.preParser', hint: 'settings.preParserHint' },
      ],
    },
    {
      title: 'settings.stall.title',
      rows: [
        { key: 'settings.stall.enabled', hint: 'settings.stall.enabledHint' },
        { key: 'settings.stall.timeout', hint: 'settings.stall.timeoutHint' },
        { key: 'settings.stall.reconnect', hint: 'settings.stall.reconnectHint' },
        { key: 'settings.stall.restart', hint: 'settings.stall.restartHint' },
        { key: 'settings.stall.maxRestarts', hint: 'settings.stall.maxRestartsHint' },
      ],
    },
    {
      title: 'settings.downloads.diskTitle',
      hint: 'settings.downloads.diskHint',
      rows: [
        { key: 'settings.downloads.diskReserve', hint: 'settings.downloads.diskReserveHint' },
        { key: 'settings.downloads.diskLowSpace', hint: 'settings.downloads.diskLowSpaceHint' },
        { key: 'settings.downloads.diskCriticalSpace', hint: 'settings.downloads.diskCriticalSpaceHint' },
      ],
    },
    {
      title: 'settings.volume.title',
      hint: 'settings.volume.titleHint',
      rows: [
        { key: 'settings.volume.cap', hint: 'settings.volume.capHint' },
        { key: 'settings.volume.resetDay', hint: 'settings.volume.resetDayHint' },
        { key: 'settings.volume.action', hint: 'settings.volume.actionHint' },
        { key: 'settings.volume.throttle', hint: 'settings.volume.throttleHint' },
      ],
    },
    {
      title: 'settings.module.feeds',
      hint: 'settings.feeds.titleHint',
      rows: [
        { key: 'settings.feeds.import', hint: 'settings.feeds.importHint' },
        { key: 'settings.feeds.export', hint: 'settings.feeds.exportHint' },
        { key: 'settings.feeds.kind', hint: 'settings.feeds.kindHint' },
        { key: 'settings.feeds.url', hint: 'settings.feeds.urlHint' },
        { key: 'settings.feeds.channelUrl', hint: 'settings.feeds.channelUrlHint' },
        { key: 'settings.feeds.searchUrl', hint: 'settings.feeds.searchUrlHint' },
        { key: 'settings.feeds.name', hint: 'settings.feeds.nameHint' },
        { key: 'settings.feeds.interval', hint: 'settings.feeds.intervalHint' },
        { key: 'settings.feeds.sectionMediathek', hint: 'settings.feeds.sectionMediathekHint' },
        { key: 'settings.feeds.mediathekChannel', hint: 'settings.feeds.mediathekChannelHint' },
        { key: 'settings.feeds.mediathekTopic', hint: 'settings.feeds.mediathekTopicHint' },
        { key: 'settings.feeds.mediathekTitle', hint: 'settings.feeds.mediathekTitleHint' },
        { key: 'settings.feeds.mediathekQuality', hint: 'settings.feeds.mediathekQualityHint' },
        { key: 'settings.feeds.mediathekSubtitles', hint: 'settings.feeds.mediathekSubtitlesHint' },
        { key: 'settings.feeds.sectionEntries' },
        { key: 'settings.feeds.backfill', hint: 'settings.feeds.backfillHint' },
        { key: 'settings.feeds.filter', hint: 'settings.feeds.filterHint' },
        { key: 'settings.feeds.exclude', hint: 'settings.feeds.excludeHint' },
        { key: 'settings.feeds.minMinutes', hint: 'settings.feeds.minMinutesHint' },
        { key: 'settings.feeds.maxMinutes', hint: 'settings.feeds.maxMinutesHint' },
        { key: 'settings.feeds.allowDownloaded', hint: 'settings.feeds.allowDownloadedHint' },
        { key: 'settings.feeds.sectionDownloads' },
        { key: 'settings.feeds.autoStart', hint: 'settings.feeds.autoStartHint' },
        { key: 'settings.feeds.dir', hint: 'settings.feeds.dirHint' },
        { key: 'settings.feeds.naming', hint: 'settings.feeds.namingHint' },
        { key: 'settings.feeds.library', hint: 'settings.feeds.libraryHint' },
        { key: 'settings.feeds.priority', hint: 'settings.feeds.priorityHint' },
        { key: 'settings.feeds.sectionYtdlp', hint: 'settings.feeds.sectionYtdlpHint' },
        { key: 'settings.feeds.media', hint: 'settings.feeds.mediaHint' },
        { key: 'settings.resolvers.sponsorBlock', hint: 'settings.feeds.sponsorBlockHint' },
        { key: 'settings.feeds.status', hint: 'settings.feeds.lastPolledHint' },
        { key: 'settings.feeds.testResult', hint: 'settings.feeds.testHint' },
      ],
      also: ['settings.feeds.test', 'settings.feeds.subscribeSearch', 'settings.feeds.subscribeOlder'],
    },
    {
      title: 'downloads.listTitle',
      rows: [
        { key: 'settings.downloads.finishedCard', hint: 'settings.downloads.finishedCardHint' },
        { key: 'settings.downloads.torrentCard', hint: 'settings.downloads.torrentCardHint' },
      ],
    },
  ],

  archives: [
    {
      title: 'settings.archives.journey',
      hint: 'settings.archives.journeyHint',
      rows: [],
      // The names the hint is filled with: the stations and the switches they follow.
      body: [
        'status.verifying',
        'settings.module.checksums',
        'settings.nav.downloads',
        'status.repairing',
        'picture.journey.move',
        'settings.downloads.workDir',
        'picture.journey.cleanup',
      ],
    },
    {
      title: 'settings.module.extraction',
      rows: [
        { key: 'settings.archives.destination', hint: 'settings.archives.destinationHint' },
        { key: 'settings.archives.subfolder', hint: 'settings.archives.subfolderHint' },
        { key: 'settings.archives.moveTo', hint: 'settings.archives.moveToHint' },
        { key: 'settings.archives.collision', hint: 'settings.archives.collisionHint' },
        { key: 'settings.archivePasswords', hint: 'settings.archivePasswordsHint' },
      ],
      body: ['settings.modules.about.extraction', 'settings.pathVars'],
    },
    {
      title: 'settings.archives.afterwards',
      rows: [
        { key: 'settings.archives.disposal', hint: 'settings.archives.disposalHint' },
        { key: 'settings.archives.retention', hint: 'settings.archives.retentionHint' },
        { key: 'settings.archives.infoFiles', hint: 'settings.archives.infoFilesHint' },
      ],
    },
  ],

  // The General tab, Look.tsx's `{general && …}` half.
  look: [
    // The event rows come from NOTIFY_EVENTS and never appear in the page's
    // source, so quiet mode is the only row indexed.
    {
      title: 'notifications.title',
      hint: 'notifications.titleHint',
      rows: [{ key: 'notifications.quiet', hint: 'notifications.quietHint' }],
    },
    { title: 'settings.dialogs.title', hint: 'settings.dialogs.hint', rows: [] },
    // Its hint depends on how this instance runs.
    {
      title: 'settings.system.lifecycleTitle',
      rows: [],
      also: ['settings.system.quit', 'settings.system.restart', 'settings.system.shuttingDownTitle'],
      body: [
        'settings.system.unavailable',
        'settings.system.lifecycleNoteDesktop',
        'settings.system.lifecycleNoteContainer',
      ],
    },
    // The backup card, whose rows are its three tiles and the folder.
    {
      title: 'settings.autoBackup.title',
      hint: 'settings.autoBackup.titleHint',
      rows: [
        { key: 'settings.backupCard.everyDays', hint: 'settings.autoBackup.intervalHint' },
        { key: 'settings.backupCard.at', hint: 'settings.backupCard.atHint' },
        { key: 'settings.backupCard.keep', hint: 'settings.autoBackup.keepHint' },
        { key: 'settings.backupCard.folder', hint: 'settings.autoBackup.whereHint' },
      ],
      // The sign-ins switch and the buttons, with no anchor of their own. The
      // restore's strings stay out: its dialog exists only once a file is chosen.
      also: [
        'settings.backupCard.credentials',
        'settings.backupCard.set',
        'settings.backupCard.remove',
        'settings.system.backupButton',
        'settings.system.restoreButton',
      ],
    },
    {
      title: 'settings.jdimport.cardTitle',
      hint: 'settings.jdimport.cardHint',
      rows: [
        { key: 'settings.jdimport.uploadButton', hint: 'settings.jdimport.uploadText' },
        { key: 'settings.jdimport.folderButton', hint: 'settings.jdimport.pathHint' },
      ],
      // The preview's strings stay out: its dialog exists only once a folder is read.
    },
  ],

  // The `{appearance && …}` half of the same component.
  appearance: [
    // The window's switches carry the tray menu's own words. A browser tab
    // draws the card with a sentence in their place and the keep awake switch.
    {
      title: 'settings.window.title',
      hint: 'settings.window.hint',
      rows: [
        { key: 'tray.startHidden', hint: 'settings.window.startHiddenHint' },
        { key: 'tray.closeToTray', hint: 'settings.window.closeToTrayHint' },
        { key: 'tray.minimiseToTray', hint: 'settings.window.minimiseToTrayHint' },
        { key: 'tray.captcha', hint: 'settings.window.captchaHint' },
        { key: 'settings.module.keepawake', hint: 'settings.downloads.keepAwakeHint' },
      ],
      body: [
        'settings.window.noTray',
        'settings.window.desktopOnly',
        'tray.raiseOff',
        'tray.raiseFront',
        'tray.raiseFocus',
        'settings.downloads.keepAwakeContainerHint',
      ],
    },
    {
      title: 'settings.look.displayTitle',
      rows: [
        { key: 'lang.label' },
        { key: 'settings.region', hint: 'settings.regionHint' },
        { key: 'settings.theme', hint: 'settings.themeHint' },
        { key: 'settings.oled', hint: 'settings.oledHint' },
        { key: 'settings.toneStrength' },
        { key: 'settings.shape', hint: 'settings.shapeHint' },
        { key: 'settings.motion.title', hint: 'settings.motion.hint' },
        { key: 'settings.light.title', hint: 'settings.light.hint' },
        { key: 'settings.glyphs.title', hint: 'settings.glyphs.hint' },
        { key: 'settings.layout.title', hint: 'settings.layout.hint' },
        { key: 'settings.tileOrder.title', hint: 'settings.tileOrder.hint' },
        { key: 'settings.rowHeight.title', hint: 'settings.rowHeight.hint' },
        { key: 'settings.listShade.title', hint: 'settings.listShade.hint' },
      ],
      also: ['settings.toneNeutral', 'settings.toneSoft', 'settings.toneStrong'],
      // The choice the theme's hint is filled with.
      body: ['theme.system'],
    },
    {
      title: 'settings.labels',
      hint: 'settings.labelsHint',
      rows: [
        { key: 'settings.labels.buttons' },
        { key: 'settings.labels.sidebar', hint: 'settings.axisSidebarHint' },
        { key: 'settings.labels.tabs' },
        { key: 'settings.labels.bottombar', hint: 'settings.axisBottombarHint' },
      ],
    },
    {
      title: 'settings.sidebar.title',
      rows: [
        { key: 'settings.sidebar.overview', hint: 'settings.sidebar.overviewHint' },
        { key: 'settings.sidebar.accounts', hint: 'settings.sidebar.accountsHint' },
        { key: 'settings.sidebar.instances', hint: 'settings.sidebar.instancesHint' },
      ],
    },
    {
      title: 'settings.colours',
      // The heading over the colours of the two speed graphs.
      rows: [{ key: 'settings.lines.title' }],
      // The other rows are captions beside a bare Toggle, with no anchor.
      also: [
        'settings.accent',
        'settings.tone',
        'settings.rainbow',
        'settings.rainbowOn',
        'settings.rainbowReactive',
        'settings.rainbowRotate',
        'settings.rainbowPaletteLabel',
        'settings.accentReset',
        'settings.lines.download',
        'settings.lines.seeding',
      ],
      body: [
        'settings.accentHint',
        'settings.toneHint',
        'settings.lines.downloadHint',
        'settings.lines.seedingHint',
        // The accent's (i) while rainbow mode owns the colours.
        'settings.accentRainbowOwns',
        'settings.rainbowHint',
        'settings.rainbowReactiveHint',
        'settings.rainbowRotateHint',
        'settings.rainbowPaletteHint',
      ],
    },
  ],

  accounts: [
    {
      title: 'settings.accounts.freeTitle',
      rows: [{ key: 'settings.accounts.allowFree', hint: 'settings.accounts.allowFreeHint' }],
    },
    // The solver rows are named by the server. When the accounts start and
    // the test captcha are the card's groups under the picture.
    {
      title: 'settings.captcha.orderTitle',
      hint: 'settings.captcha.orderHint',
      rows: [
        { key: 'settings.captcha.whenTitle' },
        { key: 'settings.captcha.onlyUnwatched', hint: 'settings.captcha.onlyUnwatchedHint' },
        { key: 'settings.captcha.wait', hint: 'settings.captcha.waitHint' },
        { key: 'settings.captcha.testTitle' },
        { key: 'settings.captcha.testKind', hint: 'settings.captcha.testKindHint' },
        { key: 'settings.captcha.test', hint: 'settings.captcha.testHint' },
        { key: 'settings.captcha.testSolvers', hint: 'settings.captcha.testSolversHint' },
      ],
      // The hint sends the reader to the captcha accounts card by its name.
      also: ['accounts.captcha.title'],
      body: [
        'settings.captcha.orderIntro',
        'settings.captcha.orderEmpty',
        'settings.modules.about.captcha',
        'settings.modules.reason.captchaNoJD',
      ],
    },
    // The fields are in the windows the tiles open, so they lead to the card.
    {
      title: 'accounts.newAccount',
      rows: [],
      also: [
        'accounts.accountLabel',
        'accounts.server.hostField',
        'accounts.usenet.host',
        'accounts.usenet.port',
        'accounts.usenet.tls',
        'accounts.usernameField',
        'accounts.passwordField',
        'accounts.usenet.connections',
        'accounts.usenet.level',
        'accounts.usenet.retention',
        'accounts.usenet.optional',
        'accounts.usenet.test',
      ],
      body: [
        'accounts.debrid.hint',
        'accounts.captcha.hint',
        'accounts.captcha.jd',
        'accounts.server.hint',
        'accounts.server.hostHint',
        'accounts.accountLabelHint',
        'accounts.keyLabel',
        'accounts.keyHint',
        'accounts.usenet.hint',
        'accounts.usenet.hostHint',
        'accounts.usenet.portHint',
        'accounts.usenet.tlsHint',
        'accounts.usenet.loginHint',
        'accounts.usenet.connectionsHint',
        'accounts.usenet.levelHint',
        'accounts.usenet.retentionHint',
        'accounts.usenet.optionalHint',
      ],
    },
    {
      title: 'accounts.routing.priorityTitle',
      hint: 'accounts.routing.orderHint',
      rows: [],
      body: ['accounts.routing.orderHintTorrents', 'accounts.routing.priorityIntro', 'accounts.routing.priorityAutoHint'],
    },
  ],

  integrations: [
    {
      title: 'settings.vpn.title',
      hint: 'settings.vpn.cardHint',
      rows: [],
      also: [
        'settings.vpn.add',
        'settings.vpn.pick',
        'settings.vpn.use',
        'accounts.rowActions',
        'settings.vpn.col.port',
      ],
      // The empty card, and the picker's window, which opens from Add.
      body: [
        'settings.vpn.empty',
        'settings.vpn.pickHint',
        'settings.vpn.portForwardingHint',
        'settings.vpn.noPortForwardingHint',
        'settings.vpn.note.kaspersky',
        'settings.vpn.note.anonine',
        'settings.vpn.note.nordvpn',
        'settings.vpn.note.pia',
        'settings.vpn.note.torguard',
        'settings.vpn.manualPortNote',
        'settings.vpn.portToForward',
        'settings.vpn.portToForwardHint',
        'settings.vpn.field.locationHint.nordvpn',
        'settings.vpn.field.locationHint.pia',
        'settings.vpn.field.locationHint.mullvad',
        'settings.vpn.field.locationHint.hideme',
        'settings.vpn.field.locationHint.torguard',
        'settings.vpn.field.locationHint.azirevpn',
        'settings.vpn.field.locationHint.obscura',
        'settings.vpn.col.portHint',
      ],
    },
    {
      title: 'settings.vpn.routesTitle',
      hint: 'settings.vpn.routesHint',
      rows: [
        { key: 'settings.vpn.route.torrents', hint: 'settings.vpn.route.torrentsHint' },
        { key: 'settings.vpn.route.hosters' },
        { key: 'settings.vpn.route.ytdlp' },
        { key: 'settings.vpn.route.debrid', hint: 'settings.vpn.route.debridHint' },
        { key: 'settings.vpn.route.usenet', hint: 'settings.vpn.route.usenetHint' },
      ],
    },
    {
      title: 'settings.access.mcp.title',
      hint: 'settings.access.mcp.intro',
      rows: [],
      // The picker's groups and the form and setup of the window that adds a client.
      also: [
        'settings.access.mcp.add',
        'settings.access.mcp.kind.desktop',
        'settings.access.mcp.kind.localModels',
        'settings.access.mcp.kind.webChat',
        'settings.access.mcp.kind.editor',
        'settings.access.mcp.kind.vscode',
        'settings.access.mcp.kind.terminal',
        'settings.access.mcp.kind.automation',
        'settings.access.mcp.config',
        'settings.access.mcp.tokenGone',
        'settings.access.tokens.name',
        'settings.access.tokens.rights',
      ],
      body: [
        'settings.access.mcp.pickHint',
        'settings.access.mcp.cloudHint', 'settings.access.mcp.nameHint', 'settings.access.mcp.rightsHint'],
    },
    // The drive's switch is the card's title, so it has no row of its own.
    {
      title: 'settings.module.debriddrive',
      rows: [
        { key: 'settings.accounts.driveRefresh', hint: 'settings.accounts.driveRefreshHint' },
        { key: 'settings.accounts.driveAddress', hint: 'settings.accounts.driveAddressHint' },
        { key: 'settings.accounts.driveRclone', hint: 'settings.accounts.driveRcloneHint' },
      ],
      also: ['common.copy', 'common.copied'],
      body: ['settings.accounts.driveHint'],
    },
  ],

  instances: [
    // The module's switch is the card's title, so it has no row of its own.
    { title: 'settings.module.federation', rows: [], body: ['settings.modules.about.federation'] },
    // The page drawn below that card.
    {
      title: 'instances.title',
      rows: [],
      // The page's floating action.
      also: ['pairing.title'],
    },
  ],

  pairing: [
    {
      title: 'pairing.phraseTitle',
      hint: 'pairing.phraseHint',
      rows: [],
      // The two tiles, the word fields, the words' window and the sub-card
      // of a group without a relay.
      also: [
        'pairing.create',
        'pairing.enter',
        'pairing.enterSub',
        'pairing.enterLabel',
        'pairing.enterLabelOther',
        'pairing.wordsLabel',
        'pairing.otherNetTitle',
      ],
      // The rest of the card's (i), and the (i) of the two windows a group
      // nobody has come to opens.
      body: ['pairing.lead', 'pairing.keyNote', 'pairing.wordsTip', 'pairing.twoBody'],
    },
    // The card in the phrase card's place once the pairing is in a fortress,
    // with the (i) of its Change.
    { title: 'pairing.movedTitle', rows: [], body: ['pairing.fortressChangePhraseAbout'] },
    {
      title: 'instances.title',
      hint: 'pairing.groupHint',
      rows: [],
      // The devices that wait for approval, and the (i) beside them.
      also: ['pairing.pendingTitle'],
      body: ['pairing.pendingTip'],
    },
    {
      title: 'settings.access.identity.title',
      rows: [
        { key: 'settings.access.identity.nameLabel', hint: 'settings.access.identity.nameHint' },
        { key: 'settings.access.identity.addressesLabel', hint: 'settings.access.identity.addressesHint' },
      ],
    },
    {
      title: 'relay.title',
      rows: [{ key: 'relay.addressLabel' }],
      // GlimStone's relay card, worded in its own texts but for these: the
      // way picker, the state on the picture and the window behind its
      // button.
      also: ['relay.project', 'relay.own', 'relay.noGroup', 'pairing.relayCheckOpen', 'relay.seesTitle'],
    },
    // GlimStone's fortress below the relay, worded in its own texts but for
    // these, which say where the phrase comes from.
    { title: 'pairing.fortressTitle', rows: [], body: ['pairing.fortressOutHint', 'pairing.fortressPhraseWhere'] },
    // The name of this server in the fortress, once KnightLoader is in one.
    {
      title: 'pairing.fortressDeviceTitle',
      rows: [{ key: 'pairing.fortressDeviceName', hint: 'pairing.fortressDeviceHint' }],
    },
  ],

  access: [
    // The sign-in tile above it is GlimStone's and draws its own cards.
    {
      title: 'master.title',
      desktop: true,
      rows: [
        { key: 'master.title', hint: 'master.hint' },
        { key: 'master.lockAfter', hint: 'master.lockAfterHint' },
      ],
    },
    {
      title: 'settings.appKeyTitle',
      rows: [
        { key: 'settings.appKeyTitle', hint: 'settings.appKeyHint' },
        { key: 'settings.access.trustedProxies', hint: 'settings.access.trustedProxiesHint' },
        { key: 'settings.module.downloadclient', hint: 'settings.modules.about.downloadclient' },
      ],
    },
  ],

  advanced: [
    {
      title: 'settings.advanced.retryTitle',
      rows: [{ key: 'settings.advanced.retryTries', hint: 'settings.advanced.retryTriesHint' }],
    },
    {
      title: 'settings.dbmaint.title',
      hint: 'settings.dbmaint.hint',
      rows: [
        { key: 'settings.dbmaint.storeSize', hint: 'settings.dbmaint.storeSizeHint' },
        { key: 'settings.dbmaint.reclaimable', hint: 'settings.dbmaint.reclaimableHint' },
        // Indexed with the (i) that only shows while the file is missing.
        { key: 'settings.dbmaint.settingsSize', hint: 'settings.dbmaint.settingsMissingHint' },
        { key: 'settings.dbmaint.check', hint: 'settings.dbmaint.checkHint' },
        { key: 'settings.dbmaint.compact', hint: 'settings.dbmaint.compactHint' },
        { key: 'settings.dbmaint.analyze', hint: 'settings.dbmaint.analyzeHint' },
        { key: 'settings.dbmaint.interval', hint: 'settings.dbmaint.intervalHint' },
        { key: 'settings.dbmaint.compactOnSchedule', hint: 'settings.dbmaint.compactOnScheduleHint' },
      ],
      also: [
        'settings.dbmaint.inBundle',
        'settings.dbmaint.settingsMissing',
        'settings.dbmaint.running',
        'settings.dbmaint.intervalNever',
        'settings.dbmaint.interval30',
        'settings.dbmaint.interval90',
        'settings.dbmaint.interval180',
        'settings.dbmaint.confirmTitle',
      ],
      body: [
        'settings.dbmaint.neverRun',
        'settings.dbmaint.lastRun',
        'settings.dbmaint.nextRun',
        'settings.dbmaint.checkOk',
        'settings.dbmaint.checkFailed',
        'settings.dbmaint.checkFailedHelp',
        'settings.dbmaint.compacted',
        'settings.dbmaint.compactedNothing',
        'settings.dbmaint.analyzed',
        'settings.dbmaint.failed',
        'settings.dbmaint.diskFullHelp',
        'settings.dbmaint.skippedBusy',
        'settings.dbmaint.busy',
        'settings.dbmaint.confirmBody',
        'settings.dbmaint.loadFailed',
      ],
    },
    {
      title: 'settings.module.metrics',
      rows: [{ key: 'settings.health.scrapeUrl' }],
      also: ['settings.health.scrapeCopy', 'settings.health.scrapeCopied'],
      body: ['settings.health.scrapeHint'],
    },
    // The key table has its own search box and stays out of the index.
    { title: 'settings.advanced.allSettings', rows: [] },
  ],

  rules: [
    {
      title: 'settings.rules.setupTitle',
      // One switch at a time, for the list the selector shows; Rules.tsx
      // shows the list a jump asks for.
      rows: [
        { key: 'settings.module.packagizer', hint: 'settings.rules.setSwitchHint' },
        { key: 'settings.module.linkfilter', hint: 'settings.rules.setSwitchHint' },
        { key: 'settings.rules.stopAfterMatch', hint: 'settings.rules.stopHint' },
      ],
      also: ['settings.rules.flavourLabel'],
    },
    {
      title: 'settings.rules.listTitle',
      // The sample fields above the picture of the list.
      rows: [{ key: 'settings.rules.testUrl', hint: 'picture.rules.sampleHint' }, { key: 'settings.rules.testFilename' }],
      // The rule editor's fields carry aria-labels and exist only while a rule
      // is open.
      also: [
        'settings.rules.fieldPicker',
        'settings.rules.opPicker',
        'settings.rules.value',
        'settings.rules.min',
        'settings.rules.max',
        'settings.rules.category',
        'settings.rules.import',
        'settings.rules.export',
        'settings.rules.name',
        'settings.rules.sectionIf',
        'settings.rules.sectionThen',
      ],
      // The (i) inside the Import and Export buttons, the variables menu's,
      // and the open rule's.
      body: [
        'settings.rules.importTitle',
        'settings.rules.exportTitle',
        'settings.rules.variablesHint',
        'settings.rules.nameHint',
        'settings.rules.ifHint',
        'settings.rules.thenHintPackagizer',
        'settings.rules.thenHintFilter',
      ],
    },
    {
      title: 'settings.rules.testTitle',
      rows: [
        { key: 'settings.rules.testSource', hint: 'settings.rules.testSourceHint' },
        { key: 'settings.rules.testSize', hint: 'settings.rules.sizeHint' },
        { key: 'settings.rules.testPackage', hint: 'settings.rules.testPackageHint' },
      ],
      body: ['settings.rules.testHint'],
    },
    {
      title: 'settings.categories.listTitle',
      hint: 'settings.categories.listHint',
      rows: [
        { key: 'settings.categories.name', hint: 'settings.categories.nameHint' },
        { key: 'settings.categories.id', hint: 'settings.categories.idHint' },
        { key: 'settings.categories.dir', hint: 'settings.categories.dirHint' },
        { key: 'settings.categories.extractTo', hint: 'settings.categories.extractToHint' },
        { key: 'props.priority', hint: 'settings.categories.priorityHint' },
        { key: 'props.autoExtract', hint: 'settings.categories.extractHint' },
        { key: 'settings.categories.speedLimit', hint: 'settings.categories.speedLimitHint' },
        { key: 'settings.categories.collision', hint: 'settings.categories.collisionHint' },
        { key: 'settings.categories.free', hint: 'settings.categories.freeHint' },
        { key: 'settings.categories.notify', hint: 'settings.categories.notifyHint' },
        { key: 'settings.categories.afterDownload', hint: 'settings.categories.afterDownloadHint' },
        { key: 'settings.categories.afterDownloadNew', hint: 'settings.categories.afterDownloadNewHint' },
        { key: 'settings.categories.torrentFiles', hint: 'settings.categories.torrentFilesHint' },
      ],
      also: ['settings.categories.notifyNone', 'settings.categories.torrentFilesOwn'],
      body: ['settings.pathVars', 'settings.categories.notifyEmpty', 'settings.categories.notifyMissing'],
    },
  ],

  network: [
    {
      title: 'settings.module.connections',
      rows: [
        { key: 'settings.connections.type', hint: 'settings.connections.typeHint' },
        { key: 'settings.connections.host' },
        { key: 'settings.connections.port' },
        { key: 'settings.connections.username', hint: 'settings.connections.usernameHint' },
        { key: 'settings.connections.password', hint: 'settings.connections.passwordHint' },
        { key: 'settings.connections.filter', hint: 'settings.connections.filterHint' },
        { key: 'settings.connections.cap', hint: 'settings.connections.capHint' },
        { key: 'settings.connections.testTarget', hint: 'settings.connections.testTargetHint' },
        { key: 'settings.connections.importLabel', hint: 'settings.connections.importHint' },
      ],
      also: ['settings.connections.test'],
      // The user name's (i) on a SOCKS4 row.
      body: ['settings.modules.about.connections', 'settings.connections.stateSocks4'],
    },
    {
      title: 'settings.selftest.proxy.title',
      hint: 'settings.selftest.proxy.hint',
      rows: [],
      also: [
        'settings.selftest.proxy.host',
        'settings.selftest.proxy.proto',
        'settings.selftest.proxy.prefix',
        'settings.selftest.proxy.ws',
      ],
      body: [
        'settings.selftest.proxy.desktopSkip',
        'settings.selftest.proxy.host.rewrittenAdvice',
        'settings.selftest.proxy.proto.missingAdvice',
        'settings.selftest.proxy.prefix.mismatchAdvice',
        'settings.selftest.proxy.ws.failedAdvice',
      ],
    },
    {
      title: 'settings.module.reconnect',
      rows: [
        { key: 'settings.reconnect.method', hint: 'settings.reconnect.methodHint' },
        { key: 'settings.reconnect.command', hint: 'settings.reconnect.commandHint' },
        { key: 'settings.reconnect.args', hint: 'settings.reconnect.argsHint' },
        { key: 'settings.reconnect.upnpLocation', hint: 'settings.reconnect.upnpLocationHint' },
        { key: 'settings.reconnect.interpreter', hint: 'settings.reconnect.interpreterHint' },
        { key: 'settings.reconnect.interpreterArgs', hint: 'settings.reconnect.interpreterArgsHint' },
        { key: 'settings.reconnect.script', hint: 'settings.reconnect.scriptHint' },
        { key: 'settings.reconnect.router', hint: 'settings.reconnect.routerHint' },
        { key: 'settings.reconnect.username', hint: 'settings.reconnect.usernameHint' },
        { key: 'settings.reconnect.password', hint: 'settings.reconnect.passwordHint' },
        // The requests' own heading inside the card.
        { key: 'settings.reconnect.requests', hint: 'settings.reconnect.requestsHint' },
        { key: 'settings.reconnect.requestMethod' },
        { key: 'settings.reconnect.requestUrl', hint: 'settings.reconnect.requestUrlHint' },
        { key: 'settings.reconnect.requestHeaders', hint: 'settings.reconnect.requestHeadersHint' },
        { key: 'settings.reconnect.requestBody', hint: 'settings.reconnect.requestBodyHint' },
        { key: 'settings.reconnect.importLabel', hint: 'settings.reconnect.importHint' },
      ],
      body: ['settings.modules.about.reconnect', 'settings.reconnect.upnpState'],
    },
    {
      title: 'settings.reconnect.checkTitle',
      rows: [
        { key: 'settings.reconnect.checkUrl', hint: 'settings.reconnect.checkUrlHint' },
        { key: 'settings.reconnect.checkPresets', hint: 'settings.reconnect.checkPresetsHint' },
        { key: 'settings.reconnect.interval', hint: 'settings.reconnect.intervalHint' },
        { key: 'settings.reconnect.timeout', hint: 'settings.reconnect.timeoutHint' },
      ],
    },
    {
      title: 'settings.reconnect.runTitle',
      rows: [],
      also: [
        'settings.reconnect.runNow',
        'settings.reconnect.stateConfigured',
        'settings.reconnect.stateNotConfigured',
        'settings.reconnect.stateBusy',
        'settings.reconnect.stateIdle',
      ],
    },
    {
      title: 'settings.headerProfiles.title',
      hint: 'settings.headerProfiles.hint',
      rows: [
        { key: 'settings.headerProfiles.name', hint: 'settings.headerProfiles.nameHint' },
        { key: 'settings.headerProfiles.origin', hint: 'settings.headerProfiles.originHint' },
        { key: 'settings.headerProfiles.headers' },
        { key: 'settings.headerProfiles.headerName' },
        { key: 'settings.headerProfiles.headerValue' },
        { key: 'settings.headerProfiles.valueStored', hint: 'settings.headerProfiles.valueStoredHint' },
      ],
    },
    {
      title: 'settings.hostRules.title',
      hint: 'settings.hostRules.titleHint',
      rows: [
        { key: 'settings.hostRules.pattern', hint: 'settings.hostRules.patternHint' },
        { key: 'props.backend', hint: 'settings.hostRules.preferHint' },
        { key: 'settings.hostRules.backends', hint: 'settings.hostRules.backendsHint' },
        { key: 'settings.hostRules.maxPerHost', hint: 'settings.hostRules.maxPerHostHint' },
        { key: 'settings.hostRules.chunks', hint: 'settings.hostRules.chunksHint' },
        { key: 'settings.hostRules.never', hint: 'settings.hostRules.neverHint' },
        { key: 'settings.hostRules.retryDelay', hint: 'settings.hostRules.retryDelayHint' },
        { key: 'settings.hostRules.retryMax', hint: 'settings.hostRules.retryMaxHint' },
        { key: 'settings.hostRules.retryTries', hint: 'settings.hostRules.retryTriesHint' },
      ],
    },
  ],

  resolvers: [
    {
      title: 'columns.variant.video',
      rows: [
        { key: 'settings.resolvers.format', hint: 'settings.resolvers.formatHint' },
        { key: 'settings.resolvers.resolution', hint: 'settings.resolvers.resolutionHint' },
        { key: 'settings.resolvers.customFormat', hint: 'settings.resolvers.customFormatHint' },
      ],
    },
    {
      title: 'settings.resolvers.audioTitle',
      rows: [
        { key: 'settings.resolvers.audioFormat', hint: 'settings.resolvers.audioFormatHint' },
        { key: 'settings.resolvers.audioBitrate', hint: 'settings.resolvers.audioBitrateHint' },
        { key: 'settings.resolvers.audioLang', hint: 'settings.resolvers.audioLangHint' },
        { key: 'settings.resolvers.music', hint: 'settings.resolvers.musicHint' },
      ],
    },
    {
      title: 'settings.resolvers.subtitlesTitle',
      rows: [
        { key: 'settings.resolvers.subtitleLangs', hint: 'settings.resolvers.subtitleLangsHint' },
        { key: 'settings.resolvers.subtitleAuto' },
        { key: 'settings.resolvers.subtitleStrict', hint: 'settings.resolvers.subtitleStrictHint' },
      ],
    },
    {
      title: 'settings.resolvers.embedTitle',
      rows: [
        { key: 'settings.resolvers.mergeFiles', hint: 'settings.resolvers.mergeFilesHint' },
        { key: 'settings.resolvers.embedMetadata', hint: 'settings.resolvers.embedMetadataHint' },
        { key: 'settings.resolvers.embedThumbnail', hint: 'settings.resolvers.embedThumbnailHint' },
        { key: 'settings.resolvers.embedChapters', hint: 'settings.resolvers.embedChaptersHint' },
        { key: 'settings.resolvers.embedSubs', hint: 'settings.resolvers.embedSubsHint' },
        { key: 'settings.resolvers.embedSplitChapters', hint: 'settings.resolvers.embedSplitChaptersHint' },
        { key: 'settings.resolvers.embedNfo', hint: 'settings.resolvers.embedNfoHint' },
      ],
    },
    // Three groups under headings of their own, each a row to land on.
    {
      title: 'settings.resolvers.filesCard',
      rows: [
        { key: 'settings.resolvers.filesTitle' },
        { key: 'settings.resolvers.playlist' },
        { key: 'settings.resolvers.outputTitle', hint: 'settings.resolvers.outputHint' },
        { key: 'settings.resolvers.measureTitle' },
        { key: 'settings.resolvers.measure', hint: 'settings.resolvers.measureHint' },
        { key: 'settings.resolvers.measureShortPercent', hint: 'settings.resolvers.measureShortPercentHint' },
        { key: 'settings.resolvers.measureFailOnShort', hint: 'settings.resolvers.measureFailOnShortHint' },
        { key: 'settings.resolvers.liveTitle' },
        { key: 'settings.resolvers.live', hint: 'settings.resolvers.liveHint' },
        { key: 'settings.resolvers.liveFromStart', hint: 'settings.resolvers.liveFromStartHint' },
        { key: 'settings.resolvers.liveMaxMinutes', hint: 'settings.resolvers.liveMaxMinutesHint' },
        { key: 'settings.resolvers.liveMaxMB', hint: 'settings.resolvers.liveMaxMBHint' },
      ],
    },
    {
      title: 'settings.resolvers.variantDefaults',
      hint: 'settings.resolvers.presetsHint',
      rows: [{ key: 'settings.resolvers.presetHost', hint: 'settings.resolvers.presetHostHint' }],
    },
    {
      title: 'settings.resolvers.sponsorBlock',
      hint: 'settings.resolvers.sponsorBlockHint',
      rows: [],
    },
  ],

  torrents: [
    {
      title: 'settings.torrents.seedingTitle',
      rows: [
        { key: 'settings.module.torrents', hint: 'settings.modules.about.torrents' },
        { key: 'settings.torrents.seedRatio', hint: 'settings.torrents.seedRatioHint' },
        { key: 'settings.torrents.seedDuration', hint: 'settings.torrents.seedDurationHint' },
        { key: 'settings.torrents.uploadLimit', hint: 'settings.torrents.uploadLimitHint' },
      ],
    },
    {
      title: 'settings.torrents.portTitle',
      rows: [
        { key: 'settings.torrents.port', hint: 'settings.torrents.portHint' },
        { key: 'settings.torrents.interface', hint: 'settings.torrents.interfaceHint' },
      ],
      also: ['settings.torrents.portMapButton'],
      // The port's further paragraphs, and the (i) inside the mapping button.
      body: [
        'settings.torrents.portMapNowHint',
        'settings.torrents.portMapHint',
        'settings.torrents.portMapNeedsPort',
      ],
    },
    {
      title: 'settings.torrents.networkTitle',
      hint: 'settings.torrents.privateNote',
      rows: [
        { key: 'settings.torrents.dht', hint: 'settings.torrents.dhtHint' },
        { key: 'settings.torrents.pex', hint: 'settings.torrents.pexHint' },
      ],
    },
    {
      title: 'settings.torrents.filesTitle',
      hint: 'settings.torrents.filesHint',
      rows: [
        { key: 'settings.torrents.minFileSize', hint: 'settings.torrents.minFileSizeHint' },
        { key: 'settings.torrents.includeFiles', hint: 'settings.torrents.includeFilesHint' },
        { key: 'settings.torrents.excludeFiles', hint: 'settings.torrents.excludeFilesHint' },
      ],
    },
    {
      title: 'settings.torrents.trackersTitle',
      rows: [
        { key: 'settings.torrents.extraTrackers', hint: 'settings.torrents.extraTrackersHint' },
        { key: 'settings.torrents.trackerList', hint: 'settings.torrents.trackerListHint' },
        { key: 'settings.torrents.bannedTrackers', hint: 'settings.torrents.bannedTrackersHint' },
      ],
    },
    {
      title: 'settings.torrents.debridTitle',
      hint: 'settings.torrents.debridHint',
      rows: [
        { key: 'settings.torrents.keepOnService', hint: 'settings.torrents.keepOnServiceHint' },
        { key: 'settings.torrents.cachedOnly', hint: 'settings.torrents.cachedOnlyHint' },
        { key: 'settings.torrents.debridStall', hint: 'settings.torrents.debridStallHint' },
        { key: 'settings.torrents.seedAfterDebrid', hint: 'settings.torrents.seedAfterDebridHint' },
        { key: 'settings.torrents.seedIn', hint: 'settings.torrents.seedInHint' },
        { key: 'settings.torrents.qbitUrl', hint: 'settings.torrents.qbitUrlHint' },
        { key: 'settings.torrents.qbitUsername', hint: 'settings.torrents.qbitUsernameHint' },
        { key: 'settings.torrents.qbitPassword', hint: 'settings.torrents.qbitPasswordHint' },
        { key: 'settings.torrents.qbitCategory', hint: 'settings.torrents.qbitCategoryHint' },
        { key: 'settings.torrents.qbitDownloadsPath', hint: 'settings.torrents.qbitDownloadsPathHint' },
      ],
      also: ['settings.torrents.qbitTest'],
      // The (i) inside the test button.
      body: ['settings.torrents.qbitTestHint'],
    },
    {
      title: 'settings.torrents.crossSeedTitle',
      hint: 'settings.torrents.crossSeedHint',
      rows: [
        { key: 'settings.torrents.crossSeedOn', hint: 'settings.torrents.crossSeedOnHint' },
        { key: 'settings.torrents.crossSeedApiKey', hint: 'settings.torrents.crossSeedApiKeyHint' },
        { key: 'settings.torrents.crossSeedAnnounce', hint: 'settings.torrents.crossSeedAnnounceHint' },
        { key: 'settings.torrents.crossSeedIndexers', hint: 'settings.torrents.crossSeedIndexersHint' },
        { key: 'settings.torrents.crossSeedIndexerName', hint: 'settings.torrents.crossSeedIndexerNameHint' },
        { key: 'settings.torrents.crossSeedIndexerUrl', hint: 'settings.torrents.crossSeedIndexerUrlHint' },
        { key: 'settings.torrents.crossSeedLinkMode', hint: 'settings.torrents.crossSeedLinkModeHint' },
        { key: 'settings.torrents.crossSeedLinkDir', hint: 'settings.torrents.crossSeedLinkDirHint' },
        { key: 'settings.torrents.crossSeedCategory', hint: 'settings.torrents.crossSeedCategoryHint' },
        { key: 'settings.torrents.crossSeedDaemon', hint: 'settings.torrents.crossSeedDaemonHint' },
        { key: 'settings.torrents.crossSeedDaemonUrl', hint: 'settings.torrents.crossSeedDaemonUrlHint' },
        { key: 'settings.torrents.crossSeedDaemonFolder', hint: 'settings.torrents.crossSeedDaemonFolderHint' },
        { key: 'settings.torrents.crossSeedLog', hint: 'settings.torrents.crossSeedLogHint' },
      ],
      also: [
        'settings.torrents.crossSeedIndexerAdd',
        'settings.torrents.crossSeedIndexer',
        'settings.torrents.crossSeedTestKey',
        'settings.torrents.crossSeedTestIndexer',
        'settings.torrents.crossSeedTestDaemon',
      ],
      // The sites' (i), the keys' hints beside the fields and the (i) inside
      // each test button.
      body: [
        'settings.torrents.crossSeedGazelleHint',
        'settings.torrents.crossSeedIndexerKeyHint',
        'settings.torrents.crossSeedDaemonKeyHint',
        'settings.torrents.crossSeedTestKeyHint',
        'settings.torrents.crossSeedTestIndexerHint',
        'settings.torrents.crossSeedTestDaemonHint',
      ],
    },
  ],

  automation: [
    {
      title: 'settings.schedule.statusTitle',
      rows: [{ key: 'settings.schedule.suspend', hint: 'settings.schedule.suspendHint' }],
      also: [
        'settings.schedule.suspend.hour',
        'settings.schedule.suspend.threeHours',
        'settings.schedule.suspend.midnight',
        'settings.schedule.suspend.open',
      ],
      body: ['settings.schedule.stateNow.suspendedOpen'],
    },
    {
      title: 'settings.module.scheduler',
      hint: 'settings.schedule.orderHint',
      rows: [
        { key: 'settings.schedule.name' },
        { key: 'settings.schedule.action' },
        { key: 'settings.schedule.start', hint: 'settings.schedule.confirmHint' },
        { key: 'settings.schedule.end', hint: 'settings.schedule.endHint' },
        { key: 'settings.schedule.limit' },
        { key: 'settings.schedule.days', hint: 'settings.schedule.daysHint' },
      ],
      body: ['settings.schedule.empty'],
    },
    {
      title: 'settings.quietmode.title',
      hint: 'settings.quietmode.hint',
      rows: [
        { key: 'settings.quietmode.speedLimit', hint: 'settings.quietmode.speedLimitHint' },
        { key: 'settings.quietmode.maxConcurrent', hint: 'settings.quietmode.maxConcurrentHint' },
        { key: 'settings.quietmode.uploadLimit', hint: 'settings.quietmode.uploadLimitHint' },
        { key: 'settings.module.playback', hint: 'settings.modules.about.playback' },
        { key: 'settings.playback.serversTitle', hint: 'settings.playback.serversHint' },
        { key: 'settings.playback.name', hint: 'settings.playback.nameHint' },
        { key: 'settings.playback.url', hint: 'settings.playback.urlHint' },
        { key: 'settings.playback.token' },
        { key: 'settings.playback.ignoreLocal', hint: 'settings.playback.ignoreLocalHint' },
        { key: 'settings.playback.pausedMinutes', hint: 'settings.playback.pausedMinutesHint' },
        { key: 'settings.playback.holdExtraction', hint: 'settings.playback.holdExtractionHint' },
      ],
      also: ['settings.playback.add', 'settings.playback.kindHint', 'settings.playback.test', 'settings.playback.waive'],
      body: ['settings.playback.empty', 'settings.playback.statusIdle'],
    },
    {
      title: 'settings.downloads.idleTitle',
      rows: [
        { key: 'settings.downloads.idleAction', hint: 'settings.downloads.idleActionHint' },
        { key: 'settings.downloads.idleCountdown', hint: 'settings.downloads.idleCountdownHint' },
        { key: 'settings.downloads.idleCommandProgram', hint: 'settings.downloads.idleCommandProgramHint' },
        { key: 'settings.downloads.idleCommandArgs', hint: 'settings.downloads.idleCommandArgsHint' },
        { key: 'settings.downloads.idleCommandTimeout', hint: 'settings.downloads.idleCommandTimeoutHint' },
        { key: 'settings.downloads.idleCommandVerify', hint: 'settings.downloads.idleCommandVerifyHint' },
        { key: 'idleAction.lastRun', hint: 'idleAction.lastRunHint' },
      ],
      // The menu entries and buttons have no caption, so they land on the card.
      also: [
        'settings.downloads.idleActionPause',
        'settings.downloads.idleActionQuit',
        'settings.downloads.idleActionCommand',
        'settings.downloads.idleActionSuspend',
        'settings.downloads.idleCommandCheck',
        'settings.downloads.idleCommandRun',
      ],
      // Prose the card carries without a caption of its own.
      body: [
        'settings.downloads.idleDeploymentContainer',
        'settings.downloads.idleDeploymentDesktop',
        'settings.downloads.idleQuitHint',
        'settings.downloads.idleSuspendHint',
        'settings.downloads.idleArmHint',
        'settings.downloads.idleCommandSecretHint',
        'settings.downloads.idleCommandStored',
      ],
    },
    {
      title: 'settings.mediahook.title',
      hint: 'settings.mediahook.hint',
      rows: [
        { key: 'settings.mediahook.name', hint: 'settings.mediahook.nameHint' },
        { key: 'settings.mediahook.wait', hint: 'settings.mediahook.waitHint' },
        { key: 'settings.mediahook.url', hint: 'settings.mediahook.urlHint' },
        { key: 'settings.mediahook.method', hint: 'settings.mediahook.methodHint' },
        { key: 'settings.mediahook.headerName', hint: 'settings.mediahook.headerNameHint' },
        { key: 'settings.mediahook.headerValue', hint: 'settings.mediahook.headerValueHint' },
        { key: 'settings.mediahook.valueStored', hint: 'settings.mediahook.valueStoredHint' },
        { key: 'settings.mediahook.lastCall', hint: 'settings.mediahook.lastCallHint' },
      ],
      also: [
        'settings.mediahook.add',
        'settings.mediahook.test',
        'settings.mediahook.usedBy',
        'settings.mediahook.usedByNone',
      ],
      body: [
        'settings.mediahook.empty',
        'settings.mediahook.goesTo',
        'settings.mediahook.goesToForeign',
        'settings.mediahook.waitImmediate',
        'settings.mediahook.lastCallNever',
        'settings.mediahook.deleteInUse',
      ],
    },
    {
      title: 'settings.module.eventtargets',
      hint: 'settings.eventTargets.titleHint',
      rows: [
        { key: 'settings.eventTargets.enabled', hint: 'settings.eventTargets.enabledHint' },
        { key: 'settings.eventTargets.name', hint: 'settings.eventTargets.nameHint' },
        { key: 'settings.eventTargets.url', hint: 'settings.eventTargets.urlHint' },
        { key: 'settings.eventTargets.method', hint: 'settings.eventTargets.methodHint' },
        { key: 'settings.eventTargets.headers', hint: 'settings.eventTargets.headersHint' },
        { key: 'settings.eventTargets.body', hint: 'settings.eventTargets.bodyHint' },
        { key: 'settings.eventTargets.on', hint: 'settings.eventTargets.onHint' },
        { key: 'settings.eventTargets.token', hint: 'settings.eventTargets.ntfyTokenHint' },
        { key: 'settings.eventTargets.homeserver', hint: 'settings.eventTargets.homeserverHint' },
        { key: 'settings.eventTargets.room', hint: 'settings.eventTargets.roomHint' },
        { key: 'settings.eventTargets.smtpHost', hint: 'settings.eventTargets.smtpHostHint' },
        { key: 'settings.eventTargets.smtpTls', hint: 'settings.eventTargets.smtpTlsHint' },
        { key: 'settings.eventTargets.smtpPort', hint: 'settings.eventTargets.smtpPortHint' },
        { key: 'settings.eventTargets.smtpTo', hint: 'settings.eventTargets.smtpToHint' },
        { key: 'settings.eventTargets.appriseUrls', hint: 'settings.eventTargets.appriseUrlsHint' },
        { key: 'settings.eventTargets.appriseTags', hint: 'settings.eventTargets.appriseTagsHint' },
        { key: 'settings.eventTargets.events', hint: 'settings.eventTargets.eventsHint' },
        { key: 'settings.eventTargets.placeholders', hint: 'settings.eventTargets.placeholdersHint' },
        { key: 'settings.eventTargets.attempts', hint: 'settings.eventTargets.attemptsHint' },
        { key: 'settings.eventTargets.timeout', hint: 'settings.eventTargets.timeoutHint' },
        { key: 'settings.eventTargets.status', hint: 'settings.eventTargets.droppedHint' },
        { key: 'settings.eventTargets.testResult', hint: 'settings.eventTargets.testHint' },
      ],
      also: [
        'settings.eventTargets.add',
        'settings.eventTargets.remove',
        'settings.eventTargets.test',
        'settings.eventTargets.testBusy',
        'settings.eventTargets.smtpUser',
        'settings.eventTargets.smtpPassword',
        'settings.eventTargets.smtpFrom',
        'settings.eventTargets.smtpTls.none',
        'settings.eventTargets.on.failure',
        'settings.eventTargets.on.always',
        'settings.eventTargets.kind.smtp',
        'settings.eventTargets.lastAttempt',
        'settings.eventTargets.lastOk',
        'settings.eventTargets.attemptsDefault',
        'settings.eventTargets.anyAddress',
      ],
      // The problem.* sentences are built from a server code, so no source
      // names them.
      body: [
        'settings.eventTargets.empty',
        'settings.eventTargets.pickHint',
        'settings.eventTargets.discordUrlHint',
        'settings.eventTargets.slackUrlHint',
        'settings.eventTargets.gotifyUrlHint',
        'settings.eventTargets.gotifyTokenHint',
        'settings.eventTargets.ntfyUrlHint',
        'settings.eventTargets.matrixTokenHint',
        'settings.eventTargets.appriseUrlHint',
        'settings.eventTargets.eventsAll',
        'settings.eventTargets.eventsBurst',
        'settings.eventTargets.replaysHint',
        'settings.eventTargets.placeholderUnused',
        'settings.eventTargets.leavesTheBox',
        'settings.eventTargets.statusUnknown',
        'settings.eventTargets.lastOkNever',
        'settings.eventTargets.sentCount',
        'settings.eventTargets.dropped',
        'settings.eventTargets.took',
        'settings.eventTargets.testOk',
      ],
    },
    {
      title: 'settings.module.eventprograms',
      hint: 'settings.eventPrograms.titleHint',
      rows: [
        { key: 'settings.eventPrograms.enabled', hint: 'settings.eventPrograms.enabledHint' },
        { key: 'settings.eventPrograms.name', hint: 'settings.eventPrograms.nameHint' },
        { key: 'settings.eventPrograms.program', hint: 'settings.eventPrograms.programHint' },
        { key: 'settings.eventPrograms.args', hint: 'settings.eventPrograms.argsHint' },
        { key: 'settings.eventTargets.placeholders', hint: 'settings.eventPrograms.placeholdersHint' },
        { key: 'settings.eventPrograms.env', hint: 'settings.eventPrograms.envHint' },
        { key: 'settings.eventTargets.events', hint: 'settings.eventPrograms.eventsHint' },
        { key: 'settings.eventPrograms.timeout', hint: 'settings.eventPrograms.timeoutHint' },
        { key: 'settings.eventPrograms.parallel', hint: 'settings.eventPrograms.parallelHint' },
        { key: 'settings.eventPrograms.status', hint: 'settings.eventPrograms.statusHint' },
      ],
      also: ['settings.eventPrograms.add', 'settings.eventPrograms.remove'],
      body: [
        'settings.eventPrograms.empty',
        'settings.eventPrograms.eventsNone',
        'settings.eventPrograms.eventsBurst',
        'settings.eventPrograms.statusUnknown',
        'settings.eventPrograms.checkOk',
        'settings.eventPrograms.lastRun',
        'settings.eventPrograms.lastRunOk',
        'settings.eventPrograms.runCount',
        'settings.eventPrograms.dropped',
      ],
    },
    {
      title: 'settings.module.scripting',
      rows: [
        { key: 'settings.scripts.name' },
        { key: 'settings.scripts.trigger', hint: 'settings.scripts.triggerHint' },
        { key: 'settings.scripts.timeout', hint: 'settings.scripts.timeoutHint' },
        { key: 'settings.scripts.code' },
      ],
      also: ['settings.scripts.run'],
      body: ['settings.modules.about.scripting', 'settings.scripts.empty'],
    },
  ],

  health: [
    // The parts are built from server ids, and the self-test lines have no
    // captions, so the check names go in `also` and the advice, with words
    // like "nginx" or "TZ", in `body`. The two rows that open are captions.
    {
      title: 'settings.health.stateTitle',
      hint: 'settings.health.stateHint',
      rows: [
        { key: 'settings.selftest.title', hint: 'settings.selftest.hint' },
        { key: 'settings.health.atStart', hint: 'settings.diagnostics.startupHint' },
      ],
      also: [
        'settings.health.openLog',
        'settings.selftest.run',
        'settings.selftest.jd',
        'settings.selftest.ytdlp',
        'settings.selftest.folders',
        'settings.selftest.accounts',
        'settings.selftest.relay',
        'settings.selftest.clock',
        'settings.selftest.torrentPort',
        'settings.diagnostics.startupRecheck',
      ],
      body: [
        'settings.health.noReason',
        'settings.health.loadFailed',
        'settings.selftest.never',
        'settings.selftest.accounts.readOnlyHint',
        'settings.selftest.jd.missingAdvice',
        'settings.selftest.ytdlp.oldAdvice',
        'settings.selftest.folders.notWritableAdvice',
        'settings.selftest.clock.utcAdvice',
        'settings.selftest.clock.skewAdvice',
        'settings.selftest.relay.notConnectedAdvice',
        'settings.selftest.torrentPort.notCheckedAdvice',
        'settings.diagnostics.startupNotRun',
        'settings.diagnostics.startupOff',
        'settings.diagnostics.startupStatOnly',
        'settings.diagnostics.startupRecheckHint',
      ],
    },
    // The gap banner is indexed although it only shows after lines were lost,
    // and the file's problem sentences only while it is not written, which is
    // when somebody searches for them.
    {
      title: 'settings.diagnostics.logCardTitle',
      hint: 'settings.diagnostics.logHint',
      rows: [
        { key: 'settings.diagnostics.logSearch', hint: 'settings.diagnostics.logSearchHint' },
        { key: 'settings.diagnostics.logSource', hint: 'settings.diagnostics.logSourceHint' },
        { key: 'settings.diagnostics.logFollow', hint: 'settings.diagnostics.logFollowHint' },
        { key: 'settings.diagnostics.fileTitle' },
        { key: 'settings.diagnostics.fileOn', hint: 'settings.diagnostics.fileOnHint' },
        { key: 'settings.diagnostics.fileSize', hint: 'settings.diagnostics.fileSizeHint' },
        { key: 'settings.diagnostics.fileKeep', hint: 'settings.diagnostics.fileKeepHint' },
        { key: 'settings.diagnostics.fileWhere', hint: 'settings.diagnostics.fileWhereHint' },
      ],
      body: [
        'settings.diagnostics.logEmpty',
        'settings.diagnostics.logNoMatches',
        'settings.diagnostics.logGap',
        'settings.diagnostics.fileStateOff',
        'settings.diagnostics.fileProblem',
        'settings.diagnostics.fileProblemHint',
        'settings.diagnostics.fileEmpty',
        'settings.diagnostics.fileDownload',
      ],
    },
    // uid, gid and umask are local Stat readings without data-glim-label, so
    // they go in `also`.
    {
      title: 'settings.diagnostics.systemReportTitle',
      hint: 'settings.diagnostics.subtitle',
      rows: [
        { key: 'settings.diagnostics.version' },
        { key: 'settings.diagnostics.deployment' },
        { key: 'settings.diagnostics.platform' },
        { key: 'settings.owner.identityTitle', hint: 'settings.owner.identityHint' },
      ],
      also: [
        'settings.diagnostics.download',
        'settings.owner.uid',
        'settings.owner.gid',
        'settings.owner.umask',
        'settings.owner.asked',
      ],
      body: [
        'settings.diagnostics.downloadHint',
        'settings.owner.umaskUnknown',
        'settings.owner.envIgnored',
        'settings.owner.envApplied',
        'settings.owner.umaskApplied',
        'settings.owner.umaskRefused',
        'settings.owner.envHow',
        'settings.owner.desktopNote',
        'settings.owner.noOwners',
      ],
    },
  ],

  help: [
    // The Info tile's four cards. Their buttons carry no caption to scroll
    // to, so they are `also` entries.
    {
      title: 'versionCard.title',
      hint: 'versionCard.hint',
      rows: [{ key: 'versionCard.auto', hint: 'versionCard.autoHint' }],
      // Why a container and a Flatpak refuse the switch.
      body: ['settings.look.updatesRefusedContainer', 'settings.look.updatesRefusedStore'],
      also: ['versionCard.whatsNew', 'versionCard.check', 'versionCard.update', 'versionCard.guide'],
    },
    {
      title: 'componentsCard.title',
      hint: 'componentsCard.hint',
      rows: [
        { key: 'componentsCard.auto', hint: 'settings.info.componentsAutoHint' },
        { key: 'settings.info.qbitVersion', hint: 'settings.info.qbitVersionHint' },
      ],
      // A status's (i) says what went wrong where something needs doing.
      body: [
        'settings.resolvers.toolsShadowedOlder',
        'settings.resolvers.toolsManagedBroken',
        'settings.info.statusWaitsHint',
      ],
      also: ['componentsCard.update'],
    },
    {
      title: 'settings.info.helpTitle',
      hint: 'settings.info.helpHint',
      rows: [],
      also: ['settings.about.github', 'settings.about.discord', 'settings.info.manual', 'settings.info.bugReport'],
      body: ['settings.about.report'],
    },
    {
      title: 'settings.about.title',
      rows: [],
      also: ['settings.about.coffeeButton', 'settings.about.paypal', 'settings.about.crypto'],
      body: ['settings.about.body', 'settings.about.coffee'],
    },
  ],

  browsertools: [
    {
      title: 'settings.browsertools.phoneTitle',
      hint: 'settings.browsertools.phoneHint',
      rows: [],
      also: [
        'settings.browsertools.storeAndroid',
        'settings.browsertools.qrCode',
        'settings.browsertools.installPwaLabel',
      ],
    },
    // Only one of the next two is drawn: the desktop app in a container, a
    // server install in the desktop app.
    {
      title: 'settings.browsertools.desktopTitle',
      hint: 'settings.browsertools.desktopHint',
      rows: [],
      body: ['settings.browsertools.desktopArchHint'],
    },
    {
      title: 'settings.browsertools.serverTitle',
      hint: 'settings.browsertools.serverHint',
      rows: [],
      also: [
        'settings.browsertools.sourceCode',
        'settings.browsertools.dockerSub',
        'settings.browsertools.unraidSub',
        'settings.browsertools.parleyportSub',
      ],
      body: ['settings.browsertools.dockerHint', 'settings.browsertools.parleyportHint'],
    },
    {
      title: 'settings.browsertools.bookmarkletTitle',
      rows: [],
      body: [
        'settings.browsertools.bookmarkletStep1',
        'settings.browsertools.bookmarkletStep2',
        'settings.browsertools.bookmarkletStep3',
      ],
    },
    {
      title: 'settings.browsertools.extensionTitle',
      rows: [],
      also: ['settings.browsertools.installLabel'],
      body: [
        'settings.browsertools.installStoreOpenChrome',
        'settings.browsertools.installStoreOpenEdge',
        'settings.browsertools.installStoreAddChrome',
        'settings.browsertools.installStoreGetEdge',
        'settings.browsertools.installStoreOpera',
        'settings.browsertools.installPinPuzzle',
        'settings.browsertools.installPinEdge',
        'settings.browsertools.installPinOpera',
        'settings.browsertools.installPinVivaldi',
        'settings.browsertools.installFirefoxStep1',
        'settings.browsertools.installFirefoxStep2',
        'settings.browsertools.installFirefoxStep3',
      ],
    },
  ],

  shortcuts: [
    // The command palette already searches the command names, and the groups'
    // titles come from the commands, so the one card with a title of its own
    // is here. It also answers for what the page is for and for the reset that
    // stands at the head of the first group.
    {
      title: 'settings.shortcuts.listTitle',
      hint: 'settings.shortcuts.listHint',
      rows: [],
      also: ['settings.shortcuts.resetAll'],
      body: ['settings.shortcuts.subtitle'],
    },
  ],
};

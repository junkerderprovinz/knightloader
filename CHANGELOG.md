# Changelog

All notable changes to KnightLoader. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Versioning

KnightLoader has one version number. The server, the web UI, the container
image, the desktop apps, the Android app and the browser extension all carry
it, and one `vX.Y.Z` tag releases them together, with the APK and the extension
zip attached next to the desktop downloads. A release gives the app and the
extension the new number even when neither changed, so the number alone tells
you which app, extension and server belong together.

| What | Version lives in |
| --- | --- |
| Server, web UI, container image, desktop apps | the tag |
| Android app | `mobile/app.json` (`expo.version`) |
| Browser extension | `extension/src/manifest.json` |

Raise both files to the new number before tagging. `release.yml` refuses a tag
that either file disagrees with, and `web/check-version-sources.mjs` fails CI
while the two files name different versions.

Android decides upgrade order by `versionCode`, not by the version name.
`mobile/app.json` carries it next to the version, worked out as
`major * 10000 + minor * 100 + patch`, so 2.0.0 is 20000. It lives in the file
because F-Droid builds from the tag and reads both from there, and
`release.yml` refuses a tag whose `versionCode` does not match its version.

The copy of the extension most people run does not come from the release. The
App page in Settings serves a zip built from the copy embedded in whatever
server binary is running, so that one always matches the server. The zip on the
release is a fixed download. Once a release is out and is the newest one,
`stores.yml` sends the extension to the Chrome Web Store, Edge Add-ons and
Firefox Add-ons and the app to Google Play, each only when it changed.

## [3.2.8] - 2027-01-01

**TL;DR:** The phone app's lock screen shows the pictures you know from the sign-in page, and you pick one under Settings, Appearance. Downloads check more carefully what a server sends before they save it, and the desktop app installs only updates that carry KnightLoader's signature. You have nothing to do after the update.

### Added

- **The phone app's lock screen can stand in a picture of the logo.** Choose particles, paper cut, stained glass or the plain screen under Settings, Appearance. The picture turns red when your finger is turned down and opens when it is recognised. Android asks for your finger or PIN in its own window, which needs one more permission that is granted by itself.

### Design

- **The yellow button in the phone app opens into larger buttons.** They rise one after the other, and the usual one sits closest to your thumb.
- **Two odd fields in the settings look like their neighbours.** The one for the sign-in screen is as wide as the others in its card, and the number of connections in a rule has the app's own arrows.
- **A wrong password turns the sign-in page red.** Paper cut and stained glass already did, now the particles and the plain card join them. The particles burst apart from the middle and settle back into the logo.
- **Every instance in the group's picture shows what it runs on in the same clear colour.** Some of the small signs were dark on dark, and a container was drawn as a crate. It has its whale there too.
- **Rapidgator and Le VPN keep their plate** when you point at their tile.

### Improved

- **The desktop app installs only signed updates.** Each release is signed with a key that is not kept on GitHub. An update without that signature is refused, and the app says why. It applies from the update after this one.
- **The desktop window comes back where you left it**, at the same size and maximised if it was. Under Wayland the position is up to the window manager. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the idea ([#429](https://github.com/junkerderprovinz/knightloader/issues/429)).
- **The key is all KnightLoader asks for when a hoster works with an API key alone.** The field for a user name is gone there.
- **Rules name the priority the way the download list does**, from Highest down to Lowest, instead of a number.
- **Long lists are much quicker in the Linux desktop app.** With hundreds of links, unfolding a package, switching pages and opening a menu made the window stall, and it got worse while downloads finished. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the detailed report ([#431](https://github.com/junkerderprovinz/knightloader/issues/431)). Long lists also stay smooth in Chrome and Edge while entries are added.
- **Many finished downloads no longer fill the screen with messages.** The newest three show, and Events has them all.
- **Clearer hints and a clearer manual.** People who did not know KnightLoader read both and marked every sentence they stumbled over. A dozen hints described something else than the app does, for example what happens to a download after a restart.

### Fixed

- **A free Rapidgator download failed after a solved captcha.** KnightLoader 3.2.6 and 3.2.7 overlooked the download link when Rapidgator names it in the page's script. Thanks to [@Sereyon](https://github.com/Sereyon) for the report ([#427](https://github.com/junkerderprovinz/knightloader/issues/427)).
- **New packages overtook the ones already waiting** when their name came first in the alphabet. Packages download in the order you started them, and the queue order view shows the same. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the report ([#428](https://github.com/junkerderprovinz/knightloader/issues/428)).
- **Start all hid behind a long list** in the Linux desktop app. It stays in the corner while the list scrolls. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the report ([#432](https://github.com/junkerderprovinz/knightloader/issues/432)).
- **The Linux desktop app stayed empty** on a system whose language is set to `C`.
- **A download could be reported done although the file was damaged.** It happened when a server answered with an error page or the wrong part of the file, or when a download was paused right after its start. KnightLoader checks each answer before it writes it.
- **A file whose size the server does not tell could end too early** after a pause or a lost connection. It is read to the end.
- **A download you deleted while it was starting or pausing came back** and fetched its file again.
- **A paused download whose file was deleted ended with holes** and was reported done. It starts over.
- **Parts of a RAR set with the same name could not be unpacked.** Some link lists cut long titles, and every part arrives as `Title.rar`. KnightLoader takes the number back from the link.
- **An archive that failed on a full disk stayed failed.** It unpacks by itself once there is room.
- **Several downloads could fill the disk together**, except on Windows. What the running ones still have to fetch counts as taken. Thanks to [@faritvidal](https://github.com/faritvidal) for finding and fixing all four ([#430](https://github.com/junkerderprovinz/knightloader/pull/430)).
- **The Click'n'Load switch was forgotten after a restart.** It stays the way you set it, unless `KL_CNL` decides.
- **On the Mac, KnightLoader did not find an FFmpeg from Homebrew** when it was opened from the Finder.
- **On Windows, a virus scanner could get in the way** when KnightLoader deleted or read a file it had just written. It waits a moment and tries again.
- **The end of the sword's hilt was cut off** on the sign-in screen with the particles.
- **The sign-in button blinked when you pressed it** on the three screens with a picture.
- **With motion off, the stained glass stayed red** after a wrong password.

## [3.2.7] - 2026-12-31

**TL;DR:** The sign-in page has three new looks made from KnightLoader's logo, and you can pick one or keep the plain card. In the container, the browser that opens sites for a sign-in now runs under an account of its own, away from your passwords and keys. In the phone app you can type a colour code again and see what you type. You have nothing to do after the update.

### Added

- **The sign-in page can stand in a picture of the logo.** Choose particles, paper cut, stained glass or the plain card under Settings, Appearance. The page shows the particles until you pick something else, and each browser remembers its own choice.

### Improved

- **The container's sign-in browser runs under its own account.** If a harmful website ever broke out of that browser, it could not read KnightLoader's passwords, keys or database. Your saved sign-ins move along by themselves. A container started with `--user` works as before.
- **The hints on the components card say what each part is.** ParleyPort, for example, is the relay that connects your instances.
- **Videos from more websites.** When yt-dlp does not know a site, KnightLoader looks at the page itself and takes the video its player would play.
- **Fetched programs go once KnightLoader stops using them.** On Linux, switching to the system's programs deletes the yt-dlp, FFmpeg and Deno it fetched. Turning torrents off deletes its qBittorrent, on every system. Switch back and it fetches them again. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the idea ([#409](https://github.com/junkerderprovinz/knightloader/issues/409)).
- **The settings search has a button.** The magnifier in the sidebar's Settings row opens the search and closes it again. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the idea ([#426](https://github.com/junkerderprovinz/knightloader/issues/426)).

### Fixed

- **KDE Plasma drew a second title bar above the Linux app on Wayland.** The main window keeps Plasma's bar and leaves its own out. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the report ([#425](https://github.com/junkerderprovinz/knightloader/issues/425)).
- **On Wayland the title bar and the taskbar show KnightLoader's icon.** KDE Plasma put a generic one there.
- **On Linux the app could not fetch FFmpeg any more.** The published archive needs more memory to unpack than KnightLoader allowed.
- **"Search all settings" in the command palette did not open the search.** It opens on the settings page you used last, with the cursor in the field.
- **In the desktop app the sidebar sat higher than the page beside it.** They line up at the top.
- **Instance cards and Health & diagnostics put a v in front of the version.** They show just the number, like the other cards.
- **You could not type a colour code in the phone app.** The field dropped what you typed until the code was complete, and the keyboard covered it. Thanks to [@jonnilius](https://github.com/jonnilius) for the report ([#423](https://github.com/junkerderprovinz/knightloader/issues/423)).
- **Some fields in the phone app swallowed the first character** when you tapped them and started typing, such as the number fields in the settings.
- **The keyboard covered part of the subscription form in the phone app.** The form makes room for it.
- **A bug report from the phone app could be an empty file** if you attached it before it was finished. It has the phone's details from the start ([#423](https://github.com/junkerderprovinz/knightloader/issues/423)).

## [3.2.6] - 2026-12-31

**TL;DR:** KnightLoader went through a complete security review, and this release closes what it found. If you run it without a password behind your own domain, open it once by its IP address after the update and allow the domain there. Everyone else has nothing to do. Also new: a removal asks what goes with it, the Linux desktop app can use your system's yt-dlp, FFmpeg, Deno and UnRAR, and saving a file to your phone gets through a dropout.

### Added

- **You choose what a removal deletes:** only the link, the unpacked archives too, or all files. The window tells you how much space that frees, and KnightLoader remembers your choice. The phone app asks the same way. Thanks to [@yasuoiwakura](https://github.com/yasuoiwakura) for the idea ([#411](https://github.com/junkerderprovinz/knightloader/issues/411), [#412](https://github.com/junkerderprovinz/knightloader/issues/412)).
- **"Use the system's programs" in the Linux desktop app.** With the switch under Settings, Info, KnightLoader takes yt-dlp, FFmpeg, Deno and UnRAR from your package manager and stops downloading its own. Thanks to [@IchIchIch](https://github.com/IchIchIch) for the idea ([#409](https://github.com/junkerderprovinz/knightloader/issues/409)).
- **A package for Arch Linux.** `knightloader-aur.tar.gz` below builds one for pacman, and [the guide](https://junkerderprovinz.github.io/knightloader/installing/#the-arch-linux-package) has the commands ([#410](https://github.com/junkerderprovinz/knightloader/issues/410)).
- **Videos from Vidara.** KnightLoader recognises the player, whatever address the site uses that day, and offers the qualities it has.
- **TeraBytez, with your own account.** A free one is enough to see names and sizes and to download, Premium works too ([#415](https://github.com/junkerderprovinz/knightloader/issues/415)).
- **Scripts can follow every step of unpacking.** The trigger "Any unpacking event" runs when an archive is queued, starts, finishes, fails or is cancelled, and a script can pause the downloads and start them again. Thanks to [@Kayn2106](https://github.com/Kayn2106) for the idea ([#420](https://github.com/junkerderprovinz/knightloader/issues/420)).
- **"Set extraction folder" in the right-click menu**, right below "Set download folder". It is in the phone app too ([#421](https://github.com/junkerderprovinz/knightloader/issues/421)).
- **Buy Me a Coffee and PayPal open inside the phone app**, like the crypto window. If you have no internet, the window says so and offers another try.

### Design

- **Windows show what they are about.** Each has a picture on top, then the question and one line. Accounts, VPNs, AI clients and donations show the logo of the service instead, on a band in its colour.
- **Window buttons have larger icons**, in the web interface and in the phone app.
- **Hosters go by their name everywhere.** It says Nitroflare on the tile, in the window and in your list of accounts, instead of nitroflare.com in some of them.
- **The crypto window shows just the code and the coins**, so all eight fit on a phone at once.
- **The cards for event scripts, programs, targets, subscriptions and schedules have no switch of their own any more**, because every entry has one, and each subscription got one too. If you had switched a whole card off, its entries are off after the update.
- **Delete buttons in the settings lists say "Remove"** instead of showing only a bin, unless you turned button labels off.
- **You type your own PayPal amount right into the row of amounts.** The coffee and PayPal windows also lost their extra sentences.
- **Selectors end where their options do**, in the web interface and in the phone app, instead of stretching two short words across the whole card. Where space is tight, they drop their symbols before their words.
- **The moving pictures on empty cards take breaks** and stop after a while, which is easier on your battery.

### Improved

- **Without a password, KnightLoader asks before it opens under a new domain.** Open it by its IP address and click "Allow" on the overview, or run `knightloader allow-host <name>`. With a password, nothing changes.
- **Links into your home network need your word.** You and your paired devices can add them as before. When a web page, a feed, an indexer or an API key without admin rights brings one, KnightLoader leaves it out and tells you why. It asks you first about copied magnets and copied links to your home network or your own servers.
- **Click'n'Load and link protector pages add up to 2,000 links at once.** The list of links that were not added shows how many were left out.
- **The login for your own server counts for one protocol and port.** Logins you already have take on those of their next finished download. If one of yours covers two ports, add a second login. You can also make KnightLoader forget a server's SSH key.
- **One set of recovery codes for everything.** Each of the five works once, for a forgotten password, for a lost phone with the authenticator app, or to open your data on another machine. Codes you already have keep working until you make new ones.
- **Resetting the password also changes your fortress words**, so the old ones let nobody back in. After restoring a backup, you sign in again.
- **A watch folder can't overlap a folder for downloads or unpacked files.** If yours does, it keeps working and the settings tell you.
- **Setup on Windows installs only KnightLoader and UnRAR.** KnightLoader fetches yt-dlp, FFmpeg, Deno and qBittorrent itself at the first start.
- **At home, files reach your phone directly.** Playing or saving one no longer takes the detour through the relay when both are on the same network. This works with the desktop app and with a container behind Docker's bridge, and neither needs an open port ([#413](https://github.com/junkerderprovinz/knightloader/issues/413)).
- **A new manual, in English and German.** [It](https://junkerderprovinz.github.io/knightloader/) has a short page for each task, with pictures. Old links still work.
- **Paired instances find a relay you host yourself.** Open the instance that serves it once at its outside address, and the others pick the relay up on their own.
- **qBittorrent stays away while Torrents is off.** KnightLoader neither downloads nor starts it.
- **In the fortress, KnightLoader goes by the name of its instance**, so there is only one name to set.
- **A device you take out is out right away.** It leaves the fortress and the pairing together, and its running transfers end.
- **"Add a passkey" shows up only where it works.** Passkeys need an https address with a name. On plain http or a bare IP address the button is gone, and the (i) at the card's title says why.
- **Fresh building blocks.** GlimStone 5.4.10, ParleyPort 1.6.7, PommelPorter 1.3.5, Deno 2.9.10 and SQLite 3.55.0.
- **The Components card is complete.** It also lists ParleyPort, UnRAR and, in the container, Chromium. PommelPorter is left out on the Mac and in the AppImage, which come without an installer.

### Fixed

- **A link that arrived while an account was being saved could miss that account.** It waits for it now.
- **The permissions in the fortress show each app's logo** instead of the same symbol for all.
- **Saving a file to your phone started over after a dropout.** It now waits for the connection, and a copy that did stop goes on where it was. "Stop saving" stops at once ([#413](https://github.com/junkerderprovinz/knightloader/issues/413)).
- **Packagizer rules on a file's name, type or size missed links that had no name yet**, such as the imported rule that disables .rev archives. They now also apply once the hoster has named the file, and the rule tester reads the name from the link ([#414](https://github.com/junkerderprovinz/knightloader/issues/414)).
- **The bug report form sent you to the wrong place for the version.** It now names the page that shows it ([#411](https://github.com/junkerderprovinz/knightloader/issues/411)).
- **The keyboard covered the buttons of a window in the phone app.** The window now moves up all the way.
- **The button in the phone app's colour window kept jumping between sizes.** It stays put and keeps its icon. Thanks to [@jonnilius](https://github.com/jonnilius) for the report ([#422](https://github.com/junkerderprovinz/knightloader/issues/422)).
- **The bridge could not sign in** to an instance with a password. It works again.

## [3.2.5] - 2026-12-26

Downloads that wait for a hoster's volume go on by themselves once it is back, and speeds can read in Mbit/s.

### Added

- **Speeds in Mbit/s.** Under Settings, Appearance you choose between MB/s and Mbit/s. The phone app and the browser extension follow your choice.
- **New recovery codes without the sign-in.** You can make them with the sign-in switched off. Your password is enough.
- **KnightLoader is on [itch.io](https://junkerderprovinz.itch.io/knightloader).** You can get the desktop apps and the Android app there too.

### Design

- **Statuses are badges**, in the web interface and in the phone app. The download lists keep their plain words.
- **Settings pages have one card per topic**, with no more cards inside cards. Router requests and Torznab indexers each get a card of their own.
- **Graph colours are picked like the accent colour** under Settings, Appearance, with room for a colour of your own.
- **You pick a time on a clock face.** In a narrow window and in the phone app you spin two wheels instead.
- **Notification channels are tiles** across the full width, with buttons to test them, switch them off and edit them.
- **Settings and events sit at the top on a phone.** The bar at the bottom only holds the pages.
- **The overview sums up your instances in one line** and names the ones that are not connected. Their cards are on the Instances page.
- **Settings sit closer to what they do.** "Allow free downloads" is the last line of the download priority order, the test captcha is under Settings, Health & diagnostics, and the window and tray settings only show in the desktop app.
- **Password, two-factor and passkeys share one card** under Settings, Security. It starts empty, and each one gets its line once you set it up.
- **The phone app's lock is called "Biometric unlock"** and has a fingerprint as its picture.
- **Settings stay readable on a wide screen.** The pages stop growing at 1100 pixels, so a switch stands near its name.

### Improved

- **The download priority order is explained in plain words**, including what happens when an account has used up its volume. The hint on "Allow free downloads" says in short what on and off do.
- **Uploady's daily limit is checked every 20 to 30 minutes.** Your files start as soon as it is lifted, without a captcha. If Uploady names the limit only after a captcha, they still wait a day ([#404](https://github.com/junkerderprovinz/knightloader/issues/404)).
- **Fresh building blocks.** GlimStone 5.4.0 and ParleyPort 1.6.4.

### Fixed

- **Links waiting for an account's volume stayed put after it came back.** They now start by themselves, and an empty volume no longer counts as a failed try.
- **Captchas came up with free downloads switched off** when an account ran out of volume. Those downloads now wait for the volume instead.
- **Sensitive changes went through without your password** once you had signed out everywhere else. KnightLoader keeps asking now.
- **A second reset code made the first one useless.** Each one now lasts its full ten minutes.
- **Wrong reset codes locked everyone out for a while.** Now only the address they came from has to wait.
- **The Remote Control window opened light and in your browser's language.** It now opens in the look, language and region you use, from the phone app too.
- **On most phones, the app's Remote Control window stayed empty.** It now loads the instance you picked.
- **The phone's navigation bar stayed white in the dark app** when the phone itself was set to light. It now takes the app's colours, under open windows too.
- **ClamAV no longer mistakes the Linux desktop app for a trojan.** Thanks to [@editon96](https://github.com/editon96) for the report ([#408](https://github.com/junkerderprovinz/knightloader/issues/408)).

## [3.2.4] - 2026-12-24

When you reach Uploady's daily limit, your files wait a day and no more captchas come up.

### Improved

- **Long waits make room.** When a site like Uploady tells a free download to wait more than three hours, it gives its place to the next one and starts by itself once the wait is over.
- **Fresh building blocks.** ParleyPort 1.6.3.

### Fixed

- **One captcha is enough to hear about Uploady's daily limit.** Uploady names its free limit of 5 GB a day only after a captcha, and KnightLoader asked for another one for every file. All Uploady files now wait 24 hours. If your allowance is back sooner, restart a file by hand. Thanks to [@MueChris82](https://github.com/MueChris82) for the report and the log line ([#404](https://github.com/junkerderprovinz/knightloader/issues/404)).
- **Sign out shows only while the sign-in is on.** With the sign-in switched off, there is nothing to sign out of.
- **An app that left the fortress stays out.** The others sometimes went on listing it as a member.

## [3.2.3] - 2026-12-23

You can change your password with the sign-in switched off, and Uploady downloads start after the captcha.

### Improved

- **Fresh building blocks.** ParleyPort 1.6.2.

### Fixed

- **The password card stays when the sign-in is off.** Settings, Security used to hide it until you turned the sign-in back on, although your password also encrypts your data. You find it there at any time, and changing it takes the current password.
- **Uploady downloads start after the captcha.** Uploady's last page keeps an empty form beside the download link, and KnightLoader sent that form again instead of taking the link. Thanks to [@MueChris82](https://github.com/MueChris82) for testing again and sending the log line ([#404](https://github.com/junkerderprovinz/knightloader/issues/404)).

## [3.2.2] - 2026-12-23

Your fans can calm down, and archive.org is back with a login of its own.

### Added

- **KnightLoader downloads from archive.org by itself.** The link to an item opens into the files that were uploaded to it. Your archive.org login under Hoster accounts works again and fetches the files that only signed-in visitors get to see. Thanks to [@Platanos](https://github.com/Platanos) for the report ([#407](https://github.com/junkerderprovinz/knightloader/issues/407)).

### Improved

- **Fresh building blocks.** ParleyPort 1.6.1.

### Fixed

- **An idle KnightLoader leaves the CPU alone.** With the connection to your other instances switched on, a container with a published port found itself on the network and said hello to itself without end. That could keep several cores busy. Thanks to [@h0wlermonkey](https://github.com/h0wlermonkey) for the bug report that gave it away ([#406](https://github.com/junkerderprovinz/knightloader/issues/406)).

## [3.2.1] - 2026-12-23

One password for everything. The password you sign in with now encrypts what KnightLoader keeps and locks your backups, so there is nothing else to remember.

### Added

- **Everything KnightLoader keeps is encrypted.** Settings, logins, history, databases and logs are sealed as soon as you set a password under Settings, Security. After a restart the machine opens them by itself, so nobody has to sign in first. On another machine the folder opens with your password. Without a password everything stays readable, and downloaded files are never encrypted. Versions up to 3.2.0 cannot read an encrypted folder, so remove the password before you go back to one of them.
- **Five recovery codes.** If you forget the password, each code opens your data once on another machine. The new Encryption card counts the codes left and makes fresh ones to copy or download.
- **`knightloader unseal`.** This command prints an encrypted file of the data folder, such as your settings, as readable text. On another machine it asks for the password or a recovery code.
- **A moved server asks for its password in the browser.** It waits on a page in your language, takes the password or a recovery code and starts right there.
- **The sign-in can be switched off.** The password then keeps encrypting your data and backups, and nobody is asked for it at the door. KnightLoader wants the password once before it turns the sign-in off.
- **A password for the desktop app.** It works the same way there, and the window can still lock itself after an idle time.

### Design

- **GlimStone 5.3.4.** Icons keep a clean accent colour on the light theme, and the automatic backups show interval, time and count in one row. On a phone they stand under each other.
- **Fewer info signs.** The ones that only repeated their label are gone.

### Improved

- **Backups are locked with the same password.** Once a password is set, every backup carries your logins and the pairing and opens only with it. When you set your first password, the readable backups KnightLoader made before are replaced by locked copies. Backups from 3.2.0 and older still open the way they did.
- **The container gives up root for good.** It starts as root for a moment to read the mainboard's identifier and hand over new folders, then runs as `PUID` and `PGID`. An install that starts with `--user` keeps working and opens its data through the disk instead.
- **Background rules on every phone.** The hint that keeps the Android app alive names the settings of Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung and Asus.
- **The bug report names the programs KnightLoader started.** It lists the CPU of qBittorrent, yt-dlp, ffmpeg and the others one by one, so a busy one stands out.
- **Adiantum in the Components card.** It is the cipher the databases are encrypted with.
- **Paired instances reach each other sooner.** An instance passes on its direct address as soon as its link is up, where the others could wait up to 30 seconds for it. A question that got stuck on a lost connection is asked again.
- **Fresh building blocks.** ParleyPort 1.6.0, and domutils 4.1.2 in the phone app, which closes six security reports.

### Removed

- **`KL_APP_KEY`, the backup password and the master password.** KnightLoader takes over the old key at the first start. After that you can delete the variable from your template or compose file. A backup locked with an old backup password still opens with it.
- **The empty sign-in services card.** One account needs no sign-in service, so Settings, Security leaves the card out. If you have set one up, it keeps working and the card stays.

### Fixed

- **Setting a password keeps you signed in.** The page no longer says that your session ran out while the new password is being saved.
- **Play links end with your first password.** A link made while KnightLoader was open to everybody used to work for up to twelve more hours.
- **The sign-in card is narrow again, and the clock for automatic backups has its face back.** The bar that counts a relay's calls shows how full it is.
- **Signing out is offered right after you set a password.** The menu entry used to appear only once the page was loaded again.
- **Two messages speak your language.** The line after you upload a backup and the goodbye after signing out used to come up in English.
- **KnightLoader starts with its data on an SMB share.** It used to stop with "database is locked" unless the share was mounted with `nobrl`.
- **Uploady's wait for guests is read and sat out.** KnightLoader shows the time left, and no other Uploady file asks for a captcha until it is over. Thanks to [@MueChris82](https://github.com/MueChris82) for the log lines ([#404](https://github.com/junkerderprovinz/knightloader/issues/404)).
- **Every failed download is in the log.** The line names the hoster and the reason, and leaves the download address out.
- **An odd answer from the router no longer keeps a CPU core busy.** Some routers open a port for zero seconds, and KnightLoader asked again without a pause. It asks once a minute at most.
- **Only web addresses are taken from a site's player.** KnightLoader turns down anything else before yt-dlp sees it.

## [3.2.0] - 2026-12-23

JDownloader got the boot. I opened the castle gate, gave it a hearty kick in the ass, and all the old code ballast went flying out after it, Java included. KnightLoader 3.2.0 downloads from 93 more file hosters itself, signs in to 24 more debrid services and opens your other instances right where you are, on the web and on the phone.

### Added

- **93 more file hosters.** KnightLoader now downloads from them itself, among them Turbobit, FileFactory, Webshare, 4shared, pCloud, Smash, Nexus Mods and many XFileSharing and YetiShare sites. A premium login goes under Accounts, and free downloads go through the site's captcha, countdown and waiting time. Nexus Mods needs the API key of a premium account.
- **24 more debrid services.** Each one takes the key or login its website shows, brings its list of hosters and shows the plan or the transfer left on the Accounts page. A few of them fetch a file to their own server first, and KnightLoader waits for it.
- **Video and image hosters.** KnightLoader follows the player to the file, also when it only loads on play, hides behind a redirect or sends you on to a mirror.
- **Videos from 119 Kernel Video Sharing sites.** KnightLoader reads the player of such a site, decodes its scrambled links and fetches the best quality that answers. Pages that only stream in pieces go to yt-dlp.
- **Hosters behind a browser check.** When a hoster sits behind a strict Cloudflare check, its requests go through a Chromium window of KnightLoader's own.
- **Open a paired instance in a window.** On the Instances page, Open shows the whole interface of another instance in a window, also when that instance is only reachable through the relay or Yggdrasil.
- **The same window on the phone.** The Android app opens any instance of your group the same way. The instance needs a sign-in password for that, so a lost phone does not open it.
- **Every paired instance stands in the fortress.** An instance you pair joins the fortress of its pairing phrase by itself, and instances paired earlier join with the update. The twelve words are all another instance needs, while phones and browsers still wait for your approval. Leave fortress asks "Really leave?" on the second press, and Join again brings the instance back.
- **Filecrypt and Keeplinks folders open by themselves.** Their captcha goes through the captcha window or your captcha accounts, and a folder password is tried from your lists before you are asked. A browser check, a Cutcaptcha or a layout KnightLoader does not know brings the page up in KnightLoader's own browser.
- **Usenet indexer search.** Add Newznab indexers under Accounts and search them from the link collector or the phone app. Every indexer you switched on is asked at once, and a result you pick goes into the Usenet queue like an uploaded .nzb. The indexer's API key is stored sealed and never leaves the server.
- **Several configs for one VPN.** A provider that hands out one WireGuard file per server keeps several on its card. When one does not come up, or drops and does not come back, KnightLoader moves on to the next. Thanks to [@ivenos](https://github.com/ivenos) for the idea ([#402](https://github.com/junkerderprovinz/knightloader/issues/402)).
- **Captchas go out at once.** A captcha goes to your captcha accounts and to the captcha window at the same moment, and the first answer wins. A solver still at work is called off when the download stops or the captcha runs out.
- **Ask before a file is overwritten.** A fourth collision policy, Ask, holds a download whose file name is already taken until you choose. The detail panel shows both files side by side, and you keep the existing one, the new one or both. A replaced file goes to the extraction trash.
- **Removing a download looks for its files first.** If some are still on disk, a window says how many and how big they are, and you choose whether they go too. If none are left, the row goes at once and you can undo it. The Android app asks the same way, so an approved phone can now delete files.
- **Backups at a set time and behind a password.** Automatic backups run at a time of day you choose. Stored passwords, the sign-in and the pairing go into a backup only when it is locked with a backup password, and a setting keeps them out even then.
- **Backups on the phone.** The Android app saves its settings to a file and reads them back. It also copies them to a folder you pick, at the time you set, and right before an import replaces them. The keys of your instances go in only behind a backup password. Without one, a restore asks for each group's twelve words.
- **Master password for the desktop app.** The app key can be kept under a master password instead of the system's credential store. The window locks on demand or after an idle time you choose, and the web interface, the phone app and the browser extension show the desktop app as Locked.
- **App lock on the phone.** The Android app can ask for the phone's screen lock when it opens. It locks again after a minute in the background and hides its screen from screenshots and the app switcher.
- **Click'n'Load in the Android app.** Switch it on in the settings, and a site's Click'n'Load button works in the phone's browser. Since any page can send links that way, they wait in a notification, and a tap opens the share screen to pick the instance. Archive passwords go along with them. The first time, the browser may ask whether the site may reach other apps on the device, and nothing arrives until you allow it.
- **OPML import and export for feeds.** Feed subscriptions move in and out as an OPML file. A pasted web page is searched for its RSS and Atom feeds: one is taken straight away, several are offered to pick from.
- **A fuller bug report.** The Bug report button on the Help card under Settings, Info downloads a ZIP with a short summary, the system, the process with a CPU profile, the tools, the state of pairing, fortress and downloads, the settings without any password and the whole log. The phone puts its own details and the report of your instance in one ZIP.
- **The supported hosters in the README and the manual.** Both list every hoster KnightLoader downloads from itself and every debrid service it signs in to, with their logos.

### Design

- **The Android app has a new design.** Overview, downloads, collector and captchas sit in a bar at the bottom, a card on top shows what is downloading, and the settings follow the order of the web interface. Windows slide up from the bottom, within reach of your thumb.
- **A new overview.** What waits for you, such as a file waiting for your choice, stands as tiles at the top, and the history shows each day with what finished, what failed and why. An archive that wanted a password or a file whose checksum failed stays under its day after it leaves the list.
- **What an instance runs on and how it is reached.** Each card on the Instances page names the system, the kind and the version under the name, and for a phone its Android. The badge names the way there: directly, through the relay or over Yggdrasil.
- **The pairing page lists the group as rows.** Every instance, phone and extension has its own row with its kind and the way to it, the same as in ArrowLoop.
- **Status badges explain themselves.** Hover over a badge, or tap it in the Android app, and it says what the state means. The small (i) next to it is gone, which leaves more room for the name.
- **Accounts as add tiles over one list.** The Accounts page opens with a tile for each kind of account to add and lists every account below in one list. A hoster whose own volume is spent says so on its row.
- **VPNs and MCP clients stand as tiles.** Each one has its own tile with its mark, its state and its buttons, like the accounts you connect.
- **Picker windows without a search field.** The windows where you choose a service, a hoster, a provider or a client show only their tiles, and the first tile has the focus when the window opens. A picker with nothing left to add says so in one line.
- **One backup card.** The automatic backups, the backup password, Download backup and Upload backup sit on one card. A strip shows the kept backups, and each one downloads with a click.
- **A calmer folder picker.** The chosen folder stands on top with every part of its path clickable. A search narrows the list or opens a typed path, each folder says how many folders it holds, and hidden folders show only when you switch them on.
- **Buttons where you look for them.** A card's buttons sit at its bottom right, and buttons in a row are always there instead of waiting for the pointer.
- **Remove buttons ask on themselves.** The first press turns the button into "Really remove?" and the second one does it. No window opens for that, and at rest the button looks like the ones beside it.
- **Units inside the number fields.** Days, minutes, gigabytes, percent and the other units stand inside their fields, so the fields of a card line up.
- **The last ten messages of each event target.** Every event target shows its last ten messages as a strip, so a channel that stopped answering stands out.
- **Offline in the status column only.** A download whose file the source has removed says Offline in the status column, with no retry count and no second line under its name.
- **The Status panel's quick filters show their whole name.** The panel's one-line strip cut each filter to a letter or two. The filters now wrap as chips with the same count. Thanks to [@faritvidal](https://github.com/faritvidal) for [#391](https://github.com/junkerderprovinz/knightloader/pull/391).
- **New pictures throughout.** Empty lists, the first-run tour, the priority order, the rules and the data volume bars are drawn in one half-flat style, on the phone too. On the light theme their grey parts are darker, so they stand out from the card behind them.
- **Redrawn hoster and debrid logos.** Every hoster and debrid service has a sharp logo of its own that stays readable on light and dark tiles. A tile under the pointer lights up in its colour.
- **Icons only in the phone's bottom bar.** The bar shows its places as icons, so long names no longer crowd it.
- **The Components card explains itself.** Behind every (i) is a short sentence that says what the part is for.
- **New words on the About card.** It tells you who forges KnightLoader, and at what kind of desk.
- **The Windows installer has pictures of its own.** A computer with a green seal closes an install, and a window drops into the bin after an uninstall.
- **The device name field says what it is.** In the phone settings a "Device name" label stands above the field.
- **GlimStone 5.3.2.** The web interface, the Android app and the browser extension follow GlimStone 5.3.2. Context menus use its menu rows, cards drop their thin outline, the ground tone's strength sits right under OLED, and the info sign follows the glyphs and the corners you picked.

### Improved

- **Sizes count in steps of 1024.** Sizes and speeds are counted the way most systems show them, so a 4 TB disk reads 3.6 TB, and the size and speed columns make room for four digits. Limits saved in steps of 1000 are converted once.
- **A failure KnightLoader does not know shows its own words.** Instead of saying the error is unknown, the row shows the message the backend gave, without yt-dlp's prefixes, on the web and in the phone app.
- **Reset works on every download.** Reset also takes waiting, running, paused and unpacking downloads, so a link stuck waiting can start over. It stops what runs and calls off an unpacking first.
- **Link checks ask the hoster's own client first.** On a recheck, a debrid service that takes the link is asked next. A link nobody can judge is marked as uncheckable.
- **KnightLoader keeps its own list of file hosters.** The direct download and yt-dlp no longer take a hoster's landing page for the file.
- **The login picker offers only file hosts a login helps with.** Sites a login buys nothing on, Usenet servers, leech and torrent services and the scripts file sites run on stay out of it.
- **More dead hoster sites are recognised.** The offline check waits long enough for Cloudflare's 522 and counts parked domains, DDoS-Guard error pages, default pages, closing notices and unrelated sites on a hoster's domain as offline.
- **A second try past Cloudflare's bot check.** When yt-dlp meets Cloudflare's check on a page, the download or the title check tries once more the way a browser would.
- **Containers in a watched folder open like an upload.** A DLC, RSDF or CCF file dropped into a watched folder keeps its file names and package. A file that does not open stays in the folder with the reason.
- **No relay address to enter on the phone.** If your instances use their own relay, its address comes with the QR code or with the phrase you copy. The Android app has no field for it any more, and the browser extension fills in its own when you paste.
- **A faster, smoother loading ring.** The ring turns twice as fast, and its inner arc no longer jumps back once per lap.
- **A reproducible Android APK.** The release APK is built so that F-Droid's build server produces the same file byte for byte.
- **Fresh building blocks.** UnRAR 7.30, yt-dlp 2026.12.12 and ParleyPort 1.5.8.

### Removed

- **The built-in JDownloader is gone, and Java with it.** KnightLoader no longer sets up its own JDownloader or the Java runtime it needed, so the image is smaller and the desktop app fetches less at its first start. A hoster without a KnightLoader client goes to a debrid service that carries it, and hoster logins are offered only for the hosters KnightLoader downloads from itself.
- **Downloads left on it fail with a reason.** Retry sends such a download to a debrid service. The old backend's folder and its Java runtime are removed from the data folder once at the next start.
- **Placeholders lose their jd: prefix.** Folder and rule templates are written as `<packagename>` now. Templates written the old way keep working.
- **A .dlc needs the official key.** Every download from the releases carries the DLC key, the Flatpak included. A build of your own has none, so it refuses a .dlc and says why.

### Fixed

- **The AppImage no longer closes when it shows an SVG icon.** On Debian 13 and other recent distributions, the desktop app quit as soon as a dialog such as the file picker loaded an icon.
- **A free download behind a used-up debrid volume waits for the volume.** When the debrid account had no volume left for a hoster such as Rapidgator, KnightLoader fell back to a free download that stops on a captcha. It now goes back to the debrid account once that has volume again.
- **A debrid service that is only down keeps its links.** When a debrid account is benched for an outage, such as an expired server certificate, its links wait for it instead of falling to a free download that asks for a captcha.
- **A hoster Real-Debrid turns away no longer benches the whole account.** When Real-Debrid's volume for one hoster runs out, or Real-Debrid switches that hoster off, only that hoster's links move on to the next service or a free download. Thanks to [@ivenos](https://github.com/ivenos) for the report ([#403](https://github.com/junkerderprovinz/knightloader/issues/403)).
- **One solved captcha per try.** When a hoster such as Uploady or Rapidgator took the answer but KnightLoader found no link on the next page, each retry asked for another captcha. The download stops after the first one. On Uploady and sites built like it, KnightLoader also recognises more kinds of link. If there is none, it shows what the page says and logs what it looked like ([#404](https://github.com/junkerderprovinz/knightloader/issues/404), thanks to [@MueChris82](https://github.com/MueChris82)).
- **A link being unlocked keeps its name.** While a debrid service or TorBox unlocked a link, the list showed "unlocking via Debrid-Link…" as its name, and after a failure or a restart the file could be saved under it. Rows with that text were also taken for copies of one file, so real parts of an archive were parked. The next start puts both right.
- **New files in a MEGA folder show up.** When you paste a folder link again, KnightLoader asks MEGA for the current files. It used to keep the first list for ten minutes.
- **File names with an apostrophe.** A free download of such a file could end up with a link cut off at the apostrophe.
- **Click'n'Load from sites that send extra headers.** hide.cx sends its links with an X-Referer header, and the browser dropped the request before it reached KnightLoader.
- **A pause no longer gets lost.** A pause given just before or while a download was moved or reconnected could go unnoticed, and the download carried on.
- **Unpacking.** A download that was reset and finished early is unpacked, a damaged archive inside a download stays a file instead of failing the package around it, and an archive part saved under the right name no longer shows "not renamed".
- **A speed limit below 16 KiB/s.** Such a limit raised every download to 16 KiB/s instead of holding it below.
- **The list tells the truth sooner.** A restarted download shows its new finish time at once, the queue switches always show the current state, and selecting a row no longer moves the list under the pointer.
- **A VPN that was disconnected stays disconnected in the status.** The status could show an exit address or a forwarded port again for a moment.
- **A web page saved as a feed is refused.** It was polled as a feed that never had anything in it.
- **Older browsers show the whole interface.** Before Chromium 111, which includes the web view on older Android phones, surfaces and borders were missing, and before Chromium 99 the pages were bare text. A phone gets this from the instance it opens, so that instance needs this version.
- **Top bars on phones with a tall status bar.** The top bar of every screen slid under a status bar taller than usual. Thanks to [@jkoch22](https://github.com/jkoch22) for the report in [#392](https://github.com/junkerderprovinz/knightloader/issues/392).
- **Videos on the phone play to the end.** The Android app could close the connection to its player before the last bytes went out, so a video stopped short of its end.
- **The phone app no longer shows "connecting…" under an instance that answered.** A phone waiting for approval, or one talking to a locked desktop app, gets only the sentence that says why.
- **An app that is missing a part is not built.** The app from F-Droid closed right at the start because its build had left out a part it needs. Such a build now stops with an error ([#401](https://github.com/junkerderprovinz/knightloader/issues/401), [#405](https://github.com/junkerderprovinz/knightloader/issues/405), thanks to [@Revan335](https://github.com/Revan335) and [@BerndLauert1](https://github.com/BerndLauert1)).
- **The top of the page in the desktop app.** Under the desktop window bar, the top of each page was cut off, and with it half of the speed badge on the Downloads page.
- **The Windows installer waits for a file in use.** A virus scanner can hold KnightLoader's program file for a moment, and the update stopped with an error. It tries again for up to five seconds.
- **Another app of the fortress keeps its tools in the MCP server.** When its first tool listing failed, the app showed without tools for a minute. The server asks again after two seconds and keeps the last tools it knew until then.
- **A stream opened with a deleted API token ends with the right reason.** It could be cut off before the server said the token was no longer valid.
- **Nothing is written after the shutdown.** A group on its way to a new phrase could start up again while KnightLoader was stopping.

### Translations

- **European Portuguese.** The Portuguese translation of the web interface and the phone app follows European Portuguese throughout.
- **Every line translated.** The lines about skipped links, paused accounts and spent volume are translated in every language.

## [3.1.0] - 2026-12-11

### Added

- **Your instances link up over Yggdrasil.** Each instance and phone in your
  group runs a small Yggdrasil node inside KnightLoader and links it through the
  relay, your own or the project relay. Where your routers allow it, two of them
  reach each other directly, so a large transfer such as a backup does not have
  to go through the relay. You don't set anything up, and nobody has to pair
  again. On the project relay, what runs through its Yggdrasil node counts
  against its limits for bridges, 5 MB/s and 2 GB a day per group.
- **The relay KnightLoader serves takes Yggdrasil links and answers STUN.** With
  Instance as relay switched on, the instances link their Yggdrasil nodes at
  `/relay/ygg`, which a reverse proxy passes with WebSocket upgrades as it does
  `/relay/connect`. For direct links, forward the UDP port of the relay's
  address (443 for an `https://` address) to 8749/udp of the container.
- **Yggdrasil, age and licences in the Components card.** Settings > Info lists
  Yggdrasil and age with the version this build carries, and the (i) beside each
  name says what it does. Every bundled component names its licence. For FFmpeg
  it names the licence of the build that runs, the fetched one or the
  container's own.
- **KnightLoader is in the TrueNAS app catalog.** On TrueNAS, open Apps, then
  Discover Apps, and install it from the
  [catalog](https://apps.truenas.com/catalog/knightloader_community/). The
  README, the install guide and the server buttons in the web interface and the
  Android app lead there.
- **A region for dates, times and numbers.** The appearance settings take a
  country, and dates, times and numbers follow its way of writing them, whatever
  the language.
- **Bitcoin donations can go over Lightning.** In Settings > Info > Donate with
  crypto, Bitcoin offers Lightning next to its on-chain address,
  junkerderprovinz@cake.cash, which any Lightning wallet can pay. The browser
  extension and the Android app show the same choice. Thanks to @yasuoiwakura
  for asking in
  [#359](https://github.com/junkerderprovinz/knightloader/issues/359).
- **The fortress for assistants.** The MCP server lists the fortress members,
  their status and log, and the tools the other apps offer. Another app allowed
  to use KnightLoader's tools for assistants can add links and steer the queue.
- **An own relay from the relay card.** The relay card shows the `docker run`
  line for running your own relay.
- **Hints close with a cross.** A hint such as the one about a missing login
  password closes with a cross, and the silenced questions and notices in the
  general settings bring it back.
- **Inherit for a batch's priority.** The collector options can set a batch's
  priority back to Inherit after it was changed.

### Design

- **GlimStone 5.1.2.** The web UI, the phone and the extension follow GlimStone
  5.1.2, with the accent and ground tone rows, the state colours, the settings
  column, the relay card with a picture of the route your instances' messages
  take, the automatic backup card and the colour choice for the speed graph
  lines. Language and region in the appearance settings use GlimStone's own
  pickers, each as wide as the value it shows, and the language menus draw
  GlimStone's flags.
- **Pages and download rows.** Every page stands 2rem from the rail, with its
  first card on the rail's top line. A download row's buttons read More, Remove
  and then its next step, so that step ends every row in the same place.
- **Menus.** A menu closes on a second press of its button, its entries light up
  in the accent under the pointer or a finger, and Remove stays beside More in
  the download and link lists.
- **Empty states.** The empty overview on the phone and the options page's
  notice for a browser outside a group are drawn as GlimStone's nested empty
  state with a foot row.
- **Accessible figures.** A screen reader reads the torrent card's figures, and
  the icon-only sidebar announces each place's count.

### Improved

- **Everything between the apps in your fortress is sealed with age.** Each app
  has its own age key with post-quantum hybrid keys (ML-KEM-768 with X25519),
  made from the key it already has, so nothing has to be paired again. A call
  goes sealed to the one app it is for, and a backup, a stream or an upload goes
  as one age file. Apps on an older version keep working with it.
- **The relay KnightLoader serves carries files too.** When two apps in the
  fortress reach each other only through KnightLoader's relay, a stream or an
  upload between them goes across `/relay/bridge`, sealed end to end. A reverse
  proxy in front has to pass that path with WebSocket upgrades, as it does for
  `/relay/connect`.
- **Update now without an administrator prompt.** The installed desktop app
  updates through its scheduled task, which any signed-in user may start, and
  restarts into the new version by itself. The Version card and the update note
  offer Restart now.
- **Pause all also pauses waiting downloads**, so the queue does not fill the
  freed slots. Clear finished is not offered while a peer's list is shown.
- **A retry where a page kept loading.** The first-run folder step, the Usenet
  servers and the accounts page's download order offer a retry when they do not
  load.
- **Clearer refusals.** A refused account, archive or package action, Check all,
  or move to a package says that it failed and why, in your language.
- **The phone** keeps playing and copying awake until the last one is done,
  takes relayed answers in parts, joins under the chosen name from the start,
  and opens every instance from the overview.
- **Caddy with `handle_path`.** The reverse proxy section of the docs also shows
  the Caddy setup that strips the path prefix and sends it back with `header_up
  X-Forwarded-Prefix`. Thanks to @yasuoiwakura for
  [#363](https://github.com/junkerderprovinz/knightloader/issues/363).
- **Releases** are tagged only after CI has passed on their commit, and the
  Flatpak's sources are checked against every Go module the Linux build loads.
- **Pion DTLS 3.1.14.** It fixes two ways a DTLS server could let a client
  resume a session without the client certificate it asks for
  ([GHSA-hhpj-h56m-9f2p](https://github.com/advisories/GHSA-hhpj-h56m-9f2p),
  [GHSA-cqhp-ggp7-58qj](https://github.com/advisories/GHSA-cqhp-ggp7-58qj)).
  KnightLoader reaches the library only through WebRTC for torrents, which
  neither advisory affects, so this update is a precaution.
- **Fresh building blocks.** ParleyPort 1.5.2, PommelPorter 1.3.2, Deno 2.9.9,
  yt-dlp 2026.12.06 and the MCP Go SDK 1.9.1.

### Fixed

- **A Keep2Share file too big for the traffic left waits alone.** When your
  account still has traffic but not enough for one file, only that file waits
  and smaller files go on until the traffic is spent. The router is not
  reconnected for it, since a new address does not bring traffic back. Thanks to
  @faritvidal for
  [#376](https://github.com/junkerderprovinz/knightloader/pull/376).
- **ddownload with a premium account.** Every ddownload link failed with "Only a
  premium account can download this file" while a premium account was signed in,
  because KnightLoader read the card ddownload uses for files kept from free
  users. Thanks to @cpos for the report and the saved page in
  [#365](https://github.com/junkerderprovinz/knightloader/issues/365).
- **A multipart RAR unpacks when its first part is no longer in the list.** If
  the package with the first part was removed and a replacement brought the
  other parts into the same folder, KnightLoader finds the first part on disk
  beside the others and unpacks the set. Thanks to @MueChris82 for the report
  and the steps to reproduce it in
  [#369](https://github.com/junkerderprovinz/knightloader/issues/369).
- **Brave starts with a VPN extension installed.** Brave crashed on every start
  when a VPN extension such as Proton VPN asked the relay connection of a
  browser in a group to log in
  ([brave/brave-browser#60118](https://github.com/brave/brave-browser/issues/60118)).
  In Chrome and Brave the extension opens that connection from its offscreen
  document, where a login request only fails the connection. Thanks to
  @yasuoiwakura for the report and the crash details in
  [#370](https://github.com/junkerderprovinz/knightloader/issues/370).
- **The phone no longer drains its battery while it watches.** While a captcha
  waited, the background watch looked every 10 seconds, held a wake lock and
  fetched every captcha's picture. It looks once a minute, with one quick look
  after a change, and reads the captcha list without pictures. Thanks to
  @MueChris82 for
  [#377](https://github.com/junkerderprovinz/knightloader/issues/377).
- **All qualities from sites with a KVS player.** Some video sites keep a plain
  copy of the video beside their player, and yt-dlp offered only that copy. The
  link collector asks yt-dlp again without it and lists what the player offers,
  such as 480p and 720p, and the download fetches the quality you picked.
- **One file from two hosters downloads once.** When the link check learns that
  two hosters carry the same file only after the links were added, the second
  copy is parked as a spare instead of downloading again as `name (2)`, which
  kept the archive from unpacking. A size rounded on a hoster page still matches
  the exact one, and a copy that already started is stopped and parked.
- **Downloads stay behind their proxy or VPN.** A download whose proxy is full
  waits instead of going out over the machine's own address, names of tunnelled
  hosts are looked up inside the VPN, and an unreadable VPN state file holds
  traffic back instead of switching the kill switch off. A SOCKS4 row fails with
  a clear message, a WireGuard configuration without a DNS server is refused,
  and the proxy into the tunnel asks for a password.
- **Downloads that finish at once.** A small file that was done the moment it
  started could sit at 0 bytes on "Downloading" until KnightLoader gave up on it
  two minutes later and fetched it again.
- **Pausing right after a start.** A pause pressed in the same instant a
  download started could lose to the start, and the download carried on in the
  background while it showed as paused.
- **Downloads caught by a shutdown.** A download KnightLoader was still setting
  up when it stopped kept writing after the stop and had to start over after the
  restart. It carries on where it was.
- **qBittorrent comes back after a crash on the first try.** Its port came from
  the range the system also lends to outgoing connections, so one of
  KnightLoader's own connections could hold it. The port comes from 20000 to
  32767, which outgoing connections never use.
- **Extraction.** Sparse tar entries and hard links are unpacked instead of
  dropped, and 7z contents are checked against their CRC. A missing par2 file is
  rebuilt under a free name rather than over an unrelated file, and an existing
  file is replaced only once the new one is whole.
- **Accounts and hosters.** Each hoster keeps one login and one JDownloader
  account, even when its logins name different domains. A benched account is
  tried again after a restart. KnightLoader waits for AllDebrid's delayed links,
  and a TorBox unlock picks up the download it left on the account.
- **Restoring a backup asks for a fresh sign-in**, says when the typed password
  is wrong or tried too often, and a staged restore is never applied twice.
- **Groups and the relay.** Only approved instances are listed and called,
  members whose key is gone are dropped, a group member cannot restart a
  finished download, and only http or https addresses of a member are opened.
  The served relay goes only by this machine's own names.
- **A busy device stays connected.** A device that sent many requests to one
  that had just gone offline could fill its own queue on the relay with refusals
  and lose its connection. The refusals only slow it down.
- **Back sooner after a restart.** An instance that restarts asks the others in
  its Yggdrasil network for fresh signatures right away, so it is reachable
  again sooner.
- **A member who leaves does not hold up a newcomer.** If a member left the
  group while it was being asked about a newcomer, the join waited for a 15
  second timeout, and every newcomer after it waited too. The join goes through
  right away.
- **Stored secrets.** A seedbox password is never sent over an unencrypted link
  across the internet, a missing key stops the app instead of starting without
  the stored logins, and tokens and keys stay out of logs and error messages.
- **Settings and the web UI.** An edit made just before leaving the page or
  closing the tab is saved, the captcha clock keeps counting while you type,
  Delete leaves the list alone while a window is open, and a peer's list stays
  current when the peer goes quiet.
- **Coins in the crypto window.** The coins stand on raised tiles, so they no
  longer blend into the window behind them, and the chosen coin keeps the accent
  colour, in the browser extension and the Android app too.
- **The browser extension.** The clipboard watch ends when the browser leaves
  its group, a parked send is not replaced by the next one, archive passwords
  from Click'n'Load are passed on, and the video button and sign-ins work on
  sites added in the options and in a fortress.
- **The phone** does not crash when the camera will not start and uses the front
  camera where there is no back one, keeps its id in its other groups when one
  group removes it, and does not act on an old notification when reopened from
  Recents.
- **The desktop app.** Update now does not report a failure after it succeeded,
  a second unattended update works while a window still runs the old program,
  the UnRAR beside the program follows the version the build pins, and the
  installer leaves the components to the first start when it runs under another
  account. The Version card shows the version that is installed, and a failed
  update is offered again and says what went wrong in your language.
- **Router and port map.** A reconnect and the UPnP port map reach the router
  directly instead of through the environment's proxy, a reconnect script runs
  through cmd or PowerShell, and the IP check counts only real public addresses.

## [3.0.0] - 2026-12-01

### Added

- **Choose the lighting, the icons and the layout.** Settings > Appearance
  offers Lighting (Off, Edge or Glow), Icons (Filled or Line) and Layout (With
  cards or Without cards). The instance keeps your choice, so every browser
  opens in the same look. The phone app's Appearance card and the extension's
  Display card offer the same three and take the instance's choice while they
  follow the default instance.
- **The timetable can start the link collector.** The new action "Start the link
  collector" under Settings > Automation > Schedules moves everything waiting in
  the collector to the downloads at a set time, as if you had pressed Start all.
  Links you gather during the day can then download together at night. Thanks to
  @Donimax for asking in
  [#342](https://github.com/junkerderprovinz/knightloader/issues/342).
- **Keep2Share accounts show their daily traffic.** The account's row under
  Settings > Accounts > Hoster accounts shows how much traffic is left today and
  when it refills. Keep2Share sells plans of several sizes, so KnightLoader
  learns each account's daily amount from a refill it has seen and from then on
  draws what is left as a bar. Thanks to @faritvidal for
  [#340](https://github.com/junkerderprovinz/knightloader/pull/340) and
  [#348](https://github.com/junkerderprovinz/knightloader/pull/348).
- **Starting links asks about offline links and links you already have.** When
  a start would move links a check found offline, or links already in your
  list, a window asks whether they go to the downloads too or stay in the link
  collector. Tick "Do not ask again" and your answer is kept under Settings >
  Link collector, where such links can also be thrown away. A start nobody
  watches, such as a schedule's, never asks. The phone app asks the same when
  you start a package.
- **The overview names phone apps that need an update.** A phone app older than
  3.0.0 cannot show every captcha the server asks for, such as a Cloudflare
  Turnstile. The overview lists each such phone with the version it runs and
  the version to update to.
- **JDownloader solves captchas with your captcha accounts too.** JDownloader
  shows its captchas to nobody, so it now gets the keys for 2Captcha,
  Anti-Captcha, CapMonster Cloud, DeathByCaptcha and 9kw.eu and solves them
  with its own solvers. Switch an account off and JDownloader stops using that
  service. CapSolver and Solvecha work in KnightLoader only.
- **KnightLoader runs its own qBittorrent for torrents.** It fetches
  qBittorrent, checks it against the SHA-256 it ships with and runs it in the
  background on 127.0.0.1, behind a login only KnightLoader knows. Private
  trackers that admit only listed clients take your torrents, and the Components
  card keeps qBittorrent at the version you pick: 5.0.5, or 4.6.7 and 4.5.5 for
  trackers that let in only older clients. Every release carries the Windows and
  macOS builds of qBittorrent with their sources.
- **Cross-seeding.** A finished torrent is looked for on your other trackers and
  seeded there too, from the same files or from links to them in a folder you
  pick. RED and OPS ask each other's API with your key, any other tracker is
  searched through Prowlarr or Jackett, and your own cross-seed daemon can take
  each finished torrent instead, through a folder you share with it. A torrent
  you remove and add again is looked for once more.
- **A torrent's details show its piece map,** with the pieces that are here and
  a marker on each one on its way, like an HTTP download's.
- **An AppImage for Linux,** for amd64 and arm64, beside the installer and the
  Flatpak. It runs without installing anything, and the built-in updater
  replaces the AppImage file it was started from. The download buttons in the
  README and under Browser tools name the architecture, the AppImage comes
  before the Flatpak, and the macOS button says Apple and Intel.
- **The Version card shows where updates stand.** Under Settings, Info it shows
  KnightLoader's version, checks for a newer release and opens What's new in the
  app. On the desktop, Update now downloads the update with a progress bar, and
  the Restart button, which names the new version, closes KnightLoader and opens
  it again. A container and the Flatpak link to the guide on how to update them.
- **Sign in through a sign-in service.** Under Settings > Security > Sign-in
  services you can add Pocket ID, authentik, Authelia, Keycloak, Kanidm, Zitadel
  or any other OpenID Connect service. Enter its address, client ID and secret,
  run the test sign-in, and the sign-in page gets a button for it.
- **What an account set up leaves with it.** When you block or remove an account
  that came in through a sign-in service, the MCP clients it set up stop
  working, and the phones and browsers it let into your group leave it.
- **A new phrase when an account goes.** When you block or remove an account,
  end all of its sign-ins, or give it a lower role, KnightLoader gives your
  group a new phrase by itself. Your other instances, phones and browsers move
  to it and stay connected, and the old words that account could see let nobody
  new in. In a fortress, the fortress phrase changes the same way.
- **Sessions you can see.** The Sessions card lists every browser that is signed
  in, and you can sign any of them out, or all the others at once.
- **The password check on changes.** Before a new passkey, token, pairing or
  fortress change, and before a phrase shows, KnightLoader asks for your
  password in a small window when you signed in more than ten minutes ago. You
  can turn the question off.
- **KnightLoader joins a fortress.** Enter the fortress's twelve words on the
  Pairing page, and KnightLoader joins your other apps there. The instances,
  phones and browser extensions it is paired with come along, and one that was
  away follows once it is back.
- **Devices that did not come along are named.** The old pairing stays open
  until everyone has followed, for 30 days at most. A device still missing after
  that shows up on the Pairing page by name, so you can bring it in with the
  fortress phrase or remove it.
- **KnightLoader shows up with its own logo** in your other apps, and they find
  it on its server whatever name you give it there.
- **Open your other apps from anywhere.** Open on an app's card on the Pairing
  page shows that app in a new tab, behind its own password. At home the pages
  come straight from it, on the road through the relay, and not a single port
  has to be forwarded. Each app has its own switch for it. A plugin shows how it
  is doing instead, and the app you opened writes each visit to its log.
- **Every permission between apps has its own switch.** The Pairing page shows
  what the other apps of your fortress may do at KnightLoader and what
  KnightLoader may do at them, each with a switch of its own.
- **You can show and change the fortress phrase, or leave the fortress.** The
  words appear once you enter your password. A new phrase reaches every app and
  instance in reach, and any it missed are named, so you know where to type the
  new words.
- **A phrase change KnightLoader missed asks for the new words.** If every app
  it still reaches has moved on and none can hand the new phrase over, the
  Pairing page says so. Enter the new words there and KnightLoader stays the
  member it was. An app that never said what it is shows up under its device's
  name, and after a change every app still on the old phrase is named with the
  device it runs on.
- **You can take an app out of the fortress.** Remove on its card on the Pairing
  page asks first. After that the fortress lets no new app join until you change
  the phrase, so it offers a new phrase right away. Until then, a short line
  names who is out, and an app that tries to join is told why.
- **An ArrowLoop job can follow a download.** Pick a job per category under
  After download, and KnightLoader starts it once a package has landed and left
  the working folder. You can also set up a new ArrowLoop job for the category's
  folder right there.
- **A backup app in your fortress can keep your settings.** It fetches
  KnightLoader's backup and can hand it back later, and KnightLoader puts it in
  place at the next start, just like a restore you upload.
- **Status for dashboards.** Homepage, Homarr and the like read how KnightLoader
  is doing and what happened at `/api/fortress/v1/status` and
  `/api/fortress/v1/log`, with an API token that has the status right. That
  token opens nothing else.
- **More kinds of event targets.** Add target on the Automation page offers
  Slack, Gotify, ntfy, Matrix, e-mail and Apprise next to Discord and your own
  webhook. Your targets come over as they are.
- **The browser extension pairs on your own relay.** A Relay field under the
  phrase takes the address your instances use, https:// or wss://. Left empty,
  it is the project relay. The Android app has the same field, which scanning
  the QR code fills, and typed words pair on it as well. Thanks to @MueChris82
  ([#329](https://github.com/junkerderprovinz/knightloader/issues/329)).
- **Act on links and packages from the app.** The More menu on each row pauses,
  resumes, retries, rechecks, starts at once, moves to the top or bottom, sets
  the priority and removes, and a removal can be undone. One button resets every
  failed download.
- **Properties in the app.** Rename a link or a package, move links to another
  package, and set the category, folder, archive and link passwords, comment and
  connections.
- **Add links with options in the app.** Package, folder, category, priority,
  unpacking, comment and passwords, as on the web.
- **Containers and .torrent files from the phone.** Choose a file on the add
  screen takes DLC, CCF, RSDF, NZB and text files of links, and shows a
  torrent's files to pick from first.
- **Search, quick filters and saved views in the app.** Saved views are shared
  with the web interface, and the Collector lists rejected links and links that
  were not added.
- **Speed limit and parallel downloads from the app,** in a quick settings
  window on the queue card.
- **Save a finished file to the phone,** every file of a torrent included,
  through Android's own folder picker.
- **Pick a video's format and quality when adding it in the app,** audio
  conversions included.
- **More notifications in the app.** It tells you when unpacking finishes or
  fails, and when an account is paused or back in use. The phone reaches all of
  this through narrow routes of its own, and the settings stay closed to it.
- **Subscribe to a YouTube channel, @handle or playlist by pasting its link.**
  KnightLoader finds the channel's feed and names the subscription after it,
  even while YouTube is slow to hand out the feed. A channel subscription can
  also bring the older videos: all of them, the last few, or those of the last
  few days. When a link holds nothing to subscribe to, KnightLoader says so in
  plain words. Thanks to @Revan335 for asking in
  [#330](https://github.com/junkerderprovinz/knightloader/issues/330) and
  [#331](https://github.com/junkerderprovinz/knightloader/issues/331).
- **Subscribe to a Mediathek show.** Paste a MediathekViewWeb search and pick
  "Subscribe to this search". New episodes arrive in the quality you choose,
  with subtitles if you like, named after the programme instead of the server's
  file name.
- **Each subscription decides how it downloads.** It picks video or audio only,
  a quality cap and which rows a video gets, and "Starts on its own" lets that
  one subscription skip the link collector.
- **Subscriptions can leave entries out by an exclude pattern or by length.** An
  entry whose title matches the pattern, or that is shorter or longer than you
  set, is skipped. The length comes from the feed or from a quick look at the
  video.
- **Downloads can be named after the channel or show and filed as a series.**
  Jellyfin and Plex get a show folder with tvshow.nfo, poster and fanart, a
  season per year and an episode NFO beside every file.
- **SponsorBlock for YouTube videos.** Sponsor reads, intros, reminders to
  subscribe and the other categories can be cut out or kept as chapters, for
  every video or per subscription.
- **A video you downloaded before is not downloaded twice.** KnightLoader
  remembers each video by its site and id. The same video under another link,
  playlist or subscription waits in the rejected links with the date and folder
  of the first download, and "Download anyway" fetches it again. Subscriptions
  check this on their own, and pasted links follow "Reject links already
  downloaded". Thanks to @Revan335 for
  [#333](https://github.com/junkerderprovinz/knightloader/issues/333).
- **The Android app manages subscriptions.** You can list, add from a pasted
  link, edit, test and remove them on the phone.

### Design

- **KnightLoader follows GlimStone 5.0.3** in the web interface, the phone app
  and the browser extension. Cards and windows stand on GlimStone's stone greys,
  text is set in IBM Plex Sans, and a chosen row, tab or option is filled with
  your accent colour. A button you cannot use right now keeps a faint fill
  instead of turning see-through, and the sidebar catches the light like the
  cards beside it.
- **The overview opens with a status summary.** A sentence and the live figures
  say how the downloads are doing. Below them is a count for each kind of thing
  that waits for you: captchas, failed downloads, archives that did not unpack,
  accounts, limits and parts of KnightLoader itself. A captcha's count opens the
  captcha right away, and every other count opens a window with a row for each
  item and the step that settles it.
- **The settings column comes in five groups:** App, Downloading, Accounts and
  services, Connection and System, with General and Appearance at the top. With
  cards, the pages are tiles you can drag into your own order or move with Alt
  and an arrow key, and "Reset tile order" under Settings > Appearance puts them
  back. On a narrow screen the list and the page take turns.
- **Download rows keep their buttons in view.** Each row shows the one step its
  state needs, such as Start, Pause, Resume or Reset, and More for everything
  else, without waiting for the pointer. A selected row is filled with your
  accent colour.
- **Empty cards and lists stay quiet.** They show the page's icon above one
  short line, without a hint or a button of their own, since Add and the other
  actions already sit in the card's header or the page's toolbar.
- **The account picker is tidier.** A tile shows the service's name, with a
  second line only once you have added a key for it. MultiUp's logo is redrawn
  from the site's own icon so it stays sharp, and the Real-Debrid and TorBox
  logos keep their parts apart when a tile lights up.
- **On the phone, a download's state is a coloured dot beside plain words,** and
  package headers and rows lie flat on the page when cards are off.
- **The folder window's drives sit in a GlimStone selector.** The chosen drive
  is filled with your accent colour, arrow keys move the focus, and Space,
  Enter or a click opens the drive.
- **Tile pickers take the keyboard.** In every window that offers tiles to pick
  from, the arrow keys move across the tiles, Enter takes the one tile a search
  leaves, and the search finds a name without minding accents or hyphens. A
  window holding a choice you have made stays open on a click beside it, so the
  choice is not lost.
- **Every provider shows its own mark.** The VPN, MCP client, debrid, captcha,
  hoster login and event target pickers take their tiles from GlimStone's
  catalogs, and the MCP clients stand in seven groups. Services that left the
  catalog but still work in KnightLoader, such as LinkSnappy, Clicknupload and
  FileSpace, keep KnightLoader's own picture. A long form after a pick scrolls
  inside the window, and the tile you picked last is marked when you go back.
- **Every connected service stands as a connection row,** on the Accounts page
  and for sign-ins at sites and hosters: debrid and hoster accounts, Usenet
  servers, seedboxes and captcha accounts. The status line carries plan and
  expiry, anything out of the ordinary is a badge right after the name, traffic
  left is a short bar, and every action is a button. The right-click menu of the
  old table is gone, and on a phone the buttons keep to their glyphs.
- **A disabled download sits on a darker band** that follows the shading level
  under Settings, Appearance, and the alternating stripes stay visible around
  it. On a dark theme the band stays grey, and the files of a disabled torrent
  get the same band. Suggested by @MueChris82
  ([#177](https://github.com/junkerderprovinz/knightloader/issues/177)).
- **Settings, Info holds the same four cards** in the web interface, the phone
  app and the extension: Version, Components, Help and About. The Components
  card says what each program does in its (i), and on the desktop it ends with
  the PommelPorter release the installer was built with.
- **The Security tile lists its entries as rows.** Tokens, passkeys, sessions,
  sign-in services and accounts stand in the same rows as your connections: the
  service's logo or the kind's glyph on a tile, the name over a quiet line, and
  the buttons at the end. A long passkey or device name wraps, so two that start
  alike stay apart.
- **The password question sits in the password card,** as a switch under the
  password, and a sign-in service's switch sits at the end of the name's line,
  above its buttons.
- **The Feed subscriptions card is called Subscriptions,** since it holds
  channels and Mediathek searches as well.

### Improved

- **DLC containers open in KnightLoader itself.** Each link keeps the file name
  and size the container recorded, and the package keeps its name. JDownloader
  took minutes to open them and lost the names on the way. It still gets any DLC
  that KnightLoader cannot open. Thanks to @faritvidal for
  [#340](https://github.com/junkerderprovinz/knightloader/pull/340).
- **A spent Keep2Share allowance holds back only Keep2Share.** Its downloads
  read "Not enough traffic left" instead of "Account unavailable", wait for the
  refill, also across a restart, and start again by themselves once the traffic
  is back. Downloads from other hosts keep going. Under Settings > Downloads >
  After a restart, a queue that was only waiting for the refill counts as "What
  was running". Thanks to @faritvidal for
  [#340](https://github.com/junkerderprovinz/knightloader/pull/340) and
  [#348](https://github.com/junkerderprovinz/knightloader/pull/348).
- **pion/dtls is at 3.1.13** for
  [GHSA-7c2r-jhm9-43vf](https://github.com/advisories/GHSA-7c2r-jhm9-43vf). None
  of KnightLoader's programs builds this library in, so no install was affected.
- **Every torrent runs in qBittorrent, KnightLoader's new torrent engine, in
  place of the built-in client.** KnightLoader still picks the folder and the
  files, keeps banned trackers out and stops seeding at your targets. Torrents
  you already have move over on the first start with the bytes they have, and
  when qBittorrent starts, none of its torrents reaches anybody before
  KnightLoader has taken them over.
- **Torrents through the built-in VPN only connect outwards.** They go through a
  proxy inside KnightLoader and wait while the tunnel is down, so other peers
  cannot connect to you and a forwarded VPN port no longer reaches them
  ([#112](https://github.com/junkerderprovinz/knightloader/issues/112)). For
  ratio on private trackers, a VPN container of your own or your own qBittorrent
  works better.
- **What cross-seeded twins send counts in the overview's torrent totals.**
- **The list shading has three levels.** Off, Moderate or High contrast under
  Settings, Appearance, and every second package header takes a second shade, so
  folded packages stand apart. Suggested by @MueChris82
  ([#177](https://github.com/junkerderprovinz/knightloader/issues/177)).
- **Importing from JDownloader takes two buttons side by side,** like Download
  backup and Upload backup. Choose zip reads a backup zip, Choose folder opens a
  folder window to pick a JDownloader folder on the server.
- **Packages arrive folded in the link collector too,** as on Downloads, and one
  you open stays open.
- **Setting a password asks for it twice.** A second field appears once you
  type, and Set password stays off until both match.
- **The app key is called the encryption key** in the app and the docs, which
  says what it does. It stays optional, and the variable `KL_APP_KEY` keeps its
  name.
- **The phone app and the extension say which store brings their updates.** The
  phone app names Google Play or F-Droid, and an APK installed by hand points to
  the release page for new versions. The extension names its browser's add-on
  store.
- **The container takes yt-dlp and Deno from their own releases,** so they no
  longer wait for Alpine's packages to catch up. The image and the app check
  yt-dlp's signature on every release they fetch, and Deno against its checksum.
- **Fresh building blocks.** Deno 2.9.8, yt-dlp 2026.11.23 and PommelPorter
  1.3.0.
- **Security fixes in the container image.** The build installs every Alpine
  update published after the base image, which brings the fixed OpenSSL and
  zlib. Python is gone from the image, and py3-cryptography with it.
- **The published images get OS updates every week.** Between releases, the
  KnightLoader and relay images tagged `latest` take Alpine's pending updates
  once a week and are left alone when no package has an update.
- **Dashboard labels.** Dashboards that read container labels list KnightLoader
  with its name, logo and description on their own. Put the address in the
  template's Dashboard Link field to make the entry a link.
- **The sign-in is the one your whole fortress shares.** The sign-in page and
  the Security tile come from GlimStone: at most two buttons, Forgot password?
  as a link below them, and your browser offers a saved passkey right in the
  password field. Your password, two-factor authentication, recovery codes,
  passkeys and API tokens move along, and a browser that was signed in stays
  signed in. Nothing has to be set up again.
- **A password is fully optional, in the desktop app too.** Without one,
  KnightLoader answers on every name it is reached under, and backups download
  as well. A password you set in the desktop app before stays. Any length works:
  below 12 characters the field says the password is quick to guess and sets it
  all the same.
- **API tokens have one level each.** Status only, read, add and read, or
  everything. Your tokens keep exactly the rights they had.
- **Staying signed in.** A sign-in lasts 30 days, or 7 without a visit.
- **No network address on any page.** KnightLoader shows no address of an
  instance any more. Every member reads Connected or Not reachable, in the web
  interface, on the phone and in the browser extension.
- **Pairing runs on the code your whole fortress shares.** The twelve words, the
  device keys, the relay, the search on your network and the list of who is in
  your group come from ParleyPort's kit, which the other apps of your fortress
  use as well. Your group, its phones and browsers and every approval come along
  with the update, and instances that are not updated yet still talk to it, so
  you can update them one at a time.
- **Answers over the relay may be up to 8 MiB again,** so a long download list
  still reaches your phone away from home. This needs a ParleyPort relay with 16
  MiB frames, which the project relay has. If you run your own ParleyPort,
  update it first, since an older one closes the connection when an answer is
  that large.
- **The Android app's Play button plays through your group.** VLC or any other
  player opens the file without an address of the instance: the app hands the
  player a link on the phone itself and fetches what the player reads through
  the group, in pieces, so seeking works too. At home it comes straight from the
  instance, and away through the relay. A phone paired before streams at home
  once you scan the phrase again, and the app offers that once.
- **A video blocked in your country says so.** Geo blocks from yt-dlp, the
  Mediathek servers and ORF's stand-in clip end with a note on what helps,
  instead of a bare 403 or a ten-second placeholder that looks like a success.
- **The same hoster file counts as a duplicate under another address.** Short
  domains such as rg.to, tracking parameters and other link forms of 14 hosters
  are recognised as the file you already have.
- **Subscriptions remember what they added in a table of their own.** Hundreds
  of them fit, and a channel can remember up to 20,000 videos.
- **The phone and the other instances in your group see subscription addresses
  without their secrets.** Passkeys, API keys, tokens and sign-ins show as …,
  and saving a subscription there keeps the real address. The web interface
  still shows the whole address.

### Removed

- **`-reset-2fa` is gone.** Forgot password? on the sign-in page writes a code
  to the log, and the reset that takes it sets a new password and turns
  two-factor authentication off.
- **Instances are no longer added by their address.** Every app pairs the same
  simple way, with the twelve words. Instances you had added by address are gone
  after the update, the Instances page names them once, and the tokens kept for
  them are revoked. Enter your group's phrase on them, and they are back.
- **The Android app keeps only the connections made with the phrase.** A
  connection an older build saved by its address leaves the list on the first
  start after the update, and the app names it once. Scan your group's phrase,
  and it is back.
- **A relay key typed in by hand no longer pairs instances.** Older releases let
  you pair instances with a relay key instead of the twelve words. The relay
  could read along with such a key, so it is gone. An instance paired that way
  stands on its own after the update, and Settings > Pairing tells you so.
  Generate a phrase on one instance, enter it on the others, and they are back
  together.
- **The `knightloader-relay` image hands over to ParleyPort.** If you run your
  own relay with it, switch the image to `junkerderprovinz/parleyport`.
  ParleyPort reads the same `KL_RELAY_…` settings, so your configuration carries
  over as it is, and it brings the 16 MiB frames the relay answers need. Only
  the certificate folder moves to `/var/lib/parleyport/certs`, so mount your
  volume there or let ParleyPort fetch a new certificate.

### Fixed

- **A download cut off part way keeps what it already has.** When a hoster
  stops sending mid-file, for example because the day's traffic ran out,
  KnightLoader keeps the part on disk and fetches only the rest from a fresh
  link, also after a restart. It used to delete the file and start again from
  the first byte, which spent the traffic a second time. Thanks to @faritvidal
  for [#353](https://github.com/junkerderprovinz/knightloader/pull/353).
- **A full download folder says so, and the queue starts again once there is
  room.** The overview counts the folder among the limits to check and names its
  free space and how many downloads stopped. Freeing space used to leave the
  queue waiting until another download ended or a new link came in. KnightLoader
  now looks again every 15 seconds while downloads wait for room. Thanks to
  @faritvidal for
  [#347](https://github.com/junkerderprovinz/knightloader/pull/347).
- **Downloads carry the name they came with from the first byte.** A name from a
  DLC, Click'n'Load or a list in the watch folder used to be applied only after
  the download, so a program that files finished downloads could take the
  hoster's often shorter name first. Thanks to @faritvidal for
  [#340](https://github.com/junkerderprovinz/knightloader/pull/340).
- **Rapidgator links with more after the file name, such as /tag/..., are
  recognised.** Thanks to @faritvidal for
  [#340](https://github.com/junkerderprovinz/knightloader/pull/340).
- **Quiet mode can be picked in the timetable.** The action menu under Settings
  > Automation > Schedules took its choices from a server list that left quiet
  mode out, so a quiet window could not be set up there.
- **An instance taken out of its group finishes leaving before it stops.** The
  leave ran on its own, so stopping KnightLoader right then could end while the
  leave was still writing the accounts file.
- **A qBittorrent left over from the last run gets time to quit.** KnightLoader
  asks it to shut down before starting its own. When the old one answered late
  or not at all, the new one started on another port while the old one was still
  closing.
- **Automatic backups list only what is in the folder.** When a backup run ended
  while Settings > General > Automatic backups was reading the folder, the card
  could still list a backup the run had just removed.
- **On the phone, the text in a field stays in place** when you tap into it or
  switch the theme. It used to slip to the field's edge.
- **On the phone, a page you scroll no longer runs under the status bar** with
  the clock.
- **A ddownload captcha reaches you.** A saved hoster order could put
  KnightLoader's own free download for a host behind JDownloader's free mode,
  and JDownloader shows its captchas to nobody, so the download ended on a
  captcha nobody saw. KnightLoader's own free clients now come first, unless
  JDownloader downloads that host with a login. This applies to every host
  KnightLoader downloads for free itself.
- **A Cloudflare Turnstile says where to answer it.** The captcha window and the
  download row tell you to answer it in the KnightLoader app on your phone, and
  the window says when no app that can show it has checked in during the last
  15 minutes. A download whose Turnstile nobody answered names the phone app
  and a captcha account as the way out.
- **A captcha JDownloader gave up on fails with an honest reason.** The download
  says that JDownloader gave up on it and that a debrid service or a premium
  account gets the file without a captcha. It used to promise a prompt that
  never came. A captcha failure also keeps its reason when the captcha leaves
  the list, so it no longer turns into an unknown error that is tried again.
- **A package downloads from the top of the list down.** The queue took links of
  the same position by age, so a site that handed over a package's links last
  one first had it downloaded from the bottom up. It takes them in the order the
  download list shows them.
- **A silent install into a folder with spaces lands there.** The Windows
  installer took the folder after `/D=` only up to its first space, so
  `/D=C:\Program Files\KnightLoader` installed into `C:\Program`. It reads the
  whole folder.
- **The link collector shows its links right away.** Every page opened a
  connection of its own and waited for a full list over it, so with many links a
  switch to the collector showed it empty for a while. All pages share one list.
- **Start all no longer makes the sidebar flicker.** Every small step of the
  Downloads and Link collector counts replayed their badges' animation. A badge
  waits until its count holds still and rolls once to the final number.
- **A share on exclusive access shows up in the folder picker.** On Unraid such
  a share is a link from /mnt/user into its pool, which a container that only
  has /mnt/user cannot follow, so the picker called it a folder that does not
  exist yet. It shows the share, says where the link leads and which path to add
  to the container, and does not take a folder there. Tracked down by @Kayn2106
  ([#174](https://github.com/junkerderprovinz/knightloader/issues/174)).
- **Deleting a download with its files takes along the empty folders its name
  made,** such as the artist and album folders of a song. The download folder
  and everything above it stay.
- **A hoster's icon is fetched once** when two pages ask for it at the same
  moment.
- **A free Rapidgator download with a Turnstile captcha starts after the
  countdown.** Rapidgator accepts only an answer that is still fresh when the
  link is fetched, so KnightLoader asks for the captcha during the countdown,
  remembering the last one since file pages show none. A refused answer is asked
  again on the same page, up to three times, instead of starting a new
  countdown, the link is read in more of the forms the page carries it, and the
  log says what the page showed. Reported by @MueChris82
  ([#308](https://github.com/junkerderprovinz/knightloader/issues/308)).
- **The download list shows up right after an update in Firefox.** After a few
  failed attempts at the same address, as happen while the container restarts,
  Firefox holds a new live connection back for up to a minute, and the list said
  nothing was downloading all that time. Until the live connection is up, the
  list comes over plain requests every two seconds.
- **Downloads pick up again once a used-up volume is back.** Downloads that ran
  into a used-up download volume, such as Debrid-Link's daily traffic for one
  hoster, gave up after three quick retries and never started again. They wait
  until the volume is back and pick up by themselves.
- **Uninstalling quietly closes KnightLoader first.** A silent uninstall left a
  running KnightLoader and its qBittorrent open, also when the app ran in
  another Windows session. It ends both before it removes the files.
- **KnightLoader starts on a fresh Proxmox mount point.** A new ext4 volume,
  such as the one Proxmox VE creates for a container's mount point, always holds
  an empty lost+found folder. KnightLoader took that for somebody's data, left
  the folder to root and stopped with "unable to open database file". It takes
  such a folder over like an empty one, also in an unprivileged container, and
  lost+found stays with root.
- **The browser extension works with an instance that serves the relay.** Its
  handshake carries the extension's own origin, which the instance turned away
  with 403 before the relay saw it. Extension origins pass on /relay/connect and
  nowhere else. Thanks to @MueChris82 for the careful handshake tests
  ([#329](https://github.com/junkerderprovinz/knightloader/issues/329)).
- **Calls reach an instance while it reconnects.** Right after a rename, the
  relay could report the reconnecting instance offline to the others, and a call
  that changes something, such as sending links, failed while the instance's
  address briefly refused the connection. The relay keeps its messages in order,
  and such a call is tried again.
- **The app connects again when the relay drops it silently.** A call that goes
  unanswered makes the app drop the dead connection and dial again, instead of
  staying at "connecting".
- **The app says why an instance turns it away.** The downloads screen shows the
  instance's reason under "connecting", for example that the phone still waits
  for approval.
- **An approved phone gets everything at once.** Saved views, the finished and
  torrent cards and the instance's look are read again once a phone that waited
  for approval gets through.
- **Pressing Add twice saves an instance once.**
- **Rejected links no longer show up as collected links in the app.**
- **Every screen of the app stays above Android's navigation bar.** With
  three-button navigation the bar covered the foot of a screen, such as the
  button that adds an instance.
- **The app's add screen scrolls** once a torrent's files or a video's choices
  open, so the button that adds stays in reach.
- **A long button label in the app wraps and is hyphenated** instead of ending
  in an ellipsis, and segment buttons show their whole label, such as "2160p".
- **The app's Firefox button opens the add-on's listing** instead of saying
  Soon.
- **arte.tv videos download again.** Every arte download gave up after ten
  retries with "Conflicting range" and left an empty file. KnightLoader asked
  yt-dlp to fetch everything in 10 MiB pieces, and arte serves its videos as
  slices of one large file, which those pieces break. KnightLoader leaves the
  piece size to yt-dlp, which still splits YouTube downloads so YouTube does not
  slow them down.
- **Saving the settings keeps every subscription on its schedule.** Each save
  started every subscription's wait over, so an instance whose settings were
  saved more often than the interval never checked its feeds. A save leaves the
  remaining wait alone. Only a changed interval moves it, and a shorter one
  applies at once. Thanks to @Revan335 for the requests in
  [#330](https://github.com/junkerderprovinz/knightloader/issues/330) and
  [#331](https://github.com/junkerderprovinz/knightloader/issues/331) that led
  to this fix.
- **A subscription that remembers one entry says "1 entry".**
- **API tokens survive a crash in the middle of a save.** The token files were
  rewritten in place, so a crash or power cut at the wrong moment left them
  empty. The next start found no tokens, and the next save made that final.
  KnightLoader writes each file to a temporary copy, puts it on the disk and
  only then swaps it in. The sign-in key is saved the same way.
- **Accounts, settings, the group and the cross-seed state are saved just as
  safely.** The cross-seed history and the torrents handed to the cross-seed
  daemon were not written through to the disk, so a power cut right after a save
  could leave them empty.
- **Copy buttons work over plain http.** Browsers keep their clipboard to https
  and localhost. On a LAN address, which is where the Unraid WebUI link goes,
  the copy button in the donation dialog did nothing, the metrics card hid its
  button and "Copy links" in a download's menu failed. They copy the older way
  there, like the other copy buttons.

### Translations

- **Every new text in this release is in all 42 languages** of the web
  interface, the phone app and the browser extension.
- **All 42 languages use GlimStone's glossary,** so sign-in, account, instance,
  backup, session and the other shared words read the same in every app. Eleven
  Serbian texts that were still in Latin script are in Cyrillic, and About no
  longer repeats the app's name.

## [2.9.0] - 2026-11-17

### Added

- **Sign in to Patreon and YouTube right in KnightLoader.** The site's window
  has "Sign in here": the login page opens in a browser KnightLoader runs
  itself and shows live in the window, and you click and type in it as
  anywhere else. In the container that is a browser on your server, so you
  need nothing beside it. In the desktop app it is a Chromium-based browser
  installed on your computer, with a profile of its own, so it works even
  when you are signed in nowhere. Choose "Done" once you are signed in, and
  KnightLoader keeps the session, never what you typed. The window opens only
  the site and the pages it signs you in with, never your own network, and
  closes after five minutes without input. The extension still works the
  same way beside it.
- **Patreon, YouTube, Instagram, X, Facebook, Vimeo, TikTok, Twitch and
  Reddit sign in with your browser's own session.** Add a site under Hoster
  accounts with "Add an account", and the desktop app, and a server outside a
  container, read its sign-in straight from Firefox, LibreWolf, Waterfox,
  Zen, Edge, Brave, Opera, Vivaldi or Chromium on the same computer, also
  when you signed in there long before. The accounts page names the browser
  the session came from, and Remove drops a site like any other account while
  the browser stays signed in. Patreon goes along with every link, the others
  only with a link that asks for a sign-in. A sign-in kept from before keeps
  its row. Chrome on Windows locks its cookies away from every other program, and the
  page tells you when that is the case. Your sessions only go along with
  links you added yourself, signed in, with an admin token or with the
  extension. Links from a token that may only add, the phone app, a feed or
  the watch folder are fetched without them.
- **Any site that wants you signed in gets a second try with your browser's
  session.** When a yt-dlp download fails because the site asks for a
  sign-in, such as a private or age-restricted video, the desktop app tries it
  once more right away with that site's cookies from your browser.
- **The browser extension passes the sign-in of the sites you added on by
  itself,** for KnightLoader in a container, which has no browser to read.
  It asks once to read those sites' cookies (or nothing at all while
  taking over downloads or finding media is on), then hands the sign-in over
  whenever you sign in or it changes, also one from before, and tells your
  instance when you sign out. Private windows are never read, Firefox
  containers are. "Pass my sign-ins to KnightLoader" in the extension's
  settings turns it off again.
- **Patreon and YouTube always have a row under Hoster accounts,** which says
  who you are signed in as and where the sign-in came from, or the one step
  that signs you in. A download that fails because the site wants a
  signed-in account offers to sign in to that site and starts again once the
  sign-in is there.
- **Packagizer rules can add a link disabled.** The new "Link enabled" action
  adds a matching link switched off, so it stays in its package and nothing
  starts it until you enable it.
- **The Host filter in the link collector selects all links of a host in one
  click,** so you can delete the mirror hosts you do not need in one go
  ([#288](https://github.com/junkerderprovinz/knightloader/issues/288)).
- **The browser extension's video button shows on other sites too,** on a
  video you are watching, once your instance says yt-dlp can download the
  page. Its switch is "All other sites" in the video button's settings, with
  its own defaults for what a click downloads.
- **Video sites can be added in the extension's settings,** each with its
  own switch and its own defaults for what a click downloads. The sites have
  a card of their own, where each row opens a window with that site's
  settings.
- **The video button always downloads with yt-dlp,** also on a site whose
  links your instance hands to JDownloader, such as archive.org. Links you
  paste keep their routing. Other clients can pin a link the same way, with
  `resolver` on `POST /api/links` and `pinned=true` on
  `GET /api/ytdlp/link`.

### Changed

- **A value a field cannot take is marked the same way in the web interface
  and the extension's settings.** The field turns red, and a line under it
  says why.
- **Screen readers read out the notifications.** In the web interface a
  failure is read at once and anything else at the next pause. A
  notification with a button stays until you close it, unless its offer runs
  out first. The extension's status line and the phone app's captcha banner
  are read out too.
- **While a window is open, the page behind it is out of reach** for the
  pointer and for a screen reader, in the web interface and in the
  extension's settings.
- **The Settings page offers the installers.** Under Settings, Apps, the
  Windows and Linux buttons lead to the installers instead of the zipped
  program, like the buttons in the README. macOS keeps its zip, because there
  is no macOS installer.
- **YouTube downloads start without your session.** Google flags accounts
  that download a lot while signed in, so KnightLoader uses your YouTube
  session only for a video that asks for it (members only, age-restricted,
  private, or the "not a bot" check) and tries that one again at once.
  Patreon still gets the session with every link.
- **One switch keeps every component current.** yt-dlp, FFmpeg, Deno, the
  desktop app's Java and JDownloader now share "Update components
  automatically" on the Components card, and it is on from the start.
  KnightLoader looks for a new yt-dlp every day and for the others once a
  week, and only downloads what is newer. "Update now" does it all at once.
  If you had switched off the automatic update of yt-dlp or JDownloader, the
  new switch stays off for you.
- **KnightLoader's own row has one switch too, "Automatically update".** It
  looks for a new version and, in the desktop app, installs it. A container
  or a Flatpak only looks and says how it is updated. If you had switched off
  either of the two old switches, the new one stays off for you.
- **The hoster login window tests the login right away.** After Save it stays
  open and says "Connected" once the hoster takes the login, or why it did
  not, so you can correct it and save again without reopening anything.
- **The installer fetches yt-dlp like the other components.** On Windows and
  Linux it lands in the data folder during the install, checked against
  yt-dlp's own checksums, so the copy KnightLoader keeps current is there from
  the first start. The macOS app fetches it when it first starts.
- **Downloads and the link collector shade their rows,** so you can see at a
  glance which files belong to which package, also in the dark themes and on
  a wide screen. The files alternate faintly, like a quiet zebra, and a
  package's header stands a hair above them. "Shade the lists" under
  Settings, Appearance turns it off in this browser
  ([#177](https://github.com/junkerderprovinz/knightloader/issues/177)).
- **You enable and disable accounts in the gear menu on their card.** The
  rows have no switch any more. "Enable or disable accounts" lists the card's
  accounts with a switch each, and "Enable all" and "Disable all" do it at
  once. An account's own menu has it too, and a disabled account says so in
  its row.
- **The Patreon and YouTube rows stay on one line.** Where the sign-in came
  from, or how to sign in, sits in the (i) beside the state. The site's
  window keeps its buttons in the footer, with Close first and, until you are
  signed in, opening the site last as the one step forward.
- **KnightLoader follows GlimStone 4.5.4,** and the Version card names it.
  Whatever the pointer is over lights up in your accent colour, a button, a
  row, a menu or a tile, in the link collector and the downloads too. Accent
  text in the light theme stays easy to read on every grey it stands on.
  Accent text reads equally well in every colour, and the contrast goes up
  when the system asks for more, Windows contrast themes included. Lists and
  menus take PageUp and PageDown, Home and End and jumps by letter, and screen
  readers hear how many rows are picked. A switch that is on draws its knob in
  the accent's ink, so it stays easy to see in the light theme, and a group
  inside a card carries its name as a badge on its top edge. The desktop
  installer follows PommelPorter 1.2.2, so its folder picker lights up in the
  accent colour as well.
- **The JDownloader import brings the default rules along.** The .rev and
  .par2 rules arrive as rules that add those files disabled, and "Create
  Subfolder by Packagename" turns on "Put each package in its own subfolder".
  The rules that still cannot come over each say why
  ([#289](https://github.com/junkerderprovinz/knightloader/issues/289)).
- **The Help card points to Discord instead of email.** Next to GitHub, a
  Discord button opens KnightLoader's server, and the sentence above it names
  GitHub and Discord. The extension's settings and the phone app's About card
  do the same.
- **An account's options sit right on its row.** Point at a row on the
  accounts page, or tab into it, and a button for each option comes in at its
  end, such as Refresh, Disable, Edit credential and Remove, in the same order
  on every card. The menu behind the gear is gone, and on a touch screen the
  buttons are always there.
- **Hoster logos come with KnightLoader.** The hosters in the "add a login"
  picker show their logo at once instead of waiting for KnightLoader to fetch
  it from each site, and some that never got one have it now. Hosts outside
  that list are still looked up on their own site.
- **Offline hosters are left out of the account picker.** A hoster is
  offline when its site no longer answers, or when it shows a parked domain,
  a web host's placeholder or a different site instead. Links to it still go
  to JDownloader as before. KnightLoader asks such a site again once a week and
  shows the hoster as soon as it answers.
- **The sign-in window tells you when you are signed in.** A message in the
  middle of the window asks you to click Done, and Done only works from then
  on. Back sits on the other side of the footer and says what it does.
- **The desktop installer downloads ffmpeg, Java and JDownloader while it
  installs,** each with its own progress, so the app has everything at its
  first start. Without a connection the app fetches them itself when it
  starts, and the last page of the installer says why.
- **The browser extension says when it is not connected yet.** Until you
  enter your instance's connection phrase, the video button's menu, the
  toolbar popup and the settings page say so at the top, with a button that
  takes you to the phrase. A click on the video button leads there too,
  instead of a menu with no qualities in it.

### Removed

- **Pasting a cookies.txt is gone,** on the accounts page and for yt-dlp,
  together with the switch that let yt-dlp use pasted files. Sessions come
  from your browser or the extension. Files pasted before are deleted at the
  next start.

### Security

- **A rare race in Go's HTTP server could crash KnightLoader's web server.**
  KnightLoader is built with Go 1.27.4, which fixes it (GO-2026-6859), in the
  container, the relay and the desktop app.
- **Reading a brotli-compressed answer, such as JDownloader's status, could
  take far more memory than it should.** The brotli library is at 1.2.8
  (GO-2026-6888).

### Fixed

- **Every date shows the full year,** such as an account's expiry date, in
  the web interface and in the phone app. Some languages printed only its
  last two digits.
- **Rapidgator accounts with two-factor sign-in work.** When Rapidgator asks
  for the code, the login's window shows one more field for the six digits
  from your authenticator app, and KnightLoader signs in with it once without
  storing it. The session is kept for as long as Rapidgator accepts it, also
  across a restart, sealed like your passwords. Once it ends, the login's row
  and the overview ask for a new code rather than trying the password again,
  which could get the account locked.
- **ddownload, KatFile, Clicknupload, FileSpace and Uploadrar logins with
  two-factor sign-in work.** Once the site asks for the code, the login's
  window shows a field for the six digits. KnightLoader puts them into the
  site's own code form, in the session the password opened, so the site sends
  no second code, and a wrong code asks for the next one. Where the code form
  also wants a captcha, the login's row offers **Sign in here**, which opens
  the site's page in the sign-in browser, and KnightLoader downloads on the
  session you signed in to there. When that session ends, the row asks for a
  new sign-in instead of trying the password again.
- **A ddownload, KatFile, Clicknupload, FileSpace or Uploadrar account that is
  not activated yet says so.** The login's row points you to the link in the
  site's welcome mail. It told you to check the password before.
- **Linksnappy signs in once and keeps the session.** KnightLoader signed in
  afresh for the host list, for every unlock and for every account check, and
  Linksnappy can mail a confirmation for each sign-in. The session is kept
  sealed like your passwords, also across a restart, and KnightLoader checks
  it the way JDownloader does and signs in again only once Linksnappy has
  ended it.
- **A Linksnappy account that waits for an emailed confirmation says so.**
  Linksnappy confirms a sign-in from a new place through a link it emails, and
  the account's check now tells you to open that link rather than showing
  Linksnappy's bare "Two-Factor Verification Required".
- **Keep2Share, FileBoom, TezFiles and Nitroflare logins get past a captcha
  at sign-in.** When the site wants one before it takes the login,
  KnightLoader hands it to your captcha solver or the captcha prompt, the same
  way as for free downloads, and signs in with the answer. A Keep2Share
  sign-in the site holds off for a while no longer reads as a wrong password.
  KnightLoader waits and tries again. Nitroflare gets the email address in
  lower case, like JDownloader sends it.
  the account's check tells you to open that link and names the page
  Linksnappy gives for it, instead of showing Linksnappy's bare "Two-Factor
  Verification Required".
- **filer.net premium accounts read as JDownloader reads them.** KnightLoader
  looked for fields filer.net's live API may not send, so a premium account
  could read as free or as out of traffic. A refusal that comes without
  filer.net's usual answer counts as a wrong password too, instead of handing
  the login to JDownloader.
- **A Rapidgator login that waits for an emailed link says which one.** An
  account whose email address Rapidgator has not activated yet points you to
  the link in Rapidgator's activation mail (check the spam folder too), and a
  sign-in from a new IP address to the link Rapidgator just sent to confirm
  it. Both told you to check the password before.
- **YouTube gives yt-dlp all its formats again.** yt-dlp needs a JavaScript
  runtime to read YouTube's player, and the desktop app had none, so some
  formats were missing. The desktop app fetches Deno during the install, or at
  the first start of an older install, keeps it current and hands it to
  yt-dlp. The container image brings Deno as well, and the self-test warns
  when yt-dlp finds no JavaScript runtime.
- **A torrent your debrid service passed on says why.** When the service
  turns a torrent down, such as one from a private tracker, one it has not
  cached while only cached ones may go there, or one it made no progress on,
  the built-in torrent client takes it over. Its row now names the service
  and the reason, so a torrent from Radarr or Sonarr no longer just sits
  there leeching with nothing to explain it.
- **Radarr and Sonarr see the debrid service's progress.** While the service
  still fetches a torrent onto its own servers, the qBittorrent connection
  reports how far it has got and how fast, instead of a download stuck at
  nothing.
- **A paid Patreon post says that it needs a sign-in.** It fails at once
  instead of being retried, and the download row offers signing in to
  Patreon.
- **Signing in to Patreon or YouTube from your own browser is for the
  desktop app.** "Open in browser" in a site's sign-in window and "Open" in
  an account's window only show where KnightLoader reads the sign-in from the
  browsers on the computer. A container signs in in the window inside
  KnightLoader. Once you sign in in the tab, the tab says you can close it.
- **The JDownloader import explains a folder the container cannot see.** The
  folder picker says when a path is not mapped into the container and points
  to the Unraid shares path in the template
  ([#174](https://github.com/junkerderprovinz/knightloader/issues/174)).
- **The Linux installer comes with the release.** Every release built it, but
  the upload skipped it, so the Linux buttons offered the zipped program
  instead. They lead to the installer now, which puts KnightLoader in your
  application menu and asks for no password. Make it executable before the
  first start (`chmod +x knightloader-linux-amd64-installer`).
- **A new target keeps the mark on an address it refuses.** The red mark
  vanished as soon as it appeared, so nothing showed what was wrong.
- **Stopping KnightLoader waits for a group leave to finish,** so a stop
  right then no longer leaves the group half left.
- **`<jd:packagename>` in a Packagizer rule uses the name the link collector
  would give the package.** Every pasted link's package and a rule's download
  folder were called "package" instead
  ([#288](https://github.com/junkerderprovinz/knightloader/issues/288)).
- **A YouTube video sent right after installing the desktop app no longer
  fails with "No ffmpeg".** The app fetches ffmpeg when it first starts, and a
  video that needs it now shows "Waiting for ffmpeg" and starts once ffmpeg is
  in place ([#169](https://github.com/junkerderprovinz/knightloader/issues/169)).
- **A pinned or Start menu KnightLoader shows the new icon after an update on
  Windows.** The updater tells Explorer that the program changed, so Windows
  no longer keeps the old program's icon in its cache.
- **The desktop app fetches ffmpeg from its new address.** The project that
  publishes the ffmpeg builds moved to a new address on GitHub, and KnightLoader refused
  GitHub's redirect to it, so a new install had no ffmpeg and said it would
  come at the first start. It fetches from the new address and follows such
  a redirect within GitHub's API.

## [2.8.0] - 2026-11-12

### Added

- **Free 1fichier links download without JDownloader.** KnightLoader reads the
  file page itself, so a 1fichier link shows its name, size and whether it is
  still online in the link collector, and the file comes over one connection,
  as a free download allows. When 1fichier asks for a pause between free
  downloads, the task keeps running, shows how long 1fichier wants it to wait
  and starts the file once the time is up. Pause or remove it to call the wait
  off. A download password set on the link goes into 1fichier's password
  field. A debrid service that carries 1fichier and a 1fichier login in
  JDownloader still go first, since neither has to wait
  ([#155](https://github.com/junkerderprovinz/knightloader/issues/155)).
- **Rapidgator downloads on your premium login without JDownloader.** Save the
  login under Hoster accounts and KnightLoader signs in through Rapidgator's
  API itself, fetches the file over several connections and shows on the
  login's row whether the account is premium, when it runs out and how much
  traffic is left. Every Rapidgator link shows its name, size and whether it
  is online in the link collector, with or without a login. A refused login, a
  free account, spent traffic and a deleted file each fail with their own
  reason.
- **Keep2Share, FileBoom, TezFiles and Nitroflare download on your premium
  login without JDownloader.** Save the login under Hoster accounts and
  KnightLoader signs in through the site's API itself, fetches the file over
  several connections and shows on the login's row whether the account is
  premium, when it runs out and how much traffic is left. Every link of these
  sites shows its name, size and whether it is online in the link collector,
  with or without a login. A refused login, a captcha at sign-in, a free
  account, spent traffic and a deleted file each fail with their own reason.
- **filer.net downloads on your premium login without JDownloader.** Save the
  login under Hoster accounts and KnightLoader asks filer.net's own API for
  the download link, fetches the file over one connection and shows on the
  login's row whether the account is premium, when it runs out and how much
  traffic is left. Every filer.net link shows its name, size and whether it is
  online in the link collector, with or without a login. A refused login, a
  free account, spent traffic, a folder password and a deleted file each fail
  with their own reason.
- **Free Rapidgator, Keep2Share, FileBoom, TezFiles and filer.net links
  download without JDownloader.** Without a premium login KnightLoader goes
  through the hoster's free download itself: it sits out the countdown, asks
  for the captcha through the phone app and your captcha accounts and fetches
  the file over one connection. The countdown and the wait a hoster sets
  between free downloads show on the task. These free clients rank below every
  debrid service and above JDownloader's free mode. Free Nitroflare links stay
  with JDownloader, since Nitroflare's API turns free downloads away and its
  website wants a chain of form posts.
- **ddownload links download without JDownloader.** A `ddownload.com` or
  `ddl.to` link shows its name, size and online state in the link collector.
  With a ddownload login saved on the Accounts page, KnightLoader signs in
  itself, downloads on your premium and shows the plan, the day it runs out
  and the traffic left on the login's row. The login no longer goes to
  JDownloader. ddownload asks for a Turnstile captcha at sign-in and before
  each free download, which the phone app or one of your captcha accounts can
  answer. The session is kept, so a restart needs no new sign-in. Without
  premium the file comes for free, and the wait ddownload sets between free
  downloads shows on the task until it is over. A wrong login, a premium that
  ran out, used-up traffic, a deleted file and a file for premium accounts
  only each stop the download with its own message.
- **KatFile, Clicknupload, FileSpace and Uploadrar links download without
  JDownloader.** They run on the same client as ddownload, one that fits any
  hoster built on XFileSharing. The link collector shows each file's name,
  size and online state. A login for one of them is signed in by KnightLoader
  and downloads on your premium, and without premium the file comes for free
  with the hoster's countdown, captcha and wait between downloads. KatFile's
  sign-in asks for a Turnstile captcha, which the phone app or a captcha
  account can answer.
- **Pixeldrain, Gofile and Mediafire links download without JDownloader.** The
  link collector names and sizes their files as soon as they arrive, and a
  Pixeldrain list or a Gofile or Mediafire folder becomes one row per file,
  subfolders included. A Gofile folder locked with a password opens with the
  link password from the add-links form. When a hoster asks for a pause, the
  task keeps running and shows why and for how long. A Pixeldrain API key or a
  Gofile account token stored as a hoster login stays with KnightLoader, goes
  along with the downloads and ranks where the login's row sits on the
  priority card. Without one, a debrid service that carries the hoster goes
  first.
- **Google Drive, Dropbox, OneDrive, SharePoint, WeTransfer and SwissTransfer
  links download without JDownloader.** The link collector names and sizes a
  shared file as soon as it arrives, and a shared folder or a transfer becomes
  one row per file, subfolders included. A large Google Drive file goes past
  Drive's virus scan warning, a Google document downloads as its Word, Excel
  or PowerPoint file, and a Drive folder opens without a Google API key. A
  Dropbox, WeTransfer or SwissTransfer link locked with a password opens with
  the link password from the add-links form. When Drive has used up a file's
  download quota or Dropbox pauses a link, the task keeps running and shows
  why and for how long. A debrid service that carries the service goes first.
- **Krakenfiles, Workupload and Send.now links download for free without
  JDownloader.** The link collector shows each file's name, size and online
  state. Krakenfiles asks for a Turnstile captcha before each download, which
  the phone app or one of your captcha accounts can answer. Workupload's robot
  check is a small puzzle KnightLoader solves itself, and a file locked with a
  password opens with the link password from the add-links form. When a
  hoster's free limit for the day is used up, the task keeps running and shows
  the wait. A Krakenfiles or Send.now login, a Krakenfiles profile, a
  Workupload archive and a Send.now folder stay with JDownloader, and so do
  Buzzheavier links, whose pages sit behind a Cloudflare check only a browser
  passes.
- **KnightLoader comes as a Flatpak for Linux.** Every release carries
  `knightloader-linux-amd64.flatpak` and `knightloader-linux-arm64.flatpak`.
  Open one in your software center or run `flatpak install` on it, and the
  GNOME runtime comes along from Flathub. On the Apps page a Flatpak button
  next to Windows, macOS and Linux downloads the build for this computer, with
  the other architecture as its second part. The Flatpak waits in the tray and
  keeps the machine awake while downloads run, like the other Linux build, and
  saves downloads anywhere in your home folder and on the drives under
  `/media`, `/run/media` and `/mnt`. It never replaces itself: install the
  newer bundle to update it. A `.dlc` file opened in the Flatpak goes to
  JDownloader.
- **The browser extension puts a download button on videos.** On YouTube,
  Vimeo, Dailymotion, Twitch and Bilibili a small button sits on the player
  and sends the video you are watching to your default instance with one
  click, and yt-dlp downloads it there and starts it, whatever "Start added
  links immediately" says. It follows YouTube from one video to the next,
  stays in fullscreen and shows on embedded YouTube players too. The arrow
  next to it picks something else for one video or sends the whole playlist.
  The button is on by default, and its switch is in the extension's settings.
  Switching it off takes it off every open tab at once. For a video that is
  already in your list the button says "Already there", and the instance's
  answer tells the two apart. A video that has finished downloading counts as
  there too, unless duplicates are set to be included. When a send fails,
  pointing at "Could not send" tells you whether the relay could not be
  reached or your instance did not answer in time. The button needs access to
  these sites only, which Click'n'Load's access to all websites already
  includes. For this, `POST /api/links` takes a `format` of `video`, `audio`
  or a resolution, or a choice of rows and qualities, which stands in for the
  host's preset for that link
  ([#169](https://github.com/junkerderprovinz/knightloader/issues/169)).
- **The extension's video button has a card of its own in the settings.** For
  each site you pick whether the button shows there and what a click
  downloads: the video, the audio, the subtitles, the thumbnail or the
  description, with the video and audio quality and format and the subtitle
  languages and format you prefer, from what the site has offered so far. The
  arrow next to the button opens a card for each of these with every quality
  and format this one video offers, each with its size and under its proper
  name, such as H.264, VP9, AAC or Opus, along with its audio languages and
  its subtitles as SRT, WebVTT or TTML. Audio can also come as MP3 or FLAC,
  and a format KnightLoader converts to says so. A quality at 60 fps or in HDR
  carries a small badge saying so. A pick that differs from what is already in
  your list downloads as a row of its own, named after its codec where another
  row has the same height. After a send, a ring around the mark follows the
  download and "Done" opens your downloads. With more than one instance
  online, the toolbar popup asks where the video goes. Alt+Shift+K sends the
  video you are watching, and the card lets you change the shortcut. You can
  drag the button anywhere on the player, and each site keeps its place, or
  let it show only on hover. It carries the KnightLoader mark, follows the
  extension's light or dark theme, turns gold under the pointer and lets a few
  stars fly when a video went through.
- **The thumbnail can come as JPG, PNG or WebP,** whatever format the site
  serves it in.
- **A video filmed in HDR offers its HDR tracks apart from the plain ones,**
  and a plain quality downloads the SDR track, where yt-dlp took the HDR one
  of the same height.
- **A video can be converted to H.265 in MKV.** It downloads at the quality
  you pick and is encoded again once it is there, and the row shows how far
  the conversion has got.
- **You can put links in a category by hand.** Right-click a package or a
  selection in the collector or in Downloads and pick one under Category, or
  None to take them out. When you add links, Options has a Category field too,
  so a batch lands in its category from the start. A Packagizer rule that
  names a category still wins. Thanks to @Kayn2106 for asking how
  ([#158](https://github.com/junkerderprovinz/knightloader/issues/158)).
- **Each category can unpack into its own folder.** A category has an
  Extraction folder next to its download folder, so all downloads can land in
  one temporary folder while series unpack in one place and films in another.
  It may be a template like the download folder. Left empty, the category
  unpacks where "Unpack to" on the Archives page says
  ([#158](https://github.com/junkerderprovinz/knightloader/issues/158)).
- **A Deepbrid premium account fetches torrents and `.nzb` files**, like
  TorBox and Premiumize.me
  ([#157](https://github.com/junkerderprovinz/knightloader/issues/157)).
- **Well-known Usenet providers come as tiles.** Under Accounts, "Add a
  server" offers ten of them, Eweka and Newshosting among them. Pick yours and
  its server and encrypted port are filled in, along with the connection count
  where the provider states one, so only your login is left. "Other server"
  opens the empty form for any other provider.

### Changed

- **KnightLoader has a redrawn logo,** in the web interface, the browser
  extension, the desktop app and the Android app.
- **KnightLoader follows GlimStone 4.3.7 everywhere,** and the Version card
  names it. Every selector keeps to one row: where its labels do not fit, it
  shows its glyphs alone, or turns into a dropdown if it has no glyphs. Under
  OLED the cards keep the dark theme's shadow, which still lifts a bubble or a
  menu off a card. A switch that refuses dims its track to half, and on a
  touch screen its reason stands under the row.
- **The second part of the Windows, Linux and Flatpak buttons on the Apps
  page says only what differs,** such as ARM64 beside Windows x64, and a
  screen reader still reads out the whole name.
- **The sign-in page is GlimStone's sign-in card,** the same in every app of
  the family. The logo stands large above the name in one card, and Sign in,
  the passkey and Forgot password? are full width. The code from the
  authenticator app and the reset form take their turn in the same card. A
  refused try selects what was typed, so the next try starts by typing, and
  only its button shakes: the card keeps its place and grows downward when the
  error line appears. The language picker over the card is gone: the page
  speaks the language last chosen in this browser, or the browser's own.
- **The password fields on the sign-in page show their name inside.** It
  stands there in grey until you start typing, and a password manager that
  fills the field in takes it away too.
- **While you hold an item to move it, every other item of the list trembles
  clearly,** so it is plain at once that they can be moved: the settings rail,
  the tabs, the overview's cards, the priority card, the download rows and the
  column heads, and the phone app's lists. Neighbours tremble out of step, and
  the download rows sway gently, since a full-width row would swing far at its
  ends.
- **Every list you reorder by hand places the moved item the same way.** An
  item passes a neighbour once its leading edge is past the neighbour's
  middle, so a wide card in the overview, a long entry in the settings rail
  and a wide column such as Name reach both ends of their list. In the phone
  app a package with its files open can be moved to either end of the list as
  well.
- **The Backend column shows who handles a download by its mark.** A debrid
  service shows its logo before its name, with the account where it is not the
  default one. JDownloader, yt-dlp, the built-in torrent client, Usenet,
  direct downloads and KnightLoader's own hoster clients each get a glyph.
  Right-click the list header to switch the column on (thanks to @Kayn2106,
  [#157](https://github.com/junkerderprovinz/knightloader/issues/157)).
- **The speed column shows how fast a debrid service fetches a torrent.**
  While the service is still downloading the torrent to its own servers, the
  column shows its speed in muted ink and names the service when you hover it.
  The time left stays blank until the files come here (thanks to @Kayn2106,
  [#157](https://github.com/junkerderprovinz/knightloader/issues/157)).
- **A login KnightLoader cannot use goes back to JDownloader.** When
  KnightLoader's own client for Rapidgator, Keep2Share, FileBoom, TezFiles,
  Nitroflare, filer.net or one of the XFileSharing hosters cannot use your
  login, because the hoster answers in a way the client does not understand or
  keeps failing without saying why, JDownloader gets the login and signs in
  with it as before. The login's row says that JDownloader has taken over, and
  a download that was on its way moves on to the next backend instead of
  failing. A wrong password stays with KnightLoader and shows on the row. Save
  the login again, or switch it off and on, to have KnightLoader try once
  more.
- **The download priority order lists a hoster only once you connect it.**
  KnightLoader's own hoster clients have no row of their own: a login stored
  for a hoster brings its row, and without one the client keeps its fixed
  place. JDownloader, yt-dlp, the direct download, the torrent client and MEGA
  keep their rows. Moving a row leaves the clients the card does not show
  where they were in the order.
- **A hoster that asks for a browser check hands the download on.** When
  FileSpace or another hoster answers KnightLoader's own client with
  Cloudflare's browser check, the download moves on to JDownloader or a debrid
  service that carries the hoster, and its row says why. If nothing else can
  take the link, the download fails with that reason.
- **Captchas can no longer be switched off.** Captchas from JDownloader and
  from links KnightLoader downloads without it always show in the web
  interface and in the phone app.
- **The test captcha comes as a widget too.** Next to the picture, the test
  captcha under Captcha priority order can be a Cloudflare Turnstile, hCaptcha
  or reCAPTCHA check, on the test key each service publishes, which always
  passes. You see that the check opens in the window or the phone app and that
  its answer comes through. A Turnstile test shows in the phone app only.
- **Open folder sits at the top of a download's right-click menu.** It follows
  Play, Open and Open with the default app, or leads the menu on its own when
  there is no single file to open, in the download list and the link collector
  alike.
- **The Own servers card on the Accounts page is called Seedboxes.** It says
  what a seedbox is and that KnightLoader brings its finished files home. Any
  other FTP, SFTP or WebDAV server still works there the same way.
- **Stop at the first matching rule is a switch like every other,** with its
  name at the start of the row and the switch at the end, on the Rule set card
  under Rules & categories.

### Fixed

- **"Remove and delete files" takes the unpacked files along.** The archive
  went, but the folder it had been unpacked into stayed. Now what unpacking
  the download wrote goes too, also after a restart and where "Move the
  unpacked files to" took it, and the confirmation counts it in. The folder
  you unpack into, files that were there before and anything that arrived in
  the unpacked folder later stay. "Remove" still keeps every file. Thanks to
  @Kayn2106 for the report
  ([#157](https://github.com/junkerderprovinz/knightloader/issues/157)).
- **A download JDownloader holds back for a hoster's cool-down waits instead
  of failing.** A free 1fichier link can make JDownloader wait several hours
  between files. KnightLoader took that for a stall after 45 minutes and
  marked the task as failed, while JDownloader finished the file later without
  anyone watching. The task shows JDownloader's wait and keeps following it,
  and a task KnightLoader does give up on is switched off in JDownloader, so
  the two never disagree
  ([#155](https://github.com/junkerderprovinz/knightloader/issues/155)).
- **Stop works while downloads run.** The page only heard how many downloads
  were in flight when someone pressed Play or Pause, so Stop stayed greyed out
  for downloads that started on their own
  ([#159](https://github.com/junkerderprovinz/knightloader/issues/159)).
- **The browser extension keeps its pairing in a Firefox that never remembers
  history or does not let it write to its database.** Firefox refuses the
  extension its database in the first case and lets it read but not write in
  the second, so the toolbar popup stayed empty or stopped before it showed
  your group. The extension keeps the pairing in its own storage in both
  cases. Thanks to @sabascos for the photos
  ([#169](https://github.com/junkerderprovinz/knightloader/issues/169)).
- **The Firefox extension loads without a warning.** Its manifest no longer
  asks for the offscreen permission, which only Chromium has and which Firefox
  listed as a long warning on its debugging page.
- **A page's own short sounds stay off "Media on this page".** On YouTube the
  extension listed the voice-search sounds instead of anything worth sending.
  Audio of a few seconds is left out, and the size shown for a file the
  browser fetched in parts is the whole file's.
- **Rules can be edited and removed in the Graphic view.** Point at a rule or
  reach it with the keyboard, and the pencil and the bin from the list appear
  beside its name. On a touch screen they stay in view.
- **The About text in the phone app no longer says the QR scanner sends
  diagnostics to Google.** The scanner reads the camera with ZXing and sends
  nothing anywhere, so the sentence was out of date in all 42 languages.
- **A video's quality pickers offer only what the video has.** Before yt-dlp
  had answered, or when it could not, the collector listed every resolution
  from 4320p down, and after an answer every step below the tallest track. The
  pickers say they are checking until yt-dlp answers, then list the
  resolutions and audio tracks the video has, and offer the best quality alone
  with yt-dlp's reason when it cannot be asked.
- **A YouTube video set to 1080p shows the size of what yt-dlp downloads.**
  Where YouTube offers a Premium track, 1080p and "Best" both fetch it, but
  1080p showed the smaller size of another track. Now the two match, in the
  list and in the video button's menu.
- **A video wider than 16:9 names its qualities the way YouTube does,** so a
  2:1 video offers its 1920x960 track as 1080p rather than 960p, and "Up to
  1080p" on a 21:9 video no longer takes the 2560x1080 track that YouTube
  calls 1440p.
- **A video file carries the quality the menu showed,** so the 1080p track of
  a 2:1 video and a portrait 1080x1920 video both save as "(1080p)" instead of
  "(960p)" and "(1920p)", and their subtitles and thumbnail take the same
  name.
- **Subtitles picked as SRT or VTT come in that format from every site,**
  converted where the site serves another, and a TTML pick on a site without
  TTML keeps the site's own format and says so on the row.
- **A plain file behind a link without an extension downloads under its own
  name.** Such a link went to yt-dlp, which saved a text file from GitHub as
  "LICENSE (best).unknown_video" and added four empty variant rows. Once
  yt-dlp says the link is just a file, KnightLoader fetches it directly as one
  row.
- **A yt-dlp that starts slowly is still found.** The one-file build of yt-dlp
  unpacks itself on its first start, which on a slow disk takes longer than
  the ten seconds KnightLoader waited, so video sites went without yt-dlp.
  KnightLoader keeps checking in the background and takes yt-dlp as soon as it
  answers, and it does not start a yt-dlp that answered once again just to
  check it.
- **Open folder in the Windows desktop app shows the download's own folder.**
  When the file's path held a space or a comma, as a package folder like `My
  Package` does, Explorer opened Documents instead. The folder opens with the
  file selected, and a folder or file with an `&` in its name opens too.
- **A second desktop copy on Linux with its own `KL_DATA` folder starts.** Its
  single-instance name could begin with a digit, which D-Bus refuses, and the
  copy stopped before it opened a window. The name starts with a letter.
- **Uninstalling the desktop app on Windows leaves nothing behind,** and the
  installer window shows KnightLoader's icon on Linux. The installer follows
  PommelPorter 1.1.5.

## [2.7.0] - 2026-11-07

### Added

- **An OLED switch under the theme puts the dark theme on true black** for
  OLED and AMOLED screens, in the web interface, the desktop app, the phone
  app and the browser extension. It counts whenever dark shows, also when the
  theme follows the device, and each browser or phone keeps its own choice.
  With Light chosen the switch keeps its state and shakes when pressed. The
  desktop window's frame turns black with the page.
- **A wand swatch at the start of the accent row takes the system's colour**:
  Material You on Android 12 and newer, the accent colour of Windows, macOS or
  Linux in the desktop app, and the system colour in Firefox and Safari.
  Choosing it changes only that device, so the instance's accent stays as
  every other client sees it, and a circle picked afterwards goes back to the
  instance. Where the system has no colour, the swatch isn't there.
- **The browser extension has a Version card** before Help and About, as the
  Info tile of the web interface does. Each version links to its release.
- **MEGA file and folder links download without JDownloader.** KnightLoader
  decrypts them as they arrive and checks each file against the checksum in
  its key. A folder link stages one row per file with its name and size, and
  each subfolder becomes a package of its own, with or without a debrid
  service. When MEGA's free transfer quota runs out, the download waits as
  long as MEGA says and then carries on where it stopped. A debrid service or
  JDownloader still takes MEGA links when you move it above MEGA on the
  priority card, and a MEGA login in JDownloader goes first anyway
  ([#147](https://github.com/junkerderprovinz/knightloader/issues/147)).

### Changed

- **KnightLoader follows GlimStone 4.2.1 everywhere,** in the web interface,
  the desktop app, the phone app and the browser extension, and the Version
  card names it.
- **Text on an accent fill is near-black on Blue, Red, Purple, Orange and
  Pink,** where white read at only 2.3 to 3.0:1. Every ink the colour engine
  works out reaches 4.5:1, so a colour mixed by hand or taken from the system
  reads as well as the presets.
- **The lists tell more kinds of file apart by their symbol:** PDFs, office
  documents, spreadsheets, presentations, e-books, playlists, disk images,
  programs, fonts, 3D models, checksums, torrents, RAW photos and design files.
- **Notifications all have the same width,** and a button such as Undo stands
  under the message. A path breaks after a slash instead of in the middle of a
  name. On a phone the notifications span the window and the newest two show.
- **A text field shows that you are typing in it by a lighter fill** rather
  than a ring, in the web interface, the phone app and the extension. Menus
  and other fields without a caret keep the ring.
- **A switch that is off is darker in the light theme,** so it stands out
  from the card it sits on.
- **The colour picker works with the arrow keys,** Shift for bigger steps, and
  with a pen as well as a mouse or a finger. The handle shows the colour under
  it.
- **The buttons at the foot of a window wrap on a narrow screen** instead of
  squeezing their words. A button that does not fit moves to a second row.
- **The phone app and the extension use GlimStone's five text sizes and its
  button symbols,** and their warnings are orange. Under rainbow each
  selector takes its own colour while text keeps the one accent.
- **Chrome's button is green.** On the Apps page, in the phone app and in the
  README, Chrome takes the green of its own logo, so it no longer looks like
  Edge's blue button right beside it.
- **The KnightLoader logo is touched up.** The shield is a little wider, and
  the sword's crossguard and grip are redrawn. It shows in the web interface,
  the desktop app and its tray, the Android app, the browser extension, the
  desktop installer and the store listings.
- **Update now on the JDownloader row wears the two arrows of the update
  check.**
- **The desktop installer's grey buttons take on a touch of the app's colour**
  when you point at them, through PommelPorter 1.1.1.

### Security

- **A download server can no longer put a file outside the download folder.**
  When the file name it sent in the Content-Disposition header, or at the end
  of the link, had a path in it, KnightLoader kept the path. A server could use
  that to overwrite or delete a file elsewhere on the disk, create folders
  there, or find out whether a file exists. Only the last part of such a name
  counts now, and names from resolvers, link containers and torrents are cut
  down the same way. Names saved by an earlier version are cut down when
  KnightLoader starts.

### Fixed

- **A hoster shows under its own name.** A link to one of a hoster's other
  domains, such as rg.to for Rapidgator, showed that domain in the Host
  column. It reads rapidgator.net there, as in JDownloader, and links already
  in the list take the main domain at the next start.
- **A folder link JDownloader opens becomes its files.** The link check
  waited for exactly as many links as went in and ran out of time on a folder.
- **A file from a folder that JDownloader downloads shows as done.** It landed
  in a JDownloader package named after the folder, so the row stayed queued.
- **A settings address that names no page shows the empty page.** An address
  such as `#/settings/constructor` broke the settings page instead of saying
  that there is nothing there.

## [2.6.0] - 2026-11-01

### Added

- **Hoster links show their name, size and state as soon as they arrive.** A
  rapidgator link or any other hoster link that a debrid service downloads
  used to sit in the link collector as its bare address, with no size, until
  it started. KnightLoader now asks the hoster plugins of its headless
  JDownloader about each new batch at once, the way JDownloader's own link
  collector does, and fills in the file name, the size and whether the file is
  online. It costs no traffic and needs no account. Recheck asks them too.
- **The desktop app keeps its Java up to date.** Once a week it asks Adoptium
  for a newer Temurin 21 for the JDownloader it runs. With Update
  automatically on the JDownloader row it fetches the new runtime, checks it
  against Adoptium's SHA-256 and moves JDownloader onto it while none of its
  downloads runs. The old runtime stays until JDownloader has started on the
  new one and comes back if it does not. With only Check automatically on,
  the row shows that a newer Java waits.

### Changed

- **Columns move live while you drag them.** Grab a column head on Downloads
  or in the link collector and the whole column, head and cells, follows the
  pointer while the others slide aside as it passes them. Let go and it
  settles into its gap; Escape puts everything back. Alt with an arrow key
  slides the columns the same way. The new order is saved once, when you drop
  the column, and with reduced motion or motion off the columns swap without
  the slide. On a touch screen, hold a head briefly and then move.
- **KnightLoader follows GlimStone 3.8.5,** which the Components card names.
  Buttons take the accent under the pointer the way the design language
  describes it, and the symbols for each kind of file come from its list.
  Under rainbow the buttons of a page count through the palette in the order
  they stand, so two buttons side by side on a card no longer light up alike.
  A button with its own colour keeps it.
- **The Components card shows what KnightLoader updates or follows:**
  KnightLoader, yt-dlp, JDownloader and GlimStone. ffmpeg, UnRAR, Java and
  the built-in libraries ship inside KnightLoader and speak up where they are
  missed instead, and the Java download still shows on the JDownloader row.
- **yt-dlp has no Back to the system copy button any more.** A fetched copy
  that is gone or does not start makes KnightLoader use the other yt-dlp by
  itself, and the row says so.
- **The pinned parts are checked every week.** The repository looks for a
  newer Temurin 21 and UnRAR and opens a pull request with the new versions
  and their checksums, and it notes a new GlimStone release.

### Fixed

- **Click'n'Load from filecrypt reaches KnightLoader through the browser
  extension.** filecrypt hands its links over from a small helper window of
  its own, and two things stopped them there. Inside a container session the
  helper carries a strict Content-Security-Policy that blocks its own check
  for JDownloader, so it never sent anything; the page can no longer clear
  the extension's JDownloader flag. And the window has no toolbar, so the
  extension could not show its popup there; the popup now opens in the
  browser window that shows the site, in Firefox and in Chrome alike.
- **Click'n'Load names the program that holds its port.** With JDownloader
  running, switching Click'n'Load on showed the raw Windows error. KnightLoader
  now asks the system which program listens on the port and names it, with a
  short hint on what to close, and says the port is taken where the system
  does not tell. A KnightLoader that answers for itself can still be taken
  over.
- **A pasted video page downloads its video.** With "Follow pages and collect
  the files they link to" on, a pasted page that plays a video and links a few
  screenshots was crawled for the screenshots, and the video never reached
  yt-dlp. yt-dlp now looks at the page first. If it finds a video or a
  playlist there, the page goes to yt-dlp and is not crawled; if it finds
  nothing, the page is crawled for its files as before.
- **A missing ffmpeg or UnRAR says so where it matters.** A yt-dlp download
  that needs ffmpeg to merge, convert or embed and finds none now fails as
  "No ffmpeg", with what to do on the desktop app, in the container and on a
  self-built install, instead of yt-dlp's raw line, and it is not retried
  until ffmpeg is there. A RAR set that fails while no UnRAR could be started
  now says it was unpacked without UnRAR and suggests installing it or setting
  `KL_UNRAR` before trying again. yt-dlp's own words stay in the details.
- **A release that par2 rebuilt is passed only once all its rows are done.**
  A file that failed to download and was rebuilt by the repair could still
  read as failed for a moment after its release passed the check, which an
  arr app reading the history right then would count as a failed download.

### Security

- **The Android app's build tooling takes glob 14.0.2 and minimatch 11.0.1.**
  They close two advisories: a cancelled glob search could keep walking the
  file system, and some minimatch patterns could tie it up for a long time.
  Expo still reads the app's config and bundles it as before.

## [2.5.0] - 2026-11-01

### Changed

- **The Android app is on F-Droid.** The README, the installing page and
  Settings, Apps link to its listing beside the APK, with F-Droid's own logo,
  and F-Droid keeps it up to date.

- **RAR sets are unpacked with RARLAB's UnRAR,** the decoder WinRAR itself
  uses. The container image and the desktop app for Windows, for Linux on
  x86-64 and for macOS on Apple silicon bring it, and Settings, Info shows its
  version with a link to rarlab.com. Where it is missing or does not start,
  the built-in reader unpacks the set as before. Names keep their umlauts, a
  password is tried the same way, and a damaged or missing part is reported
  as it was.
- **Reject links already downloaded is off by default.** A link the download
  history knows is added like any other unless you switch the check on under
  Settings, Link collector. Installs that had it on start with it off as well,
  since a setting saved at its default cannot tell that from a choice.
- **Every button lights up under the pointer.** A filled button's ground takes
  a little of the accent and its symbol the accent itself; a bare one turns
  its symbol and words to the accent. Under the rainbow a badge takes its own
  colour. Keyboard focus shows the same, with its ring.
- **Downloads are listed by name.** Links inside a package and the packages
  themselves read in name order, part2 before part10, and a row stays where
  it is when it starts, finishes or unpacks. A column header still sorts by
  that column, its third click goes back to the name order, and Queue order
  in the sort menu shows the order the downloads run in.
- **Restart is called Reset,** as in JDownloader, in the right-click menu, on
  the row's button, in the toolbar and wherever a hint names it; the row's
  button says in its bubble that it resets the download and loads it again.
  Retry failed is Reset failed.
- **The container leaves Click'n'Load to the browser extension and the desktop
  app.** Its own port was inside the container, where no browser reaches it,
  so the switch under Settings, Link collector is greyed out there and its (i)
  says where Click'n'Load works. A container with host networking can still
  open it with `KL_CNL`.
- **A second KnightLoader on the same computer can take Click'n'Load over.**
  One computer has one Click'n'Load port. When another KnightLoader holds
  it, the switch under Settings, Link collector names it and offers Take over,
  which asks it through the group to let go and listens here. A KnightLoader
  outside the group cannot be asked, and a program that is not KnightLoader,
  usually a running JDownloader, is named as such.
- **The desktop app runs JDownloader on a Java of its own.** At the first
  start it fetches Eclipse Temurin 21 into its data folder, checks it against
  the checksum it carries and starts JDownloader on it, so an installed copy
  started from the Start menu no longer goes without one. The Components card
  shows the download while JDownloader is set up, and the reason with Try
  again when that fails, and lists the Java it runs on.
- **The right-click menu reads more like JDownloader's.** In the desktop app,
  Open folder opens the folder a link or a package downloads into, with the
  file selected once there is one, on Downloads and in the link collector.
  Copy links, Open in browser and Set connections are new. Open with default
  app no longer stands greyed out in a browser, where it cannot work.
- **One Components card lists everything KnightLoader is made of.** It sits
  on the Info page and names KnightLoader, GlimStone, yt-dlp, JDownloader,
  ffmpeg, UnRAR, Java and the built-in libraries, each with its version, where
  it comes from and a link to its page. KnightLoader, yt-dlp and JDownloader
  are checked and updated there. General keeps Quit & restart on a card of
  its own, and Resolvers has a line that leads to yt-dlp.
- **Downloads and the link collector have no button row above the list.** A
  click on a column head sorts and a second click turns the order round. The
  ▾ in the Status head, and in the collector's Name and Hoster heads, filters
  that column and marks the head while it narrows the list. Typing in the list
  or Ctrl+F opens a search over the rows, and Escape closes it. Pause all,
  Resume all, Select all, Reset failed with an entry per cause, Check all,
  Clean up and the sort are in the right-click on the list and in the command
  palette. A line under the heads says what they do; on a phone a long press
  on a head offers the sort, the filter and the search.
- **A media file carries its quality in its name, as in JDownloader.** A video
  row writes "Title (1080p).mkv" and an audio row "Title (128kbit).m4a", with
  "best" where the site does not say, so two picks of one video land beside
  each other. The thumbnail, subtitles and description take the video's name,
  "Title (1080p).jpg" and "Title (1080p).de.srt", so Plex, Jellyfin and Kodi
  pair them with it. Two picks of one video each get their own thumbnail and
  description, even when both are fetched before either video is done, and a
  video that fails or is removed leaves them the plain "Title.jpg". A video
  confirmed later from the collector still gives them its name. A typed
  output template, music mode and separate streams keep their own names. The
  download list has no Variant column any more; the
  row's details name the pick, and the collector keeps its pickers.
- **Downloads has a Totals card.** It sits to the right of the speed graph,
  which wears a Speed badge, takes only the width its figures need while the
  graph takes the rest, and wraps under it in a narrow window. It says
  how much of the list is loaded, how many links it holds and how long the
  running downloads still need, and on a second line how many are done, open
  and failed and the average speed over the graph's window. There, and in the
  collector's Totals card, stand how many rows the search and the filters
  show, with one click to show all again, the selection and the saved views.
- **The percentage sits inside the progress bar,** centred, and turns the
  colour of the fill where the fill passes under it. The column starts wider
  so the bar has room; a width you dragged yourself stays as it is.
- **The link collector's card has one way less to paste.** Paste from
  clipboard is gone, since Ctrl+V and the box do the same; Watch clipboard
  wears its glyph instead.
- **Options and Quick settings open under their button,** at one width that
  fits the seven priority steps on one line.
- **The Components card lists each part on one line:** its name, a short
  status where there is one, a small button where there is something to do,
  such as an update to install, and at the right edge its version, which
  leads to its release or project page. The versions line up in one column,
  and one Check all button at the foot of the card checks every part at once.
  KnightLoader, yt-dlp and JDownloader each have Check automatically and
  Update automatically right under their name, on from the start; a choice
  already saved stays as it is. A container checks for a newer KnightLoader
  when the card opens and leaves updating it to its container manager.
  JDownloader is asked shortly after KnightLoader starts and then once a day,
  its row shows an update it found, and with Update automatically on it
  installs that update while none of its downloads runs. A status keeps its
  (i) only when something went wrong and needs you, and one that is under way
  says how far it has come, such as "Being set up · 45%" while the desktop
  app fetches the Java runtime for JDownloader.
- **The speed graph calls its second curve Upload,** in the legend and in
  Settings, Appearance, since it shows what your torrents send.
- **The size column moved.** In the link collector it is the last column, and
  on Downloads it stands just left of the progress bar. A layout stored before
  takes the new order once; widths and hidden columns stay. A focused column
  head moves one place with Alt and an arrow key, as dragging it does, and
  Reset columns in the header's right-click menu brings the default order back.
- **The link collector ends above Start all.** A short list stops above the
  button, and only a list long enough to scroll runs under it, with room for
  its last row to scroll clear.

### Fixed

- **Install now works in the desktop app.** The card found a newer release
  but had nothing to press, since the installed copy waited for its daily
  run. Install now downloads the release's installer, checks it against the
  release's checksums and starts it, or puts a portable copy in place for the
  next start, with the progress and any error on the card.
- **Every button with words looks like a button.** Done on the overview's
  Needs you card, Undo, Copy, Reset and a few more were words beside an icon
  with nothing around them. They have a fill like every other button, and a
  check in the build keeps it that way.

- **A download you removed can be added again.** Removing it from Downloads
  used to leave its link in the history check, so adding it again landed it
  among the rejected links with the download it repeated. The history keeps
  the entry, and an undo of the removal makes the link a duplicate again.
  Downloads that retention or an arr app took out of the list still count.
- **The link notices list every link they count.** "12 links rejected" showed
  one row until you pressed Show; every link is listed now, scrolling when
  there are many. The reason takes the room the window has instead of being
  cut short, and the columns of every row line up.
- **Removing or restarting a download on Windows lets go of its file.** A
  download removed or started over while it was being reconnected could come
  back to life unseen, keep its connection and hold the file, so Windows
  refused to delete it. The removal now waits for the reconnect to finish.
- **Settings and sign-outs are saved on Windows while a virus scanner looks.**
  A scanner that opened a freshly written state file for a moment made
  saving it fail with "access denied". KnightLoader now tries again for a
  few seconds, as the updater already did.

### Security

- **The desktop app unpacks its Java runtime only into its own folder.** An
  entry or a link in the download that would land anywhere else stops the
  unpacking, and the runtime's links are written as plain copies, so no link
  can lead a later file out of the folder.
- **Dependency updates close seven open advisories.** The web UI test tooling
  takes undici 8.12.3, and the Android app takes zod 4.6.6 and node-forge 1.4.2.

## [2.4.0] - 2026-10-30

### Added

- **Solvecha as a seventh captcha account.** It reads pictures only, so
  reCAPTCHA, hCaptcha, Turnstile and click captchas go on to the next account
  in the order. It is tried only once its key is saved on the Accounts page.
- **The desktop app pops up a note when the clipboard watch catches links.**
  It pops up at the edge of the screen, even with the window in the tray,
  says how many links went into the collector and from which site, and the
  knight celebrates with a flourish of the sword. A click on it opens the
  collector, and copies made while it is up add to the same note. Under Watch
  the clipboard in Settings, Link collector you can switch it off, pick how
  long it stays (3 to 15 seconds, or until clicked) and put it in any corner
  or the middle of the top or bottom edge.
- **The desktop app brings its own yt-dlp.** A YouTube link, or one to any
  other video site, opens into its variant rows right after installing instead
  of landing in JDownloader as one plain row. A copy with no yt-dlp beside it,
  like the one in the Windows or Linux zip, fetches one into its data folder
  when it starts.
- **The desktop app gets its own ffmpeg.** On Windows and Linux it fetches
  ffmpeg and ffprobe at the first start when none are installed, so videos
  arrive with picture and sound joined. The Resolvers page names the LGPL
  build it uses and links to its source.
- **Every link shows what kind of file it is** with a symbol before its name:
  video, audio, image, subtitles, text, archive or any other file. A YouTube
  package's video, sound track, thumbnail, subtitles and description each have
  their own.
- **Notices and questions can be switched off with a box.** "Don't show
  again" under a notice and "Do not ask again" in a window are checkboxes.
  Settings, General, Silenced questions and notices lists what you switched
  off and brings it back.

### Changed

- **The desktop app draws its own title bar on Windows and Linux.** It follows
  your theme and corner shape and has its own buttons to minimise, maximise
  and close. Drag it to move the window and double-click it to maximise.
  Closing still hides the window in the notification area or quits, whichever
  you chose in Settings. On macOS the window keeps its usual title bar.
- **Every button shows a symbol before its name.** 130 buttons had only words,
  among them Save, Cancel, Test and Undo. They now show the symbol the other
  GlimStone apps use for the same thing.
- **The Labels setting reaches every button.** Set to Symbol or Reactive,
  buttons with words show their symbol alone and name themselves in the
  bubble, and set to Text they show their words alone. Before, a button with
  both kept them whatever the setting said.
- **Every choice under Labels and Row height shows a symbol before its name,**
  as Theme, Corners and Animation already do. The four label modes and the
  three row heights each have their own.
- **A few symbols change so that each one means one thing.** Try again,
  Restart and Refresh get an arrow of their own, and the old arrow stays for
  putting something back to its default. Import and Export show a file, Done
  and Approve a thumbs up, Refuse a thumbs down, and the drag handle two
  columns of dots. Move to a package shows an arrow instead of a folder.
  Sleep and Quiet mode show a Zzz in place of the moon, which stays with the
  dark look, and Leave group a broken link. Check for updates shows a cloud,
  which gains a tick when the app is up to date. The New button on the
  Version card shows the What's new gift, with the green dot in front of it
  while something is unseen.
- **New glyphs for Downloads and the link collector.** Downloads wears a plain
  arrow pointing down, the link collector a magnifying glass, in the sidebar,
  the phone bar, the command palette and the settings pages.
- **The Help page names GlimStone 3.8.0** as the design the app follows.
- **Version numbers show without a leading "v",** on the Version card and on
  the browser tools card alike. The links still lead to the release.
- **On a narrow phone the bottom bar shows its symbols alone,** a size larger,
  and each still carries its page's name for screen readers and in its tip.
  Below 720 pixels a fifth of the bar has no room for a page name in many
  languages.
- **While you customise the overview, its cards wiggle gently** to show that
  they can be moved. The one under the pointer holds still, and nothing moves
  with animations off.
- **Tab stays inside an open window,** and closing the window puts the focus
  back on the button that opened it.
- **A row's buttons stand at its right edge.** In the link collector and on
  Downloads, Start, Check again and the others sit in a column of their own at
  the end of every row with Remove always last, so each row's trash is in one
  line, and they no longer lie over the end of the name.
- **A row's buttons light up instead of filling in.** Under the pointer or
  keyboard focus a row button gets no grey square any more; its symbol takes
  the accent, or its rainbow colour, and grows a little.
- **The variant presets of a YouTube package are a quiet gear** beside the
  package's trash, like the other buttons on a row.
- **The two link notices look and work alike.** "Links not added" and
  "Rejected links" count in proper words ("1 link", "12 links"), keep their
  buttons in one row at the foot, close with a real button, and list each link
  with its reason in your language, a shortened name, where it came from and
  when, with Restore at the end of its row. Empty the list shows the symbol
  for emptying and Restore all the one for restoring.
- **Rename shows the whole name.** The windows for renaming a link or a
  package are wide, the name stands under its label at full width, and a name
  longer than one line wraps instead of scrolling out of view.
- **Packages arrive on Downloads folded.** Whatever way they leave the link
  collector, a package shows as one row until you open it, and one you opened
  stays open.
- **The link collector's availability column is called Status,** as the same
  column is on Downloads. It shows what the link check found.
- **The Enabled column is gone from the link collector.** It was hardly used.
  Enable and Disable are still in the right-click menu of a link or package,
  and a disabled link keeps its mark in the name.
- **Removing downloads asks about the files with a switch.** It starts off, so
  the rows go and the files stay unless you turn it on. Shift+Del and Remove
  and delete the files open the dialog with it on.
- **Deleting downloaded files no longer needs a login password.** Only
  downloading a backup still waits for one.
- **The cards on the Instances page are all the same size.** Every card is as
  wide and as tall as the others, the logo stands in the same place on each,
  and a name is always shown in full: the kind has a line of its own, and the
  badges go under a name that needs the room.
- **Every device in the picture of the group wears the KnightLoader logo.** A
  small badge on it says whether it is an instance, the desktop app, the
  Android app or a browser extension. Names in the picture are shown in full,
  on two lines where they need the room.
- **The installer's progress and uninstall pages sit in the middle of the
  window,** with room under the app tile, like its other pages.

### Fixed

- **Long multi-part archives unpack again.** When a name such as
  `name.part01.rar` was longer than about 100 characters, shortening it cut
  off the `.part01`, so every part of the set was saved as `name.rar`,
  `name (2).rar` and so on in no fixed order, and unpacking failed. The name
  is now shortened before the part number, which stays, and the same holds
  for `.vol` repair files and split archives such as `.001`.
- **A used-up download volume says so instead of asking for a captcha.**
  JDownloader falls back to free mode when the hoster account it would use has
  no traffic left, or when the debrid service ahead of it has none, and a
  hoster that asks free users for a captcha then reported "Captcha is
  required". Such a link now names the volume and the service, says when the
  volume resets where that is known, tries again then and starts no
  reconnect. A captcha nothing explains stays a captcha.
- **A debrid service with no volume left stays off until the reset.** It used
  to come back every 15 minutes and take the next batch of links into the
  same refusal. It now waits for the reset the service names, or looks again
  every hour, and a volume used up for one hoster keeps it off that hoster
  alone. The Accounts page shows such an account as Download volume used up
  and says for which hoster and until when; Refresh tries it again at once.
- **The browser extension takes its instance's look whenever it opens.** The
  popup and the options page used the look stored when following was switched
  on, so a theme the instance changed later only arrived after Refresh.
- **A paired desktop app no longer vanishes from the Instances page when it is
  closed.** It keeps its card and its place in the picture, shows Inactive with
  when it was last seen, and stays until you remove it, also after the server
  restarts. The Pairing page lists it the same way. A phone that is away shows
  Inactive in grey instead of a red Not connected.
- **The browser extension keeps a closed desktop app in its list.** On the
  options page an instance of the group that is away shows Inactive with when
  it was last seen, and once it is back it is listed once, as before.
- **The Android app shows a closed instance as Inactive.** A saved instance
  that the group lists as away reads Inactive in grey with when it was last
  seen, instead of a red Not connected.
- **The Android app lists every instance of the group on its own.** An
  instance that joined later, or was closed while the phone joined, appears
  without entering the phrase again, online or as Inactive, and one removed
  from the group leaves the list. An instance removed on the phone stays off
  until the phrase is entered again. A renamed instance shows its new name.
- **Every instance of a group lists the same phones and browsers.** An
  instance that was closed when a browser extension last checked in, or when a
  device was approved or taken out, now learns of it from the other instances
  as soon as it is back. Before, the desktop app could miss an extension the
  server listed, and a device approved elsewhere still waited there.
- **Every device shows in the picture of the group at every width.** The
  phones and browsers next to this instance waited hidden for the picture to
  be in sight, and on the Pairing page or after the page shifted while loading
  they stayed hidden.
- **An instance card no longer flashes red while the page loads.** Until the
  instance first answers, its card says Checking, and the card of the instance
  you are on shows Connected right away.
- **The Android app's background notice stays put.** With Stay connected on,
  the app posted its "No downloads running" notice again on every look at the
  server, and some phones popped it up each time. It is posted again only when
  its words change.
- **KnightLoader Test keeps its own data.** The test build installs beside a
  real installation but still opened its downloads, accounts and group from
  `%APPDATA%\KnightLoader`. It now uses `%APPDATA%\KnightLoader Test`, and its
  window storage sits apart from the real one's too.
- **The Windows installer closes a running KnightLoader before it updates
  it.** It used to put the new version next to the running one, which went on
  as the old version until the next start. Starting KnightLoader a second time
  now brings the open window forward instead of running a second copy.
- **The installer's folder chooser no longer dims the desktop on Windows.** A
  dark frame showed around the installer window while the chooser was open.
- **A YouTube link becomes its video, audio and other rows again when
  JDownloader sits above yt-dlp on the priority card.** JDownloader took the
  link, and the link collector showed it as a single row with the address as
  its name. Video sites stay with yt-dlp whatever the order, unless you have a
  JDownloader login for the site. Links collected before need adding again.
- **Start all no longer flickers** with many links in the collector. The list
  stays as it is until every link has moved and Downloads opens, and the lists
  take a burst of changes in one go instead of one link at a time.
- **A failure's bubble is short and stays inside its frame.** It says what
  failed and what you can do, a long archive name is shortened in the middle
  instead of running past the bubble's edge, and the tool's own message with
  its full path is in the row's details, where you can copy it.
- **The link collector's totals no longer run into each other** in a narrow
  window. A label that does not fit beside its figure goes under it.
- **Cancel looks like a button.** In every window, such as Remove the
  downloads, and on the cards with an inline form, Cancel and the other
  answers beside the main one have a fill and a hover of their own instead of
  standing there as bare words. So does Paste from clipboard in the link
  collector.
- **The link list reaches the bottom of the window.** Start all floats over
  its corner instead of standing in an empty band under it, and the last
  link can still be scrolled out from under the button.
- **The Click'n'Load button's info is a plain sentence.** It no longer shows
  the address it listens on or the name of the container setting; the
  module's card in Settings still has both.
- **The captcha order card no longer shows a switch that cannot switch.**
  Without a JDownloader backend no captcha can arrive, and the card's (i) says
  so in place of a greyed switch and a paragraph under it.

## [2.3.0] - 2026-10-21

### Added

- **The app lists the group's phones and browser extensions.** They appear
  under the instances on the overview, each with its state and when it was
  last seen: Connected, Waiting for approval, Not connected, or Paired for an
  extension that is approved but not in use right now. The phone you hold is
  marked as this device. An instance that cannot list them yet shows none.
- **The browser extension lists them too, and has a name of its own.** Its
  settings page shows the group's phones and browsers under the instances, the
  same way the app does. The new Name field in the Group card is what the
  instances show for this browser; it starts as the browser and system, such
  as "Brave on Windows", and is saved when you leave the field.
- **A new installer for Windows and Linux.** One window, the app's tile on
  top, a folder you choose and nothing else to answer. It checks that the
  folder can be written, and on a drive whose root is open to everyone the
  update task runs under your own account instead of SYSTEM. The desktop app
  starts in the language Windows or your Linux desktop uses.
- **The overview can leave the sidebar.** Settings, Appearance, Sidebar has
  a switch for it next to Accounts and Instances. Switched off, KnightLoader
  opens on Downloads, and the logo leads there too.

### Changed

- **Take the look from the default instance also takes light or dark.** The
  instance keeps the theme last chosen in its web interface, and while the
  extension follows it, the extension's own theme and corner buttons are
  greyed out like its colours. Switching off brings the local look back.
- **The watched folder is no longer mounted by default.** The Unraid template
  and the compose file left a `knightloader-watch` folder on the host even
  with the module off. Whoever wants one now picks a host folder for `/watch`.
- **Start all in the link collector goes to the download list.** It switches
  once links have left the collector and stays put when nothing started.
- **The row buttons in the download list and the link collector sit at the
  end of the name column.** They show on hover as before.
- **The app's background notification is quiet and says what is going on.**
  It sits collapsed at the bottom of the shade with no icon in the status bar
  and reads like "2 downloads, 4.1 MB/s", or that no downloads are running
  while Stay connected keeps the connection open.
- **The logo on the app's instance cards is larger.** It stands about as tall
  as the card's text, like the one on the instance cards in the web interface.

### Fixed

- **A paired browser extension no longer shows as Not connected.** The
  extension connects only while you use it, so the Instances and Pairing pages
  now call an approved one Paired, take its last seen time from its last call,
  and change without a reload.
- **The extension's settings page notices the approval.** After pairing with
  the phrase, every instance stayed Not connected until the page was opened
  again. The page now asks again every few seconds until all instances answer.
- **The folder chooser on Windows offers every drive.** Each one has its own
  tab, not only the drive KnightLoader runs from.
- **No empty column after Progress.** The download list and the link
  collector kept an empty track at the right edge for row buttons that only
  appear on hover.
- **A release unpacks into one folder.** When every file of an archive sits
  in a folder named like the archive itself, as scene releases do, it no
  longer ends up in `Release/Release/`. Compressed tar files keep the old
  layout, since they cannot be listed without reading them through.
- **An instance's badge in the app follows its state while the overview is
  open.** After pairing with the phrase, the badge kept saying Not connected
  until the screen was opened again, even once the instance had approved the
  phone. The overview also shows instances paired or removed on another screen
  straight away.
- **The device name in the app's settings is kept when you leave with the back
  key.** Android's first press only closed the keyboard, and the second left
  the screen before the name was saved.
- **The app's speed graph moves smoothly.** It glides at a steady pace instead
  of jumping a step every second. With motion off or reduced it moves once a
  second as before.

## [2.2.0] - 2026-10-20

### Added

- **Automatic backups.** Under Settings, General, Backup & transfer, the
  Automatic backups switch writes the same archive as Download backup every so
  many days, daily unless you set another interval. The folder is yours to
  choose; left empty it is the `backups` folder in the data folder. KnightLoader
  keeps the newest seven unless you set another number and deletes only the
  automatic backups, never anything else in that folder. The days count from
  the newest backup in the folder, so a restart neither skips one nor adds one.
  A failed backup shows under Settings, Health & diagnostics and is tried again
  an hour later.
- **Discord as an event target.** Add target on the Automation page asks first
  whether the target is Discord or any other address. A Discord webhook needs
  nothing but its address: each event arrives as a Discord message with the
  file or package name, its size and category and, for a failure, the reason,
  in green, red or blue. A long name is cut to what Discord accepts, a mention
  in a file name pings nobody, and when Discord asks for a pause the next
  message waits that long. The webhook's token stays out of the log and the
  status. A body you write yourself is still sent as you wrote it.
- **The category as a placeholder.** `%%task.category%%` names the category a
  download is filed under.
- **Quiet mode during playback.** Add your media server in the Quiet mode
  card under Settings, Automation, and quiet mode switches itself on while
  something plays there and off again about half a minute after the last
  stream ends. KnightLoader asks Plex, Jellyfin and Emby every ten seconds. A
  stream paused for more than half an hour stops counting, and streams at home
  can be left out.
- **Unpacking waits for the film.** While a stream counts, archives that
  finish downloading wait in the list as "Waiting for playback to end" and are
  unpacked once it is over. The same card switches this off.
- **An upload limit for quiet mode.** Torrents upload at most this much while
  quiet mode is on. That is the number that matters when your media server
  streams to someone away from home.
- **Off for this stream.** The card shows what is playing and whether it
  counts. Off for this stream brings the usual limits back until that stream
  ends.
- **JDownloader updates itself.** The JDownloader backend card under Settings,
  General, Updates has an Update automatically switch, on by default. Once a
  day KnightLoader asks JDownloader for an update and installs it while none of
  its downloads is running. If one is running, it tries again an hour later.
- **Every Unraid share in the folder chooser.** The Community Applications
  template has a new path, Unraid shares, which mounts /mnt/user at the same
  path inside the container. The folder chooser then lists every share, so the
  download folder can be any of them, for example /mnt/user/downloads. An
  existing container gets it when you add the path in its settings.
- **PUID and PGID.** Started without `--user`, the container is root only
  long enough to give the empty folders Docker has just created for it to
  PUID:PGID, 1000:1000 unless you set them, and then runs as that account. A
  folder that already holds something keeps its owner. With `--user`, as in
  the Unraid template, nothing changes and PUID and PGID are not read.
  Settings, Health & diagnostics shows whether they were applied.
- **A compose file for other Docker hosts.** The README's Other Docker hosts
  section links a `compose.yaml` that runs KnightLoader on any Linux server
  with Docker, with notes for Synology and Proxmox.
- **The bug report shows the speed.** The file from Settings, Health &
  diagnostics carries the speed of the last two minutes second by second and
  of the last hour in ten-second steps, and every running download with its
  backend and how many connections it has open. Names and links stay out.
- **One card per release in What's new.** After an update the window lists
  every release since the one you had, newest first. Each card shows its
  release notes and the changes that release brought, each with Go there where
  a page shows it. A change that no page shows has its dot in the window only
  and counts as seen once you close it.

### Changed

- **One backup button, and a backup holds everything.** Download backup
  saves the download list, the history, the settings, the hoster and debrid
  logins with header profiles, captcha keys and media server tokens, the login
  password, the API tokens, the scripts and the pairing. Upload backup takes
  it back all at once or not at all, also under another app key or none when
  you give the key of the instance that made it, and says before it starts
  what becomes of the login. A backup made without a login password never
  removes the one that is set. The separate settings export and its import are
  gone.
- **Quiet mode has a card on the Automation page** with its speed limit, the
  number of downloads at once and the torrent upload limit. Media servers are
  added from tiles, the way a VPN is, and the timetable offers Quiet mode as an
  action.
- **A back arrow in the folder chooser.** The way up one folder sits in front
  of the path as an arrow pointing back. The small icon after the path looked
  like New folder.
- **Logos on hover.** In the windows where you pick an account or a hoster, a
  logo under the pointer turns into a solid mark in the tile's text colour. A
  logo whose outline would only be a shapeless blob keeps its detail in greys
  instead. TorBox's cube no longer fades into its green tile.
- **Rapidgator has a sharp logo** drawn from its own mark, where a small,
  blurred icon stood before.
- **The working folder says it is optional.** Its empty field reads "Empty:
  straight into the download folder", and its hint starts with Optional.
- **The extension's settings have a Display and an In the browser card.**
  Display holds the theme, corners, accent colour, rainbow mode and palette
  under the names the web app uses. In the browser holds Click'n'Load,
  downloads, media and the clipboard as rows, with their explanations in info
  bubbles. Help and About this browser extension are separate sections.
- **The extension's theme can follow your device.** Next to light and dark,
  System takes the device's setting, in the popup too. The selectors sit at
  the end of their rows and are only as wide as they need to be.
- **Take the look from the default instance is the first row of Display.**
  When the extension cannot follow an instance, the switch stays off, shakes
  when you press it, and the reason opens in its info bubble.
- **The toolbar icon is the bare logo** without its tile. The store icon stays
  as it was.

### Fixed

- **A torrent deleted on the debrid service is added again.** If a debrid
  service no longer has a torrent, for example because you deleted it on the
  service's website, KnightLoader adds it there once more and keeps the files
  already here. Premiumize.me and AllDebrid could fail the task and ask for the
  deleted torrent again on every retry, while the other services handed it
  straight on. A torrent the service loses a second time goes to the next
  service or the built-in client, and its row says why.
- **Status reads on a debrid account keep their distance on a busy machine.**
  A read that started late no longer leaves the next one only milliseconds
  behind it, so the gap between two reads on one account holds under load.
- **The desktop app applies an uploaded backup.** A backup uploaded on the
  desktop app was staged but never applied, because the app skipped that step
  when it started. It is applied on the next start, as in the container.
- **Click'n'Load keeps every link.** A site can pad the links it sends with
  control characters or put sixteen bytes of noise in front of the first one,
  and KnightLoader dropped that link. A link starts where its http:// begins,
  and the browser extension and the desktop app's Click'n'Load listener split
  on those characters, as JDownloader does. A site that sends the first part on
  its own and the rest right after it lost the first part, because the second
  post replaced it in the browser extension, which joins them. Reported in
  [#119](https://github.com/junkerderprovinz/knightloader/issues/119).
- **Downloads keep their speed to the end.** A connection that had finished
  its part of a file looked only once for a slower one to help. When another
  connection slowed down later, it fetched the rest of its part alone,
  sometimes at a few KB/s for minutes, whatever the connection setting said.
  Finished connections keep looking while any part is still large enough to
  share, and a connection that has stopped receiving counts as slow. Reported
  in [#120](https://github.com/junkerderprovinz/knightloader/issues/120).
- **A refused connection's part is fetched right away.** When a host answered
  one connection too many with 403, nobody fetched that connection's part of
  the file until the rest was done. A free connection takes it over at once.
- **The `docker run` from the README works on a fresh host.** Docker creates
  a missing bind-mount folder as root, so KnightLoader could not write its own
  data folder and restarted in a loop until you ran `chown` on the host. This
  happened on MOS and on any Docker host that does not create the folders
  itself the way Unraid does.
- **Hints that name an account name the right one.** A program that cannot be
  run, an action the system refuses and a folder KnightLoader may not write
  into name the uid and gid it actually runs as, instead of always 1000.
- **A changed quiet limit applies at once.** A new quiet mode figure had no
  effect while the mode was already on, until it was switched off and on
  again.
- **The features of 2.1 have their dots.** The VPN and the MCP server came
  without a dot in What's new.
- **The container leaves update checks to the container manager.** In the
  container, Check automatically is greyed out like Update automatically, and
  opening the page no longer asks GitHub. Check for updates still works.
- **The extension's language list opens above the cards below it** instead of
  behind the next one, and its entries start at the list's left edge.

### Translations

- **Every new and changed text is in all 42 languages** of the web interface.

## [2.1.0] - 2026-10-15

### Added

- **A VPN inside KnightLoader.** Settings, Integrations connects to a
  WireGuard VPN without a VPN app or an extra container. hide.me, Mullvad,
  Obscura, AzireVPN, NordVPN, Private Internet Access and TorGuard sign in with
  your account, Proton VPN, Surfshark, Windscribe, AirVPN and 22 others take
  the WireGuard file from your account, and a WireGuard server of your own
  works with its config. Providers that allow WireGuard only in their own app,
  such as ExpressVPN and CyberGhost, are shown greyed out. One VPN is in use at
  a time.
- **You choose what goes through the VPN.** Torrents, hosters and direct
  links, yt-dlp and streams, debrid services and Usenet each have a switch on
  a card of their own below the VPN, and torrents start switched on. A running
  or paused download moves over as soon as you flip its switch, the Usenet
  servers are dialled again when Usenet moves, and KnightLoader's own requests
  of each kind, such as link checks, follow the same switch. The Connection
  column says VPN for a download in the tunnel.
- **Downloads wait while the VPN is down.** A download of a switched-on kind
  waits until the tunnel is back and never falls back to your own connection,
  also when the VPN cannot be taken up again after a restart.
- **Forwarded ports for torrents.** With Proton VPN and hide.me (NAT-PMP),
  Private Internet Access and AzireVPN (through their APIs) and cryptostorm,
  KnightLoader asks for a port, keeps it alive and moves the torrent client to
  a new one without a restart, so torrents find more peers and can seed. The
  VPN card shows the exit address and where others reach the port, which can
  differ, and for providers where you forward it in your account, such as
  TorGuard, AirVPN or Windscribe, it names the port to request. This resolves
  [#112](https://github.com/junkerderprovinz/knightloader/issues/112).
- **An MCP server for AI assistants.** Cursor, GitHub Copilot, LM Studio and
  other clients of the Model Context Protocol can read your downloads and,
  with the rights you give them, add links and control the queue through 13
  tools. Each client gets a token of its own with Read only, Add and read, or
  Read, add and control, and KnightLoader shows the configuration for exactly
  that client. Remove on a client's row revokes its token. `/mcp` answers 404
  until you add a client under Settings, Integrations.

### Changed

- **Integrations is a new settings page after Accounts.** It holds the VPN,
  the MCP server and the debrid drive, which no longer has a page of its own;
  its old address opens Integrations.
- **The Modules page is gone.** Each module is switched on the page of what it
  switches, and one that is off folds down to its title, its switch and a line
  on its state. A module never set up says what is missing and opens to be set
  up when switched on. The captcha switch is on its card on Accounts.
- **Health and diagnostics are one page** with three cards: the state of every
  part with the self-test and the start report, the log with its file, and the
  system with the bug report. The reverse proxy check is on Network, and
  database upkeep and the metrics address are on Advanced.
- **Every field stands beside its name in one row,** in the settings, in
  dialogs and on the sign-in page.
- **Every list card has its own Add button** at the end of its heading, and it
  opens the right window straight away. On Accounts it takes the place of the
  floating button and the kind picker, and API tokens, passkeys, cookie jars
  and the yt-dlp host presets are added the same way.
- **Logo tiles light up in their brand's colour** when you point at them in
  the account, VPN and MCP pickers, and greyed-out tiles no longer react to the
  pointer. Debrid and captcha services show sharp logos where many had small,
  blurry icons.
- **The Resolvers page is regrouped.** JDownloader is a row in the Tools card
  beside yt-dlp and ffmpeg, and the card's update badge leads straight to the
  yt-dlp updates. The video card sits above the audio card, playlists, the
  file check and livestreams share one Files card, and the track picture draws
  each track larger.
- **JDownloader and yt-dlp are always on** and have no switch of their own. A
  backend switched off before the update is on again.
- **yt-dlp has a default video format.** Format (Best, MP4, MKV or WebM) and
  resolution are picked separately, and a video without a format of its own
  takes tracks in the chosen one first. The default resolution starts at 360p:
  a stored 240p or 144p becomes 360p, and a smaller picture is still a choice
  for a single download.
- **Every new text is in all 42 languages** of the web interface.

### Fixed

- **Removing a torrent with its files on Windows deletes them** also while the
  torrent is still starting, where the files stayed behind because they were
  still open.
- **Removing a torrent with its files no longer waits** for the check of the
  files already on disk to finish.
- **New connections for a stalled download open without a 30 second wait,**
  which held up every other stalled download behind it.

## [2.0.0] - 2026-10-14

### Added

- **The Overview opens with what is going on.** A line at the top says what is
  loading and how long it will take, a "Needs you" card collects what only you
  can settle, such as a captcha or a failed download, and Customize moves and
  hides the cards.
- **From hoster to disk.** A card on the Overview shows where the running
  downloads come from, what carries them (direct, a proxy or a debrid account)
  and the folder they land in. Packets run along each line at the speed of the
  downloads, a line that waits is dashed, and a folder's fill level sloshes
  when a packet lands in it.
- **Seeding in the speed graphs.** The graphs in the web interface and in the
  Android app draw what your torrents upload as a second graph that is always
  shown, flat while nothing goes out. A seeding torrent shows its upload rate
  in the Speed column, and Settings, Appearance, Colours sets the colour of
  both graphs. The server records the upload beside the download speed.
- **Pictures on the settings pages.** Rules show which rule catches a sample
  link and where it lands, Network draws the routes out of the instance with a
  test that turns each line green or red, and the link collector shows every
  way a link comes in. The week's schedule and today's speed against it, a
  reconnect, a torrent's seeding goal, what goes into a video file, the steps
  after a download and the self-test are drawn too, and every picture holds
  still when animation is off.
- **The server keeps a day of download speed** as five minute means in memory,
  for today's curve. The record starts again with the server.
- **The pieces of a file.** The detail panel shows a download as a band of
  pieces: the written ranges of an HTTP download with a marker for each
  connection, the articles of a Usenet file and the blocks a par2 check found
  damaged.
- **After an update, dots mark what changed.** A dot stands at each change and
  on every link that leads there, a click hides it, and what you have seen
  follows you between browsers. The release notes of the running version open
  once after an update and stay reachable from the Version card.
- **The theme has a third choice, System.** It follows the device and changes
  with it, in the web interface and in the Android app. A browser that has not
  been here before starts with it.
- **yt-dlp can keep a video's streams apart.** Switch off "Merge into one file"
  under Settings, Resolvers to keep video, audio and subtitles as separate
  files. Audio converted without a set bitrate gets the encoder's best
  quality, and the empty choice is called best.
- **The Updates card lists every part KnightLoader brings** with its version.
  KnightLoader, yt-dlp and the JDownloader backend each get a card with their
  updates, so JDownloader, which still updates itself, can also be checked and
  updated by hand. ffmpeg, ffprobe and the built-in libraries show where they
  come from, and an info bubble beside each part says what it does.
- **Health says why a part has a fault,** and where the part writes to the log
  a button opens its lines there. A stopped queue says whether it was stopped
  by hand or by a schedule.

### Changed

- **The web interface follows GlimStone 3.5.1.** Glyphs come from GlimStone's
  shared list, so a meaning has the same drawing as in the other GlimStone
  apps, and only the main action of a view carries the accent colour.
- **The main action of a page floats at its lower right corner:** Customize on
  the Overview, Start all in the link collector, Add an account on Accounts and
  Pairing on Instances. Add links sits in the link collector beside the box
  you paste links into.
- **Filter, Sort and Search stand above the lists as three buttons.** The quick
  filters open under Filter, Sort offers every sortable column in both
  directions, and Search turns into its field. Every search field looks and
  works like the settings search.
- **Rows are picked by a click or tap.** Ctrl adds more and Shift picks a range,
  and the buttons of a row appear while the pointer or the focus is on it and
  stay visible on touch screens.
- **The link collector's filters open from the Filter button.** Host, file type
  and package moved into the Filter window. Click'n'Load and the clipboard
  watch are buttons on the add-links card, filled while on, and the options of
  a batch of links open in a window.
- **Table cells are a size larger** and a column head is no longer cut: in a
  language whose word is longer than the column, the column starts as wide as
  its head.
- **Play and Pause in the head bar show the queue's state.** The filled one is
  what the queue is doing.
- **Accounts are added from one window.** "Add an account" shows a large tile
  for each kind of account, and debrid, captcha and hoster services are picked
  from tiles with their logos. Over 400 hoster logos come with KnightLoader;
  only a hoster without one is fetched from its site, and one with none shows
  its first letter. A click on an account opens it and a right click opens its
  menu.
- **Priority pictures on the Accounts page.** "Download priority order" and
  "Captcha priority order" draw every connected account in the order it is
  asked, and a name is moved by dragging it or with the arrow keys on its
  grip. An account whose check failed keeps its place, dimmed and with the
  reason. Free downloads stand above both cards.
- **Every captcha account with a key is tried,** in the stored order first.
  Each account has its own switch on the Accounts page, and one switched off
  before the update stays off.
- **The Instances page shows the group.** Every device is a compact card with
  its state and its kind side by side on its name's line, under a picture of
  the group in which a parcel travels when links go to another instance or
  arrive from a device of the group. Phones and extensions wear the
  KnightLoader mark, and a device that waits for approval appears once you
  approve it.
- **The Pairing tab explains itself.** Three pictures show how pairing works, a
  card lists every device of the group and how it is reached, and Known
  addresses lists the address the instance found on its network. The relay
  card offers "Instance as relay" as a choice of its own.
- **Settings are reorganised.** Dropdowns and fields stand beside their names,
  rows such as rules, categories, feeds or schedules open in a window, and a
  button that tests something shows its answer on itself in green or red.
  Appearance holds one Display card for language, theme, corners, animation
  and row height, the Sidebar card and, in the desktop app, the window, the
  tray icon and keep awake. The debrid drive has a page of its own, the
  captcha order is on Accounts, and the updates are on General.
- **Info closes the settings** with Version, Help and About, and the help
  chapters moved into the manual. The settings search appears on a second
  upward push at the top of a settings page or with the `/` key.
- **The phone layout's bottom bar keeps four places** and opens the rest from
  More, and a dialog in a narrow window stands on the bottom edge.
- **The Android app draws its speed graph like the web interface,** seeding
  included. The theme choices carry glyphs and the language entry is a button.
- **A speed limit is a mark at the right edge of the speed graphs,** neutral
  and with a limit glyph, where a red line used to cross the plot. The live
  figures take the colour of their graph, and a limit above the scale sits at
  the top edge with an arrow.
- **Sizes and speeds count in thousands.** The web interface, the Android app,
  the browser extension and the server's messages show kB, MB and GB in place
  of KiB, MiB and GiB, and every limit is typed in the same units, so a limit
  of 30 MB/s is 30 million bytes a second. A limit set as 10 MiB/s reads
  10.49 MB/s for the same number of bytes. The size cap of a live recording and
  the size of the log file count 1,000,000 bytes per MB.
- **`torrent.uploadLimitKiBs` is `torrent.uploadLimit` in bytes per second.**
  Settings files and exports from an earlier version keep their exact limit; a
  script that sets the limit through the API needs the new name.
- **Downloads are counted the same way everywhere.** The Overview, the
  sidebar's badge and the tray window take their figures from one place: a
  paused download or a coming retry counts as waiting, and Failed counts only
  what will not be tried again.
- **A Usenet job on your own servers starts at once** instead of at the next
  round.
- **The properties panel names what is selected.** A package selected whole is
  renamed in the panel, and every other name is listed with a rename button of
  its own.
- **The desktop card on the Apps page names its release** and offers that
  release's files.
- **Every new text is in all 42 languages** of the web interface and the
  Android app, and the link collector has one name throughout the German and
  English interface.

### Fixed

- **A torrent removed while its first tracker announce was still out tells the
  tracker it has left,** where the tracker went on counting KnightLoader as a
  peer of it.
- **The files yt-dlp keeps beside a finished download,** such as further
  subtitle languages, move out of the working folder with it, and KnightLoader
  only keeps track of files inside that download's folder.
- **The Network settings page no longer crashes** when its picture redraws
  after a route test.
- **A debrid or TorBox download that is paused or removed stops,** also after
  its account was changed or its host list refreshed, where it went on
  downloading out of sight until a restart and took part of the speed limit
  from the downloads after it.
- **The browser extension clears its "waiting for approval" note once the
  browser is approved,** where Refresh kept it above an instance that was
  already connected.
- **A JDownloader that restarted to install an update stops with
  KnightLoader,** where the container killed it without letting it save and the
  desktop app left it running after KnightLoader quit.

### Removed

- **The import from a debrid account.** The Import column on the Accounts page
  is gone, and KnightLoader no longer picks up downloads you add on the
  service's own website. An imported download still waiting after the update
  is marked failed with a hint to add its link again. "Keep downloads on the
  debrid service" only decides about the torrents KnightLoader sends there.

## [1.9.0] - 2026-10-13

### Added

- **Every device shows its own key.** The Pairing card shows this instance's
  key, the Android app shows the phone's under Settings, This device, and the
  extension shows the browser's on its options page, in the same four groups
  the Pairing card lists a waiting device with. A device names itself, so
  compare the keys before you approve one.
- **An instance says it waits for approval as soon as the other one answers,**
  not only after you approved the other instance in turn.
- **Devices learn when an instance was reset.** For 30 days after a password
  reset, the phone and the extension say that the instance was reset and that
  they need its new twelve words, instead of losing it without a word. Only
  the instance itself can send that notice, and on a relay it serves, the old
  words reach that instance and nobody else.
- **Forgot password? on the sign-in page.** KnightLoader writes a code where
  only somebody with access to the machine can read it: the container log (on
  Unraid: Docker tab, KnightLoader icon, Logs), the output of a server started
  from a terminal or as a service, or the file `password-reset-code.txt` in the
  data folder for the desktop app. That code and a new password sign you in. A
  code is valid for 10 minutes. The reset switches two-factor authentication
  off, removes every passkey and API token, signs out every other browser and
  replaces the key sessions are signed with. Event programs and scripts stay
  as they are. Anybody who can read the container log can do this, and the
  manual says who that includes.
- **A reset takes the instance out of its pairing group.** It gets twelve new
  words that nobody else holds, a relay key entered by hand is removed, and
  every phone, browser extension and other instance pairs again with the new
  words. The page after the reset lists what was removed.
- **Trusted proxies under Settings, Security.** Behind a reverse proxy, the
  sign-in limit counts every visitor by the address the proxy reports, so one
  person guessing at the password no longer makes everybody wait. The relay
  an instance serves reads the same list. The field shows up once requests
  come through a proxy. It starts out empty, and the manual says when to fill
  it in. A range has to cover your proxies and none of your visitors, so one
  wider than a /28 (IPv4) or a /124 (IPv6) is refused. The standalone relay
  takes the list from `KL_RELAY_TRUSTED_PROXIES`.
- **The sign-in limit counts an IPv6 visitor by its /64,** the block one
  connection usually gets, so moving to another address of the same network
  does not start a fresh count.
- **The extension is on Firefox Add-ons.** The Firefox button in the README and
  on Settings > Apps opens the listing, with the steps to add and pin it, and
  the manual names it beside the Chrome and Edge stores.
- **KnightLoader opens `.dlc` files itself.** A DLC you upload, drop into a
  watched folder or get from a site's Click'n'Load button is read on the spot,
  and its links are staged the way those of an RSDF or CCF are. One that does
  not open is handed on as before, and the log says why.
- **Usenet downloads from your own servers are checked and repaired with par2.**
  Once every file of a release is here, KnightLoader checks it against its par2
  files and rebuilds the blocks of missing articles, so a release with gaps no
  longer has to go to a debrid account. A file posted under a random name gets
  the name its par2 set gives it. Only as many recovery files are downloaded
  as the repair needs, and a file whose download failed counts as done once
  the repair has rebuilt it. Until the release has passed, its files show
  Verifying or Repairing, in the list, the Android app and in Sonarr and
  Radarr, and nothing of it is unpacked. A release with more damage than its
  recovery files can rebuild goes to your next account or fails as soon as
  that is certain, before the rest of it is downloaded.

### Changed

- **The motion setting is called Animation** in the web interface and the
  Android app, in every language.
- **Five failed sign-ins a minute.** After five wrong passwords or codes from
  one address within a minute, KnightLoader makes that address wait until the
  first of them is a minute old. It allowed eight and then half a minute.
- **Removing the password deletes every passkey,** as it already switched
  two-factor authentication off, so no old passkey opens the instance again
  once a new password is set. The hint under New password says so.
- **A browser whose session has ended returns to the sign-in page,** after a
  reset, a changed password or a sign-out everywhere, instead of showing load
  errors.
- **The two-factor info says that a password reset from the log switches
  two-factor authentication off.**

### Fixed

- **An instance that reconnected to its relay quickly could not be reached.**
  If it opened its new connection before the relay noticed the old one close,
  and no other device of its group was connected at that moment, the relay
  kept the new connection where nobody could find it until the instance
  reconnected again.
- **The extension says "1 file", not "1 files".** The status line on an
  instance card used the plural for every count, and in languages with more
  plural forms, such as Russian, Polish or Arabic, the same form stood after 2
  and after 5. It uses the form each language's plural rules ask for.
- **A damaged group file no longer opens an empty group.** It is written so a
  crash leaves the old or the new one, and an instance that finds it cut off
  stops with a message instead of forgetting every approval and removal.
- **Unpacking a large archive is quick again,** and a download folder on a
  network share that hangs no longer stalls the whole instance.
- **Android: a connection by address whose token was revoked** says that the
  instance's password was changed or reset and that the connection has to be
  made again with the twelve words, where it showed "unauthorized".
- **The sign-in page says to wait after too many attempts,** where it said
  "Wrong password." even when the password was right. A refused passkey
  sign-in says the same.
- **"At least 12 characters" counts characters, not bytes,** so a password in
  another alphabet is held to the same length as one in English. A password
  over 72 bytes, the most the hash takes, gets its own message on the
  settings card and the reset form instead of an English error.
- **A backup from a newer KnightLoader is refused when you upload it,** with a
  message that says to update first. It was accepted and then kept the
  instance from starting.
- **A Usenet release whose files finished very quickly could stay in
  Verifying for good,** and one already known to be lost could fetch its
  remaining parts anyway. The files of a release start only after the queue
  has recorded which files belong to it.
- **A forged Usenet article could crash KnightLoader.** An article whose yEnc
  header named an absurd size made KnightLoader try to reserve that much memory
  and crash. When the `.nzb` listed no article sizes, the same header could
  also grow the download's file on disk to that size. A server that sent an
  article or a reply line without end could fill the memory the same way. All
  of these now count as a damaged article, and the next server is asked for it.
- **An `.nzb` that left out articles finished with a hole.** When an `.nzb`
  skipped some of a file's articles, the file was finished with zeros where
  they belonged and reported as completed to Sonarr and Radarr. Those articles
  now count as missing, so the release goes on to your next account or fails
  with the reason.
- **Progress after a restart was wrong for large Usenet downloads.** A download
  above about 3 GB that carried on after a restart showed no progress, or
  progress that jumped, and a wrong time left.
- **A download removed or paused just as it starts stays stopped.** Removing a
  selection, or removing or pausing a single download right as it started,
  could leave its transfer running. It then wrote the whole file with no row in
  the list, even when you had asked for the files to be deleted.
- **Restarting a download no longer deletes another download's file.** If you
  deleted a finished file by hand and another download with the same name then
  landed at that path, restarting the first one deleted the second one's file.
- **Undo after removing a download that is being unpacked keeps it finished.**
  It came back as waiting, its archive was deleted, and the download started
  over.
- **A finished or failed download brought back with Undo no longer blocks its
  link.** Pasting the link again was silently skipped until the next restart.
- **A failed download brought back with Undo gets the retry it shows.** If the
  retry fell due while the row was removed, it never came.
- **A download paused or removed before it started kept downloading in the
  background.** While a start waited for further sources, or when the "skip"
  rule found the file already there, the server's first answer went on being
  copied into the system's temp folder until the whole file had arrived. That
  copy was never deleted, and each time it used the file's full traffic.
  KnightLoader now stops the copy and deletes it. A pause stops it straight
  away instead of once the wait for further sources is over.
- **On Windows, a paused live recording kept recording.** Pausing a live
  yt-dlp recording, renaming its package or removing it without its files
  stopped yt-dlp after 30 seconds but left ffmpeg writing into the file, which
  on a 24/7 stream never ends. A Resume then started a second recording into
  the same file. ffmpeg now stops with yt-dlp.
- **A paused download whose package was renamed started over after a
  restart.** Its partial file was deleted and it downloaded again from the
  first byte. It now carries on where it stopped, in the renamed folder.
- **Several sources for one file could open more connections than a second
  debrid account allows.** Every source gets as many connections as the
  download's own link, so the service could refuse them or flag the account.
  An account that allows fewer connections for the hoster is no longer asked
  to unlock the file.
- **Restarting KnightLoader no longer waits for a player paused on the debrid
  drive.** A media server that stopped reading from an rclone mount of the
  drive held a restart up for five seconds.
- **The browser extension filled the Instances page with Browser cards.** Each
  time the extension talked to the group it counted as a new browser, so a
  browser in daily use left card after card behind, and once the list held 32
  the phones started dropping off it. Removing a browser card did not sign the
  browser out either: it stayed in the group and could keep sending links. The
  extension now keeps one ID while it is in the group, and a browser you remove
  leaves the group. Cards left over from before can be removed by hand.
- **The JDownloader import ticked Packagizer rules whose folder exists only on
  JDownloader's machine.** A rule that sends downloads to a folder that cannot
  be used here, such as `/output/...` from a JDownloader container or a Linux
  path on Windows, arrives unticked with a note, the way JDownloader's own
  download folder already did.
- **The JDownloader import report counted rejected links as waiting in the
  link collector.** Links that a filter rule or the download history rejected
  get a line of their own.
- **The drop folder renamed files ending in `.opening` that it had not set
  aside itself.** Only a container it parked while opening it gets its name
  back.
- **Feed entries and the files on a crawled page could point into the local
  network.** A link that leads further inside the network than the feed or
  page it came from, such as a LAN or cloud metadata address, is left out and
  named in the log.
- **The Android app asked about battery optimisation or notifications a
  second time.** Flipping a switch on the Notifications card in Settings could
  undo the record that the app had already asked, so the one-time question
  came up again the next time the watch started.
- **A "Captcha waiting" notification on Android stayed up after the app
  stopped watching.** When you switched every notification off or removed the
  connection it belonged to, the notification stayed in the shade, and tapping
  it opened nothing. The app now removes it.
- **The QR scanner in the Android app did not notice the camera being allowed
  in Android's settings.** After you refused the camera twice, the button sent
  you to settings, but coming back with the camera allowed still showed the
  request until you closed and reopened the scanner. The scanner now opens
  when you come back, and once Android has stopped asking, the button says
  "Open settings".
- **Connect after scanning a pairing code searched the wrong relay.** If the
  code named the instance's own relay and the instance had not answered within
  a few seconds, pressing Connect searched the project relay instead and
  reported that nobody answered. Connect now uses the relay from the code
  until you type or paste other words.

### Security

- **The phone, the extension and the other instances of a group reach only
  the routes on a list.** Everything else answers that you have to sign in on
  that instance's own web interface, and the web interface, the Android app
  and the browser extension say so in your language. A path that does not exist answers 404.
- **A group member no longer sees archive or download passwords,** a sign-in
  or passkey inside a link, or a private tracker's passkey. API tokens without
  the Admin right get the same redacted task list, on the live stream too.
- **Group members and API tokens without the Admin right no longer see a
  sign-in or passkey in any link.** That covers a task named after its link
  because the link names no file, an error that quotes a link, the phone's
  watch list, folded links and the download history.
- **With an app key, settings.json also seals the addresses of event targets
  and feeds,** an event target's body, and the reconnect requests and script,
  the same way it seals passwords.
- **The diagnostics bundle and the log no longer carry tokens from links.**
  The bundle shows event targets and feeds by host only and hides the
  reconnect requests and script. Log lines drop the sign-in and API keys from
  any link they quote.
- **A group member picks a download folder only inside your download folder
  or a category's folder, and can remove rows but not erase the files behind
  them.**
- **Another website can no longer change anything through your browser.** A
  call that changes something and carries a body has to be sent as JSON, and
  a request your browser marks as started by another site is refused. Scripts
  that post with `curl -d` need `-H 'Content-Type: application/json'`. Uploads
  and the doors for Sonarr and Radarr take what they always took.
- **Without a password, backups, passwords and your files stay put.**
  Downloading a backup, exporting the settings with their passwords and
  deleting downloaded files need a login password first. The desktop app's own
  window still does all three without one.
- **KnightLoader no longer takes a domain from a sign-in.** The address it
  tells its group is only ever one you typed under Settings > Pairing > Known
  domains, never the name a request happened to arrive on. Domains it noted
  before stay listed until you remove them.
- **Nothing lands in the data folder any more.** A download, an unpacking, a
  move or a rename that would write next to `auth.json`, `tokens.json` and
  `settings.json` is refused, whether the folder was typed in the settings, set
  for one download, built from a template or a package name, or reached through
  a link. The built-in `downloads` folder inside it still works. The row, the
  rename window and the Android app say why in your language.
- **Clean up removes only what its preview showed.** If the links in a class
  changed between the preview and your confirmation, such as a download that
  finished in between, nothing is removed and the message says to look again.
  `POST /api/cleanup/{class}` now takes the `digest` from the preview in a JSON
  body, with `files` beside it.
- **An older KnightLoader no longer starts on a database a newer one wrote,**
  as after going back to an older image. It stops with a message that says
  which version to run, instead of reading and writing a schema it does not
  know.
- **A restored backup brings no passkeys and no database code along.** The
  passkeys registered on the running server stay, so a backup made before a
  passkey was removed cannot bring it back. Triggers and views in an uploaded
  database are removed before it is put in place.
- **Removing a download with its files no longer deletes another download's
  file that has a second path.** A path through a symlink, a junction or a bind
  mount, or one spelled in another case on a disk that ignores case, counts as
  the same file, and so does one the disk cannot answer for.
- **Every member of a group signs its own calls.** Instances, the Android app
  and the browser extension each make a key of their own when they join, and
  an instance remembers it on the member's first signed call. After that no
  other key is taken in that member's name. A call without a signature is
  refused, and a phone or a browser that cannot sign is told to update. The
  devices of a group paired with an earlier version are approved once, like
  new ones, so update every instance and device of a group together.
- **A new device has to be approved.** A phone, a browser or an instance that
  enters the twelve words waits under **Waiting for approval** on the Pairing
  card, with its kind and key fingerprint, until somebody approves or refuses
  it there. The decision reaches every instance of the group, and the waiting
  device says where to approve it. Instances approve each other both ways:
  one that enters the words waits on the instances already there, and they
  wait on its Pairing card in turn, each listed as soon as the cards are open.
- **Nobody can sign in under another device's id.** Every instance, phone and
  browser makes its id from its own key, and an instance takes a call only
  under the id its key makes. Somebody holding the twelve words can no longer
  wait under a new phone's or a new instance's name to be approved in its
  place. The ids of the three kinds differ in shape, so a browser announcing an
  instance's id gets no card, and refusing or removing a device never takes an
  instance out.
- **Answers within a group are signed, and calls carry no token.** The phone,
  the extension and the instances send no API token to another member any
  more, and take an answer only when the instance that gives it signed it with
  its own key. An instance also uses another's answers only once you approved
  that instance on its Pairing card. Somebody who takes an instance's place on
  the relay or on your network can no longer read a token from the calls or
  tell a phone that it was removed. On the relay, a new connection takes over
  an id already connected only when it proves the key behind that id.
- **A removed device stays out.** Play links a removed phone asked for stop working with the
  removal, and the sign-in status a group member can read no longer shows
  whether two-factor sign-in is on.
- **A removal that arrives during a password reset no longer takes the
  instance out of the new group the reset made.** Refusing an instance this
  one has no key of no longer bans its id for good, and a key pinned under the
  wrong kind of device can be removed again.
- **Removing or refusing a device takes back its key for good.** It can come
  back only as a new device, which waits for approval again. A removal made on
  your Pairing page reaches every instance of the group, and an instance you
  take out forgets the twelve words. The instances take approvals and removals
  only from another instance with an approved key, so a phone or the
  extension cannot remove anybody or make an instance leave.
- **One member can no longer crowd out the others.** How many calls wait at
  once and which request ids are used up are counted per key by the instance
  itself, and only for keys it knows, so calls made up by somebody with the
  twelve words no longer hold up the whole group. How many new devices join
  in an hour is counted per relay connection too. Once the hour is full, new
  devices wait for the next one, and a device waiting for approval is never
  pushed off the Pairing card to make room; you refuse the ones you do not
  know there.
- **The relay writes every call it passes on afresh, with the sender it
  knows,** and drops one that names a field twice or in another spelling, so a
  sender cannot pass itself off as another connection.
- **API tokens without the Admin right no longer see tracker passkeys through
  the qBittorrent bridge.** A magnet link's trackers keep only their host there.
- **More kinds of tokens in links stay out of logs and member views:** a
  Newznab feed's key, access and auth tokens, `key` and `tp` arguments,
  signed S3 addresses, the tokens of Telegram bots and of Discord and Slack
  webhooks, and the keys in TorrentLeech feeds and download links. A magnet
  link's sources and web seeds keep only their host, like its trackers, and a
  link passed inside another link, as a redirect takes one, is redacted the
  same way. Feed and crawler log lines are redacted too.
- **A trusted proxy range can be at most `/28` for IPv4 or `/124` for IPv6,**
  sixteen addresses either way, so a home network can no longer be named a
  proxy. A wider range saved earlier is shown under the field as not used,
  instead of being dropped without a word.
- **Guessing passwords costs the server less.** At most two password checks
  run at once, and a whole IPv6 `/48` shares one count of failed sign-ins on
  top of the one per `/64`.
- **The standalone relay trusts only a proxy on its own host** when
  `KL_RELAY_TRUSTED_PROXIES` is not set. A proxy in another container or on
  another machine has to be named there by its address.
- **An instance's signed answer counts only for the call it answers.**
  Somebody holding the twelve words could call an instance under a phone's
  request id, or change what a phone's call asks, and hand the phone that
  answer, a "removed" that made it leave its group included. The answer now names the call it belongs to, and an
  instance answers "removed" only to the key of the device that was removed.
- **A hello seen once can no longer push an instance off the relay.** The relay
  opens every connection with a challenge the hello has to sign, so a hello
  sent again on another connection proves nothing. Run a standalone relay on
  this release together with the instances, since an older relay sends no
  challenge.
- **A hello names the relay it is meant for,** so another relay that an
  instance or a phone dials with the same key cannot pass on its challenge and
  use the answer elsewhere. The standalone relay goes by the address set in
  the new `KL_RELAY_PUBLIC_URL` and by the names in `KL_RELAY_DOMAIN`. Set
  `KL_RELAY_PUBLIC_URL` on a relay behind a reverse proxy.
- **The old words of a reset instance reach only that instance,** even while
  it is offline. Nobody else on the old key can announce its id to meet the
  other devices still holding those words.
- **A device approved on another instance is no longer pushed out of a full
  group.** Approving counts as use, at most 16 devices wait for approval at
  once, and an instance is never dropped to make room.
- **An authenticator code signs in once.** The same code, or an older one, is
  refused for the rest of the time it would otherwise still be valid.
- **A changed password and a sign-out everywhere close the live updates** of
  every open page, as a reset does. The page you changed the password on
  picks them up again with its new session.
- **Nothing started with a session outlasts its end.** A token, a passkey, a
  second factor or a pairing group set up by a session that a reset or a
  password change ends in the meantime is refused, and a sign-in checked
  against the old password gets no session.
- **Behind a reverse proxy that serves https, the session cookie is marked
  Secure,** so the browser never sends it over plain HTTP. The same goes for
  the qBittorrent login Sonarr and Radarr use.
- **The relay an instance serves no longer believes `X-Forwarded-For` from
  every address on the local network,** only from the trusted proxies, so a
  device there cannot dodge the limit on failed handshakes.
- **A new password needs at least 12 characters.** A shorter one set before
  keeps working until you change it.
- **Signing out during a password reset can no longer bring the old password
  back,** and two sign-outs at the same moment no longer stop KnightLoader.
  `auth.json` is written whole or not at all, one write at a time.
- **KnightLoader no longer starts on a damaged `auth.json`.** It read as no
  password, so the instance was open to anybody. It now stops and says to
  restore the file from a backup, or to remove it and set a password again.
- **The code that turns on two-factor authentication cannot sign in
  afterwards.**
- **Wrong reset codes meet the limit before anything else is checked.** The
  right code still always gets through.
- **The page after a reset lists only what was removed.** A token or the
  pairing group that could not be removed is no longer counted.
- **An app key keeps a copied data folder useless.** Set `KL_APP_KEY` once
  (`openssl rand -hex 32`) and the password is hashed with Argon2id and
  peppered with it, while the session key, the second factor, the recovery
  codes, the key to the stored accounts, the passwords and tokens in
  settings.json and the archive and download passwords of each download are
  sealed with it. An existing install seals its files at the next start and
  keeps a copy of them first, which it deletes after seven days without an
  error; the Security page says when. The password moves over at the next
  sign-in. Without the variable everything works as before, and an info
  bubble on the Security page explains the key and how to add one. The
  desktop apps make their key themselves and keep it
  in the system's credential store.
- **Backups are encrypted with the app key.** A downloaded backup then opens
  only on an instance with the same key, and a restore without it says which
  key it needs. Backups made before still restore.
- **No download, unpacking, move or rename writes into KnightLoader's data
  folder from a folder above it.** A download, category, extraction or move
  folder that holds the data folder, such as `C:\Users\you` or `D:\`, is
  refused like one inside it, and every file an archive unpacks, a move puts
  in place or a rename names is checked where it lands, links on the way
  included. A link to a folder inside the data folder is refused too.
- **Sealing the download passwords leaves no plain copy in the database
  file.** The first start with an app key wipes the space the old values held
  and rebuilds the file.
- **A restore runs nothing the uploaded database brings along.** Triggers and
  views are removed however their type is spelled, before anything in the
  file is changed.
- **Signing out ends every copy of the session cookie.** A copy taken before
  the sign-out worked again once its last character was changed.
- **Play links end with the token that asked for them.** Revoking a phone's
  token, changing the password or signing out everywhere ends the play links
  handed out before. They used to keep working for up to twelve hours.
- **A body sent with an API token stops at 16 MiB** when it adds links or
  changes downloads, the same ceiling as without a token. The instance used to
  read all of it into memory first.
- **A file asked for through the group is refused rather than read into
  memory.** A group member, or a token on another instance, could make an
  instance load a whole finished file into memory before it answered, and no
  member can receive an answer that large anyway.
- **Another website could trick you into adding a link.** On an instance
  without a password, a site that knew the instance's address could load the
  page the bookmarklet opens, hidden behind a button of its own, so a click on
  that button pressed Add. That page now refuses to load inside another
  website.

## [1.8.0] - 2026-10-05

### Added

- **Usenet from your own servers.** Add your provider's server under Accounts,
  Usenet servers, with TLS, your login, the number of connections, a level, a
  retention in days and whether it is optional, and test the login there.
  An `.nzb` from Sonarr, Radarr, the upload button or the watched folder then
  downloads straight from it: every file is a download of its own, its
  articles come in over all connections and are written into place, and a
  paused or interrupted download carries on with the articles it still lacks.
  So does one you remove without its files and then bring back with Undo, and
  two releases with the same file name in one folder never mix their articles.
  A main server and fill servers on higher levels are asked in turn for each
  article. Your servers come before TorBox and Premiumize.me unless you move
  them in the priority order, and a release with articles none of them has
  goes on to your debrid account, or fails in Sonarr's history with the reason
  when there is none. Damaged downloads are not repaired with par2 yet; the
  recovery files are listed, switched off, and load only when needed.

- **Play while downloading.** Play in the download list's right-click menu,
  and a new Play button on a link in the phone app, open a video or song that
  is still downloading. The browser plays it in a tab of its own, and the
  phone hands it to a player app. KnightLoader then fetches that file in order
  from the point being played, with the beginning and the end first, since
  players look for a file's index there, while everything else downloads as
  usual. For a torrent, the pieces just ahead of the player come first, also
  from a web seed; a direct download moves one of its connections to the part
  being played. The player in a download's details can jump ahead now too. A jump waits until
  that part has arrived, for up to a minute and a half per read. Once playback
  stops or the file is complete, the download goes back to its usual order. In
  a torrent of several files, Play opens the largest video or song among the
  files it fetches, and a torrent without any gets no Play. A download that
  stopped halfway has to run again before it plays. On the phone this needs a
  direct connection to the instance, because a player app cannot go through
  the relay. Restarting KnightLoader no longer waits for a player that still
  has a file open.

- **One file from several sources.** With "Use several sources for one file"
  on under Settings, Downloads, a file is split across up to three further
  sources KnightLoader can get for it: the same link unlocked by a second debrid
  account, and the spare copies the list keeps from other hosters. Each source
  gets the connections set for one download, and when one stops part way the
  others fetch its share. A source joins only if it reports the same size and
  sends the same bytes at sample points in the file. It is off by default,
  because it helps only when a service caps one link or one connection, and
  every extra unlock uses that account's traffic. A download paused before a
  restart carries on from its own link alone, with the connections set for one
  download. A link that answers only KnightLoader's own agent gets further
  sources too, and when a file stays with its own link, the log says why.

- **Torrents can be tied to one network interface.** Settings, Torrents has a
  Network interface field that lists the interfaces the system has, such as
  `wg0` or `tun0` from a VPN. Peers, trackers and the DHT of the built-in
  client then use only that interface, and while it is missing or down the
  client sends and receives nothing, a kill switch like qBittorrent's. The
  torrents wait without failing, the Overview's Torrents card says they are on
  hold, and they carry on once the interface is back. A change applies to
  running torrents at once. Torrents a debrid service fetches are not
  affected. The default stays Any interface.

- **Stream from your debrid accounts through rclone.** The new debrid drive
  shows what is on your TorBox, Real-Debrid, AllDebrid, Premiumize.me and
  Debrid-Link accounts as a read-only WebDAV share at `/dav/`, with a folder
  per account and one per download. Mount it with rclone and Plex or Jellyfin
  stream from the service without anything being downloaded first. A file is
  unlocked only when something reads it, and every read asks for the part it
  needs, so seeking works. MKV, AVI, MOV, TS and other common video and audio
  files go out with their real content type, which some players go by. The
  drive is off until you switch it on under
  Settings, Accounts, which also shows the address and an rclone configuration
  to copy, and it opens only to an API token that can read. Listings are kept
  for five minutes unless you set another interval. The manual has a new page
  on mounting it for Plex or Jellyfin on Unraid and with Docker.

- The browser extension can take over downloads. Switched on in its options, a
  download that fits your rules (file types, minimum size, sites to leave
  alone) goes to your default instance with your cookies for that site, so
  downloads behind a login work. Hold Alt, Shift or Ctrl while clicking to
  keep one in the browser. If the hand-over fails, or the instance holds the
  link back as already downloaded or filtered, the browser keeps it.

- The browser extension can list the video and audio a page plays, HLS and
  DASH playlists included, and send any of them from the popup, with the page
  it played on.

- `POST /api/links` takes `source` and, for a single link, the browser's
  `Cookie`, `Referer` and `User-Agent` in `headers`. They stay in memory for
  that download only, never reach a log, and go when it finishes. `file` and
  `name` mark that link as a file the browser was downloading, so it is
  fetched as a plain file, never handed to yt-dlp, and saved under the
  browser's name.

- **The browser extension watches the clipboard.** Switch it on in the
  extension's options and every link you copy goes to your default instance
  while the browser is open, with no KnightLoader tab needed. Only the links
  leave the browser. When you switch a watch on, in the extension or in the
  web interface, KnightLoader asks your group who else is watching, names that
  device and offers to switch it off there or keep both. An instance turns
  away a link it already has, so with both sending to the same instance
  nothing is downloaded twice.
- **The desktop app watches the clipboard in the background.** The watch keeps
  running while the window is hidden in the tray, sends only the links, and
  can send to this instance or to a paired one such as a NAS. On Linux under
  Wayland it needs wl-clipboard and a compositor with data-control. The
  desktop app keeps its instance id across restarts, so it is listed once.
- **Notifications from the Android app, also while it is closed.** A captcha
  waiting for an answer, a finished download or package and a failed download
  show up as notifications. With "Stay connected", on by default, a quiet
  background service keeps watching every saved instance, also after a reboot
  or an update of the app. It needs no Google services, so the same app works
  on phones with and without them. Settings, Notifications has a switch per
  kind.

### Fixed

- **Trackers stopped hearing from torrents once one was removed.** After any
  torrent left the built-in client, the trackers got no more regular announces
  for the other torrents until a new one was added, so their peer lists went
  stale. Private torrents rely on these announces. The fault was in the torrent
  library and is fixed in KnightLoader's copy of it, which also tells the
  trackers the torrents stopped and closes its tracker sockets when the client
  shuts down.

- **A torrent removed and added again quickly fell silent.** When a torrent
  came back before its trackers had been told it stopped, through a restart or
  an Undo, it sent them no more announces and got no peers from them. It now
  announces as a new torrent.

- **A magnet removed while it waited for its file list stayed in the torrent
  client.** It kept announcing to its trackers and held its sockets, and so did
  a magnet whose wait ran out. While one was left over, the client never became
  idle, so a new listening port did not take effect. Such a magnet now leaves
  the client.

- **HTTP trackers were not told when KnightLoader shut down.** UDP trackers got
  their stopped announce, but the one for HTTP trackers went through the
  speed limiter's local proxy, which had already closed, and was lost. The
  proxy now closes after the torrent client.

- **The torrent client opened a piece completion database it never used.** It
  tried to create the file in its working folder, which in the container is
  not writable, so every start of the client logged a warning.

- A file name from a dropped crawljob (`filename=`) or from
  `POST /api/tasks/options` is shortened the same way as a rename. A name too
  long for the disk used to leave the file under its old name with an error.
  A rename that succeeds also clears the error an earlier failed rename left on
  the download. A long name is cut between characters and keeps its
  extension.
- **A download restarted after it finished gets a new finish time,** so the
  list, the history and the retention count from the second download.

- **An unreachable server was reported as "HTTP 502".** When a plain HTTP
  link pointed at a server that was down or did not exist, the error showed
  the 502 that KnightLoader's own speed limiter answered with. It now shows
  why the connection failed, for example that it was refused.

- **After an automatic retry, a download showed 0 bytes loaded although its
  bytes were still on disk.** The retry keeps those bytes, and the row now
  keeps counting them.

- **A settings import warned that archive passwords were missing on a box
  that never had any.** An export without passwords now records how many
  archive passwords it left out, and the import warns only when that number is
  above zero. Exports from earlier versions still warn whenever they say they
  left passwords out.

- **Remove with files left empty files behind,** such as the empty
  .description file yt-dlp writes for a video without a description. A
  download that finished empty now takes its empty file with it.

- **Remove with files could delete another download's file.** If you deleted
  a finished file by hand and a download from another link then finished
  under the same name, removing the first row with its files took the second
  one's file. The file now stays as long as another row has it.

- `POST /api/accounts/label` no longer switches off an account whose on/off
  switch had never been touched.

- **Fewer failed icon loads in the browser console.** For a host that cannot
  have a site icon, such as an IP address, a local name like nas.local, a
  torrent or a task id, the web UI shows the letter tile at once instead of
  asking the instance four times. A host the instance found no icon for is
  asked once and no longer shows up as a failed load, and neither does an
  icon the instance is still fetching. Leaving a page before its live
  connection is up no longer logs a WebSocket warning.
- **Hoster icons also show up at the end of a long list.** On an instance that
  has fetched few icons so far, the hoster list behind Add an account on the
  Accounts page asks for a few hundred at once, and the instance works through
  them eight at a time, which takes minutes. The page gave up on an icon after
  about 40 seconds, and the hoster kept its first letter until the list was
  opened again. It now keeps asking for up to ten minutes, waits as long as the
  instance asks, and asks a little less often each time.
- **A download paused before a restart carries on at once.** Started again
  after the restart, it waited about ten seconds before it fetched anything.
- **A download that is running when KnightLoader restarts carries on where it
  stopped.** Only a download paused before a restart kept its place. One still
  running started again from the first byte, or from where it was last
  paused. KnightLoader now pauses running downloads as it shuts down and,
  after the restart, picks them up from the bytes on disk, as long as the
  server still sends the file in parts.

## [1.7.0] - 2026-10-04

### Added

- **The duplicate check knows the download history.** A link this instance
  has already downloaded, whether the same URL or the same file under the
  mirror policy, goes to the rejected links with the name and date of that
  download, so a feed or a second paste no longer fetches a file twice.
  Restore adds it anyway. The check is on by default and has a switch under
  Settings > Link collector > Copies of the same file. A magnet is recognised
  by its info hash, whatever name and trackers it carries, so it also matches
  the same torrent downloaded earlier from a .torrent file, and the other way
  round. The list matches them the same way, so a magnet and an uploaded
  .torrent of one torrent no longer both stay in the collector, whichever was
  added first. A link restored past the filter or a banned tracker is still
  checked against the history, and a mirror of a link the history rejected
  says so instead of claiming it is already in the list. Names are compared as
  the files were saved, so a mirror whose name holds a colon or a control
  character still counts.
- **RSDF and CCF files open without JDownloader.** KnightLoader reads `.rsdf`
  and `.ccf` (CCF 0.7 to 1.0, 3.0 and 5.0) itself, whether they are uploaded,
  dropped on the page or left in the watched folder. Every program that reads
  these formats has their keys built in, so nothing is borrowed. A file that
  will not open here still goes to the JDownloader backend, and the log says
  which of the two opened it. A `.dlc` goes to JDownloader as before, because
  its key is only handed out to registered clients.
- **A test captcha.** Settings, Captcha has a button that sends a captcha
  KnightLoader draws itself. It arrives in the captcha window, the phone app
  and at the event targets the way a hoster's captcha does, with the same
  countdown, and the answer comes back as right or wrong. A second button,
  shown while a captcha account is enabled with a key, sends it to the captcha
  accounts as well, which charge for it. The first button never does.
- **The Android app takes shared links.** KnightLoader appears in Android's
  share sheet. A link or text shared from YouTube, a browser or any other app
  goes to the collector of the instance you tap, and the title the app sent
  names the package. A text file shared from a file manager is read for its
  links, so a .txt with a list of links works too. If the file is empty or
  KnightLoader can't read it, the app says so. You tap even with only one
  instance paired, so no other app can send links to your server on its own.
  Other files are not offered, because the relay does not forward container
  and torrent uploads.
- **Move over from JDownloader.** Settings, General has a card that reads a
  JDownloader 2 cfg folder, uploaded as a zip or given as a path on the
  server, and takes over the hoster and debrid accounts, the Packagizer and
  link filter rules, the archive passwords, the download folder and the open
  download list. A preview lists every item with a switch before anything is
  written, and names what cannot come over and why: Real-Debrid and
  Debrid-Link, for which JDownloader keeps no API key, rules that test
  something KnightLoader rules cannot, finished links and links from a
  protected container. The links wait in the collector and nothing starts.
  JDownloader's folder is only read. See
  [Moving over from JDownloader](docs/from-jdownloader.md).

- **MyDebrid.** KnightLoader talks to MyDebrid itself, with the username and
  password of your MyDebrid account. It reads which hosters MyDebrid supports,
  how many connections each one allows and which have used up their daily
  allowance, and the Accounts page shows the plan and when it runs out.
  MyDebrid does not take torrents.
- **ParleyPort on the Apps page.** The "On a server" card offers
  [ParleyPort](https://github.com/junkerderprovinz/parleyport), the relay you
  can run yourself, next to Unraid, Docker and the source code, in the web
  interface and in the phone app. A click copies the command that starts it.

- **Torrents through Linksnappy.** Like TorBox, Real-Debrid, AllDebrid,
  Premiumize.me and Debrid-Link, Linksnappy can fetch magnet links and
  `.torrent` files in place of the built-in torrent client. Rank it above
  "Built-in torrent client" on the Accounts page and it takes them; the files
  then come here over HTTP, one at a time. With "Send only cached torrents to
  the debrid service" on, KnightLoader asks Linksnappy directly whether it has
  the torrent cached. A torrent the account already has is fetched from there
  and never deleted. Linksnappy has no list of your downloads to read, so there
  is no import from that account.
  ([#61](https://github.com/junkerderprovinz/knightloader/issues/61))

- Store pictures for Google Play and F-Droid: five dark screenshots of the app in a drawn phone under a caption, and a feature graphic, in German and English. `mobile/store/render.mjs` builds them from the captures in `mobile/store/captures`.

### Changed

- **The README shows each way to run KnightLoader in a picture of its own:**
  the desktop app, the server in a browser, the Android app and the browser
  extension, followed by the pages of the web interface.

- **The store description names the default relay and the captcha widgets.**
  It says that the developer runs parleyport.halleluja.design, that the app
  follows a ParleyPort relay of your own when you scan the QR code, and that
  answering a captcha loads reCAPTCHA, hCaptcha or Cloudflare Turnstile in a
  web view.

- **The phone app follows an instance's own relay.** An instance set to its
  own relay puts that relay's address in the QR code beside the twelve words,
  on a line under them, and the app pairs there when it scans the code. The
  app takes the address only if it starts with `wss://`. Typed words still pair
  on the project relay, and on the project relay the code is the twelve words
  alone, as before. An older app refuses a code that names a relay, because it
  counts thirteen words.
- **The phone app sends nothing unencrypted.** It no longer allows plain HTTP
  at all. A connection saved by address before 1.5.0 that points at an
  `http://` address says it has to be added again with the twelve words,
  instead of failing with a network error.
- **The README invites testers.** The warning not to install KnightLoader is
  gone, and the README links to the bug report form instead.
- **The README names the logo's licence.** The logo is licensed under AGPL-3.0-only
  like the code, and the KnightLoader name and logo stay trademarks, so a fork
  needs a name and logo of its own.

- **The Apps page follows the README's order.** The server or desktop app
  comes first, then the phone app and the browser extension, with the
  bookmarklet last, and the phone app's own list puts the server before the
  desktop app.

- **The relay is ParleyPort.** The project relay moved into its own project,
  and instances, the phone app and the browser extension dial it at
  `parleyport.halleluja.design`. The old address keeps answering for a while,
  so installations that have not updated stay connected. The Own relay card
  copies the command that starts ParleyPort, and the docs name it and its
  `PARLEYPORT_DOMAIN` setting.

- **KnightLoader talks to every debrid service itself.** The debrid card no
  longer lists multihosters reached through JDownloader, and the hoster login
  picker no longer offers them. LeechAll has no public API and its login asks
  for a captcha, so KnightLoader has no client for it.
- **Captcha solvers are called captcha accounts.** The Accounts page, the
  captcha settings, the captcha window and the phone app use the one name in
  every language, and the captcha card adds one with the same Add an account
  button as the cards above it.

- **An instance without a password answers only on names it knows**: IP
  addresses, `localhost`, names without a dot, `.local`, `.lan`, `.home.arpa`
  and `.internal` names, its host name and the domains under Known domains.
  Anything else gets 421, so a web page cannot drive it through DNS rebinding.
  A domain is learned after a sign-in, never from a plain read. A valid API
  token passes on any name.
- **Sessions:** changing or removing the password signs out every other
  browser, and signing out revokes that cookie, also across a restart.
- **Sign-in:** the attempt limit counts before it checks, so parallel guesses
  meet it too. Showing the phrase and changing the password share that limit,
  and passkey sign-ins can no longer push out a passkey being set up.
- **Limits:** every JSON body has a ceiling (64 KiB on the routes open without
  sign-in), and the instance and the relay drop connections that send no
  header within 10 seconds or sit idle for a minute.
- **A read-only token** no longer sees event target secrets, feed addresses or
  the end-of-queue program.
- **Relay and pairing:** a member's name, address and kind come only from a
  seal that opens, member ids must be 40 hex characters, a relay this instance
  serves admits its own phrase group, its handshake limit counts the caller a
  local proxy names, and a direct call on the LAN is read and checked before it
  takes a slot.
- **Crawls and feeds** reach no address further inside the network than the
  one entered; a feed's entries stay at the feed's own scope.
- **Hoster and debrid passwords** are stripped from transport errors, so they
  stay out of logs, task rows and the diagnostics bundle.
- **`settings.json`, `accounts.json` and the key file** are written through a
  temporary file. A file that cannot be read is kept as a dated copy instead
  of being replaced, and the start report names an unreadable settings file.
- **Single-stream archives** (gz, bz2, xz) unpack to a bounded size.

### Fixed

- **Pausing or removing an FTP or SFTP download works after an account
  change.** Saving an account, switching one on or off, the host-list refresh
  and a yt-dlp update all rebuild the download backends, and the one for your
  own servers then forgot the transfers it was running. A pause or a removal
  did not stop them, and a resume or an undo started a second transfer into
  the same part file, which left a damaged file. A rebuild now keeps the
  running transfers.
- **Links to servers that hang up on a HEAD request show their size.**
  Hetzner's speed-test mirrors close the connection on every HEAD request, so
  the collector listed their links without a size. The link check now asks
  such a server for the first byte instead.
- **The login for your own server can be added on the Accounts page.** The
  help said to add an account for an FTP, SFTP or WebDAV server, but the
  Accounts page had nowhere to put one, so it could only be stored through the
  API. The Own servers card now takes the server's hostname with a username and
  password, and a link pasted into the hostname field is cut down to the
  hostname. The field doesn't take a name that can't be a hostname, such as
  one with a space.
- **A download paused before a restart carries on where it stopped.** After a
  restart, KnightLoader no longer knew how far a paused HTTP download had got,
  so resuming it deleted the file and fetched it again from the first byte. It
  now picks up from the bytes already on disk, as long as the server still
  sends the same file in parts. A server that can only send the whole file is
  asked for all of it again, and the old file is deleted first. This also works
  for servers that hang up on a browser's user agent, Hetzner's speed-test
  mirrors among them. If the server can't be reached or answers with an error
  when you resume, the bytes stay on disk and the next try picks up from them.
- **A server that hangs up on a browser's user agent no longer fails the
  download.** Some servers, Hetzner's speed-test mirrors among them, close the
  connection at once when a download program sends a browser's user agent,
  and the download failed with a bare "EOF". KnightLoader now asks such a
  server once more with its own user agent and keeps it for the rest of the
  download. A server that closes the connection either way gets an error that
  says so.
- **FTP, SFTP and WebDAV links are found in what you paste.** The link
  scanner looked only for http, https and magnet links, and Click'n'Load took
  only http and https, so the paste box, uploaded link lists, the
  download-client endpoint and Click'n'Load dropped every ftp://, ftps://,
  sftp://, webdav:// and webdavs:// link without saying so. These links now
  reach the account for your own server.
- **FTPS downloads work with vsftpd, ProFTPD and FileZilla Server.** These
  servers accept a data connection only when it resumes the TLS session of the
  login. KnightLoader opened a new one, so every ftps:// link to such a server
  failed with "425 Cannot secure data connection".
- **A password in a link to your own server is not saved.** A link like
  sftp://name:password@host was refused only after it had been added, so the
  password stayed in the task list, the database and the log in plain text.
  The link is now turned away before anything keeps it, and the skipped links
  show it with the password masked.
- **A long line of links is read quickly.** Links pasted on one line with
  spaces between them took time that grew with the square of the line's
  length, close to a minute for 8,000 links. Such a line now takes a fraction
  of a second.
- **A link in a text file in a watched folder loses the punctuation around
  it.** A `.txt` was split at spaces only, so a link at the end of a sentence
  kept its full stop or comma and failed, and a link in brackets was not found
  at all. Text files are now read the way the paste box reads them.
- **A download running when KnightLoader stops comes back queued.** Shutting
  down pauses every transfer, and now and then that pause was saved before the
  database closed. The download then came back paused, and starting the queue
  did not resume it.
- **Adding a downloaded link again leaves the finished copy alone.** When you
  added a link you had already downloaded and gave it no package name, the new
  copy's name check moved the finished copy into the new package, although its
  file stayed in the old folder. Moving the new copy by hand did the same. Only
  the rows of one yt-dlp link move together now.
- **A link's size survives a restart.** The collector showed the size a link
  check found but did not save it, so after a restart the link read as 0 bytes
  and mirrors could not be matched on their size.
- **Removing or restarting a moved download leaves other files alone.** When
  KnightLoader renamed a finished download, delivered it out of the working
  folder or moved it with its package's renamed folder, the backend that
  fetched it could still have it on record at the old place. Removing the
  download with its files, or restarting it, then deleted whatever had landed
  there since, which could be another download's file. KnightLoader now
  deletes the moved file where it is and leaves the old place alone.
- **Downloads from your own server delete only their own files.** An FTP or
  SFTP download saved as "film (2).mkv" because "film.mkv" was already there
  deleted "film.mkv" when you removed it with its files, and left its own file
  behind. Removing or restarting one of them also deleted the part file of
  another download of the same name that was still arriving. Two of them
  running into one folder at once wrote into the same part file and mixed
  their bytes, and when two finished at the same moment one could overwrite
  the other. Each download now has its own part file and deletes only the file
  it saved, and a moved one is deleted where it is now.
- **Paused FTP and SFTP downloads resume only their own bytes after a
  restart.** Two paused downloads with the same name, from two folders on one
  server, could swap part files when KnightLoader restarted. Whichever started
  again first carried on from the other's bytes and finished as a file holding
  both, and the other started over. Each part file now has its download's id
  in its name, so a download only ever picks up its own. Removing a paused one
  with its files also deletes its part file after a restart. Removing one
  without its files keeps its part file, so Undo carries on where the download
  stopped instead of starting over. A part file left by an older version is not
  picked up, and that download starts from the beginning.
- **Removing a finished download with its files after a restart deletes the
  file when the server sent no size.** Without a size, KnightLoader could not
  tell after a restart that the file on disk was the one the download wrote, so
  it left it there. It now compares the file with the number of bytes the
  download finished with.
- **Removing a video download with its files deletes the video.** yt-dlp
  never told KnightLoader which file it wrote or how large the file was once
  video and audio were merged, so a finished video stayed on disk when it was
  removed with its files. KnightLoader now records the merged file and its
  size, deletes it with the download, and shows the whole size on the row.
- **Removing an unfinished media download with its files deletes what it
  wrote.** A yt-dlp download that was still running or paused kept its .part
  and .ytdl files, its fragments and its info file on disk after a removal
  with files. KnightLoader now stops yt-dlp, waits for it to exit and deletes
  them. This also works for a row brought back with Undo and then removed with
  its files, and after KnightLoader restarts. A file that another download
  wrote too, such as the info file the video and audio rows of one link share,
  is left for that download. When yt-dlp records through ffmpeg, as it does for
  a live stream, a pause or a removal now stops ffmpeg too. ffmpeg used to keep
  recording on its own, after a removal with files into the deleted file, and
  the removal waited until ffmpeg was done.
- **Pausing or removing a media download works after an account change.**
  Saving an account, switching JDownloader on or updating yt-dlp set up yt-dlp
  again, and KnightLoader lost track of a download that was already running: a
  pause or a removal did nothing, and the download finished without a row.
  KnightLoader now keeps the same yt-dlp backend and only points it at the new
  binary.
- **Thumbnail, subtitle and description rows take their file with them.**
  Removed with their files, these rows left the .jpg, .srt or .description
  behind, and a video or audio row left its .nfo. KnightLoader now records the
  file each of these rows wrote, names the row after that file and deletes the
  file with the row. The video and audio rows of a link share one .nfo, which
  goes when the second of them is removed. A subtitle row with several
  languages records the file of each language and deletes all of them, except
  a file another row still has.
- **Add links in the Android app says why a send failed.** When the request
  never reached the instance, or a relay connection had to be added again, the
  screen said only "Could not send the links." The reason follows it now, with
  "Server:" in front only when the server sent it.
- **A control character in a link no longer ends up in a file name.** A tab,
  escape or NUL from the link's path was written into the name as it was, and
  a NUL made the download fail. Such characters become spaces now.

- **Linksnappy fetches links under a hoster's other domains.** Linksnappy
  names some hosters by a domain their links rarely use, such as mega.co.nz
  for Mega and ddl.to for DDownload, and lists rg.to apart from Rapidgator.
  KnightLoader matched only the names on the list, so a mega.nz, k2s.cc or
  rg.to link looked like one no debrid account covers, and with premium only
  switched on it waited for a premium account. Every debrid service now
  matches a hoster by all the domains KnightLoader knows for it. KnightLoader
  also logs in before it reads Linksnappy's list, as JDownloader does, and
  leaves out a hoster the account cannot download from.

- **The captcha accounts show their services' logos.** The marks for 2Captcha,
  Anti-Captcha, CapMonster Cloud, CapSolver, 9kw.eu and DeathByCaptcha ship
  with the page, because their sites give the instance no icon to fetch. 9kw.eu
  and CapSolver sit on a light plate so they stay visible in the dark theme.
- **Hoster icons no longer hold up the Accounts page.** An icon the instance
  had not fetched yet kept its request open while the hoster's site answered,
  for half a minute or longer when the site was down, and the browser queued
  the page's other requests behind a few of those. The instance answers at
  once and fetches the icon in the background, eight sites at a time, the page
  asks again a few seconds later, and a site without an icon is remembered
  across restarts. A hoster without an icon shows its first letter.

- Pausing or removing a task while its link resolves holds; the transfer no
  longer starts behind it. Pause and Resume leave finished and failed tasks
  alone.
- A multi-file torrent the built-in client had partly fetched keeps its
  progress after a restart instead of going to a debrid service.
- The end-of-queue action waits for files being checked or moved and for
  pending retries, and a change during its countdown takes effect.
- A package named `..` stays inside the download folder, and nested unpacking
  leaves archives that were in a reused folder alone.
- A failed or vanished TorBox web download ends the task, a changed hoster
  login reaches JDownloader, and 9kw error pages are not taken for answers.
- A torrent with no file selected is refused instead of fetching every file,
  and a range refetch no longer splices in bytes from a different file.
- The Windows desktop app records its log again.
- Schedules catch up after the computer slept, and a halt by hand no longer
  swallows the next resume window. A second update in one run on macOS keeps
  the running app.
- The quick-add page fills in the links and waits for Add.
- The browser extension keeps the phrase where web pages cannot read it, gives
  every session its own id, and handles relay frames in order.
- The web interface reports failed starts and row actions, keeps a newer
  colour pick made while a save was running, re-reads the label settings after
  an import, forgets a revealed phrase when the group changes, and puts the
  relay mode back after a failed save.

- The Chrome Web Store upload signs its token request with the service account key (`.github/scripts/google-token.sh`) instead of asking the IAM Credentials API, which needed that API and a token creator role.

- **Subtitles are saved as .srt when the site only has WebVTT.** A subtitle
  row showed .srt but kept the site's .vtt file when the site had no .srt, and
  the log said the download was saved under another name. KnightLoader now
  converts the subtitles to .srt. A subtitle row also follows the collision
  policy like any other download. It used to overwrite a .srt of the same name
  from another download, and the skip setting never caught it.
- **Stopped media downloads leave no zombie ffmpeg in the container.** Every
  pause or removal of a yt-dlp download that ran ffmpeg left a zombie process
  behind until the container restarted. The image now starts KnightLoader
  under tini, which reaps them.

### Changed (Android app)

- Buy Me a Coffee opens in the browser instead of an in-app web view, as F-Droid reviewers ask for author and donation pages. `CoffeeDonate.tsx` and its intro text are gone, and `mobile/PRIVACY.md` describes the button with the other links.

- The store listings call the app only KnightLoader, in every language.
- The fastlane metadata moved from `mobile/fastlane/` to `fastlane/` at the repository root, the only place F-Droid reads it from. `mobile/store/render.mjs` writes its pictures there.

- expo-camera is removed. With its barcode scanner switched off it still compiled against Google ML Kit and Play services, and F-Droid rejects an APK whose code names those classes. The scanner module declares the camera permission, the app asks through `PermissionsAndroid` and opens the app settings once Android stops asking. The release build fails when the APK names a `com.google.mlkit` or `com.google.android.gms` class, and `check-free-scanner.mjs` checks the lock file for expo-camera and ML Kit wrappers. `mobile/PRIVACY.md` describes the ZXing scanner, which sends nothing to anyone.
- An announce on the relay names a sibling only through a seal that opens. Without a seal, or with one that does not open, the app lists it under its bare id and ignores the name, deployment and client flag in the clear, as the server and the extension do.

## [1.6.0] - 2026-10-01

### Added

- **The browser extension in the Chrome Web Store and Edge Add-ons.** Chrome,
  Brave, Opera and Vivaldi install it from the
  [Chrome Web Store](https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf),
  Edge from
  [Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl).
  The README button, the buttons on Settings > Apps and the Android app open
  the listing, and the steps beside each button say what to press there.
  Firefox installs the downloaded add-on until its listing is up.
- **A Pairing page in Settings.** It opens with one sentence, connect all your instances with a 12-word
  phrase, and three numbered cards: generate a phrase once on one instance,
  press Enter phrase on every other one, done. Below them the phrase card
  offers two large tiles, **Generate phrase** and **Enter phrase**, each with a
  line saying what it does. Generate phrase shows the twelve words in a
  window beside the QR code for the Android app, with Copy next to Close, and
  the card says what to do on the next instance. Enter phrase opens a window
  with the word field, Close and Pair; its tile shows a pencil. Pressed by
  mistake, **Enter phrase** under "Already have a phrase?" leaves the empty
  group and opens that window. **Show phrase** opens the words in the same
  window as Generate phrase. The name this instance goes by in the group is
  set on the same page.
- **The field for the words takes a paste as it comes**: one word per line,
  numbered, or separated by commas. Twelve numbered slots fill as you type, a
  word that is not on the list is named with its position right away, and
  Pair stays off until all twelve are known words. The checksum still catches
  a mistyped or swapped word that is on the list. **Paste** beside Pair reads
  the clipboard into the field the same way; where the browser refuses, a
  line says to paste with Ctrl+V or a long press. The Android app's phrase
  field works the same way.
- **The badge says Paired only once somebody else is there**, another
  instance or the Android app. Before that it says New group right after
  generating the phrase, Searching in the first minute after joining, and
  Still alone after that. The server keeps when the instance joined its group
  and whether anyone came, and `GET /api/connect` reports both along with the
  members and the phones.
- **Still alone after a minute, the card says what to do** in two tiles side
  by side. **Nothing entered over there yet?** opens the window with the
  twelve words. **Generated a phrase over there too?** opens the window Enter
  phrase opens, and Pair there joins the other group in one step. Without a
  relay the card points out that the other instance may be on another
  network. The state badge ends the card's first line; how the relay is doing
  stays on the relay card. If the relay cannot be reached and nobody has
  joined, one line says so and **What to check** lists it: outgoing HTTPS on
  port 443 to relay.halleluja.design, a firewall or DNS filter, or for your
  own relay whether it runs and its address is right.
- **The phrase card lists the whole group**, one row each and all of one
  height: this instance, marked This instance, the other instances with
  Direct or Via relay, instances added by address, and every phone and
  browser extension. Each row says Connected or Not connected, and every row
  but this instance's has a **Remove** button, which asks first.
- **A phone or browser extension can be taken out of the group.** Removed on
  one instance, it is removed on every instance of the group, its calls get
  no answer from then on, and it drops its connections to the group. Entering
  the phrase there again brings it back as a new member. The app and the
  extension put their id inside every sealed call for this.
- **An instance can be taken out of the group** from another one. It leaves
  and forgets the phrase, and entering the phrase there again brings it back.
- **Every instance shows its address on the Instances page**, and Open goes
  there. An instance tells its group its first known domain, else its address
  on its network, in the announce members already send: sealed on the relay,
  signed on the local network and kept only from a member. A phone shows no
  address.
- **`-version` on the server and the relay** prints the version and the
  commit and exits without starting anything. The relay refuses any other
  flag or argument instead of starting with them, and its image is stamped
  with its commit as the server's is.
- **Instances of a group find each other on the local network without the
  relay.** A member tags its network announce with a MAC keyed from the
  phrase, which tells the others it belongs and tells nobody else anything.
  Members on one network call each other directly, sealed with the same key
  as over the relay, and the relay only carries what has to cross networks.
  **No relay** therefore means "only on this network".
- **The phone and the browser extension are on the Instances page.** Every
  Android app and extension that joined with the phrase gets a card with its
  name, Connected or Not connected and when it was last seen. A connected
  phone counts for the badge, so an instance whose only partner is the phone
  shows Paired. Every card carries the KnightLoader logo at the same height,
  and a badge beside its state says what it is: the Docker whale for the
  container, a screen for the desktop app, a phone for the Android app and a
  browser for the extension. A peer added by address that never said has
  none. Cards have no Remove; the pairing list does that.
- **A name for the phone.** Settings > This device in the Android app sets
  the name the phone goes by on every instance of its group. Left empty, it
  goes by the device model.
- **A default instance in the Android app**, marked with a star badge on its
  card. The app opens on it and takes its look and rainbow palette from it,
  whichever instance is open; the star in an instance makes that one the
  default, and a tap on a star says Default instance.
- **The Android app can be built by F-Droid** from source, with nothing of
  Google's in it.
- **A Torrents card on the Overview.** It shows how many torrents are leeching
  and how many seeding, the download and upload speed, what came in and went
  out today and in all, the overall ratio, and the three torrents uploading
  fastest with their ratio and the time left to the seed target. A click opens
  the Torrents card under Downloads. The card stays away while there is no
  torrent and while the torrent module is off. The totals are kept in
  `torrent-totals.json` in the data folder, so a restart keeps them, and an
  existing install starts from what its torrents on the list have already
  moved.
- **Four more captcha solvers: CapMonster Cloud, CapSolver, 9kw.eu and
  DeathByCaptcha.** CapMonster Cloud and CapSolver speak the Anti-Captcha API
  with their own task lists; 9kw.eu takes an API key and DeathByCaptcha its
  login. Every solver's key is checked against the service's balance before it
  is saved. What each one solves is listed under Captchas in the docs.
- **A torrent still downloading reads Leeching** (Leecht in German), the
  counterpart of Seeding, in its row, in the package header and in the Android
  app, and has a quick filter of its own. A plain download still reads
  Downloading, and so does a torrent a debrid service fetches.

### Changed

- **The Instances page shows the cards directly**, this one first and marked
  This instance, each Connected or Not connected with its live figures. While
  the page is open it asks every 20 seconds who is there. A **Pairing** button
  without an info bubble opens the Pairing page, and
  before there is a group it stands in the middle of the page with one line
  saying what pairing does. The module switch for the page is called
  Instances.
- **The Settings pages come in a new order**: General, Appearance, Modules,
  Accounts, Link collector, Downloads, Archives, Rules & categories, Network,
  then Pairing, Instances and Security, Resolvers, Torrents, Captcha,
  Automation, Shortcuts, Apps, Advanced, Health, Diagnostics and Help. An
  order you dragged yourself stays as it is.
- **Remote access is split into Pairing and Security.** Security holds the
  login password, the second factor, passkeys and API tokens. An old link to
  the pairing section on Remote access lands on the Pairing page.
- **Pairing works without a login password.** Without one, the phrase card
  says that anyone who can open this web interface can see the words and
  control every instance in the group, with a button to the Security page.
  The note can be closed and stays closed in that browser. With a password
  set, showing the words again asks for it.
- **Before there is a phrase the relay card says No group yet**, not Not
  connected, and adds that the relay connects as soon as this instance has a
  phrase: the relay key comes from the words.
- **The relay card starts with what a relay is for** and has a badge in its
  header: Connected, Not connected or No relay. The route picker uses filled
  glyphs, a cloud for the project relay, a house for your own relay and a
  crossed-out cloud for no relay. **Your own relay** names the two ways to run
  one, the KnightLoader Relay container or any instance of the group that can
  be reached from outside with **Serve as relay**. An address over plain
  `ws://` or `http://` is allowed, with a warning. **How does it work?** opens
  the route picture, what the relay sees next to what it never sees, and how
  the traffic is encrypted.
- **The Settings page tiles take the sidebar's colour** in light and dark,
  and hover as its rows do; the open page keeps the accent.
- **The quick settings window has a Close button** at its foot, like every
  other window, which hands the focus back to its square.
- **Existing groups keep working.** An instance that is already in a group
  counts as having joined at the update. If nobody else is reachable then, it
  shows Still alone after a minute.
- **The rows in Downloads and the link collector are as dense as
  JDownloader's.** A link or package row is 28 pixels tall instead of 48, so
  about 70 percent more of them fit on the screen. The badges, switches and
  twisties in a row are 24 pixels, and the font stays the same. **Row height**
  under Settings, Appearance switches between Compact, Medium (38 pixels) and
  Comfortable, the 48 pixels from before, and each browser keeps its own
  choice.
- **The Stop and Start badges on the Torrents card say why they are dimmed.**
  Stop is dimmed while no torrent in the card seeds or waits to seed, for
  example once all of them reached their seed target, and its bubble now says
  so; Start likewise while every torrent still seeds.
- **A package row has the same background as its links**, in every colour
  mode. The folder glyph and the bold name set it apart.
- **A torrent that is the only link in a package of its own name is drawn as
  the package header**, so one click on its twisty shows its files. Before,
  the package and the torrent were two folders of the same name, one inside
  the other. A package with more links keeps the torrent as a row inside it.
- **Captcha solver keys are on the Accounts page**, in a section of their own
  next to the debrid and hoster accounts, where a key is added, checked,
  changed, switched off or removed. Settings, Captcha keeps the order the
  solvers are tried in and when they start. Keys stored before stay where
  they are and keep working.

### Changed (Android app)

- **The QR scanner reads the camera's live frames** with ZXing, with focus
  and exposure measured on the middle of the frame, and finds a code in about
  a second, also on a bright screen. It replaces Google's ML Kit, which is
  not free software.
- **The package is `knightloader.halleluja.design`.** Android installs it
  next to an older copy; pair the new one, then remove the old one.
- **The release build runs R8** and the APK is about a fifth smaller.
- **The look options are dimmed** while the app follows its default
  instance; a press takes the look over on the phone and turns the following
  off. Problems sits above About, the star and the state badge sit at the end
  of each card, the phrase field and the word slots are larger, and the
  phrase page scrolls as a whole.

### Fixed

- **Cancel leaves the QR scanner with the first tap.**
- **A phone that has gone away no longer keeps a card nobody can remove.**

### Security

- **A relay cannot deliver a call again.** Every sealed call carries its
  request id and the time it was sealed, inside the seal. An instance runs
  each call once and only within two minutes of its own clock, over the relay
  and directly alike, and gives no answer to one it refuses. The Android app
  and the browser extension stamp their calls the same way, and a call
  without the stamp is refused, so the app, the extension and the instances
  have to be updated together.
- **A relay reads at most 4 KiB from a connection until its hello passes**,
  instead of 8 MiB. A name in a hello is cut to 200 bytes, so every real
  hello fits.

## [1.5.0] - 2026-09-29

### Added

- **Seeding what a debrid service fetched, in the built-in client or in
  qBittorrent.** With "Seed what the debrid service fetched" on under
  Settings, Torrents, a torrent the service fetched is seeded once all its
  files are here, which helps with cross-seeding. Nothing is downloaded for
  it: every file has to be there at its full size, and for a `.torrent` file
  every piece is checked too. A torrent that fails is not seeded, and its row
  says why. "Seed in" picks the built-in torrent client, which seeds under the
  seeding targets, or an external qBittorrent, where cross-seed or qui find it.
  qBittorrent gets the torrent through its Web UI with the files where they
  are and is told to skip its own check, so it has to reach the files at the
  same path. "Download folder in qBittorrent" maps the path when the two
  containers mount the download folder differently, and "Test connection"
  logs in and shows qBittorrent's version. ([#59](https://github.com/junkerderprovinz/knightloader/issues/59))
- **Only cached torrents to a debrid service, if you like.** With "Send only
  cached torrents to the debrid service" on under Settings, Torrents,
  KnightLoader asks the service first whether it has a torrent cached. One it
  has not goes on to the next service or the built-in torrent client, so a slow
  uncached torrent does not wait on the service. TorBox and Premiumize.me are
  asked directly. Real-Debrid, AllDebrid and Debrid-Link cannot be asked, so
  KnightLoader adds the torrent there, keeps it when the service has it ready
  within a few seconds, and otherwise deletes it there and moves on, with the
  reason in the task's log. ([#59](https://github.com/junkerderprovinz/knightloader/issues/59))
- **A debrid service that stands still hands the torrent on.** "Give up on a
  debrid service after" under Settings, Torrents deletes a torrent on the
  service once it has made no progress on it for that many minutes, 10 by
  default, and hands it to the next service or the built-in torrent client.
  Time in the service's queue and reading the magnet link count too. A
  download imported from the account and a torrent pinned to the service are
  left alone, and 0 turns it off. ([#59](https://github.com/junkerderprovinz/knightloader/issues/59))
- **Releases go to the stores on their own.** Once a release is out, the
  Stores workflow submits the extension to the Chrome Web Store, Edge Add-ons
  and Firefox Add-ons, and the Android app to Google Play. The extension goes
  only when something in it changed since the previous release, and the app
  likewise, so no store reviews a version that is the same as the last one.
  A store whose credentials are not set up yet is skipped.
- **An app bundle for Google Play.** Each release carries
  `knightloader-vX.Y.Z-android.aab` next to the APK, signed with the same key.
- **The other versions in the Android app.** Its settings have the web
  interface's Apps cards: the desktop app for Windows and Linux, each in x64
  and ARM64, and macOS; on a server, a Docker button that copies the
  `docker run` command and the source code as a ZIP; and the browser
  extension.
- **Unraid in the Android app and the README.** The app's "On a server" card
  and the README's download buttons have an Unraid button beside Docker. It
  stays dimmed and without a link until KnightLoader is listed in Community
  Applications.
- **The privacy policy in the Android app.** The About card in its settings
  links to it.

### Improved

- **Buy Me a Coffee in the app opens a window** with the appeal and the
  donation page, as the web interface does. PayPal still opens in the
  browser, since its wallet login needs a popup an embedded page does not
  open reliably.
- **The tray icon is called the icon in the notification area**, in every
  language: the module, its two switches (Close to the notification area,
  Minimise to the notification area) and the hints that mention it.
- **A torrent taken up again to seed never fetches.** After a restart, or when
  its files moved, a finished torrent with a file missing or cut short stops
  seeding with the reason on its row, rather than downloading it again.

### Fixed

- **The extension zip passes Edge Add-ons.** Edge refused the package because
  its manifest named background scripts next to the service worker, which
  only Firefox needs. Each release carries two zips:
  `knightloader-extension.zip` for Chrome, Edge and the other Chromium
  browsers without the Firefox parts, and `knightloader-extension-firefox.zip`
  for Firefox as it is in the repository.
- **The desktop app's JDownloader stays out of sight.** It opened its own
  window and its update dialogs, because on a desktop it was started without
  being told to run headless. It runs without a window now, as in
  the container. ([#58](https://github.com/junkerderprovinz/knightloader/issues/58))
- **The desktop app's window opens at once.** It waited until JDownloader
  answered, which on the first start takes minutes while JDownloader
  downloads and updates itself. JDownloader comes up in the background now
  and joins when it is ready. ([#58](https://github.com/junkerderprovinz/knightloader/issues/58))
- **No console windows on Windows.** Java, yt-dlp, ffmpeg, the tool checks
  and the programs set to run on events each opened an empty console window
  next to the desktop app.
- **Closing the desktop app stops its JDownloader.** It kept running without
  the app and held its port against the next start.
- **A torrent starts even with a single seeder.** The torrent library could
  miss its cue to ask a peer for pieces, or to send a piece a peer had asked
  for. A download with few peers then stayed at 0 bytes although a seeder was
  connected, for a minute or for good. The library is updated to the version
  that fixes it.
- **A torrent added to a debrid service at shutdown is still cleaned up.** If
  KnightLoader stopped while the service was answering the request to add a
  torrent, or just after, the job it made there was never saved. The next
  start found the job on the account, took it for one you had added yourself,
  and left it there once the download finished or was removed. Shutting down
  now waits for that answer, for up to eight seconds.
- **The app counts a single file as one.** The overview, an instance's card
  and a package said "1 files".
- **With one instance found, the app offers to add that instance.** The button
  read "Add all 1".
- **The app's About text says what the QR scanner sends.** The scanner is
  Google's and sends Google usage diagnostics when it scans a code, which
  "no telemetry" left out. The app itself still collects nothing.
- **An instance that comes back reads Connected again in the app.** The
  overview checked each instance once when it opened, so one that was
  restarting at that moment stayed "Not connected" until the app was
  restarted, while the figures beside the badge were already back.

## [1.4.0] - 2026-09-27

### Added

- **yt-dlp keeps itself up to date.** A few minutes after start and then once
  a day, KnightLoader asks GitHub for the newest yt-dlp. If it is newer than
  the one in use, KnightLoader downloads it, checks it against the release's
  checksum and makes sure it runs on the machine before switching to it. If
  any of that fails, the yt-dlp you have stays in use. The switch is Update
  yt-dlp once a day on the Tools card under Settings, Resolvers, and it is on
  from the start. It works in the container and in the desktop app, and it
  does not install yt-dlp on a machine that has none.
- **More spans for the downloaded volume, and one of your own.** The card on
  the Overview page offers 7 days, 30 days, 90 days, 12 months and all time,
  and a field under those steps takes any number of days up to 730 or months
  up to 120. Up to 92 days the chart draws a bar per day, and a longer span a
  bar per month. The card remembers the span and the split you picked.
  `GET /api/stats/volume` takes the span as `?span=`, such as `45d`, `6m` or
  `all`, and answers as before without it.
- **The container image is on Docker Hub too**, as
  `junkerderprovinz/knightloader`. `latest` there moves by the same rule as on
  GHCR, once the release is out.
- **A small window at the tray icon.** A click on KnightLoader's icon in the
  notification area or the menu bar opens it beside the icon. It shows the
  total speed, how many downloads are active, queued, done and failed, the
  captchas waiting, what is downloading right now and the latest downloads.
  One button stops or starts the queue, the other opens the main window. A
  double click on the icon opens the main window, and the menu opens on a
  right click. Drag its edges to make it larger or smaller; it opens at that
  size the next time.
- **The tray menu stops and starts the queue**, and its entries follow the
  language of the interface.

### Changed

- **One version number for everything.** The server, the desktop apps, the
  Android app and the browser extension are released together under one
  `vX.Y.Z` tag, and each release carries the APK and the extension zip next to
  the desktop downloads. The README's Android button and the App page in
  Settings download the app from there. The app and the extension no longer
  have releases of their own.
- **The README and the manual no longer warn against installing KnightLoader.**
- **The README's badges** add the lint run, the Docker Hub pulls and image
  size, the desktop app, the three download engines, the manual and the
  release downloads.
- **The desktop app is built on Wails 3 and uses its tray.** The tray came
  from a second library that also wanted the program's main thread on macOS,
  where a start could fail when both asked at once. On macOS and Linux the
  window loads the interface from a new address, so once after the update it
  forgets the language and look you chose and starts from your system's.
- **The Overview's Instances card shows each instance's name and state badge**,
  with the badge at the right edge. The speed beside it, a lone dash while
  nothing downloads, is gone.
- **The downloaded volume's selectors sit under the chart**, below the figures
  they choose.
- **The closed envelope on the About card's mail button sits in the middle of the button**, as GlimStone 3.0.1 draws it. It stood a little too low.
- **The browser extension asks for access to all websites only for
  Click'n'Load.** The install asks for no website access at all. Switching
  Click'n'Load on asks for it, and switching it off gives it back. A fresh
  install opens the options page with a card that asks in one click, and a
  refusal leaves the switch off with the reason under it. Sending a page, link,
  image or selection uses `activeTab`, the access to one tab that a click on
  the extension gives. If an update finds the access gone, the options page
  opens on that card; Chrome and Edge keep it.
- **The browser extension needs Firefox for Android 142 or later** there. On
  desktop Firefox it stays at 140.
- **The browser extension's instance cards say Connected and Not connected**,
  the words the web interface and the app use, instead of Online and Offline.

### Removed

- **The start and stop buttons on the browser extension's instance cards.**
  The extension catches and sends links; the queue is run from the web
  interface, the app and the desktop tray. A card still shows whether its
  instance is connected and what the queue is doing.

### Fixed

- **The desktop app's icon has no dark square behind the logo** in the
  taskbar, the Dock, the installer and the program file. In the taskbar and
  the notification area the logo is as tall as the icons beside it, and each
  size is drawn sharp for itself.
- **Downloads no longer race inside the download library.** Starting, pausing
  and showing progress at the same moment could read and change a download's
  state without a lock. The gopeed fork now keeps its task list and each
  task's state under their locks, always taken in the same order.

## [1.3.0] - 2026-09-27

### Added

- **The progress bar shows how far an archive has unpacked.** While an archive
  is being unpacked, the bar on each of its parts and on its package fills with
  the unpacking, as in JDownloader, and is striped so it does not look like a
  download. Once the archive is unpacked, the bar shows the finished download
  again. A failed unpacking leaves its bar red, where it stopped. The Android
  app shows the same, with the percentage on the package line, whether it is
  connected by address or with the phrase. Another instance's list shows it
  too, in the app and in the web interface, and asks that instance about its
  unpackings only while one of its archives waits or is being unpacked.
- **Stop and start seeding by hand.** In the Torrents card the right-click
  menu offers Stop seeding for a torrent that seeds and Start seeding for one
  that has stopped, for one torrent or a whole selection. Two buttons on the
  card's top edge, beside the fold, do the same for every torrent in the card.
  A torrent you stop stays stopped after a restart. One you start seeds to the
  seeding targets once more, counted from the moment you start it, so a
  torrent that had met them already does not stop straight away; with no
  targets set it seeds until you stop it. The Android app has the same on the
  Torrents part of its list and on each package in it. Scripts reach it
  through `POST /api/tasks/seeding/stop` and `POST /api/tasks/seeding/start`,
  which take a list of ids and a token with the control scope.
- **The phone app answers reCAPTCHA, hCaptcha and Cloudflare Turnstile on a
  connection made with the phrase.** The instance hands the captcha's page to
  the app over the relay, and the app shows it under the address of the
  hoster's page the captcha came from, so a captcha tied to the hoster's
  website runs as it would in a browser there. A connection saved by address
  works the same way. A Turnstile, which a browser tab cannot show, now waits
  for the phone app when Only when nobody is watching is on. If the captcha
  will not load on the phone, the app tells the instance, and the paid solvers
  take it straight away.
- **A Windows installer beside each zip.** It puts KnightLoader under Program
  Files for everyone on the computer and asks for an administrator once, while
  it installs. A page asks whether you want a Start menu entry and a desktop
  shortcut, and the next install starts from that answer. Your settings,
  accounts and private JDownloader in `%APPDATA%\KnightLoader` stay where they
  are, when installing and when uninstalling.
- **The desktop app keeps itself up to date.** It looks for a new release,
  downloads the zip for your system in the background and checks it against
  the release's `checksums.txt` before using it. The new version starts the
  next time you open KnightLoader, and a note in the corner says so as soon as
  it is ready. The switch is Update automatically on the General page of
  Settings, and it is on from the start. The installed copy is updated by a
  scheduled task called KnightLoader Update, once a day and shortly after the
  computer starts, whether KnightLoader is open or not. It runs as the system
  account, since nobody else may write to Program Files, logs to
  `%ProgramData%\KnightLoader\update.log`, and uninstalling removes it. A
  portable copy, and the app on macOS and Linux, update themselves a minute
  after they start and once a day after that. A copy in a folder you cannot
  write to stays as it is, and the log says why.
- **A torrent's files show under its row.** In the collector and in Downloads
  a torrent with more than one file opens like a package, with a row per file:
  its path inside the torrent, its size, how much of it is here and a switch.
  Switching files on or off while the torrent downloads changes what it
  fetches at once and keeps everything already downloaded. A magnet shows its
  files once the swarm has sent the list, and a finished torrent shows them
  without switches. The Android app lists them inside the torrent's card.
- **Finished and Torrents cards on the Downloads page.** A package whose links
  have all downloaded and whose archives are unpacked moves out of the download
  list into a Finished card. A finished torrent goes to a Torrents card instead
  and stays there, whether it still seeds or has stopped; the Status column
  says which. Downloading one of its links again puts the package straight
  back. Each card sorts, selects and folds on its own, and its link count sits
  in a badge beside its title. Search and quick filters apply to all three,
  with a new Seeding filter beside Finished. Both cards can be switched off
  under Settings, Downloads, and the Android app shows the same two parts.
- **The torrent upload limit works.** All torrents together upload no faster
  than the rate set under Settings, Torrents, while they download and while
  they seed, and a change reaches torrents that are already running. The limit
  is also in the quick settings, below the download speed limit.

### Changed

- **Remote access card in one row.** The phrase buttons and the three badges
  beside them sit on one line, and the warning about a missing password moves
  underneath.
- **Browser extension 1.2.0.** It follows GlimStone 3.0.0: the options page's
  About card uses the README's buttons, the popup's tabs carry the web
  interface's symbols, and Copy report answers at the button.
- Every KnightLoader release carries the browser extension it serves, as
  `knightloader-extension.zip`, and the README button downloads it from
  there. The separate `extension/latest` release is gone.
- The install steps behind each browser's extension button on Settings, Apps
  fit that browser: its own extensions page, where its Developer mode switch
  is (top right in Chrome, Opera and Vivaldi, the left column in Edge), and
  how a new extension gets onto its toolbar. Vivaldi has nothing to pin and
  shows the button in the address bar instead.
- An instance that answers is **Connected** and one that does not is **Not
  connected**, in the web interface and the Android app. The Overview's
  Instances card shows the same badge as the Instances page, and its two cards
  are the same height.
- **The App tab in Settings is called Apps.**
- **Premium only is called Allow free downloads.** The switch on the Accounts
  page is on while free downloads are allowed, the other way round from
  before, and your setting keeps its meaning. A category's choice for the same
  thing reads Inherit, Allowed or Blocked.
- The browser extension card has a button for each browser again: Chrome,
  Edge, Brave, Opera, Vivaldi and Firefox. The five Chromium browsers get the
  same ZIP.
- The bookmarklet is a button like the others on the Apps page. It is called
  KnightLoader, which is also the bookmark's name once it is dragged to the
  bar, and Copy beside it copies the code, on an address without HTTPS too.
  Under the pointer it lights up in the logo's gold with the logo in black,
  and the card explains how to set it up on a phone.
- The ARM64 builds of the desktop app are named Windows or Linux, with ARM64
  as the second line under the pointer like on every other download button.
- **GlimStone 3.0.0** in the web UI, the phone app and the browser extension.
  The link collector starts level with the sidebar like every other page. With
  Navigation labels set to On hover, a name opens at the pace of the motion
  level in the sidebar, the settings column and the crypto window's coin
  tiles: on Wild it slides in and overshoots a little, on Subtle it glides,
  and at Off it simply appears, instead of snapping open whatever the level.
- The version on the phone app and browser extension cards sits on the card's
  top edge, so every card on the Apps page starts its buttons the same
  distance below its title.
- The desktop app no longer has an Install now button or a switch that installs
  what a check finds and restarts right away. Updates come in the background
  and wait for the next start, so a running download is never cut off. Check
  automatically on startup is left on the container build, where it only
  reports a newer release.

### Fixed

- The fold buttons on the top edge of the Finished and Torrents cards are no
  longer cut off at the top. The list above them clipped half a button's
  height minus a few pixels, which left a title badge whole but not a button.
- KnightLoader no longer crashes when it is stopped within a moment of a
  torrent starting, as can happen when a restart resumes seeding and the
  container is stopped again at once.
- The DHT and PEX switches under Settings, Torrents reach ordinary torrents;
  they had no effect before. They take effect once no torrent is downloading,
  paused, or seeding, or after a restart, and so does a new port, which used
  to need a restart every time.
- Finished torrents seed again after KnightLoader restarts. Seeding stopped
  with the process, so after a restart or a container update a finished
  torrent never seeded again. Each start now picks such a torrent up where its
  files are. Its upload, ratio and seeding time carry over, so the seeding
  targets count all of its seeding. A torrent that reached a target stays
  stopped, and one whose files are gone is marked as done seeding rather than
  downloaded again. The qBittorrent door no longer tells Sonarr that a torrent
  a restart stopped is done seeding, and it reports the time a torrent really
  seeded.
- A bookmarklet dragged to the bookmarks bar by its logo arrives with its name
  and still runs. The drag used to take the picture instead of the link.
- Files KnightLoader downloads can be moved and deleted over an Unraid share.
  They landed as 0644 in 0755 folders, so the SMB account could only read
  them. The container takes `UMASK` as its umask at start, like linuxserver.io
  images, and with `UMASK=000` downloads, unpacked files and finished torrents
  come out 0666 in 0777 folders. `PUID` and `PGID` are still not read, and
  Diagnostics says whether `UMASK` took. JDownloader's folder with the hoster
  logins stays closed to other users.
- The desktop window gets live updates the way a browser tab does. It could
  never open the connection they arrive on, so the download and collector lists
  stayed empty, progress did not move and a new captcha prompt did not appear.
- The desktop app knows which release it is. It called itself `dev`, so Check
  for updates never found anything newer.
- The Windows installer's entry in the list of installed apps and the program's
  file details show the release's version instead of 1.0.0.
- The German pages of the Windows installer show their umlauts. The installer
  script was read in the system's code page, so "Startmenü" and "Verknüpfung"
  came out garbled.
- An update that lands while a virus scanner still holds the new program waits
  a moment for it instead of giving up until the next day.
- The macOS desktop build finishes again. The tray started while the build read
  the app's bindings and took the main thread from Wails.

## [1.2.0] - 2026-09-27

### Added

- **playmate.to videos download.** An embed link asks the site for its stream
  playlist and hands that to yt-dlp, so the video arrives under the page's title
  instead of the page's scripts and images.
- **A pasted stream playlist downloads the stream.** `.m3u8`, `.m3u` and `.mpd`
  links go to yt-dlp, and a playlist behind another name, such as a
  `master.txt`, is recognised by its first bytes once it arrives and handed to
  yt-dlp instead of being kept as a text file. A header profile's playlist goes
  the same way.
- **Errors say what went wrong and what to do, in the interface language.** A
  failed download or unpacking shows a short sentence and a next step in the web
  UI and the app, for example that a part of an archive is damaged and should be
  restarted or fetched from another mirror. The tool's own message stays in the
  row's bubble for a report. Rejected links, missing permissions and files, a
  host rule that excludes every backend and an unpacking folder that already
  exists each have their own wording.
- **A package shows when something in it failed.** A link that did not download
  or an archive that did not unpack marks its package header as failed, and
  while other links still run, the header counts the failures beside what is
  running.
- **Renaming a package moves its files.** A package can be renamed at any time.
  Finished and partial files move to the new folder, and downloads that are
  still running carry on there: the built-in engine, JDownloader, yt-dlp, FTP
  and SFTP, and torrents, which also keep seeding. A folder of unpacked files
  named after the package moves with it. While a part is being unpacked, moved
  into place or recorded from a live stream, the rename is refused with a
  message, and on Windows a folder with an open file stays as it was.
- **Single links can be disabled in the app.** Each link row has the power
  badge the package header already had.
- **The app has a translation ledger like the web UI.**
  `mobile/untranslated.json` lists every app text still in English, and CI fails
  on an English text the ledger does not name.
- **A magnet's file list is kept.** Removing a magnet with its files after a
  restart takes exactly its files and then its folder, as for a `.torrent`.
  Magnets that finished before this version still leave their folder.
- **Sonarr, Radarr and Prowlarr can hand torrents over through qBittorrent's
  API.** KnightLoader answers the part of qBittorrent's Web API they use at
  `/api/qbittorrent`, so the client's URL Base is `api/qbittorrent`. The
  password is one of this instance's API tokens, and Add and read is enough, as
  for the SABnzbd bridge. The username is not checked, though it cannot be
  empty; a login lasts an hour and ends with its token, and Sonarr's API Key
  field works as well. Torrents go through the normal intake
  like a pasted magnet, and each one is reported under its info hash. Sonarr
  only sees the torrents it handed over, and a torrent already in the list is
  refused, as qBittorrent refuses it. Sonarr's category is filed as the
  SABnzbd bridge files one, below. A download reads as
  finished only once every file is on disk and unpacked, and Sonarr can remove
  it after the import once nothing seeds it any more and it has reached the
  seed limit its indexer asked for. The same switch as the SABnzbd bridge opens it,
  and it is off by default. The manual's Getting links in page has the setup
  for both.
- **A hoster can have its own backend, and free downloads can wait for an
  account.** A row under Per-host exceptions on the Network settings page names
  the backend asked first for that hoster and switches off the ones it must
  never go to. A download pinned to a backend still goes there, and a paused
  one on a backend switched off since moves when you resume it. With Premium
  only on the Accounts page, a hoster link that only JDownloader's
  free mode could fetch waits in the queue as "Waiting for a premium account"
  instead of starting, and the collector shows that before you start it. It
  starts by itself once you add a login for that hoster or a debrid service
  that carries it. A category can switch this on or off for its own links.
- **Programs on events, and a desktop app that stays awake while it
  downloads.** The Automation page can start a program of yours when a download
  finishes or fails, a package is complete or an archive has been unpacked,
  like pyLoad's external scripts. It runs without a shell and gets the event as
  placeholders in its arguments and as `KL_FILE`, `KL_FOLDER` and six more
  environment variables, with a time limit and a limit on runs at once per
  program; the exit code and the output go into the log. The desktop app keeps
  the computer from sleeping while a download runs and while its files are
  checked, unpacked or moved, and lets it sleep once nothing is left to do, a
  switch that is on by default, also on the Modules page, and has no effect in
  the container.
- **Torrents can skip files by rule and find more trackers.** The Torrents
  page has a file selection: a minimum file size and regular expressions for
  files to fetch and files to skip, so samples, `.nfo` and `.exe` files stay
  out. It picks the files of a magnet once its file list arrives, and of a
  `.torrent` added without touching its file list; that list now opens with
  its choice ticked. A category can carry its own file selection instead. What
  you tick yourself always wins. Extra trackers, typed in or taken from a
  public list fetched at most once a day, are added to magnets and to
  `.torrent` files not marked private; a magnet counts as private only when its
  own tracker address carries a passkey. A torrent that announces to a banned
  tracker is rejected and waits in the collector with the reason.
- **An `.nzb` is fetched from Usenet through TorBox or Premiumize.me.** One
  from Sonarr or Radarr, the upload button or the watched folder goes to your
  TorBox account, or to Premiumize.me when there is no TorBox account, TorBox
  turns it down or TorBox is not taking new ones for the moment. Once the
  service has fetched and unpacked it, its files download here like any other
  link, folders inside the release included. Sonarr's queue shows the job at
  the service's progress, and its history names the folder to import from.
  TorBox takes 60 NZBs an hour per key; without Premiumize.me the ones over
  that wait until TorBox takes files again, and a download TorBox queues for a
  free slot is followed until it starts. An `.nzb` also waits, instead of
  failing, while Premiumize.me is out of fair-use points or transfer slots. An `.nzb` may be up to 64 MB. The
  status strip counts the ones still at the service, and one the service gives
  up on is listed with the links that were not added. Without an account that
  can take it, a real `.nzb` is refused with that reason. It is not read for
  links, since the only address in one is its XML namespace. The category
  Sonarr or Radarr sends to either bridge is now a KnightLoader category: a
  grab is filed in the one of the same name, created with its own folder
  inside the download folder the first time, and the SABnzbd bridge offers
  Sonarr's and Radarr's own defaults, `tv` and `movies`, so their connection
  test passes on a fresh install. The
  watched folder also takes `.torrent`, `.magnet`, `.dlc`, `.ccf`, `.rsdf` and
  `.nzb` files; one nothing here can open stays in the folder with the reason
  in the log, and an `.nzb` left there is taken once an account is added.
- **A manual at [junkerderprovinz.github.io/knightloader](https://junkerderprovinz.github.io/knightloader/).**
  Installing, what it does, configuration, getting links in, Click'n'Load,
  connecting instances and where files land, built from `docs/` with MkDocs
  and published on every change. The README keeps the overview, the
  comparison, the screenshots and a quick start, and its download row gains a
  Docs button after Source. The comparison table marks each cell with ✅, ⚠️ or
  ❌ like the other repositories' tables.
- **Browser extension 1.1.0 goes to the browser stores**: the Chrome Web
  Store, Microsoft Edge Add-ons and Firefox Add-ons. Once the add-on is listed
  on Firefox Add-ons, every extension tag is submitted there for review, and
  Firefox installs and updates it from the listing. Until then the README's
  Firefox button says "coming soon".
- **KnightLoader runs under a path behind a reverse proxy.** Set
  `KL_BASE_PATH=/kl` and it serves the interface and the API at
  `https://example.com/kl/`. A proxy that strips the prefix and sends
  `X-Forwarded-Prefix` needs no setting at all. Links, redirects, the session
  cookie, the live connection, the installed web app, the bookmarklet, the
  Sonarr and metrics hints and the addresses on the Remote access page carry
  the path. The Click'n'Load bridge and other instances accept an address
  that has one, and so does the relay address on the instances and in the
  phone app: one whose path does not end in `/connect` gets `/relay/connect`
  after it, as a bare host always did. The self-test's path check reports the
  prefix instead of failing on it. At the root nothing changes.
- **2Captcha and Anti-Captcha solve reCAPTCHA and Turnstile too, and can wait
  while you watch.** reCAPTCHA v2 (invisible as well), v3 and Enterprise go to
  the solvers as the task types each service documents, and so does Cloudflare
  Turnstile once JDownloader hands one out. Neither service takes hCaptcha any
  more, so an hCaptcha stays in the captcha window. A captcha is sent to the
  paid solvers once at most, a restart included: the next solver in the order
  gets it only when the one before turned it down without taking it. A solver
  that took it and sent no answer may bill it anyway, so it goes to nobody
  else, and the captcha window says so. The window also says which solver is
  working on a captcha and why one declined. A new switch on the Captcha page,
  Only when nobody is watching, holds the solvers back while KnightLoader is
  open in the foreground in a browser tab, the desktop app or the phone app,
  or another app keeps reading its captcha list, and hands over once you
  switch away or a wait you set runs out. They wait only for a captcha the one
  watching can answer: a Cloudflare Turnstile goes to them at once, the phone
  app holds them back only for pictures and clicks (and for reCAPTCHA and
  hCaptcha on a connection saved by address), and a window whose reCAPTCHA or
  hCaptcha does not load lets them start.
- **Captchas can be answered in the Android app.** A card on an instance's
  downloads, a count on its overview card and a banner over the open screen
  say when one is waiting, and the Captchas screen answers picture and click
  captchas. reCAPTCHA and hCaptcha open in the instance's own widget page only
  on a connection saved by address in an earlier build; on one made with the
  twelve words their card points to the web UI, and Cancel still skips them.
  The banner also says when a captcha timed out or was answered elsewhere,
  and the card says which paid solver is working on one. The
  relay carries the captcha list, answers and skips to the app, and
  `/api/queue/counters` counts what is waiting, so the overview downloads no
  pictures. The app watches the instance it has open while it is in front: a
  captcha that came in while it was in the background is announced when it
  returns, unless Android closed it meanwhile. There are no notifications.
- **Torrents through a debrid service.** TorBox, Real-Debrid, AllDebrid,
  Premiumize.me and Debrid-Link can fetch magnet links and `.torrent` files in
  place of the built-in torrent client, the way rdt-client does: the service downloads
  the torrent, and the files come here over HTTP through the engine. A cached
  torrent arrives at full speed, with no seeding and no open port. The
  priority order on the Accounts page decides between a service and the
  built-in torrent client, a declined torrent moves on to the next of them, and the
  row shows the service's progress while it fetches. The files ticked by
  hand, or else the Torrents page's file selection, decide what is fetched
  there too. A failed file or a restart carries on with the service's copy
  and the files already here. A finished torrent is deleted on the service
  unless the Torrents page says to keep it. A torrent from a private tracker
  stays with the built-in torrent client, so its passkey never reaches a
  service. A torrent the account already holds is fetched from there and
  never deleted.
- **Import from the debrid account.** What you add on the website of TorBox,
  Real-Debrid, AllDebrid, Premiumize.me or Debrid-Link can come into
  KnightLoader by itself, like rdt-client's automatic import. Each account on
  the Accounts page has an Import switch, off by default. KnightLoader reads
  the account's list once a minute and puts each new torrent, and at TorBox
  and Premiumize.me each web and usenet download too, into the link collector,
  from where it is fetched off that account instead of being added again.
  Nothing comes in twice, a restart included, and nothing KnightLoader added
  itself comes in at all. The services do not say who added a download, so
  the switch is for an account no other app uses. Removing such a download
  here deletes it on the service once its undo has run out, unless the
  Torrents page keeps downloads there.
- **A download's backend can be chosen in its properties.** The Properties
  panel has a Backend dropdown with the services that can take every selected
  link, and Automatic, which leaves the choice to the priority order on the
  Accounts page. A paused download pinned to another service moves there when
  you resume it and starts from the beginning.
- **Every module this build runs has a switch on the Modules page.** JDownloader,
  yt-dlp, torrents, captchas, event scripts, outbound connections, peer
  instances, the Packagizer and the link filter can be switched off like the
  modules that already could. Most modules' own settings pages carry the same
  switch, and flipping either one moves the other straight away, in other open
  tabs too; JDownloader is switched on the Modules page only. A link whose
  backend is switched off waits in the queue as "Module switched off" instead
  of going out as a plain download, which would save the hoster's web page. If a debrid service carries the host, it takes the link
  over. A link that points straight at a file still goes to the direct
  download. Each row also links to the page its module is set up on.
- **Twelve more debrid services, spoken to directly**: BestDebrid, CocoLeech,
  CoolDebrid, DebridItalia, Deepbrid, FakirDebrid, Mega-Debrid, MultiUp,
  NeoDebrid, ProLeech, RPNet and Zevera. They used to work only as a login
  handed to JDownloader. Each has its host list, its account details on the
  accounts page and a key check before saving, and the form names the fields
  the service asks for, such as ProLeech's API user and key. Video sites such
  as YouTube stay with yt-dlp even where a service lists them.
- **Each connected hoster login is a row of its own on the priority card.**
  Where it sits against a debrid service that carries the same host decides
  which of the two gets those links. A login you add after arranging the order
  starts right below JDownloader, which is where its links go.
- **The video and audio rows of a yt-dlp link pick with two dropdowns each.**
  The video row picks a format, a container and codec the site offers, and
  beside it a quality, the resolution and the frame rate where tracks differ
  in it. Together they name one track, which keeps its own container and is
  not converted, where it used to be a height merged into mkv. The audio row
  lists the formats the source has, plus Auto for its best track, then under
  "Convert to" the formats it lacks, which yt-dlp converts to with ffmpeg.
  Beside it are the bitrates of the chosen format. The variant defaults on the
  yt-dlp page and the gear on a package in the collector offer the same two
  pairs, and a new link from that host starts with them.
- **hCaptcha challenges can be solved in KnightLoader.** JDownloader's
  hCaptcha challenges showed "This captcha cannot be shown here." and waited
  until they timed out. They now open hCaptcha's own widget, and the answer
  goes back to JDownloader the same way a reCAPTCHA answer does. A plain
  reCAPTCHA v2 got the same message unless it was an Enterprise or invisible
  one; it opens now too, and an invisible one starts by itself. Both widgets
  use the interface language. When a widget cannot load, because a blocker
  stops it or because the hoster tied its key to its own website, the captcha
  window says so instead of showing an empty box.
- **The folder picker can create folders.** "New folder" under the list makes
  an empty folder inside the one shown and opens it, so "Use this folder" takes
  it. A name no folder can have, such as one with a slash in it or a Windows
  device name like CON, is refused with the reason. Every folder field has the
  picker now: the working folder, the folder in a download's options and
  properties, a Packagizer rule's "Download folder" and the folder settings on
  the Advanced page joined the fields that already had it. For a download on a peer
  instance the field stays a plain box, since the picker would show this
  machine's disk.
- **Schedules can be suspended for a while** without changing them: for an
  hour, for three hours, until midnight or until you switch them back on.
  Meanwhile the queue follows your own settings, and when the time is up the
  schedules apply again by themselves. A restart does not end the suspension.
  The schedule status card shows it and can end it.
- **More in the quick settings**: the end-of-queue action, quiet mode, "Start
  added links immediately", suspending the schedules and "Reconnect now". Each
  row is the control from its own settings page and changes the same value, so
  both places show the same thing. "Reconnect now" is greyed out while no
  reconnect is set up or the module is switched off; its (i) says which, and a
  badge below leads to the page that changes it. The button on the Network page
  is called "Reconnect now" as well.
- **A Packagizer rule can say where the unpacked files go.** The rule editor
  has a "Move the unpacked files to" field with the folder chooser, next to
  "Extract automatically". For the links the rule matches it takes the place
  of the setting of that name on the Archives page, and variables work in it.
  Rules could carry this before, but only an imported rule set could set it.
- **Settings with a fixed set of values are a menu on the Advanced page.**
  What happens when unpacked files collide, what becomes of an archive, file
  name collisions, mirrors, duplicates, offline links, the trust level for
  files already on disk and what a restart resumes each offer their values by
  the names their own page uses. They were free text fields, and a typo was
  saved as the default without a word.
- **A field in the quick settings sets how far back the head bar's speed curve
  reaches**, from 10 seconds to an hour. It carries the name the Overview gives
  its own curve's window, shows seconds below a minute and minutes from there,
  and both speed curves label their time axis the same way. Up to two minutes
  the curve draws a sample a second, beyond that one every ten seconds, which
  is how the server records them.
- **Links and packages can be renamed from the right-click menu or with F2.**
  A finished file on this machine is renamed on disk at once, and a running
  download takes the new name when it finishes. A renamed package's folder
  follows the name only while nothing in the package has started. The window
  says so beforehand, as it does for a file that cannot be renamed at all: a
  torrent, a JDownloader download, one part of a multi-volume archive, or a
  file being unpacked. A refusal it cannot see coming, such as a part of an
  archive nothing has unpacked yet, is shown in your language as well.
- **A package can be paused and switched off from its right-click menu.**
  Pause, Resume, Switch off, Switch on, Hold and Release on a package header
  act on every link in the package, including rows a filter hides.
- **The README compares KnightLoader with JDownloader 2, pyLoad and
  rdt-client.** A table under the Overview sets the four side by side, one row
  for each thing people choose a download manager by, such as debrid services,
  torrents, captchas or a phone app. The text below it says where the others
  are ahead, pyLoad's own hoster plugins and JDownloader's Usenet support among
  them. JDownloader's entry in the License row says that a few of its parts
  are closed source and names its sources.
- **The desktop app for ARM64 on Windows and Linux.** Every release has
  Windows and Linux builds for ARM64 next to the x64 ones; the macOS build is
  still universal. The desktop card on the App tab gives the build that fits
  the computer when the browser says which one that is, and x64 when it does
  not. Buttons next to the tiles give the other architecture. In the README
  the Windows and Linux buttons say x64 and each has an ARM64 part of its own.
  An installed ARM64 app updates to the ARM64 build of the next release, and
  on Windows on ARM it fetches yt-dlp's own ARM64 build.
- **API tokens carry rights.** A token can read, add, control or administer,
  in any mix, picked as Full access, Add and read, Read only or Custom when it
  is made, and the token list shows what each one may do. Add and read is
  enough for Sonarr and Radarr, whose key travels in the address. A call a
  token has no right to gets a 403 that names the missing right, and every
  route in `GET /api/help` lists the right it needs. Picking the folder a
  download goes to needs Admin, and the Modules page warns when no token can do
  what the Sonarr bridge or `/api/metrics` needs. Tokens made before this keep
  every right, and so do browser sessions, siblings on the relay and paired
  instances.
- **Download buttons in the README** for the desktop apps, the container, the
  Android app and the browser extension. Each points at the newest build, so a
  release does not need a README edit.
- **A container image of KnightLoader itself.** Every release tag publishes
  `ghcr.io/junkerderprovinz/knightloader` for amd64 and arm64, beside the relay
  image.
- **The desktop zips also carry a name without the version**, because
  `/releases/latest/download/` needs a name that stays the same from one release
  to the next. `checksums.txt` lists both names.
- **A standing release each for the app and the extension.** A new app or
  extension release also copies its file to `mobile/latest` as
  `knightloader-android.apk`, or to `extension/latest` as
  `knightloader-extension.zip`, which is where the README buttons lead.

### Fixed

- **A page whose player nothing supports fails with a reason.** JDownloader no
  longer downloads such a page's scripts and images as the download, the HTTP
  fallback no longer keeps its HTML, and files JDownloader already fetched for
  it are deleted. A page on which JDownloader finds nothing at all fails within
  seconds instead of after 15 minutes.
- **A captcha that failed to load and then loads takes back its failure mark.**
  The report names the captcha whose widget failed, not the next one, and the
  app reports its own load failure on a direct connection.
- **A magnet can no longer land in a foreign folder with its real name.** A
  magnet whose real name is already taken is refused before it writes, and a
  torrent's files stay inside its own folder.
- **A permission problem no longer reads as a network error.**
- **Sonarr and Radarr no longer delete other downloads after an import.** The
  SABnzbd door told them a grab lived in its category's folder, or in the
  download folder itself, whenever packages had no subfolder of their own or a
  Packagizer rule chose the folder. After importing, Sonarr and Radarr delete
  the folder their download client names, so one finished episode could take
  every other grab in that category with it. Every grab through the SABnzbd or
  qBittorrent door now gets a folder of its own, named after the release, and
  that folder is what the door reports. Grabs from before the update report no
  folder, so Sonarr asks for a manual import instead of deleting anything.
- **AllDebrid errors no longer show your API key.** A timeout or a DNS failure
  printed the whole request address, key included, into the download's error,
  where anyone who could read the list saw it. The key is now sent in a
  header.
- **The end-of-queue command and the reconnect program stop when their time is
  up.** A command that left something running in the background, such as
  `nohup rclone sync ... &`, kept KnightLoader waiting for it, and a shutdown
  could hang on it. Both now run like event programs: in a process group of
  their own that is ended as a whole, with a batch file's arguments quoted for
  cmd.exe, and without KnightLoader's own `KL_` variables, which hold service
  keys. A reconnect program gets the run's "Seconds to keep checking" to
  finish. Passwords are taken out of the command's output before it is
  shortened for the log, and when the command cannot start, the reason is kept
  with the run.
- **A program path ending in a dot or a space is still treated as a batch
  file.** Windows ignores those trailing characters, so `hook.bat.` ran as a
  batch file but skipped the quoting that keeps a download's name from being
  read as a command.
- **Enter starts a new line in every list box.** The boxes for crawl include and
  exclude, archive passwords, known domains, the end-of-queue command's
  arguments and a connection's filter removed empty lines as you typed, so the
  line Enter had just started vanished at once.
- **The skipped-links card explains everything it lists.** Its (i) only covered
  links that were already in the list, although failed `.nzb` files,
  containers and playlists that gave no links, and watch-folder files that
  could not be read land there too.
- **Event targets no longer offer "Manual".** Nothing ever sends that event to a
  target, so a target set to it never fired.
- **The reason a link was rejected is shown in your language.** The link
  filter's reason, in the collector and in a download's details, was an
  English sentence from the server.
- **Removing a torrent after it stopped seeding works.** When the last torrent
  reached its seed target, the torrent library closed its client, and removing
  a torrent after that crashed halfway: the download left the list, but its
  files and its database row stayed. Sonarr and Radarr remove torrents exactly
  this way after an import.
- **Two torrents with the same name no longer share a folder.** The second one
  goes into a folder with `.1` after the name, and removing a torrent with its
  files deletes only the files it downloaded and the folders left empty.
  Before, removing one of two same-named torrents deleted both.
- **A removed download stays removed.** A change that was still being saved
  when the download was removed, such as the reason it waits in a stopped queue
  or the result of a link check, wrote the download back to the database. It
  was then in the list again after the next restart.
- **A download no longer falls back to an older state.** Two changes to the
  same download that were saved at almost the same time could land in the
  wrong order. The list then showed the older state, and after a restart the
  download came back with it.
- **The bookmarklet can be dragged to the bookmarks bar again.** The link on
  the App page had been replaced with one that only raised an error, so a
  bookmark made from it did nothing. Copying its code worked all along.
- **Unpacking an archive again clears its last failure from the row.** The red
  error under its first file used to stay until the new attempt ended, next to
  a status that said it was unpacking.
- **A debrid download reaches the speed limit within seconds.** With a speed
  limit set, a download from a debrid service or TorBox started at 16 KB/s and
  took two to three minutes to reach full speed. It fell back to 16 KB/s
  whenever the next file was still being unlocked. A download running on its
  own now gets the whole limit straight away. When the built-in engine and
  JDownloader download at the same time, each gets its share within a few
  seconds. One that waits for a captcha hands its share back on the next
  update, three seconds later. One whose server sends less than its share
  leaves the rest to the other, and at most a tenth of the limit goes unused.

- **A low speed limit no longer makes downloads crawl.** The limiter charged
  every read for 32 KB, however little arrived, so under a low limit a
  connection could wait longer for its turn than the download engine waits for
  an encrypted connection to be set up. Downloads then kept reconnecting and
  moved a few KB/s for minutes. The limiter now charges for what arrives and
  passes a new connection's first bytes on at once.

- **A server that stops answering no longer holds a download at 0 B/s.** A
  download server that took a request and then sent nothing kept the download
  waiting until somebody paused it. After two minutes of silence the
  connection is now closed, and the download asks for the rest of the file
  again, keeping what it already has. A plain HTTP download whose server went
  quiet right after its headers is asked for again as well.

- **Links no longer wait in JDownloader's free mode while a debrid service can
  fetch them.** A link kept the backend it was given when it was added or on an
  earlier try, even when that was JDownloader at a moment no debrid service
  could take the host. It then sat at a captcha in free mode, across restarts,
  while TorBox or Debrid-Link would have fetched it at once. A link that has not
  loaded any bytes now goes to the highest-ranked debrid service that can take
  it when it starts, and JDownloader drops the package it still held for it, so
  the file is not fetched twice. A link a service has just turned down only
  moves further down the priority order. If the accounts below it are benched,
  it waits for them rather than going back to the service that turned it down
  and looping. yt-dlp's rows and torrents keep their backend.
- **A download that runs again shows no old retry date.** A restarted link, or
  one that started again after a failure, kept the date its retry had been due
  on its row, weeks later in some cases.
- **JDownloader takes back a link an earlier try left in its list.** Before a
  download goes to JDownloader again, the package the earlier try left in
  JDownloader's download list is removed, since JDownloader's duplicate check
  could hold the new link back while it was there. A package that already
  loaded bytes is continued instead of added a second time. The JDownloader
  that KnightLoader starts itself no longer asks what to do with a link it
  already has, a link it found offline, or a part of an archive whose other
  parts it has not seen. Nobody can answer those questions in a JDownloader
  without a window. It now adds the duplicate and the archive part to its
  download list and keeps the offline link back.
- **A link JDownloader finds offline fails at once.** The download says the
  hoster reports the file offline, and a mirror of the same file, if you kept
  one, takes over straight away. Before, it waited 15 minutes and then
  reported that the link never reached JDownloader's download list.
- **TorBox switching off one site no longer takes it away from the others.**
  When TorBox answers that a site is temporarily disabled, as it did for
  rapidgator, links to that site go to the next service for 15 minutes, and
  TorBox keeps fetching every other site. A link no other service carries
  waits and goes back to TorBox after those 15 minutes. Before, TorBox was
  benched for every site, for 15 minutes up to six hours.
- **TorBox errors no longer show your API key.** When TorBox refused to hand
  out a download link, or never answered the request for one, the task row and
  the log quoted the full request address, key included. They now name the
  request without it.
- **A retried debrid or TorBox download is written under its own name again.**
  After KnightLoader restarted, an interrupted download left its half-written
  file behind, and the next attempt was saved beside it as "name (1).rar",
  then "(2)" and "(3)". Unpacking then read the leftover and failed with "bad
  block header". A download now remembers the file it writes, and the next
  attempt deletes that file first, as long as no other download claims it and
  it is still the size the download was writing. The same goes for direct
  downloads. When a download moves from one debrid service to the next, the
  first service lets go of it before the second starts, so the new transfer
  is no longer stopped, or saved as "name (1)", because of the old one.

- **A download with part of its file missing is no longer marked finished.**
  When a debrid or TorBox link stopped working part way through, the download
  engine skipped the part it could not fetch and reported the download as
  finished, and the file only showed up as a damaged archive when it was
  unpacked. KnightLoader now checks a finished download against its size and
  fetches the missing part again, from a fresh link where the service can hand
  one out. If that does not work either, the download fails and says how much
  of the file is missing.

- **Debrid, TorBox and WebDAV downloads land in the folder the list shows.**
  They were saved to the downloads folder in KnightLoader's data folder,
  whatever the category, the per-package subfolder or the download folder
  setting said, and never went through the working folder. They now go where
  a direct download goes, and the collision policy applies to them as well.

- **A download saved under another name is used from where it was saved.**
  When a file that belongs to something else already had the name, the
  download is still saved beside it. Unpacking, the checksum, a rename rule,
  the move out of the working folder and playing or saving the file from the
  list now take the downloaded file instead of the one that was in the way. The
  download's log says which name it got. If you rename such a file back to the
  download's own name by hand, it is found there as well.

- **Removing a download with its files works after a restart.** The file
  stayed on disk when the download had started before KnightLoader last
  restarted.

- **A multi-volume archive with a part in the wrong place is not unpacked from
  the wrong file.** When a part had to be saved under another name or into
  another folder, unpacking stops and names the file it would have read and
  the file that was downloaded, instead of failing as if the archive were
  damaged. Once the part is moved to where the message says, unpacking works.

- **An unpacking error names the part it failed in.** "bad block header" and
  the other errors from inside a RAR set start with the name of the volume
  that was open, so a broken part among forty can be found.

- **RAR archives with encrypted contents try the saved passwords.** An archive
  packed with `rar -p` keeps its file names readable, and it failed with
  "archived files encrypted, password required" without trying a single
  password or showing "Needs a password". It goes through the passwords now
  like any other encrypted archive. A wrong password for an archive whose names
  are encrypted too no longer ends the list before the right one, and a file a
  wrong password had started is removed before the next one is tried.

- **A failed unpacking takes its folder with it.** The folder named after the
  archive stayed behind with empty subfolders in it, which looked like an
  extraction that had worked.

- **A failed unpacking shows how far it got.** Its row kept the byte count of
  the last progress update before the failure.

- **"Delete" and "Move to trash" for the archive reach RAR sets.** The volumes
  of a RAR set stayed where they were after unpacking, whatever the setting
  said. They are deleted or moved to the trash now, as zip and 7z archives
  were.

- **Click'n'Load works in the desktop app.** It never started a listener
  there, while the Modules page said it listened on 127.0.0.1:9666. It listens
  the way the server does now, and `KL_CNL` means the same in both. Where
  nothing listens, the Modules page says so instead of naming an address.

- **A new script starts with what it can use.** Its first lines named a
  sandbox API that was "still being finished" and a Help section that does not
  exist. They list `log`, `notify`, `trigger` and `queue` now, and the
  objects an event brings along, such as `task` or `pkg`.

- **A folder field keeps what you typed.** A watch folder, "Unpack to" folder
  or "Move the unpacked files to" folder that was not a full path was emptied
  on save, so typing "C:" and pausing cleared the field. Such a folder is
  refused instead: the reason shows under the field, the stored folder stays,
  and your other changes still save. A save that comes back while you are
  still typing no longer replaces the text in the field. This holds for every
  text field in the settings, a category's name and the reconnect password
  included. A password or command that comes back masked no longer empties its
  field while you type.

- **A refused setting is no longer sent again and again.** Picking a reconnect
  method before the IP check URL was filled in, or adding a connection before
  its host, was refused and then sent again about every 600 ms, each time with
  an error message. A refused change now waits for your next edit, and the
  reason shows once, under the field it is about: the IP check URL, the
  reconnect program, a connection, a category, a feed, an event target, a rule
  or a row on the Advanced page. The rest of your changes still save. A stored
  setting that no longer passes the check, such as a reconnect switched back on
  after its check URL was cleared, no longer blocks saves on other pages.

- **A module switch no longer brings back a value you replaced or deleted.**
  After the watch folder, feed subscriptions, event targets or schedules had
  been switched off and on once, the switch still kept its old copy. If you
  later emptied the list or the folder by hand, the Add button or the folder
  field disappeared and only the switch was left, and it put the old value
  back. Event targets that were all switched off could even be replaced by the
  old list. The switch now drops its copy once it has brought the value back,
  and it never replaces anything set up since. A value set while the module was
  switched off, on the Advanced page, by a settings import or through the API,
  takes the copy's place too, so clearing it again leaves nothing to bring back.

- **Escape closes only the window on top.** In the folder chooser opened from a
  download's options, it closed the options too. A captcha that arrived while
  the chooser was open was skipped by the Escape meant for the chooser. Escape
  on an (i) closes its bubble first and the window only on the next press, in
  the web interface and in the extension's windows.

- **A captcha no longer takes the focus from the window you are typing in.**
  Its answer box took the focus the moment it arrived, even under the folder
  chooser or the command palette. It takes it only when the captcha window is
  the top one.

- **A refused button keeps the keyboard focus.** A button that shook after a
  refusal, such as Save in a download's properties, the passkey and second
  factor buttons or a link's on/off switch, was drawn anew to shake again, and
  the focus fell back to the top of the page.

- **An instance that refuses this one says "Refused"** next to its name, with
  the reason and what to do about it in its (i), instead of the whole paragraph
  in the badge.

- **The folder chooser opens for a folder made only of placeholders**, such as
  `<jd:packagename>/x`. On Windows it refused such a folder as not a full path.
  It opens where an empty field would, as on Linux, and puts the placeholders
  back after the folder you pick.

- **Dragging a rainbow colour in the extension keeps every step.** Two steps of
  the drag could overlap, and the later one wrote the earlier colour back.

- **A name with a dollar sign shows as typed in messages.** A saved view,
  passkey, script, package or file called "AT$&T" or "$$$ deals" came out as
  "AT{name}T" or "$$ deals" in the sentence around it. This affected the web
  UI, the phone app and the browser extension.

- **A database upgrade cut short no longer keeps KnightLoader from starting.**
  Each upgrade step and the note of how far the upgrade got are written
  together, so a crash between them cannot make a step run a second time on the
  next start, where it failed and the app stopped. A new install sets up its
  database in one go.

- **Alias domains count as the filehoster they belong to.** A link to rg.to,
  ul.to, k2s.cc, ddl.to or one of 1fichier's other domains was not recognised
  as a filehoster, so the direct download could take it and save the landing
  page. These links go where rapidgator.net and the others go, and a hoster
  login covers its alias domains too.

- **Links to a filehoster go to JDownloader's free mode, however the priority
  order is arranged.** Any drag on the card saved the direct download above
  JDownloader, and from then on a filehoster link without an account went out
  as a plain download, which usually saves the hoster's landing page. The
  direct download and the HTTP fallback leave every host that JDownloader, one
  of your debrid accounts or the built-in hoster list knows as a filehoster,
  and every video site while yt-dlp is switched on, wherever they stand in the
  order. yt-dlp leaves
  the filehosters too. Header profiles and your own FTP, SFTP and WebDAV servers
  left the card, since each takes only the links it was set up for, and they
  go ahead of every row.

- **"Wait before confirming automatically" waits.** The delay was saved and
  never read, so every batch confirmed the moment it arrived. A batch now counts
  down in the status strip, where the stop button leaves its links in the
  collector. Each batch has its own countdown, links you confirm or remove in
  the meantime are left alone, and a new delay also applies to countdowns that
  are already running. A countdown cut short by a restart carries on after it.

- **A watch-folder job with `enabled=false` stays parked.** It used to be
  confirmed before it was parked, and the folder's options could arrive after
  the download had started.

- **The audio row of a video link reaches the download list.** Only the video
  row moved when a batch was confirmed, and the duplicate check took the other
  rows of the same link for copies of it. Now the whole family moves together,
  and the download list shows which variant, quality and format each row
  fetches.

- **YouTube links show their size in the collector.** A merged download counts
  the video and the audio together, a track only on HLS counts its estimate,
  and the size follows every change of format or quality, also after a
  restart.

- **Unticking a variant in a host's preset hides its rows at once**, for links
  already in the collector as well, and ticking it again brings them back with
  their own picks. The phone app hides them too.

- **Far more hosters show their icon.** The fetch gave up after four tries,
  so a site that declares several large icons it does not have never got to
  its working favicon. It also read encoded paths literally, skipped the
  `www.` address and plain http, refused SVG icons and trusted a wrong content
  type. An icon fetched once is also read back from disk after a restart. The
  check that keeps icon requests out of the local network runs on the address
  being connected, so a DNS answer that changes in between cannot get past it.

- **A header profile takes the links of its own site before a debrid service
  does.** Since header profiles left the priority card, a debrid service that
  carries the same host came first, and nothing on the card could change that.

- **A debrid unlock that runs out of time shows as an error.** After two
  minutes without an answer the link stayed at "unlocking via …" for good.

- **A debrid link paused while it is being unlocked stays paused.** Pausing,
  resuming and pausing again in quick succession could leave the second unlock
  out of reach, and a pause that came just as the service answered still
  started the download. The same holds for TorBox, where a link paused or
  removed while TorBox was preparing it also ended as a failed download.

- **Saving the proxy or torrent settings while downloads run is safe.** Both
  wrote to the configuration the download engine was reading at that moment.

- **The action for an idle queue arms when it is switched on while nothing is
  downloading**, also when the save arrives during one of the controller's
  checks. Such a save could be spent on the settings from before it.

- **A new schedule stays open for editing.** The page saved it a moment after
  it was added and closed the row while reloading.

- **Dragging a settings tile no longer opens its page on release**, and Escape
  puts the old order back on screen as well as in storage.

- **Dragging a package that holds a finished file shows where it will land.**
  The preview kept the package where it was and moved the finished file to the
  top of it, while the drop put the package where the pointer was.

- **Browser extension 1.1.0: a tooltip no longer stays up after a click.**
  Focus opens a tooltip only after keyboard input now, so Cancel in the
  "leave the group" window, which hands focus back to the bin, no longer leaves
  the bin's tooltip standing where the pointer is not. The tooltip engine
  follows GlimStone 2.6.0.

- **A schedule's day presets and times look like controls again.** Inside the
  grey editor the presets' track and the start and end fields had the editor's
  own colour, so the presets read as plain words and the times as plain text.
  Every selector's track now has a colour of its own on any ground, and the
  time fields are fields, with a clock.

- **The APK tile on Settings > App downloads the app version the
  card shows.** The number came from `mobile/app.json`, but the tile opened the
  list of all releases, where the newest app can be another version. The tile
  now fetches the APK of exactly that release. A check ties the number and the
  file to `app.json`, CI checks the built page whenever `app.json` changes, and
  a test ties the extension's number to the manifest in the zip the server
  hands out.
- **The speed graph's time axis reads the right way round in Arabic, Hebrew and
  Persian.** "-60s" and "0s" had swapped ends while the curve had not, and the
  top of the scale showed its unit before the number.
- **More of the interface mirrors in Arabic, Hebrew and Persian.** The badges on
  "Connect instances and remote access" no longer cover the sentence above the
  steps. The total download speed, a download's size, an instance's speed and
  the top of the downloaded volume scale keep the number before its unit.
  Switches, number and password fields, menus, toasts and the other notices
  sit on the correct side.
- **Every figure keeps its order in Arabic, Hebrew and Persian.** A size,
  speed, bitrate, duration, date, percentage or count inside a sentence could
  trade places with its unit or with the words around it: the Accounts page
  showed "GB 0,1 >", a bitrate read "kbit/s 128" and a size "GiB 2.7". They
  all keep their order now, in the web interface and in the phone app.
  The smallest allowance reads "< 0.1 GB" in every language, where it had a
  decimal comma.
- **A portrait video offers the qualities it has.** yt-dlp names a video
  filmed upright by its shorter side, so a 1080x1920 track is 1080p. The
  quality menu went by the height instead: it offered 1440p down to 144p for
  such a video, and "Up to 1080p" downloaded a 480p track. Qualities, caps and
  tracks follow yt-dlp's names now, so the menu lists 1080p down to 144p and a
  cap downloads the quality it names. A track picked earlier takes its new
  name when the link is checked again, and until then the menu lists it in
  order of resolution instead of at the end.
- **A video row set to "Custom format string" no longer shows another file's
  size.** The row showed mkv and the size of the best video, while yt-dlp
  downloaded whatever the string asked for. The extension and size now stay
  empty until the download reports them. With the string left empty, the row
  downloads what "Best available" does and shows the same.
- **"Unpack to" and "Move the unpacked files to" keep their caption level with
  the box** when the box shows an error under it. The caption dropped by about
  9 pixels.
- **Disabled buttons in the queue and status bar show their name** under the
  pointer, such as Stop while nothing runs.
- **The Schedules card keeps each row's name and times readable.** With
  labelled buttons, a row's buttons move to a line of their own instead of
  squeezing the name to nothing, and they wrap in a narrow window.
- **The figures on an instance card no longer overlap.** "Tasks" and "Speed"
  ran into each other on a narrow card. Every card has one width, on the
  Instances page and on the Instances settings tab alike, with the state badge
  in the name's row and the three figures on one line. A narrow window puts
  fewer cards side by side.
- **Links you add together start in the order you added them.** On Windows,
  several links from one paste could get the same timestamp. The queue starts
  the oldest link first, so it then took those links in any order.
- **Typing a folder no longer leaves half-typed folders behind.** The settings
  page saves while you type, and every save created the download or working
  folder it was given, so typing "D:\Downloads" could leave "D:\Down" on the
  disk. The watch folder did the same. A save now only checks the folder: one
  that exists has to be writable, and for one that does not exist yet the
  nearest folder above it has to allow a new folder. The first download
  creates it, and so does New folder in the folder chooser. Nothing creates a
  watch folder that is not there yet: it is watched anyway, the Modules page
  and the folder chooser say so, and files dropped into it are taken once it
  exists.
- **A folder template that starts at a drive root works on Windows.** In a
  folder such as `E:\<jd:packagename>`, the part before the variable was read
  as `E:`, which Windows takes as the current folder on that drive rather than
  its root. "Unpack to" lost such a folder on save, the folder chooser would
  not open on it, and a download folder like `D:\<jd:date>` was checked in
  whatever folder KnightLoader had been started from. The root is kept now,
  and a template there only has to be able to create its folder, which the
  root of the system drive allows even where it refuses files.
- **A setting unrelated to categories saves even when a category's folder is
  unusable.** Every save checked, and created, the folder of every category,
  so a category on a share that was offline refused a change of theme. The
  category folders are checked when the categories are saved.
- **The folder chooser stays inside KL_BROWSE_ROOTS through Windows
  junctions.** A junction inside the allowed folders led out of them, both for
  browsing and for New folder, and the same held for fetching a finished
  file. Junctions and mounted folders are followed to where they really point
  before the boundary is checked.
- **A hoster login saved under an alias domain is matched to JDownloader's
  account.** JDownloader files an rg.to login as rapidgator.net, so the login
  looked missing and was added again on every pass.
- **Server messages call pages and settings by the names the interface
  uses.** The metrics line spoke of "the Access page" and the update check of
  "the General tab", and the download client's warning said "this page" while
  it is shown on the Modules page. A module switch that has nothing to switch
  back on, and an encrypted container while JDownloader is off or missing,
  are now explained in your language.
- **reCAPTCHA Enterprise and v3 captchas can be solved.** They loaded the
  classic script and showed a checkbox that never worked. An Enterprise
  captcha loads Google's Enterprise script, and a v3 check fetches its answer
  by itself under the action the hoster asked for. Where a captcha cannot be
  solved in KnightLoader, the captcha window says so, and its (i) says why.
- **More refusals are in your language.** The folder chooser says why it
  cannot list a folder: a path that does not start at the top, a folder
  outside the allowed roots, one KnightLoader may not open, or a
  KL_BROWSE_ROOTS that names no usable folder. The same goes for a hoster
  login that JDownloader has not accepted or confirmed yet, adding a found
  instance while "Peer instances" is switched off (in the web UI and in the
  Android app), a wrong password when showing the connection phrase again, a
  header profile or media hook the server turns down, and a passkey setup
  that took too long or was started on another address. The server sends
  each of these with a code next to its English sentence, and
  `GET /api/folders` answers a refusal as JSON, like creating a folder does.
- **Error messages no longer start with "ApiError:".** A diagnostics bundle
  that could not be built or a folder check that could not run showed the
  error's type in front of the server's words.
- **Error lines read the right way round in right-to-left languages.** The
  line under a folder field, a refused save, a failed test and the card shown
  when a page cannot load set their own direction, so an English sentence on
  an Arabic page keeps its full stop at the end.
- **The paste and reveal buttons in the extension's phrase field sit side by
  side.** Both were drawn on the same spot, which looked like a grey blob. The
  eye is the one the web UI uses.

- **Links out of the desktop app open in the default browser.** On macOS and
  Linux the GitHub and email buttons, the version numbers, the "where to find
  it" links on the Accounts and Captcha pages, the store and APK tiles and the
  update link did nothing, because the app's window cannot open a second one.
  On Windows they opened a bare window with no address bar. They now go to the
  default browser or mail program.
- **A rename reaches a file still in the working folder.** With a working
  folder set, a file name from a Packagizer rule or from a rename made while
  the download ran was never applied, and neither was a rename of a finished
  file not yet moved on, because the file was looked for in the destination.
- **A rename that could never be applied is refused at once.** A file being
  unpacked, a JDownloader download that had not finished and one part of a
  multi-volume archive took the new name on the row, but the file never got
  it. The rename window now says why before anything is sent.
- **A window opened from a page dims and blurs the whole screen.** The rename
  window, the question before removing links and the other windows a page
  opens covered only the page, so the sidebar and the Downloads head bar stayed
  bright and sharp beside it.
- **The variant defaults on the yt-dlp page fit their card.** At 1440 pixels
  the table ran past the card and scrolled sideways. In a card too narrow for
  its columns, each site is now a block of its own with a name beside each
  switch. In a wider card, a format or quality too long for its button ends in
  "…", and the open menu shows it in full.
- **A variant default for youtube.com covers youtu.be and m.youtube.com.**
  Defaults were looked up by a link's exact host, so short links and the
  mobile site started with every variant switched on. For the big video sites
  a default now covers every address KnightLoader knows for the site. The
  gear on such a link's package edits that default instead of starting a
  second one, and where there is none yet, it saves one for the whole site.
- **Moving files into another package leaves them where they are on disk.**
  With the download folder named after the package, "Move to a package" sent
  a finished file's row to the new package's folder, where the file was not,
  and a part still waiting landed apart from the parts already there. Links
  moved out of a folder that already holds one of their files keep that
  folder, as they do when their package is renamed. Links nothing has been
  downloaded for follow the move.
- **The diagnostics page no longer says the desktop app brings its own Java.**
  The desktop builds come without one, so there the JDownloader backend needs
  a Java installed on the machine, on PATH or under JAVA_HOME. The advice for
  a missing Java now says so.
- **No coloured lines at the edges of the README's buttons.** They are all cut
  from one image in which they stood edge to edge, and Firefox, or Chrome at
  some zoom levels, drew a sliver of the neighbour down the side of a button.
  PayPal's dark blue had a yellow line on its left and an orange one on its
  right. The buttons in that image have space between them.
- **The crypto window has a visible way out**, a close button in its footer
  that carries its word and its glyph and follows the labelling setting like
  every other button. The window has nothing to decide and so had no footer,
  and a window draws a corner X only when it asks for one, which left Escape
  and a click on the dimmed ground as its only exits. "Close" is a shared
  string in all forty-two languages now.
- **The Linux and macOS desktop zips hold a program that runs.** The bundles
  went through a build artifact before they were zipped, and an artifact drops
  file modes, so `KnightLoader` on Linux and the executable inside
  `KnightLoader.app` on macOS came out as mode 644. They are zipped on the
  machine that built them now, where the modes are still right.
- **A send from the extension's toolbar popup could get lost.** The popup
  closed before the extension's sleeping background had the message. It now
  waits for the background to confirm.
- **Switching Click'n'Load off left the `jdcheck.js` answer on**, so sites still
  saw a receiver. The rule follows the switch now and is set again after every
  update and browser start.
- **Leaving the group kept the browser's random member ID.** It is deleted with
  the phrase now.
- **Danish and Swedish called a text selection a committee and a sample.** Both
  say "markering" now.
- **The relay's backoff for failed handshakes stopped growing at 16 minutes**
  for a caller that tries one connection at a time. It grows to 50 minutes now.

### Changed

- **Disable is the one way to park a link.** Hold and Release are gone from the
  right-click menu, the quick filters and the row marks. Held links become
  disabled on upgrade, saved views on the old filter follow them, and a disabled
  link keeps its place and is not started by "Resume all". `POST
  /api/tasks/hold` stays as the older name of `/api/tasks/enabled`.
- **"Turn off" and "Turn on" read "Disable" and "Enable"** for links and
  packages, in German "Deaktivieren" and "Aktivieren".
- **The entry that takes away a stop mark reads "Remove stop".**
- **The Downloads and Collector toolbars stay on one line.** The failure chips
  sit in the row. When room runs short, the row folds step by step (the causes
  into one menu, the verbs into glyphs, the state filters into one chip, saved
  views into one) and scrolls sideways only below 1024 pixels.
- **A row shows one status.** JDownloader's plain state word, such as
  "Running", no longer appears next to KnightLoader's own.
- **The reorder wiggle takes GlimStone's numbers** in the web UI and the phone
  app: 0.6 degrees each way at 280ms a swing at Wild, 0.3 degrees and 360ms at
  Subtle, and 1 degree and 220ms at the hidden fourth level. The phone swings
  from one side to the other and back, the way the web plays it.
- **The phone app's success swell reads GlimStone's confirm dials**, the same
  numbers the web's pulse runs on.
- **The Chrome button on the App page lights up in the README's Chrome blue.**
- **The Advanced tab shows a hammer and a wrench**, the glyph every GlimStone
  app gives that tab, drawn as large as General's sliders beside it.
- **The browser extension's popup shows a glyph on both its tabs**, the
  collector's the one the web UI's sidebar draws.
- **Copy report on the extension's options page says "Copied" at the button**,
  with a check that draws itself and a short pulse. The line in the Group card
  that said it before was usually out of view.
- **The web UI, the browser extension and the phone app follow GlimStone
  2.13.0.**
- **The App page offers the download buttons from the README.** Every way to
  get KnightLoader is a button of the README's shape: grey at rest with its
  brand's logo, filled with the brand's colour under the pointer, where the
  name moves up for a second line and a sheen crosses it once. The other
  architecture of Windows and Linux is a narrow part of the same button, and so
  is the APK's QR code, which opens the code in a small window. The Docker
  button copies its command and says "Copied" for a moment, and the source
  archive reads "Source code" over "ZIP archive". The browser extension has two
  buttons, as in the README: Chrome, whose second line names Edge and Brave,
  for every Chromium browser, and the Firefox add-on.
- **The About card gives and reports through the same buttons**, one line
  each. Buy Me a Coffee's shows the vendor's own cup and lettering, the
  envelope on the Email button opens under the pointer, and a blank line
  separates the give buttons from the sentences above and below them. The same
  holds for the About card of the browser extension and of the phone app, where
  a button fills with its brand's colour while it is pressed.
- **Every selector spans the width of its card**, in the web UI, the extension
  and the phone app. The PayPal window's own amount stands at the end of the
  row under the presets; leaving the field hands a preset's amount back to its
  preset and shakes text that is not an amount.
- **The language picker comes first on the Look tab**, as tall as a field.
  General shows a row of sliders, Look a colour palette, App a computer with a
  device beside it and Remote access a padlock, and the Settings cog is the one
  every app in the family draws, in the web UI, the extension's popup and the
  phone app.
- **More moments move, at every motion level.** A settings tab slides in from
  the side its tile is on and its cards come in one after another, as do the
  rows of the event list. A copy, an import or a restore that went through
  gives its control a short pulse, a copy button's check draws itself, Settings
  fades in over its loading card, and the other items of a list wiggle while
  one is dragged. In the extension the options page's cards and new instances
  arrive the same way, a downloading instance's status pulses, and the popup's
  tabs slide. In the phone app a copy or a save the instance took swells its
  control. Every level sets its own number for every animation, so the hidden
  fourth level keeps its own pace for hovers too.
- **One name for each thing.** Links the link filter or a banned tracker stops
  are "rejected" everywhere, and "held" belongs to the Hold action in the
  right-click menu alone. The torrent engine inside KnightLoader is the
  built-in torrent client, every row of the priority order is a backend, and
  "service" means a debrid service.
- **The selection bar fits on one line.** Clearing the selection is the ×
  beside the count, the search is a glyph, and moving into a package, the
  order actions and removing with the files sit in a More menu at the end of
  the row. Plain removal still acts at once with its undo toast. The link
  collector has the same bar.
- **The right-click menu is as tall as its entries.** It scrolls only when
  the window is shorter than the menu, and near the bottom edge it opens
  upwards.
- **Marks on the rows.** The stop mark, Start now, hold and switched off show
  as small glyphs in the name cell, each the glyph of its menu entry, and on
  a package row when every link in it carries the mark. The stop mark
  follows the queue live.
- **AAC is one audio format, called AAC (M4A).** The audio format menus
  offered aac and m4a, two names for AAC, and aac wrote a bare AAC stream
  under an .m4a name rather than an MP4 file. The menus name it after the
  container it is written in, which is what YouTube calls it. Picking it
  copies a link's AAC track, or converts to AAC where the link has none, and
  writes a real .m4a file either way. Settings, variant defaults and rows that
  chose m4a carry on as AAC.
- **The variant defaults offer the formats a site serves first.** For YouTube
  that means mp4 and webm video in YouTube's own codecs and AAC (M4A) or opus
  audio, where the menus used to list every format there is. Below the
  site's own audio formats, under "Convert to", come the others, such as MP3
  and FLAC, and yt-dlp converts to them with ffmpeg. KnightLoader knows what a
  site serves from a built-in list of the big sites and from the links of that
  site it has already checked; a site it knows nothing about still offers
  everything, and an (i) beside it says why. A default that already names a
  video format the site lacks keeps it.
- **The status column shows unpacking the way JDownloader does.** While an
  archive unpacks, every file of its set reads "Unpacking 45%", and afterwards
  "Unpacked" with a tick. A failed one reads "Needs a password", or "Not
  unpacked" with the cause beside it, and the package row sums up its archives
  with a count such as "1/2" when it holds more than one. This replaces the
  archive card under the list, and "Stop unpacking" is in the right-click menu
  of every file of the archive. Each file still says how its last unpacking
  ended after KnightLoader restarts, and forgets it when the download is
  started over.
- **The download list reaches the bottom of the window and scrolls inside its
  card**, so the queue controls and the filters stay in view. With nothing to
  show, the empty card fills the same space. A window too short for a few rows
  scrolls the whole page instead.
- **A download that stands still gets new connections, and the mark is on by
  default.** A download that moves no bytes for two minutes is marked as
  standing still, and the built-in engine closes its connections and asks for
  the rest of the file on new ones. It keeps its download slot and what it has
  fetched, unless the server can only send the whole file, and this repeats
  every two minutes while it stands still. The new switch "Open new connections
  for a stalled download" in Settings under Downloads, on the "Standing still"
  card, turns it off. Existing installs get the mark as well, also where it was
  off, because off was the default until now. Importing a settings file
  exported by an earlier version turns it on the same way, and the list you
  pick the settings from shows the value that is taken over. Switch it off
  again and it stays off. JDownloader, yt-dlp and torrent downloads are only
  marked. With "Start a stalled download over" on, a download is started over
  only once new connections have not helped.
- **The watch folder has its own switch on the Link collector tile**, the same
  switch as on the Modules page, and each place links to the other. The link on
  the Modules page lands on the switch itself. Switched off, the folder is kept
  and comes back with the switch; the field has the folder picker, and the
  module is called "Watch folder" in both places.
- **Every module can be switched on its own settings page as well as on the
  Modules page.** Archive extraction, the page crawler, checksum verification,
  feed subscriptions, event targets, schedules, reconnect, the Packagizer, the
  link filter and the metrics address now have a switch on their own page,
  like the modules that already did. Both switches are one switch, and the one
  on the page takes its card's colour. A badge beside each of them leads to the
  other and lands on it. The card, the switch
  and the Modules row share one name: "Extraction" is now "Archive extraction",
  "Page crawl" is "Page crawler", "Monitoring" is "Metrics address for a
  monitoring system", "Your scripts" is "Event scripts", "Scheduler" is
  "Schedules", and "RSS and Atom subscriptions" is "Feed subscriptions".
  Switched off, the feed, event target and schedule cards show the switch alone
  instead of claiming there are none yet. Reconnect's method strip no longer
  has an "Off" tab, because the switch turns it off and keeps the method for
  later.
- **The Link intake card keeps its explanations in (i) bubbles.** The address
  Click'n'Load listens on is in its bubble and in your language, also on the
  Modules page and in the tooltip of the collector's Click'n'Load button.
  "Start added links immediately" lost its "(skip the collector)" to a bubble of
  its own. `GET /api/features` sends a row's reading as a code with its values
  too, next to the English sentence.
- **Buy Me a Coffee and PayPal open in a window inside the app** instead of a
  browser tab. The coffee window shows Buy Me a Coffee's own donation page.
  The PayPal window asks how often and how much, then offers PayPal's own
  button and a card button, so a donation can be one-off, monthly or yearly,
  with or without a PayPal account. Nothing from either service loads before
  its window is opened. The browser extension opens Buy Me a Coffee in a
  window too and keeps PayPal as a link, and the phone app keeps both links.
  On macOS and Linux the desktop app's PayPal button opens PayPal's
  donation page in the browser instead, because the window's login needs a
  popup the app cannot open there.
- **The speed graph is a filled area that glides** from one sample to the next,
  where it used to step once a second and rescale on every value. With motion
  switched off it moves without the glide.
- **A downloading row says "Downloading"**, and a waiting row no longer repeats
  "queue stopped" or "all slots busy", which the toolbar already says for every
  row at once.
- **A sorted list says so in a second badge beside the card title**, with the
  way back in its info bubble, instead of an extra row above the list with its
  own button.
- **The name column takes the rest of the list's width.** In the download list
  and the collector the other columns are as wide as what they show, and the
  name gets what is left. The list fits its card in a window 1280 pixels wide
  or wider and scrolls sideways only when columns you widened or switched on
  need more. In a narrow window the name gives way first, then the other
  columns. A column you dragged keeps its width, and a double-click on the
  name's edge lets the name fill again. The collector's variant column is
  narrower, and an expanded package shows an open folder.
- **The debrid account picker lost its search field** and is titled "Choose a
  debrid account", after the card it opens from.
- **The windows on the Accounts page are named after the card and the button
  that open them**: "Choose a hoster account", "Add your 1fichier.com account",
  "Edit the credential for TorBox". A window opened from the debrid card wears
  that card's colour, as the hoster card's windows already did.
- **The tour's last button reads "Done".**
- **Every row of the priority card can be dragged**, JDownloader, yt-dlp and
  the direct download included, where they used to sit in a section of their
  own. What a row is for sits in an (i) beside its name instead of a grey line
  under it.
- **JDownloader's switch lives on the Modules page only**, not on the Accounts
  tab as well.
- **The schedule page speaks of schedules.** The card is "Schedules", its
  button "Create schedule", each row has an edit button, and the status card's
  title is translated. "Custom" under days is a real choice that opens the
  weekday strip.
- **The language picker sits under Appearance.**
- **The settings have 21 tiles instead of 24, grouped by task.** "Link
  collector" holds link intake, the collector, page crawling, copies of the
  same file and links that are already dead. "Automation" holds schedules,
  the idle action, the media library call, event targets and scripts.
  "Network" holds outgoing connections, reconnect, header profiles and the
  per-hoster exceptions. Categories sit on "Rules & categories", quiet mode is
  the first switch of the notifications card, and "Files already on disk"
  moved to Downloads. Old addresses, a remembered page, a saved tile order
  and a shortcut bound to an old page all lead to the new tile.
- **Every debrid service is on the debrid card.** The multihosters
  KnightLoader reaches through JDownloader, LeechAll and MyDebrid, are picked
  and listed there, marked "through JDownloader", and no longer mixed into the
  hoster accounts. DebridPlanet, Simply-Debrid, MultiVIP and DailyLeech are
  gone from the list: the first two have closed, MultiVIP's site no longer
  answers, and the DailyLeech pages JDownloader logs in through are gone.
  put.io stays with the hoster accounts, since it stores your own files
  rather than unlocking other hosters.
- **A settings tile being dragged floats under the pointer** with a shadow,
  the other tiles slide aside while it passes, and on release it slides into
  its place. Escape puts everything back.
- **Rows in the download list and the collector float under the pointer while
  you move them**, like the settings tiles. A marking, or a package with its
  files, travels as one block, the other rows slide aside at the pace of the
  motion setting, and on release the block slides into its gap and stays there
  until the server confirms the order. Escape puts everything back. On a touch
  screen, holding a finger on a row picks it up, and lifting the finger
  without moving opens the row's menu. A row that cannot be moved, such as a
  finished download or any row while the list is sorted, opens its menu the
  same way and says why it stays put only once you try to drag it.
- **The priority card's rows follow the pointer too.** The row you drag lifts,
  the others make room as it passes, and on release it slides into place.
  Escape puts it back. On a touch screen you pick a row up by holding its grip
  for a moment. A row taller than the others no longer throws off where a drop
  lands.
- **The browser tab shows only the name**, without counts, percent and speed.
  The ring on the tab's icon still shows the progress.
- **The settings tiles sit closer to the sidebar.**
- **The logo in the sidebar no longer fades under the pointer.**
- **The web UI and the browser extension (1.1.0) are set in Noto Sans**,
  shipped with them, so they look the same on every system instead of taking
  whatever font the system has. A page loads only the alphabets it shows, the
  Latin one 35 KB. Chinese, Japanese and Korean use the system's own font,
  since those fonts are several megabytes each. The extension also takes the
  web UI's letter spacing, so the font sets the same way in both.
- **The phone app is set in Noto Sans too**, shipped with it, so its labels
  match the web UI and the extension instead of taking the phone's own font.
  Arabic, Hebrew, Thai, Chinese, Japanese and Korean use the phone's own font
  for those alphabets.
- **The "Browser & App" page is called "App" and offers every other way to get
  KnightLoader**, laid out as GlimStone 2.9.0's App tab. The phone card comes
  first: Google Play, marked "Soon" until the listing is live, and the APK,
  with a Download button and a QR code button beside it. QR code turns the tile
  into a code to scan on a white ground, and pressed again it turns back. The
  app's version stands in the card's corner, linked to its release. There is
  no App Store tile, because there is no iPhone build. In a container the
  second card offers the desktop app for Windows, macOS and Linux. In the
  desktop app it offers a server instead: Unraid's Community Applications,
  marked "Soon", a Docker tile that copies the command that starts the
  container, with your time zone in it and the command in its (i), and
  "Source code.zip" for the version you are running. The bookmarklet and the
  browser extension follow below them, unchanged.
- **The web UI, the browser extension and the phone app follow GlimStone
  2.9.0.** Every window has its way out as a button in its bottom row, tooltips
  open on focus only after keyboard input and close when their control changes,
  the default motion level is "subtle", and the About card of the extension and
  the app offers PayPal and crypto beside the coffee. There a coin tile lights
  up in the coin's own colour under the pointer or a finger, as in the web UI,
  and the name beside the logo is bold at 20 pixels. In the app's download
  list a dragged row lands in its place instead of jumping, the rows it passes
  slide aside, and it keeps its new place until the server confirms the order.
  An open package takes its files along, and a drop the server would not
  apply slides straight back. In the round shape every button, tab, badge,
  selector segment and switch is a true pill while fields keep a corner, and
  cards and fields are a little rounder than before. A fresh install starts on
  soft corners, called Abgerundet in German; a shape you already chose stays.
  With square chosen, five more taps on it reveal a fourth shape, the leaf,
  with two opposite corners rounded and the other two sharp.
- **The phone app moves like the other apps of the family.** At Wild the cards
  of the overview, the download list, the settings and the language list fly
  in from both sides and bounce into place, each time you come back to the
  screen and when you switch between downloads and collector. At Subtle they
  rise a little. Rows you scroll to appear without flying in. Buttons and cards
  give way under your finger, and at Wild a list flung against its top or
  bottom runs on a little and springs back instead of Android's glow. Off, like
  the phone's own reduce motion setting, keeps it all still, and the colour
  picker and the QR scanner now open without sliding or fading there too.
- **The interface texts were reworked** in the web UI, the extension, the app,
  the README and the user docs: plainer hints, and no dashes as punctuation.
- **A release goes public only once its desktop zips and both images are
  built.** A release used to be "latest" twenty minutes and more before its
  zips were attached, and the README's buttons and the in-app update check met
  a release without files. `release.yml` runs the desktop build itself and
  creates the release with the zips and `checksums.txt` in the same command, so
  a failed build leaves no half-finished release behind.
- **A tag without release notes stops before the builds** instead of publishing
  a generated list of commit subjects, the same as the app and the extension.
- **The release workflow can be dispatched.** It then builds both images for
  both architectures and pushes neither, and releases nothing.
- **The moving image tags follow the release.** `latest` and the minor and
  major tags such as `1.2` and `1` are set once the release for that version is
  published, and only for the newest one, so re-cutting an older version pulls
  neither them nor the "Latest" badge back. The build pushes the exact version
  alone, because `docker/metadata-action` would otherwise add `latest` before
  the release exists, and a tag whose release never came out cannot leave
  anyone pinned to `:1` on an unreleased build.
- **"Latest" is decided once**, by the script that publishes the release, and
  the job that moves the image tag takes that answer instead of working it out
  a second time.
- **Tidied the code comments and log messages.**
- **Row actions are visible without hovering.** The edit, delete and move
  badges on settings rows, accounts, peer instances and list rows are there at
  rest instead of appearing under the pointer, which a touch screen does not
  have. In the download and collector lists they sit in a column of their own
  at the row's end rather than floating over the size, speed and status cells,
  and in a narrow window the name column gives way before the list scrolls.
- **Coin, browser and app tiles light up in their brand's colour under the
  pointer**, the same colour on both themes. The name and logo on the tile turn
  white, or near-black where white would not read. Bitcoin turns orange and
  Linux yellow, and a coin's symbol and Tux's beak and feet stay cut out in the
  tile's colour. The coin you picked keeps the accent colour. On the light
  theme the Android, Docker and Unraid logos keep their own colours.
- **The logo at the top of the sidebar is 104 pixels tall**, 44 in the narrow
  rail, the size the sibling apps use, and the mark on an instance card
  matches it.
- **The APK tile shows Android's logo and the word "APK"**, where it showed
  KnightLoader's shield and "Download the APK". The logo keeps Android's green
  on both themes.
- **The project relay card shows its address in the bubble behind "What can it
  see?"** instead of in a field of its own. The button sits at the bottom right
  of the card, where it no longer pushes the switch down.
- **The Downloads head bar is one row and about 40 percent lower.** Play, Pause
  and Stop sit side by side as large square buttons that show their names in
  the tooltip, and a fourth square of the same size opens the quick settings.
  The speed curve fills the rest of the row up to the bar's right edge and most
  of its height. The newest second sits on that edge with the current speed
  above it, and the top of the scale is shown above the other end. In a narrow
  window the curve moves under the buttons.
- **The speed curves end without a dot.** The dot on the newest sample, and the
  ring it threw on the Overview page, were stretched into an oval along with the
  plot. With the limit at 1337 KiB/s the line itself breathes instead.
- **Quick settings open as a small panel under their button** instead of a
  window. The speed limit field is no longer in the head bar. It comes first in
  the panel, with simultaneous downloads, downloads per hoster and connections
  per download under it, one field per line.
- **Every dropdown is the app's own.** A schedule's action, a rule's field and
  comparison, a connection's type, a reconnect request's method, a script's
  trigger, a category's media server address, a host preset's quality and audio
  format, the log source, the speed unit and the search box's field open the
  app's menu with a check mark on the current choice, like the quality picker
  in the collector, instead of the browser's own list. The mouse wheel steps
  through the choices once you have clicked or tabbed into the dropdown, so
  scrolling the page past a link's variant or "Suspend schedules" changes
  nothing. The extension's language picker works the same way.
- **Text fields, dropdowns, the time fields and the search boxes are one
  height**, the height of the buttons beside them, and share one look.
- **A selector that needs more than one line fills them evenly.** "When two
  links count as the same file" and the idle action used to leave an empty
  stretch at the end of a line; now the options share each line and reach its
  end, and the lines hold as nearly the same number of options as they can.
  They are shared out again when the window changes size. A selector that fits
  on one line keeps its width. Where an option's name would break onto a
  second line while the options still fit side by side, the selector spans its
  card and gives each option the width of its name, so „Ein Eintrag, dass
  dieser Download sie geschrieben hat“ under "When a file already on the disk
  counts as the download" reads on one line. GlimStone 2.10.0 made this its
  rule. Options with an icon, such as the reconnect methods, make room for it,
  so „Anfragen“ no longer runs into the edge of its option.
- **A button's icon is the size of its label**: 14 pixels instead of 20, and 16
  instead of 22 in the taller buttons, so a row of buttons no longer looks like
  a row of icons. A button that shows only its icon keeps it at half the
  button's height. The extension and the phone app use the same sizes.
- **Buttons carry their (i) inside them**, such as Import and Export on the
  rules card, "Check integrity", "Check again", "Play here" and "Connect an
  instance". The (i) stays readable on a button that is switched off, and where
  a button shows only its icon, the explanation joins its name in the bubble.
- **Settings tile names wrap onto a second line** instead of being cut off, so
  "Rules & categories" reads in full. The tile stays as tall as every other
  tile at any window size, and no letter is cut off at the top or the bottom,
  the marks in Arabic, Persian and Hindi included.
- **A search box shows one focus ring.** Clicking into the list search or the
  settings search ringed the box and the text field inside it; the box alone
  shows the ring while you type, and the picker beside the text shows its own
  once you tab to it.
- **Every line on the Modules page is in your language**, not only
  Click'n'Load's. `GET /api/features` sends each module's status and reason as
  a code with its values, next to the English sentence. A value in a line reads
  the way its own page names it: the reconnect method "Requests" rather than
  "http", the quality "Best available" rather than "best".
- **The web interface fits a phone.** In a window narrower than 768 pixels the
  sidebar becomes a bar along the bottom with the same entries in the same
  colours, so every page keeps the full width. The bar has its own setting,
  "Bottom bar labels" under Appearance, which uses "Navigation labels" until you
  pick something else, so the bar can show icons alone while the sidebar keeps
  its words. Toasts and notices stand above the bar. The settings tabs show
  their icons only there.
- **The direct download has one name**: "Direct download" on the priority
  card, on a download's backend badge and in the "By backend" view of the
  downloaded volume, where it read "Direct link" in one place and "Direct" in
  the others. The plain HTTP fallback and "Torrent and magnet" are named the
  same way in all three.
- **The JDownloader backend has one name**, the one its switch on the Modules
  page has. The Accounts card, the Health page, the self-test and the hoster
  password hint called it "JDownloader sidecar", and in German also
  "Beiwagen". The route list of `GET /api/help` and the errors about a missing
  backend use the name too, and a captcha answer or skip refused for that
  reason carries the code `noJD`.
- **Rainbow mode has one name**, the one on its switch in the web interface.
  The phone app's switch said "Rainbow", and German texts wrote
  „Regenbogenmodus“ beside the switch's „Regenbogen-Modus“.
- **The end-of-queue action, the theme and the reconnect method follow
  "Navigation labels"** like the badges do: set to "Icon only" or "On hover",
  each choice shows its icon alone, with its name in the bubble.
- **Hints name the settings pages the way their tabs do**: "Remote access"
  where they said "Settings → Access" or "the Access page", and "Rules &
  categories" where they said "the Rules page".
- **The package gear in the collector and the table on the yt-dlp page have
  one name, "Variant defaults"**, since they change the same settings. The
  gear's tooltip and its window said "Variant settings" and the table
  "Per-host defaults".
- **"Move to a package" offers the existing package names in the app's own
  menu**, which narrows as you type, instead of the browser's list.
- **The account windows' links are buttons.** "Choose a different account"
  goes back to the list, and "Where do I get this?" opens the service's page in
  a new tab.
- **Explanations sit behind (i) bubbles across the app.** The grey sentences
  next to or under a control moved into the (i) of the card, field or button
  they explain: in the captcha window, the hoster login window, the second
  factor step of the sign-in page, the setup tour, the crypto window and the
  quick add page, on the connection phrase, relay, second factor and settings
  transfer cards, and on the Modules, Rules, Torrents, Network, Diagnostics,
  Automation and App pages. A window's title badge can carry an (i) too. What
  stays on the page: notes about what this build or this machine cannot do,
  status and error lines, and empty lists. The crypto window in the Android app
  and in the browser extension keeps its introduction in an (i) as well.
- **The Collector's filters and a torrent's file list are switches** instead of
  tick boxes, and a click anywhere on a row flips its switch.
- **Links look like buttons.** "Get a key" on the captcha page is a badge
  called "Where do I get this?", as in the account windows. The update card
  names the new version and opens its release notes from a badge. "Open
  Collector" on the quick add page, "Set the disk limits" on the Overview, "Open
  the whole log" on a download, the page links under each help topic, "Open the
  setting" on a failed idle action, a log file's download, "Select all" and
  "Select none" in a torrent's file list, the captcha window's "More options"
  and the two entries it opens, and the reason on a failed download are
  buttons or badges.
- **Below 1024 pixels the settings tabs show their icons only**, as they
  already did on a phone, with each name in its bubble. Beside the full
  sidebar their names left the page a card about 220 pixels wide in an
  800 pixel window, so a selector put one option on each line; the card is
  about 370 pixels wide now.
- **The Downloads head bar's buttons are larger.** Play, Pause, Stop and the
  quick settings button are 48 pixels square with a 24 pixel symbol, up from 40
  and 20. The bar grows by the same 8 pixels, so the speed curve still reaches
  close to its top and bottom edges.
- **The speed limit field shows its unit and picks it by itself.** Below
  1 MiB/s it counts in KiB/s and from there in MiB/s, the units the rest of the
  app uses for speeds. A number you type counts in the unit on show, and the
  field changes unit when you press Enter or leave it; the arrows and the mouse
  wheel change it at once. The limit is still stored in bytes per second.
- **"Reconnect now" and the badge beside it sit side by side** at the bottom of
  the quick settings instead of one above the other.
- **"Hide the phrase" and "Copy" sit under the connection phrase**, in its
  column beside the QR code, instead of under the code. On a narrow screen they
  follow the words.
- **The sidebar mark's easter egg shakes the entries at the foot of the rail
  too.** The wave after the blade lands runs on through Events, Sign out and
  Settings. At the Subtle motion level every entry moves half as far and
  settles sooner, as the blade already did.
- **"Start now" replaces "Force to the front" in the right-click menu.** It
  starts the chosen links at once, ahead of the queue and past the limit of
  concurrent downloads, three at a time on top of that limit. As with
  JDownloader's forced start, it works while the queue is stopped too: the
  chosen links start and everything else keeps waiting. It is offered
  only for links still waiting their turn; failed and running links no longer
  show an entry that did nothing for them.
- **Pausing a selection pauses its waiting links too**, not only the running
  ones, so the slots the running downloads free are not handed straight to
  the rest of the selection. The whole selection goes in one request.
- **A name with / or \ in it is refused rather than cut.** The properties
  panel turned "Season 1/Episode 2" into "Season 1-Episode 2" without a word;
  it now says why the name cannot be used.
- **The page behind a window is blurred and darker**, so the window stands out
  from it. This goes for every window in the web UI and the browser extension,
  the quick settings included, which a click on the page or Escape closes; the
  phone app darkens the page without blurring it. When the system is set to
  reduce transparency, the page is darkened but not blurred. The web UI and
  the extension follow GlimStone 2.11.0.
- **The link collector reaches the bottom of the window and scrolls inside its
  card**, as the download list does, so the paste box, the filters and the
  list's buttons stay in view. A window too short for a few rows scrolls the
  whole page instead.
- **Every speed field works like the speed limit field**: a category's speed
  limit, a schedule's limit, the speed once the volume cap is reached and the
  torrent upload limit. Each shows its unit inside the field, switches between
  KiB/s, MiB/s and GiB/s by itself and steps by the same amounts. The
  schedule's unit menu is gone.
- **A typed number can name its unit.** "500k", "2m", "1.5 MiB" or "640 KB/s"
  in a speed field and "90s" or "2 min" in the speed curve's window count in
  that unit, in upper or lower case and with or without a space. The unit
  beside the number changes to match.
- **Minutes are written "min" wherever a time is shown**: a download's time
  left, the speed curve's time axis, the uptime on the Health page, the clock
  check in the self-test and the wait after dropping a container file. The
  time-left column starts a little wider so "123h 45min" fits.
- **The README's download buttons come right after the description**, and the
  donation appeal follows. The notice that KnightLoader is not ready to install
  stays under the donation row and says what exists: the releases, the image
  and the downloads are there so the builds can be tested, and there is no
  Community Applications entry yet. The band crosses the download rows first
  and the donation row after them.
- **The README's screenshots are new, and there are nine of them.** They show
  the overview, the download list, the quick settings, the link collector with
  a YouTube video's variants, the Appearance page, the accounts, the Rules &
  categories page, the App tab and the instances, each in the theme your system
  uses. The downloads, hosts and accounts in them are made up, and
  `scripts/screenshots/shoot.mjs` draws them again from that sample data.
- **The extension popup's send button says what it sends**: the page, a link,
  an image, a selection, or the links a Click'n'Load button handed over.
- **The extension reads the current tab's address only when you press send**,
  not when the popup opens, and no longer asks for the `activeTab` permission.
- **On Firefox the extension declares at install which data it sends**, and it
  needs Firefox 140 or later on desktop.

### Removed

- **`/api/controls`.** Nothing calls it any more: the quick settings save
  through `PATCH /api/settings`, and the Android app and the browser extension
  never used it.
- **The crest on the About card.** It was an easter egg: a small coat of arms
  beside the version line that turned when you pressed and held it, with the
  seven characters of this build's revision on its back. Gone with everything
  it touched: the component, the mark in the icon set, the turn in the
  stylesheet, the state that fed it, and its entry in the easter-egg list.
- **With it, the revision leaves the interface.** It still reaches the browser
  and `/api/health` still answers with it, but the back of that crest was the
  only place it was ever drawn. That matters on a `preview` build, where the
  version line reads the same in every build and the revision is what tells two
  of them apart; `docs/preview-deploy.md` points at /api/health for it.

### Security

- **The relay no longer writes client IP addresses to its log.** Failed TLS
  handshakes and other errors from the web server carried them; they read
  `[address]` now, and a failed certificate renewal still shows up.
- **A failed address's rate-limit record is deleted within 61 minutes of its
  last failed attempt**, where it used to stay until the relay restarted. The
  relay image clears records on a timer; an instance's own relay clears them as
  requests come in.

## [1.1.0] - 2026-09-16

### Added

- **Twelve finished features that nobody could reach.** Each was built, tested
  and wired to nothing: a volume cap with no card to set it on, a retry counter
  with no denominator on screen, an event list behind a bell that led nowhere, a
  disk report no page drew, plain-language failure advice with no dialogue to
  show it in. They are reachable now, and the largest piece of that is the
  download list from the keyboard.
- **The download list can be walked, selected and opened from the keyboard.**
  Arrows move a cursor, Shift extends the selection from the same anchor a
  Shift-click uses, Space picks a row out the way Ctrl-click does, left and
  right close and open a folder, Enter opens the properties panel and moves the
  focus there. It is a real tree with one tab stop rather than one per row, so
  Tab lands on the list and not on the four hundredth badge inside it. The list
  is windowed, so "focus row 3000" is not a call to `.focus()` at all: the row
  is not in the document, and a one-pixel probe is scrolled to its offset first.
  See `web/src/components/listKeyboard.ts`, which explains every awkward-looking
  line as one half of that single problem.
- **The selection says how much of itself is off screen.** A selection survives
  a search, a filter and a folded package on purpose, so somebody can hold
  eighteen rows while six are visible, and then Delete takes all eighteen. The
  action row now reads "18 selected, 12 of them not visible", the number is a
  button that drops the hidden ones, and the removal dialogue says the same
  before the press rather than the toast saying it afterwards. The dropped rows
  come back from the toast, because twelve rows picked one at a time are real
  work to lose.
- **The speed curve survives a reload.** The instance records it itself now, one
  sample a second for the last two minutes and one every ten seconds for the
  last hour, so the Overview curve draws filled instead of starting flat. It is
  held in memory only and is empty again after a restart, which the card says.
  A suspended machine or a moved clock fills the gap with idle rather than
  drawing one straight line across four missing hours.
- **The database can be checked, compacted and analysed.** An integrity check
  reads every page and reports what SQLite finds; compacting rewrites the file
  at its real size and gives back what deleted rows left inside it; analysing
  lets SQLite measure the tables again. On demand, or on an interval that ships
  off. The card names the file's size, what is free INSIDE it, and where the
  scratch copy of a compaction goes, which on a container is the temporary
  volume and not the data volume: without that, "database or disk is full" names
  the wrong disk.
- **Settings alone can be exported and taken back in, key by key.** Beside the
  full archive, and deliberately a different thing: the archive moves an
  INSTALL and applies at the next start, this moves a CONFIGURATION and applies
  live. The import previews every key and has to be confirmed. Stored passwords
  are NOT included unless a box that starts unticked is ticked, because an
  export that lands in a sync folder takes whatever it holds with it.
- **Events can be sent outward.** Operator-defined targets over plain HTTP:
  ntfy, Gotify, Matrix, or any webhook, with the address, the method, the
  headers and the body under the operator's control, a placeholder vocabulary
  and a test button. The bus had one subscriber and no way to add a second.
  There is no e-mail here and no half-built seam for one; SMTP is a second
  transport with its own credential and its own decisions, and it gets its own
  item.
- **A category can tell a media library to rescan.** One stored address per
  category drawer, called once, after the last file of a package has finished
  AND been moved into place. The one header value such an address may carry is
  sealed in the credential store rather than kept on the settings row, so it
  cannot reach the diagnostics bundle.
- **The end-of-queue action grew three more answers.** Besides doing nothing and
  pausing, an empty queue can now run one external program, quit KnightLoader
  cleanly, or suspend the machine. The command is a program and its arguments,
  never a shell line, and it is checked before it is armed rather than failing
  at three in the morning. It is redacted everywhere it could travel: the
  settings page, the diagnostics bundle, the log, and the program's own output
  before that reaches a log line.
- **yt-dlp can be kept current.** The Resolvers page shows which yt-dlp and
  which ffmpeg are actually being run and where they came from, and a button
  fetches a newer yt-dlp, verifies its checksum, proves it RUNS on this machine
  and only then swaps it in. Checking GitHub on page open is opt-in and ships
  off. There is no automatic install: replacing the extractor unattended
  silently changes what downloads produce, and the same line already stops
  KnightLoader from updating its own binary.
- **A start report at boot, and a self test on demand.** The boot pass names
  every tool it found with its version, every configured folder, and the clock
  and time zone, into the log and the diagnostics bundle. It only LOOKS: no
  probe file is written anywhere, because that would wake a spun-down array disk
  on every container restart. The write test happens when somebody presses the
  button, and only into a folder that already exists. Beside it, a self test
  that walks the instance's own checks, and a browser-side card for the reverse
  proxy in front of it, which is the only place a rewritten header can be seen
  at all.
- **A detailed health readout, per subsystem.** What is running, what is
  waiting, what failed, with a remedy for each, plus a Prometheus rendering of
  the same figures. Behind the same authentication as everything else and behind
  a switch that ships off: the list of routes that answer without a session is
  pinned in a test with a written justification per entry, and an unauthenticated
  metrics endpoint on a password-locked instance would have to be a decision
  somebody took on purpose.
- **All forty-two languages carry every one of the new strings.** The fourteen
  features above brought 661 new keys, and a key present only in English renders
  as English everywhere: `lib/i18n.tsx` resolves `dict[key] ?? en[key]`, so a
  missing translation is invisible rather than loud. Every catalogue now holds
  all 2566 keys with a translation behind each. What is still English is
  deliberate and written down, 638 values: program and file names (`yt-dlp`,
  `ffmpeg`, `settings.json`, `KL_YTDLP`), format strings holding no words at all
  (`{n}/{max} · {countdown}`), the legends printed on keys in the languages whose
  keyboards carry the Latin ones, and loanwords a language has taken over
  unchanged. Each of those was looked at in its own language rather than waved
  through in bulk, which is why the counts differ per language: thirty-four
  catalogues keep `Home`, twenty-nine keep `Del`.
- **Placeholders and dashes are guarded per language.** The extension's 120 keys
  have been checked this way since they were written and the web UI's 2566 had
  nothing, and the failure is quiet and one-language-deep: drop `{n}` and that
  language renders "Removed download(s)." with no number in it for ever, while
  `tsc` is perfectly happy because the type is `string`. Nobody reports that as a
  missing placeholder. The dash half caught 39 real ones in 32 catalogues,
  because the rule is usually written "no em dashes" and in German the
  Gedankenstrich is the EN dash: the source string carried one, and 36
  translators faithfully copied it past a green check. A dash between digits
  (`2020–2024`, `10–20 MB`) is correct typography and is left alone, because a
  check that flags those is one people learn to skip.
- **The files' owner and mask are on screen.** Which user and group downloads
  land as, per configured folder, and under which umask. It REPORTS and does not
  apply: this image runs as a fixed user, so PUID and PGID are not read, and the
  page says exactly that rather than implying a setting would take effect. A
  test reads the repository's own Dockerfile and fails in both directions, so
  the day the image changes, the wording has to change with it.

- **The log is readable, searchable and can be kept on disk.** The last 500
  lines have gone into the diagnostics bundle for a while and could be read
  nowhere else. The Diagnostics page now searches them, filters them by which
  part of the app wrote them, and follows new ones as they arrive, with a cursor
  rather than a refresh: a poll asks only for what is new, and when more lines
  arrived than memory holds the view says so instead of joining the two halves
  silently. Beside it, an optional log FILE on disk with a size cap and a few
  older generations to download. It is off, it stays off through an update, and
  switching it on writes the lines already in memory into the file first, so the
  boot that went wrong is in there rather than only what happened after somebody
  noticed. There is no path box, deliberately: the folder sits beside the
  database and `KL_LOG_DIR` moves it, because a mistyped path is the one way to
  stop a log with nothing on screen to say why.
- **Every download's own log lines, in its detail panel.** Honest rather than
  complete, and it says which: most of this app's log lines record no download
  at all, so an empty card there is a fact about the logging and not about the
  download. It reads a route under `/api/diagnostics`, which is forwarded to no
  peer and to no relay - a log line can carry the address of a feed with its key
  in it, which a task list never does.
- **The filter is by SOURCE and not by severity, and the card says so.** Nothing
  in this tree records a log level: every line is a bare `log.Printf`. A menu
  offering Info, Warn and Error would have to guess one out of the wording, and a
  guess dressed as a level hides lines from whoever trusted it. What the lines do
  carry is the name of the part of the app that wrote them, so that is what the
  picker offers, read off the server rather than copied into the browser.
- **A download can be opened and read.** Double-clicking one has shown its
  folder, its password and its connection count for a long time; beside that
  card there is now a read-only panel with the address, the page it came from,
  the hoster, the backend, every timestamp, how many attempts have been made,
  the current failure with its cause, the rules that matched it as links
  straight into the rule editor, and a small player for a finished file. Two
  things it deliberately does not show, because the server cannot answer them:
  a "started at" time, which is not stored anywhere, and a "2 of 5" retry
  ceiling, which depends on the per-host rule, the per-failure rule and the
  global maximum together and would be wrong the first time somebody adds a host
  rule.
- **A search over every settings page.** 22 pages whose set and order come from
  the server, and no way to find anything in them. The index is built from the
  page registry and the translation keys, so it is right in all 42 languages
  with no extra work, and two CI checks keep it from rotting: one fails when a
  page draws a caption the index does not carry, the other when the index points
  at a row no page draws any more.
- **Search, filters and facets survive leaving the page**, and can be saved
  under a name. The column layout and the sort order have been remembered for
  months while the search box was emptied by every trip to the settings. Named
  views go in the same document, with no new table.
- **Notifications, per event.** In the app, as a notification from your
  operating system, or nothing at all, decided one event kind at a time. The
  browser is asked for permission on the first switch somebody turns on and
  never on page load. Quiet mode still applies on top.
- **How much room is left on each target folder**, with three facts kept apart
  that are easy to blur: a folder that does not exist yet is measured at the
  nearest folder above it and says so, some systems cannot be asked at all and
  then the numbers mean nothing rather than zero, and what the queue still has
  to write is never subtracted from what is free.
- **A volume curve and a monthly cap**, aggregated per host and per backend out
  of the history table, which has carried the raw material since the first
  release and had nothing able to add it up. The cap has its own reset day and
  can report, pause the queue or throttle everything.
- **Your own request headers for one site, and your own sign-in cookies for
  yt-dlp, can finally be managed.** Both were built, encrypted and completely
  unreachable: they are sealed in the credential store on purpose, so that a
  cookie or a token can never land in a diagnostics bundle, and sealing them was
  the half that got done. Now there are routes and a page for each. **A stored
  value is never shown again** in either: a profile is its site plus the header
  names it holds, and a cookie jar is a site plus the word "stored". Editing a
  profile you already have keeps every value you do not touch, which is the one
  thing that had to be right, because an empty value means "delete this header".
- **A feed subscription says how it is doing, and can be tested before it is
  saved.** Whether it is being checked, when it was last checked, why the last
  check failed, whether the first run has happened and how many entries it
  recognises again. The test button fetches the address once and shows the
  feed's name and its first entries, each marked taken or left by your title
  filter. **It stages nothing and remembers nothing**, which is what makes it
  usable on an address you have not saved: a title filter is a pattern typed
  against titles nobody has seen, and this is the only way to see them.
- **A Packagizer rule can file links into a category.** The drawers were
  buildable last wave and nothing could put anything in one, because the rule
  editor had no such action. The grammar and the control had to land together: a
  grammar entry on its own would have put an accept/reject switch on the
  Packagizer tab wearing the word "Category", and there is now a test that reads
  the editor's source from Go and refuses to let that happen again.
- **A category's unpacking switch, collision rule and queue position are read.**
  Until now only its folder was. The queue position is written once, when the
  link arrives, and never again, so a download you have dragged up the list
  stays where you put it. The speed limit is still stored and still does
  nothing, and its own hint says so: this build has one limiter for the whole
  app, shared between the backends by measured demand, and there is no
  per-download allowance to write a number into.
- **Twelve features that were finished but unreachable now have controls.** Each
  of them worked, was tested and shipped, and could only be set by editing
  `settings.json` by hand or by calling the API, which is a feature nobody has.
  They are: the **working folder** (where bytes are written while a download is
  still arriving, so an Unraid mover or a library scanner never meets a half
  file), the **move-after-unpacking target**, the **three free-space floors**
  (a per-download reserve, a "start nothing below this" line and a "stop
  everything below this" line), **standing-still detection** with its timeout,
  automatic restart and restart cap, **per-hoster exceptions** to the connection
  counts and the retry backoff, **RSS and Atom subscriptions**, **categories** as
  a page of their own, the **name-conflict rule** for downloads and how many
  numbered names it may try, the **collector's** countdown and what it does with
  a link you already have or one already known dead, **when two addresses count
  as the same file** plus keeping and switching to the copy, **how much a file
  found on the disk has to prove** before it counts as the download, and the
  whole of **yt-dlp's** remaining configuration: audio format, bitrate and
  spoken language, what gets written into the file (metadata, thumbnail,
  chapters, subtitles, a Kodi NFO), the ffprobe pass over the finished file,
  livestream limits, the cookie switch, and per-hoster defaults.
- **A Kategorien page.** A category is a folder, a queue position, an unpacking
  switch, a speed limit and a collision rule under one name you pick once,
  instead of five answers given again for every batch. Every field left empty
  means the category has no opinion about it and the level above applies, so a
  half-filled category only changes what you filled in. Be aware of what is not
  built yet, and the page says so rather than implying otherwise: only the
  FOLDER is read by this build, and nothing but a Packagizer rule can put a
  download into a category, because the rule editor has no category action yet.

- **A playlist arrives as one row per video** instead of a single task. The
  entries are read from the playlist page alone, without touching any of the
  videos, so a fifty-video list costs one request rather than fifty; every video
  is its own row, with its own progress, its own tick box and its own failure,
  and they all land in one package named after the playlist. A video already in
  the list is folded away with a reason, the same as a link pasted twice. The
  switch is the one that was already there, "Download the whole playlist when a
  link points into one" under Settings > Resolvers: off still means the link is
  the one video it points at. At most 100 videos are staged from one playlist,
  because each of them brings the five variant rows of its own family with it,
  and a channel with ten thousand uploads would otherwise be fifty thousand rows;
  a longer list is cut and says so, with both numbers, in the skipped-links
  notice.
- **Sonarr and Radarr can use KnightLoader as their download client.** It
  answers at `/api/sabnzbd/api` in SABnzbd's own shape, because that is the one
  download-client protocol of the four the *arr apps ship whose credential is an
  API key rather than a session login, and it is six calls rather than fifteen.
  The key is one of this instance's own API tokens; set the client's URL Base to
  `api/sabnzbd`. **Off by default**, and switched on under Settings > Access: an
  interface that can create downloads and delete files does not stand open
  because a default said so, and it refuses every call without a token even on
  an instance with no password. What the *arr apps upload is scanned for links
  the way a paste is, so a DDL indexer works; a real `.nzb` is refused with that
  reason rather than accepted into a download that could never start, because
  there is no Usenet backend here to fetch articles with.
- **Your own servers as a source: FTP, FTPS, SFTP and WebDAV.** A seedbox, a NAS
  or your own Nextcloud is now a link like any other. `ftp://`, `ftps://`,
  `sftp://`, `webdav://` and `webdavs://` are staged with the name and size
  read off the server first, and a plain `https://` link is claimed as WebDAV
  only when an account exists for that exact host, so nothing ordinary is taken
  over. A link to a folder becomes one task per file inside it, subfolders
  included, the way a torrent's file list already did. Paused downloads
  continue where they stopped, by `REST` over FTP, by offset over SFTP and by
  HTTP range over WebDAV; a server that cannot do it fails loudly rather than
  quietly appending a second copy of the file to the first. Logins live in the
  encrypted account store under the server's hostname, never in the link, and a
  password written into a URL is refused rather than saved to the task list in
  plain text. An SFTP host key is remembered on first use and has to match after
  that.
- **A grip to drag the priority order by**, and the list moves under the pointer
  while you drag rather than jumping when you let go. The two arrow buttons are
  gone; the grip is a real button, so the arrow keys still move a row for anyone
  without a pointer.
- **An easter egg on the sidebar mark.** Press and hold: the blade draws out of
  the rail with a highlight running along its edge, and letting go swings it,
  with a wave that passes down the entries below. A short click still goes home.
  It follows the motion setting and falls back to a glint under reduced motion.
- **One speed limit instead of three.** The configured value used to be handed
  whole to each of the three things that move bytes, so somebody who set 10 MB/s
  and had the engine, JDownloader and yt-dlp all working got 30. It is now split
  between the ones that are actually downloading, by what each is pulling, and
  re-adjusted every few seconds; a meter using less than its share hands the rest
  to the ones that are saturated. A single working backend still gets the whole
  limit, and "unlimited" stays unlimited.
- **A queued download says why it is not running.** The dispatcher always knew:
  the slot count is full, this host is at its own ceiling, the account behind
  the only backend that claims the link is benched, the queue is stopped. It
  threw the answer away, so ten queued rows all read "waiting" and telling four
  completely different situations apart meant reasoning about the settings page.
  The reason is recomputed on every pass, so one that stops applying disappears
  by itself.
- **Multihosters are marked as such in the hoster picker.** Nineteen of the
  services JDownloader knows unlock other hosts rather than hosting files, and
  KnightLoader has no backend of its own for any of them, so JD is the only way
  to use them and the picker is the only place they can be set up. They are
  labelled rather than hidden. The list is kept by hand because JD's API cannot
  answer the question: `getAccountInfo` returns an empty `infoMap`, and nothing
  else distinguishes the two kinds.
- **A parity check for the settings pages** (`web/check-settings-pages.mjs`, run
  by CI). The rail and the command palette are two hand-kept lists of the same
  page set, and three pages had quietly drifted out of the palette.
- **The download list is a table you can arrange.** Every column is resizable,
  including the name; the last one stretches to the right edge, so no empty
  strip sits beside it. Progress moved to the far right and its bar is thicker
  and takes the shape setting's own corner.
- **Hoster logos** in the list's own Hoster column, beside the name, from the
  same self-cached icon the account picker draws.
- **A "do not ask again" switch on every confirmation** that can carry one, with
  a card under Settings > Appearance that lists what has been silenced and turns
  it back on.
- **Dragging a link into another package** moves it there instead of snapping
  back. Reordering inside a package was already possible.
- **Linksnappy and Offcloud** as debrid services too. Neither vendor publishes
  an API reference any more, so these two rest on what their live endpoints
  answer plus a working open-source client, and each file says so in place of a
  documentation link. Both decode loosely: an answer they do not recognise
  fails with a sentence, and Offcloud's undocumented site list simply claims no
  hosts rather than claiming hosts it cannot unlock.
- **Debrid-Link and Premiumize.me** as debrid services of their own, with the
  supported-host list, the direct link, the plan and the remaining allowance
  each of them publishes. Debrid-Link in particular could not be used through
  the JDownloader sidecar at all: its login is an OAuth device confirmation
  nobody can answer, because KnightLoader never shows JD's interface. A private
  API key has no such step.
- **An on/off switch on every hoster login**, beside the one the debrid rows
  already had. Off takes the account out of JDownloader's own list and keeps the
  credential sealed here, so switching it back on needs no password retyped.
- **"Move to package" in the right-click menu**, where JDownloader keeps it. The
  dialogue is the one the selection row's folder badge already opened.
- **The remaining allowance for services that meter in a percentage** rather
  than in bytes, so the column stops being blank for them.
- **The priority order is arrangeable.** Drag the services on the Accounts page
  into the order you want them asked in, or move a row with the two arrows
  beside it. A hand-made order beats every automatic one, including the boost a
  confirmed hoster login earns JDownloader; "Automatisch" throws it away again
  and follows the automatic ladder as it changes. The card also explains what
  the list IS - every road a link can take, which is why TorBox and yt-dlp are
  in it together - and it now shows the order the downloader actually walks
  rather than the registry's own registration-time one.
- **A "Linkeingang" card** in Settings > General for the two ways a link arrives
  without being pasted: Click'n'Load, and a clipboard watch that stages every
  link you copy. Both are also two badges in the collector's own button row.
  The clipboard watch is offered only where the browser will allow it - over
  HTTPS or on localhost - and says so where it will not; Ctrl+V into
  KnightLoader needs neither and works everywhere.
- **A plan column and a remaining-allowance bar on both account cards.** Free
  and premium are told apart from what JDownloader answers about the account
  (`validUntil`, `trafficMax`), which it could always say and was never asked.
- **The login can be given a second factor, a passkey, or both** (GlimStone
  1.15.0, "The second way in"). Two cards on the Access page rather than one,
  because they are two decisions somebody can want separately: one makes the
  password harder to abuse, the other replaces typing it. A login gains a way
  IN and never a way INSTEAD - the password keeps working in both cases, and
  removing every passkey locks nobody out.
  - **The second factor** is a six-digit code from an authenticator app
    (RFC 6238, written out in `internal/secret` rather than pulled in as a
    dependency). The enrolment renders the step it is on rather than every
    control at once: scan or type the secret, prove it with a code, then eight
    single-use recovery codes shown exactly once - which the card says BEFORE
    it shows them, and which are acknowledged rather than dismissed. The status
    line reads the server's answer, never which screen the card is on, so a
    half-finished enrolment still says off. Turning it off costs the same proof
    as using it, which is stricter than an ordinary "are you sure" and for a
    different reason: not regret, but a session somebody walked away from.
  - **And the way back in, because there is no second person here.** An
    instance has one password and no user accounts, so nobody can unlock it for
    you. `knightloader -reset-2fa` turns the factor off from the command line
    and leaves the password alone; with the app stopped, deleting the `totp`
    and `recovery` entries from `auth.json` does the same by hand. Both need
    write access to the data directory, which is the access that could already
    delete `auth.json` outright and take the password with it - so this grants
    nothing new, and it is documented rather than hidden, because a way back
    nobody knows about is not a way back.
  - **Passkeys**, with the refusal that is most of the feature. WebAuthn binds
    a credential to a DOMAIN, so a browser refuses the exchange on a bare IP
    address and again on a certificate it does not trust - which is the default
    KnightLoader install, reached at `http://[LAN IP]:8749`. That gets no
    control at all plus the paragraph saying what is wrong, in the reader's own
    language: the server's verdict crosses over as a boolean and its English
    sentence stays a diagnostic for the log. A key records the address it was
    registered for, and one that cannot answer here is MARKED rather than
    hidden, because a key somebody deliberately created must never look lost.
  - **The login route grew a throttle**, and it had to: a password is long and
    slow to check, a six-digit code is a million possibilities and an HMAC. It
    sits in front of the whole route rather than only the code half, so failing
    the uncounted half cannot be the way around it.

### Changed

- **Two things that look wrong on a fresh install and are not.** Worth reading
  before filing either as a bug. First: the health card reports "running, with
  one fault" out of the box, because the download folder does not exist until
  something has been downloaded into it. That is deliberate and not a special
  case: the identical state is how a bind mount that did not come up presents,
  which is the expensive one, and the remedy sentence explains it in plain
  words. It clears itself the moment anything downloads. Second: anybody who
  has ever dragged a settings tab into their own order finds the new Zustand
  page at the BOTTOM of their rail rather than beside Diagnose, because the
  stored order is honoured first and whatever it does not name is appended.
- **The translation ledger has two lists now, and they mean opposite things.**
  `untranslated.json` tracked one thing: values still carrying English because no
  wave had reached them. That list is empty. What it could not express is a value
  that is English on purpose, so those 638 sat in it as debt, and the next seeding
  wave would have re-opened all of them and sent forty translators to answer the
  same question twice. They live in a second list with their reasoning written
  above them. Both are held against the catalogues the same three ways, and the
  checker refuses a key that appears in both. One rule is new and hard: a value of
  some length carrying several words may not be byte-identical to English unless
  one of the two lists says why. `de.ts` is the calibration for it, and the reason
  it can be trusted: that file is written by hand by a native speaker and 114 of
  its values equal the English one, because Downloads is Downloads and so are
  Status, Import and Online. A check counting those would fire on a correct file,
  and a check that fires on correct files gets switched off. Sentences are
  different: `de.ts` has none, the rule found eleven elsewhere, and all eleven
  turned out to be right to be English and are now written down rather than
  tolerated by a threshold.
- **The Wails CLI version is read out of `desktop/go.mod` rather than pinned in
  the workflow.** The two had drifted twice: `go.mod` on v2.13.0 while CI
  installed v2.10.2, then `go.mod` on v2.15.0 while CI still installed v2.13.0.
  Neither time did anything fail loudly, the CLI simply built the module with an
  older toolchain, and the comment saying "bump these together" was a rule with
  nothing enforcing it. The step now reads the require line and fails outright
  when it cannot, because a silent fallback to `@latest` is the failure it
  replaces. The documentation guard moved with it: it used to compare the README
  against the workflow, which is why it stayed green through the second drift,
  both files carrying the same wrong number. It reads `desktop/go.mod` now, which
  is the one place the answer actually comes from.
- **The Beschriftung setting reaches the whole app.** It used to draw the sidebar
  and the settings rail and nothing else, so it read as a sidebar option rather
  than as a rule. The head card's buttons, both list toolbars and the collector's
  own buttons now follow it too. Note that the default is "Symbol und Text", so
  those controls show their labels out of the box; "Nur Symbol" restores the
  square glyph badges everywhere.
- **Every dropdown is a GlimStone control.** The `.glim-select` rule had been in
  the stylesheet since the port and not one `<select>` in the app used it, so
  eight of them were still drawing the platform's own widget chrome.
- **The plan column is text, and the allowance is one line.** The plan was a
  filled, uppercased chip in a column of ordinary words; the allowance stacked a
  bar over its figure and cost every row in both tables a second line. Allowances
  are quoted in GB throughout, the unit the vendors themselves advertise.
- **A service on an unlimited plan says how much has gone through it** instead of
  showing an infinity symbol and nothing else.
- **The sign-out button is only in the sidebar now**, and above Settings rather
  than under it. The copy on the password card is gone.
- **"Skip the collector" and the watch folder moved to the Linkeingang card** on
  the General tab, beside Click'n'Load and the clipboard watch. Four independent
  proposals for restructuring the settings were weighed and this was the only one
  that survived; everything else cost more in search words and bookmarks than it
  bought.
- **Names that say what a tab is.** "Sammler" is the "Linksammler", "Zugang" is
  "Passwort & Fernzugriff", "Hoster-Logins" are "Hoster-Konten", and everything
  about corners, colours and motion moved out of the General tab into a new
  "Aussehen" tab of its own, with the About card taking the last place on
  General.
- **Debrid services no longer appear in the hoster list.** They have their own
  card, and appearing in both made the same account look like two.
- **Click'n'Load is on out of the box, in the container too.** The image set
  `KL_CNL=0`, which is why the switch read "off" on every container install with
  no way to tell a choice from a default. It still binds `127.0.0.1` only, and
  deliberately not the LAN: the protocol carries no authentication at all.
- **The schedule could undo a hard stop.** The timetable runner reads what the
  queue should be doing, lets go of the lock, works out the answer and only then
  applies it, so a "stop everything" that landed in that window was overwritten
  by a reading taken before it happened, and a waiting download was handed the
  slot the stop had just emptied. The button read as broken. It surfaced as a
  test failing about one run in twenty, on this commit and on every one before
  it; the test for it now writes the interleaving out by hand instead of racing
  for it.
- **A debrid service with `www.` in its catalogue link was still offered as a
  hoster login.** The filter compared `www.premiumize.me` against JDownloader's
  `premiumize.me` and never matched, so a service with its own card could be
  configured twice, two different ways.
- **A help link pointed at a settings page that never existed** (`/settings/general`),
  and an unknown page id routes silently to Downloads, so the link had always
  landed somewhere else with no error anywhere.
- **The command palette could not reach three settings pages.** Accounts,
  Instances and Appearance all had components and no command; the comment there
  still explained why one of them had none.
- **Dragging a folder onto a row of a different priority now moves it there.**
  It used to do nothing, silently, and only for that case - which on a real
  list, where folders rarely all share one priority, is indistinguishable from
  drag-and-drop being broken. The dropped rows take the priority of the row they
  land on, because a list ordered by priority cannot honour the drop otherwise,
  and a message says so. The drag preview also stops snapping the aim onto the
  nearest same-priority row several places away.
- **The head card is a reading, not a page of prose**: the counters strip, the
  account chip and both explanatory sentences are gone; the speed curve moved to
  the trailing edge and is as tall as the card. Nothing on it is clickable any
  more, which is what the hamburger beside it is for.
- **One row for every list action**, the way the collector already worked - quick
  filters, search, the selection verbs and the page-level badges, all above the
  card instead of stacked in three rows around it. The search opens as a popover
  under its badge.
- **The status column says what it means in each list**: "Verfügbarkeit" with a
  green or red dot in the collector (amber on a package whose links disagree),
  and the transfer state with its own glyph in the download list.
- **A selected row is visibly selected** - the mark is the theme accent and an
  edge, and it survives the rainbow wash that used to paint over it.
- **The quick settings read as sentences**: one field per row, each named after
  what it counts, each with its own bubble.
- **Relay and access texts rewritten**, including four distinct sentences for the
  connection state (project relay, own relay, no relay at all, and no contact
  with a relay that is configured).
- **A media site goes to yt-dlp even when a debrid service also covers it.**
  TorBox's host list includes streaming sites and TorBox outranks yt-dlp, so on
  an instance with a TorBox key a YouTube link was fetched as one nameless file
  instead of becoming the five rows with a quality to pick. TorBox keeps those
  sites only when yt-dlp is not running at all.
- **The site icon is looked for the way a browser looks for it**: the page's own
  `<link rel="icon">` declarations first, including ones on a different host,
  then the two well-known paths, and the largest image found wins. Sites whose
  icon sits on a CDN had no logo at all before, and a 16-pixel favicon.ico was
  taken over the 180-pixel icon beside it.
- **yt-dlp downloads in parallel fragments and chunked ranges**, which is what
  the speed difference against JDownloader on the same video was. A speed limit
  is divided across the fragments, so the cap still means what it says.
- **The Debrid and Hoster cards say what they are for**, including what a debrid
  account is and why it is the recommended way; the notes on Comment and Unpack
  archives were rewritten in plain words.
- **No explanation bubble on the collector and list card titles.** The one
  explanation the table still needs, how to sort and where the column menu is,
  moved from the header row onto the card's own title badge.
- **No "Enabled" column in the download list.** It is the collector's own "take
  this along when I press start"; once a link is in the queue the switch that
  means something is pause.

### Security

- **An event target's headers no longer follow a redirect to somebody else.** A
  target row's header values are treated as secrets throughout, and the comment
  above them says so in capitals, because that is where a ntfy token or a Matrix
  access token lives. The HTTP client sending those events followed redirects,
  and a redirect is a reply from the address the operator typed telling the
  client to repeat the request somewhere else, headers included. So an operator
  who mistyped a host, or whose ntfy instance moved, could hand a Matrix token
  to whatever answered at the new address, and nothing in the UI would have said
  anything went anywhere unusual. The client now refuses redirects outright and
  reports a 3xx as its own problem kind rather than folding it in with "the
  server said no", so the test button names what happened instead of showing a
  status code. `internal/mediahook` closed the same hole first; this was its
  sibling, and the fix names it so the next transport gets checked before it
  ships rather than after. The test was written before the fix and watched to
  fail: it stood up two servers, redirected from one to the other, and read
  `gotify-secret-value` out of `X-Gotify-Key` on the second.

### Fixed

- **yt-dlp's own explanation was being thrown away before anything read it.**
  A failure kept the last line of its output and then the last 200 bytes of
  that line, and the line that says "sign in to confirm you are not a bot" is
  about 400 characters long. So the one piece of evidence worth having was
  destroyed on the way in, and every such failure arrived as a truncated
  fragment. The whole buffer is kept now and read for six causes that call for
  six different answers: a bot check, members only, geo-blocked, deleted, DRM,
  and an extractor that has stopped working.
- **A test double could take the whole test suite down with it.** It closed its
  channel on every call, so a second probe was not a failed test but a panic,
  which aborted every remaining test in the package and printed a stack naming
  neither the test nor the URL. It arrived exactly that way: green through three
  full runs here, red once on CI, with nothing in the output to say what had
  happened. The second call is now reported with its URL and the run continues.
  Why anything probes twice is still open; the evidence just stops being
  destroyed.
- **A refused folder named the wrong field.** One validator checks five
  different folders (the download folder, the working folder, a category's, a
  batch's and a single download's) and every one of them reported "the download
  folder must be an absolute path". So the field that failed was the one field
  the message did not name, and typing a relative path into the new working
  folder sent people off to fix a download folder that was fine.
- **A queue held back by the free-space floors said "all slots busy".** The disk
  guard's own reason was the only one of the nine with no word for it, so the
  list showed a different and wrong explanation, and the obvious thing to do
  about it, raising the concurrency limit, would have changed nothing.
- **A category you added and had not named yet vanished on save**, with the
  refusal shown in English on a German page. An unnamed row now waits on the
  page instead of being sent, and joins the list the moment it has a name, which
  is the moment the server would accept it.
- A link switched off in the collector is no longer started by "start
  everything"; it stays where it is and the toast says how many were passed over.
- Progress bars no longer animate while the queue is stopped. The looping bar
  now means "bytes are moving", not "this row has no size yet".
- A container's own crawl verdict is kept, so a freshly opened DLC shows online
  or offline per link immediately instead of staying grey until a manual check.
- The variant pickers are the app's own menu rather than the operating system's
  widget, which no stylesheet could reach.
- The audio menu offers AAC, ALAC and Vorbis where the source carries them, and
  the video ladder covers 144p to 4320p.
- The remote-access card follows the relay's state live instead of only after a
  reload, and the address field accepts a bare host name.
- Folders can be dragged in the download list. The queue accepted the move all
  along; the list drew its own order with a comparator that contradicted itself
  as soon as one link in a folder had failed, so the folder stayed anchored to
  its dead link.
- A media link no longer lands in a folder named after the URL's path while its
  title is being fetched. It stays ungrouped for those few seconds and then
  takes the video's own name, or the old guess if the probe fails.
- The "handed to JDownloader" bar in the collector stops when the container's
  links actually arrive, instead of sweeping until the handover expires, and it
  runs the full width of the card.
- The "new account" dialogue no longer offers the captcha solvers, which are
  configured on their own settings page and never appeared on this one.

## [1.0.0] - 2026-09-02

The first release of KnightLoader itself: server, web interface and desktop
build. The app and the extension are versioned separately, see Versioning
above.

### Added

- **Collector** that stages links before anything downloads, with name, size,
  availability and the backend that will take each one. A link no backend
  handles is still shown, with the reason attached, and can be rechecked
  without re-pasting.
- **Crawling**: a pasted page becomes the files it links to. Only a link no real
  backend recognised is opened, so a plain download costs no extra request.
- **Resolvers** for direct links, TorBox, AllDebrid and Real-Debrid, yt-dlp, and
  a headless JDownloader as the catch-all. When a backend says a link is not its
  business, the next one gets a turn.
- **Scheduler** with global and per-host concurrency, priorities, manual queue
  order, and automatic retries with a growing delay.
- **Speed limit** that applies to everything and takes effect on downloads
  already running. The embedded engine has no rate-limit hook, so its traffic
  goes through a loopback proxy where the bytes are metered.
- **Download folders**: a global folder, an optional per-package subfolder, a
  per-task override, and path templates such as
  `/downloads/<jd:date>/<jd:hoster>/<jd:packagename>`.
- **Extraction** of zip, rar including multi-volume, 7z including split volumes,
  tar, gz, bz2, xz and zst. A multi-part set waits for every part before it
  opens. Encrypted rar and 7z take passwords, tried per task first and then from
  a configured list.
- **Checksum verification** against an `.sfv`, `.md5` or `.sha*` that arrived
  with the batch, or a CRC in the file name.
- **Click'n'Load** from a site's own button, including the preflight modern
  browsers require before a page may reach a loopback address. The same binary
  runs as a bridge for instances that are not on the browser's own machine.
- **Watched folder** for `.txt` and JDownloader `.crawljob` drop files, carrying
  package name, destination and archive password.
- **Multi-instance federation**: register other KnightLoaders and drive them all
  from one dashboard. Instances on the same network announce themselves over
  multicast and are one click to add, with nothing configured. Two that cannot
  reach each other directly meet through a relay you host yourself.
- **A twelve-word connection phrase.** Read it off one instance, type it into
  the next, and they find each other across networks - no account, no login,
  no port forward, no domain, and no third-party site to visit. The words are
  BIP39's, the list hardware wallets use, chosen there for the properties that
  matter here too: no two words share their first four letters, none are
  near-homophones, none carry accents. So a phrase survives being read down a
  phone line and typed on a mobile keyboard, and its checksum refuses a
  mistyped or swapped word on the spot - naming the word and its position -
  instead of letting it become a connection that silently never finds its
  sibling. The relay is told `SHA-256(domain || secret)`, never the secret, so
  whoever runs one cannot reconstruct anybody's words; showing a phrase again
  needs the instance password re-entered, because a session opened hours ago
  is not evidence anybody is still sitting there. Run the relay yourself and
  the same phrase works against it.
- **The relay cannot read what it forwards.** A second key comes out of the
  same secret under its own domain, and every proxy frame is sealed with
  AES-256-GCM under it. A relay sees which instance a frame is for and which
  request it answers, because it routes on those - not the path, not the body,
  not the API token a phone attaches. The two domains are the point: a relay
  is handed the group key in every hello frame, so a frame key derived from
  that would be one it already holds. Routing fields are bound into the seal,
  so a frame cannot be redirected and still open. A relay configured by
  hand-entered key instead of by phrase seals against everything between the
  instances and the relay, but not against its operator, who holds that key.
- **The card explains itself before it asks anything.** Twelve words is an
  odd enough thing to be handed that "what am I looking at" comes before
  "what do I press", so connecting opens with three numbered steps and a
  paragraph on what actually happens when you press them. The button names
  inside the steps come from the buttons' own translation keys rather than
  being written into the sentence, so a step cannot end up quoting a label
  that says something else in that language.
- **Getting the app lives with getting the extension.** Both answer the same
  question - how do I reach this from somewhere that is not this browser tab -
  so the app card moved onto the tab that already held the bookmarklet and the
  extension, now called Browser & App. The store badges are the real artwork,
  with a direct APK download beside them, which is the one of the three routes
  that works before a store listing exists.
- **Instances can be hidden from the sidebar** the way Accounts already could,
  through a settings tab of the same shape - useful for anybody running the
  one instance, whose Instances page lists exactly itself, forever. Each
  instance's card now carries the app's mark down its left edge.
- **The unprotected-instance warning stopped being a banner.** It fired on
  every load of every container, because a container binds every interface in
  its own namespace by design, and it was saying what the password card three
  centimetres above it already said. It is now a second line on that card, in
  the warning colour, next to the field that fixes it.
- **Tailscale is gone.** It had been in this card since before the relay
  existed, when it was the only way in from outside, and merging the cards
  moved it rather than removing it - so the page whose whole point is not
  needing a third-party login kept offering one. Nobody ever had to use it;
  the phrase never touched it. Its one unique job was handing out a public
  address a stranger's browser could open, and the answer to that is now your
  own domain in front of a reverse proxy. Self-hosting the relay moves to
  Settings → Advanced (`relayUrl`, `relayServe`), which lists every setting
  this instance has.
- **The relay gets its own certificate.** Set `KL_RELAY_DOMAIN` and it
  terminates TLS itself over TLS-ALPN-01 - no reverse proxy, no certbot, no
  renewal cron, and no port 80, because the challenge completes inside a
  handshake on 443. Repeated failed handshakes from one address back off, so a
  relay on a public address is not a free guessing gallery.
- **Being in the group is the credential.** A request arriving over the relay
  came off a socket the relay only joins to connections presenting the same
  group key, so the sender has already proved it holds the phrase - and a
  password-protected instance accepts its own siblings instead of answering
  401 to all of them. A pairing code used to be what closed that gap, one peer
  at a time; it is gone, and nothing replaced it because nothing needs to.
  What a sibling may reach is an allowlist rather than a property each route
  happens to have: tasks, links and the queue, plus reading the auth state,
  the peer list and the instance's own accent. Not the settings, not the
  accounts, not the phrase.
- **The phone joins the group too.** Twelve words, and every instance appears
  at once - where it used to want a relay address, a relay key and then an API
  token per instance, and saved one instance per visit. It decodes the phrase
  itself, because the case the phrase exists for is the one where there is no
  server to ask.
- **The Android app asks for four fewer permissions**, and the four it dropped are the reason Play Protect blocked the install: `SYSTEM_ALERT_WINDOW` ("draw over other apps"), the microphone, biometrics and external storage. None of them came from this code. expo-camera brings the microphone along because it can also record video, React Native brings the overlay permission for its own developer overlay, and expo-secure-store brings biometrics for an option that is not used here. A download manager asking for the microphone and permission to draw over other apps looks like malware, and Play Protect was right to say so. What remains is camera, internet, and network and Wi-Fi state.
- **One instance can be the relay**, from a switch on the Access tab, instead of
  a second program on a second address. It answers under `/relay/connect` on the
  address that instance already uses, behind the same reverse proxy and the same
  certificate, and it admits only the relay key that instance stores - so
  turning it on does not make a published address a meeting place for whoever
  finds it. Off, the route answers 404, exactly as a build without the feature
  does. What it cannot change is the one thing a relay needs: it is the third
  point both sides dial out to, so the instance hosting it has to be reachable.
- **One card for connecting.** It used to be several, each showing a different
  piece of the plumbing to somebody who came for an answer. There is one now,
  named for the two things it does - connect your instances, and reach this one
  from anywhere - and it opens with the answer rather than the machinery: one
  sentence saying whether the group is up, then the phrase. Everything that was
  a third and fourth way to arrive at the same place is gone rather than folded
  away, because a fold is still a thing to wonder about.
- **The app and the extension follow GlimStone**, the design language the web
  UI already speaks: the same palette, the same corner shapes, the same
  Sunflower-gold accent before anyone touches a picker. The app takes its look
  from the instance it is connected to, so opening the app and that instance's
  web interface side by side shows one product rather than two opinions - with
  a local override for anyone who wants a different colour on their own phone.
- **Rainbow in the app**: a long list of downloads reads as distinct rows
  instead of one gold wall. Shown rather than set, because the palette offset
  lives on the instance - two clients of one server disagreeing about the
  colour of a download is a bug, not a preference.
- **Problems?** in the app's settings and the extension's options: the version,
  the platform and the shape of the configuration, copied in one tap or opened
  as a prefilled report. No address, no token and no relay key is in it - an
  address is somebody's home network and a token is a credential, and both
  would otherwise be pasted into a public issue by anyone who trusted the
  button.
- **Connect from anywhere**: the Android app finds servers on its own network
  and fills the address in; the browser extension can send to a peer that has
  no address of its own, by routing through an instance that does; the desktop
  build finds and adds instances even though nothing can dial it back. See
  [docs/connecting.md](docs/connecting.md).
- **Access control**: an optional password lock with signed session cookies,
  off by default.
- **The download list is a real table**: sortable columns you choose, packages
  drawn as rows of their own with a folder glyph and a triangle that collapses
  them, and a right-click menu on packages and files. Which packages are folded
  survives a reload.
- **Settings** as thirteen sub-pages behind one shell, with the set and the order
  coming from the server so the tab bar, the modules page and the index all read
  one list. Among them a **module registry** whose switches really do switch a
  subsystem off, a **connection manager**, and an **Advanced** page generated
  from the Go configuration struct by reflection, so a new setting cannot be
  added without becoming visible.
- **Rules**: the Packagizer and the link filter in one editor, and a holding area
  that keeps what a filter caught instead of discarding it, so a rule that was
  too broad can be seen and undone.
- **Reconnect** in four methods: run a program, replay recorded HTTP requests,
  UPnP (which needs no router details at all, because it asks the network where
  the gateway is), or run a script through a named interpreter. A recorded
  LiveHeader `[[[HSRC]]]` script imports directly, reporting which of its blocks
  mapped alongside which did not. The automatic reconnect fires only when a
  backend itself asked for a later retry, never while the queue is halted, and
  never more than one at a time.
- **Native desktop applications** for Windows, macOS and Linux alongside the
  container. The window is a webview served by the very same HTTP handler the
  container serves, so the engine, the resolvers, the API and the interface are
  not a second implementation that can drift from the first. Every release tag
  builds all three and attaches them to the release.
- **42 languages**, each fetched only when chosen, right-to-left included.
- **GlimStone**, the design language the interface is built on, documented in
  `docs/design-language.md`. Its CSS prefix is `glim-`. The palette is IBM
  Carbon, the same values the sibling apps already use: a shared design language
  has to share the ground first, so GlimStone contributes the system rather than
  a second set of greys.
- **Adjustable corners** — round, soft or square — driven by one token, so the
  whole interface changes together instead of arriving half converted.
- **Adjustable accent** with eight presets and a free colour. The text placed on
  the accent is derived from its luminance rather than configured separately.
- **Rainbow accent**: a palette of eight hues handed out by position, so a long
  download list reads as separate rows. Position, not a hash of the task id: the
  hash kept a row's colour when the rows above it finished, which sounds better
  until three rows share eight buckets and two neighbours come out the same
  colour, which is the one thing the mode exists to prevent. It has a reactive
  mode that rests neutral and colours only what is hovered or running, an
  optional rotation of the starting hue, and all eight colours are editable.
- **Info bubbles.** An explanation now sits behind a neutral `(i)` beside its
  label instead of as grey prose under the control. It opens on hover and on
  focus, closes on Escape, and is rendered at document level so no card or
  scroll container can clip it.
- **BitTorrent and magnet links** as a fourth resolver alongside direct links,
  yt-dlp and JDownloader: selective per-file download, a seed-to-ratio-or-
  duration target, port mapping, and a private torrent's own metadata
  switching off DHT and peer exchange for it automatically, no toggle
  required.

### Security

- Removing a peer now ends its credentials. It used to delete a line and
  nothing else, leaving that peer a live, full-power API token indefinitely,
  and leaving this instance's own credential for it to be inherited by whatever
  was registered under the same name next.
- Nothing announced over multicast is trusted: fields are length-capped on
  arrival and the peer list is bounded, so a device on the network cannot grow
  it without limit.
- Adding a discovered instance exchanges no credentials, and the interface now
  says so instead of claiming otherwise. A password-protected peer added that
  way is reported as having refused, rather than as offline.
- The API no longer sends a wildcard CORS header and the WebSocket no longer
  accepts any origin, which together stopped another website from driving an
  instance through the visitor's browser.
- The Click'n'Load endpoints accept POST only. Answering GET made them a browser
  simple request, which any page could have used to queue downloads and archive
  passwords without the user knowing.
- The JDownloader provisioner fetches over HTTPS and checks the downloaded bytes
  really are an archive before executing them.

### Fixed

- A peer that REFUSES this instance is no longer shown as simply offline. That
  happens on its own whenever the other side sets or changes its password, and
  reported as offline it reads as a machine somebody unplugged - so the thing
  that would actually fix it is the last thing anyone would try. The status dot
  has a third state now, and it names the connection phrase.
- A YouTube link no longer lands in a folder called "watch" when its title
  arrives quickly. The name and the folder were decided by two things racing,
  and the one that lost left the guessed folder in place - so the fix worked
  only when the title took its time.
- An instance whose name is not plain ASCII, or is longer than 32 characters,
  can be addressed at all. The name is folded into one that works as a URL path
  segment ("Bürglers Keller" becomes "Burglers Keller"); before, the far side
  refused it as invalid, about a name nobody had typed and nobody could see.
- The browser extension keeps peers it cannot open a connection to, instead of
  dropping them silently and reporting "No new instances found" - the sentence
  it also showed for an empty list, a sign-in problem, an unreachable host and
  a timeout. Each of those now says what actually happened.
- The Android app's network scan reaches the whole subnet. It probed every
  address at once, and Android's HTTP client queues past 64 concurrent
  requests, so everything past the first batch timed out while still waiting
  for a slot - never sent, never answered. A server anywhere in a typical DHCP
  range was simply never found.
- Renaming an instance reaches the network immediately, rather than leaving
  every other machine showing the old name until the process restarts.
- An instance bound to loopback no longer announces a network address nothing
  serves.
- Removing a task no longer deletes what was downloaded. That was data loss on
  the ordinary "clear finished" path.
- Task IDs are checked for collisions before entering the map, where a duplicate
  would have silently orphaned a running download.
- A single compressed file unpacks beside its archive instead of into a folder
  named after the file it produces.
- A bracketed run of eight digits is no longer read as a CRC32, which had been
  stamping intact downloads as corrupt.
- A byte-order mark no longer eats the first link of a dropped text file.
- One slow WebSocket viewer no longer delays progress updates for everybody
  else.
- The embedded UI carries an ETag and revalidates, so a redeploy cannot leave a
  browser on a stale bundle.
- A private torrent's DHT and peer exchange refusal, and the seed-ratio,
  seed-duration and port settings on the Torrents page, are now actually
  carried into a running download - all four were previously saved and
  validated but never reached the torrent engine.
- A script started at the moment of shutdown can no longer outlive it. Asking
  "is the host still open?" and signing up to be waited for were two separate
  steps, so a run that slipped between them went untracked: shutdown returned
  while the script kept calling into an app being torn down around it, and the
  same gap could trip Go's own guard against that pattern and take the process
  down. The two steps are now one.
- The same gap is closed in the two other places it existed: the background jobs
  the app itself starts - an availability probe, a checksum pass, a dropped job
  file, the update that publishes a finished task - and the desktop build's own
  window and tray helpers. A shutdown now either waits for a job or refuses it
  outright, with nothing in between, so none of them can still be writing to a
  database or a window that has just been closed underneath them.

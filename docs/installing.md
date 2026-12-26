# Installing

## As a container

Every release tag publishes `ghcr.io/junkerderprovinz/knightloader` for amd64
and arm64. The image carries yt-dlp and ffmpeg, so nothing else has to be
installed. It also carries
Chromium for the sign-in browser, which lets you sign in to Patreon and
YouTube from the web interface ([Getting links in](getting-links-in.md)).
Chromium and the fonts for it take about 650 MB on disk and add about 260 MB
to the download. It runs only while somebody signs in.

```sh
docker run -d --name knightloader \
  --restart unless-stopped \
  -p 8749:8749 \
  -v /path/to/appdata:/data \
  -v /path/to/downloads:/data/downloads \
  -e TZ=Europe/Berlin \
  ghcr.io/junkerderprovinz/knightloader:latest
```

Then open `http://<host>:8749`.

The password is optional. Without one, anybody who reaches the port can use
everything, so set one under Settings, Security before others can get there. To
reach KnightLoader from outside you don't have to open a port:
[pairing](connecting.md) with the phone app, the browser extension or another
instance works over the relay.

The container starts as root only for a moment and then runs as uid and gid 1000.
Folders that Docker has just created for it, which belong to root and are empty,
are given to that account. A folder that already holds something keeps its owner, and if
KnightLoader cannot write it, the log names the `chown` to run on the host.
`-e PUID=<uid>` and `-e PGID=<gid>` choose another account.

While it is root, KnightLoader also reads the identifier of the mainboard, which
opens [its key](#what-the-password-encrypts) after a restart. Then it gives root
up for good. Every file it writes belongs to `PUID`:`PGID`, and the programs it
starts, such as yt-dlp, ffmpeg, qBittorrent and your own scripts, run as that
account too.

On Unraid, install KnightLoader from Community Applications. Its template sets
`PUID` to `99`, `PGID` to `100` and `UMASK` to `000`. Finished files then land
as `nobody:users` with mode 0666 and their folders with 0777, so the account you
use over SMB can move, rename and delete them. `UMASK` is read the way
linuxserver.io images read it, as an octal mask such as `000`, `002` or `022`.
Settings, Health & diagnostics shows which user and mask are in force.

A container started with `--user 99:100`, as older versions of the template do,
works too. It runs as that account from the start and does not read `PUID` and
`PGID`. It cannot read the mainboard's identifier, so the identifiers of the
built-in disks open the key instead. If you add or remove `--user` while a
password is set, KnightLoader asks for the password once.

On TrueNAS, install KnightLoader from the
[app catalog](https://apps.truenas.com/catalog/knightloader_community/): open
Apps, then Discover Apps, and search for KnightLoader.

### Updating the container

A container does not update itself. The Version card under Settings, Info
tells you when a newer release exists, and **How to update** leads here: pull
the new image the way you deployed this one, with `docker pull` and a new
container, an update in Unraid's Docker tab, or Watchtower. Settings, accounts
and downloads live in `/data` and stay.

<!-- The Security pages of installed releases link to the two old names. -->
<a id="app-key"></a>
<a id="encryption-key"></a>

### What the password encrypts

One password does everything: it is asked for at the sign-in, it encrypts what
KnightLoader keeps, and it locks the backups. Without a password KnightLoader
works the same, but everything it keeps stays readable, and the settings say so.

While a password is set, KnightLoader encrypts its settings, the stored logins,
the hosters, the history, the databases and the logs in the data folder. Whoever
copies the folder, through a backup plugin for instance, can read none of it. If
you remove the password, the files go back to being readable.

Downloaded files are not encrypted. Neither is what other programs keep in the
data folder: the torrents qBittorrent knows, the profile of the sign-in browser
and, in the desktop app, the files of the window's web view. The hosters' icons
in `icons/` are named after their sites.

KnightLoader opens its files by itself on the machine it runs on, so nobody has
to sign in after a restart before it works again. What happens to the downloads
the restart cut off is up to **After a restart** under Settings, Downloads.

The key lies in `key.json` in the data folder, sealed to your password, to your
recovery codes and to the machine: to the identifier of its mainboard, or to
those of its built-in disks where the mainboard has none. The desktop app seals
it to the operating system's credential store instead. If KnightLoader finds
none of these, the key stays readable in the file, and the settings say so.

**Require sign-in** decides whether visitors need the password. With it off,
everyone who reaches KnightLoader can use it, and its files stay encrypted all
the same.

#### Moving to another machine

Copy the data folder and start KnightLoader on the new machine. It asks once for
the password or a recovery code, and its downloads wait until then. After that
the new machine opens the folder by itself. A new mainboard in the same machine
counts as another machine.

A code from **Forgot password?** does not open a folder that was moved. It sets a
new password where the key is already open.

#### Recovery codes

A recovery code opens the data folder when the password is gone. The settings
create five of them and show them once, so keep them away from the machine. Each
code works a single time, and new codes replace the old ones. If you lose the
password and all codes, nobody can open the folder on another machine.

These are not the codes of two-factor authentication, which stand in for the
authenticator app at the sign-in.

#### Updating from an older version

Older versions could be given a key in the variable `KL_APP_KEY`. KnightLoader
moves that key into `key.json` at the first start and does not use the variable
after that, so you can remove it. It does the same with the key the desktop app
had in the credential store or behind its master password. Type the master
password once more, and it becomes the password of the app.

KnightLoader does not know your password until you sign in with it. After the
update, sign in once, and it starts to encrypt.

Versions up to 3.2.0 cannot read an encrypted folder. Remove the password under
Settings, Security before you go back to one of them.

#### Backups

While a password is set, the backups you download and the automatic ones are
locked with it. To restore one, type the password it was made with, on any
machine. A backup keeps that password when you change yours later.

Backups of older versions restore as before, with the password they were made
with. Files that end in `.zip.sealed` need the key of the instance that made
them, so keep that key as long as you keep such a file.

#### Reading an encrypted file

`knightloader unseal` prints a file of the data folder as it reads without the
encryption. The file itself stays encrypted.

```sh
docker exec knightloader knightloader unseal /data/settings.json
```

On a machine that does not open the folder by itself, it asks for the password
or a recovery code, so add `-it` after `docker exec` there. It changes nothing in
the data folder, so a recovery code used here stays good. The databases have no
text to print.

### Behind a reverse proxy

KnightLoader works on a host name of its own, such as `https://kl.example.com`,
and just as well in a folder of another one, such as `https://example.com/kl/`.
Either way the proxy has to pass the WebSocket upgrade through and, when it
terminates TLS, send `X-Forwarded-Proto`. The reverse proxy check under
Settings, Network checks both from your browser.

For a folder, KnightLoader has to know the path. There are two ways to tell it:

- Set `KL_BASE_PATH=/kl` in the container's environment. The proxy may pass
  the prefix on or strip it.
- Set nothing, and let the proxy strip the prefix and name it in
  `X-Forwarded-Prefix`. Traefik's StripPrefix middleware sends that header by
  itself; in nginx add `proxy_set_header X-Forwarded-Prefix /kl;`.

If both are there, `KL_BASE_PATH` wins. The prefix has to be a plain path:
letters, digits and `-._~` between the slashes. It cannot begin with `/api`,
`/relay` or `/dav`, since the instance answers those without the prefix too.

nginx, passing the prefix on, with `KL_BASE_PATH=/kl`:

```nginx
location /kl/ {
    proxy_pass http://knightloader:8749;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
}
```

Traefik, stripping it, with nothing set:

```yaml
labels:
  - traefik.http.routers.knightloader.rule=Host(`example.com`) && PathPrefix(`/kl`)
  - traefik.http.routers.knightloader.middlewares=knightloader-strip
  - traefik.http.middlewares.knightloader-strip.stripprefix.prefixes=/kl
  - traefik.http.services.knightloader.loadbalancer.server.port=8749
```

Caddy, passing it on, with `KL_BASE_PATH=/kl`. The `redir` line sends the bare
`/kl` to `/kl/`, which `handle /kl/*` would not match. `handle_path` in place of
`handle` works too: it strips the prefix, and `KL_BASE_PATH` still names it.

```
example.com {
    redir /kl /kl/
    handle /kl/* {
        reverse_proxy knightloader:8749
    }
}
```

Caddy, stripping it, with nothing set. `handle_path` takes the prefix off, so
`header_up` has to name it:

```
example.com {
    redir /kl /kl/
    handle_path /kl/* {
        reverse_proxy knightloader:8749 {
            header_up X-Forwarded-Prefix /kl
        }
    }
}
```

Once the path is known, the instance uses it everywhere: the session cookie,
the installed web app, its share target and the bookmarklet all include it.
Where you name the instance yourself, include the path too: for the
Click'n'Load bridge (`-bridge https://example.com/kl`), and as the relay
address on the others when this one has "Instance as relay" chosen in the
relay card under Settings, Pairing. The phone app takes that address from the
QR code beside the twelve words or from the copied phrase, and the browser
extension from the Relay field on its options page.

The path does not separate the instance from the other applications on the
host. They share one origin with it, so a page served by any of them can call
KnightLoader's API with your session, whatever path the cookie carries. Only a
host name of its own keeps them apart, so give it one unless you trust
everything else on that host.

The container's health check and the LAN address `http://<host>:8749` keep
working without the prefix.

### Building the image yourself

```sh
docker build --build-arg VERSION=preview --build-arg COMMIT="$(git rev-parse HEAD)" -t knightloader:preview .
```

Pass both arguments. `.dockerignore` keeps `.git` out of the build context, so
the toolchain inside the image has no repository to read, and without `COMMIT`
the binary cannot tell which revision it is. `VERSION` shows under the
wordmark, and `COMMIT` answers as `commit` on `GET /api/health`.

## As a desktop app

The desktop app is the same binary in a native window instead of a browser tab.
The engine, the resolvers, the API and the interface are identical, because the
window is served by the same HTTP handler the container serves.

Every release tag builds `windows/amd64`, `windows/arm64`, `darwin/universal`,
`linux/amd64` and `linux/arm64`, and attaches each archive to
[that release](https://github.com/junkerderprovinz/knightloader/releases/latest).
Take x64 for most computers and ARM64 for one with an ARM processor, such as a
laptop with a Snapdragon chip. The macOS bundle is universal, so it runs on
Intel and on Apple silicon. A running instance offers the same downloads under
Settings, Apps, and picks the matching build when the browser reports the
processor.

Windows and Linux also get an **installer** beside each zip. On Windows it puts
KnightLoader under `C:\Program Files\KnightLoader` for everyone on the computer,
or into another folder you pick, and asks for an administrator once, while it
installs; later updates ask nobody (see [Updates](#updates)). Two switches
decide on a Start menu entry and a desktop shortcut, both on at first, and both
go to every user. The next install, silent or not, starts from your answer and
removes a shortcut you left out. On the way it removes an installation for you
alone under `AppData\Local\Programs`, and it never touches your settings,
and accounts in `%APPDATA%\KnightLoader`. The
`KnightLoader.exe` in the zip is the same program as a portable copy that needs
no installing.

On Linux the installer is for you alone and asks for no password. It puts
KnightLoader in `~/.local/share/com.junkerderprovinz.knightloader` and adds it
to the application menu, with a desktop icon if you want one. Right-clicking
the menu entry offers to uninstall it. That copy updates itself like the one
from the zip. Make the downloaded file executable first
(`chmod +x knightloader-linux-amd64-installer`).

The desktop app fetches yt-dlp for video sites into its data folder, checked
against the release's `SHA2-256SUMS` and yt-dlp's signature on them: the installer does it on Windows and
Linux, and the macOS app, a copy from the zip, the AppImage and the Flatpak do
it at their first start. From then on KnightLoader keeps it current, see
[Keeping the components current](#keeping-the-components-current).

ffmpeg and ffprobe, which join video with its audio and convert, are not in
the download. On Windows and Linux the desktop app fetches the LGPL build from
[FFmpeg-Builds](https://github.com/FFmpeg-Builds/FFmpeg-Builds) into its data
folder during the install, or at the first start, when there is no ffmpeg on
`PATH`, checked against that release's checksums. On macOS, where that
project builds nothing, put ffmpeg on `PATH` yourself. An ffmpeg already on
`PATH` is always the one used.

Deno, the JavaScript runtime yt-dlp needs for YouTube, comes the same way, on
macOS too. The installer, or the first start of a copy installed before it,
fetches the official build from
[Deno's releases](https://github.com/denoland/deno/releases) into the data
folder, checked against its published checksum. A Deno on `PATH` or in
`KL_DENO` is used instead when there is one.

Earlier versions kept a second download backend in the `jd` folder of the
data folder and its Java runtime in the `jre` folder. KnightLoader removes both
once at its next start.

qBittorrent, which KnightLoader runs for torrents, is fetched the same way: the
installer puts the version KnightLoader pins into `tools/qbittorrent` in the
data folder, and an app without an installer fetches it at its first start.
The container fetches it at its first start too, from
[userdocs/qbittorrent-nox-static](https://github.com/userdocs/qbittorrent-nox-static),
since the image carries no qBittorrent of its own. Each build is checked
against the SHA-256 KnightLoader carries for it before it runs.

On Linux the window needs WebKitGTK: `libwebkit2gtk-4.1-0`. The
[AppImage](#the-appimage) and the [Flatpak](#the-flatpak) bring their own.

The desktop app encrypts its data folder with
[the same one password](#what-the-password-encrypts). It keeps what opens the
folder in the operating system's credential store: Windows Credential Manager,
the macOS Keychain or the Secret Service on Linux. Without a usable credential
store the key lies readable in the data folder, and the settings say so.

<a id="master-password"></a>

The window locks on **Lock now**. It locks after an idle time as well once you
pick one, which is off until you do. Locking hides the interface and refuses the
API, but downloads keep running, since the key stays in memory until the app
quits. The phone app and the browser extension say that the desktop app is
locked until someone unlocks it at the computer, and they can never unlock it or
change the password themselves.

While a download is running, or its files are being checked, unpacked or moved,
the desktop app keeps the computer from going to sleep, and once nothing is
left to do it lets it sleep again. The screen can still turn off. The switch is on the Automation page, at the top of the Idle card. On
Linux the app asks logind for a sleep lock, which a local desktop session gets
without a password.

### The Flatpak

Add my Flatpak repository once, and new versions come through `flatpak update`
or your software center like your other Flatpaks:

```sh
flatpak remote-add --user --if-not-exists junkerderprovinz https://junkerderprovinz.github.io/flatpak/junkerderprovinz.flatpakrepo
flatpak install junkerderprovinz io.github.junkerderprovinz.knightloader
```

[Its page](https://junkerderprovinz.github.io/flatpak/) has an Install button
that does both in your software center. This works on every distribution with
Flatpak, Arch Linux and its relatives included.

For a computer that cannot reach the repository, every release also attaches
`knightloader-linux-amd64.flatpak` and `knightloader-linux-arm64.flatpak`. Open
one in your software center, or install it from a terminal:

```sh
flatpak install --user knightloader-linux-amd64.flatpak
```

Flatpak fetches the GNOME runtime it runs on from Flathub. The app keeps its
data in `~/.var/app/io.github.junkerderprovinz.knightloader/config/KnightLoader`
and fetches yt-dlp and ffmpeg there, as a copy from the zip
does. It can save downloads anywhere in your home folder and on the drives
under `/media`, `/run/media` and `/mnt`. A download folder anywhere else needs
an override first:

```sh
flatpak override --user --filesystem=/srv/downloads io.github.junkerderprovinz.knightloader
```

The Flatpak never replaces itself, so its switch on the Version card is
**Check for updates automatically**, which only looks. `flatpak update` brings
the new version, or you install the newer file by hand. It is built from the same sources as the
other downloads but without the DLC service key, so it cannot open a `.dlc`
file. It keeps the computer awake through the desktop's Inhibit portal,
but cannot put it to sleep once the queue is done, so the Idle card does not
offer that there. On Wayland the clipboard watch sees a copied link once the
window is in front, since the runtime has no `wl-paste`.

### The AppImage

Every release also attaches `knightloader-linux-amd64.AppImage` and
`knightloader-linux-arm64.AppImage`. An AppImage packs the program together
with GTK and WebKitGTK into one file, so it does not depend on the WebKitGTK
your distribution ships. It starts on Ubuntu 22.04 and on newer distributions.
Make it executable and start it:

```sh
chmod +x knightloader-linux-amd64.AppImage
./knightloader-linux-amd64.AppImage
```

It runs from wherever you keep it and updates itself like a copy from the zip:
the new version takes the AppImage's place in its folder and starts next time.
Its data lives in `~/.config/KnightLoader`, the same as the zip's, so you can
move between the two. Like the zip it comes without UnRAR, so RAR sets go to
the built-in reader unless `unrar` is on `PATH`.

### Updates

The desktop app updates itself from GitHub. It asks for the newest release,
downloads the zip for your system, or the AppImage, in the background and checks it against the
release's `checksums.txt`. The new version starts the next time you open
KnightLoader, so nothing changes while it runs, and a note in the corner of the
window says when it is ready. Pre-releases are never installed. **Update
automatically** on the Version card under Settings, Info turns this off; it is
on from the start. When **Check for updates** there finds a newer release,
**Update now** fetches it at once instead of waiting for the next daily check,
puts it in place and restarts KnightLoader into it. When a new version already
waits for the next start, the card and the note in the corner offer **Restart
now** instead. A restart stops running downloads the way quitting does, and they
carry on when the new version opens.

**The installed copy** on Windows cannot replace itself, since no user may
write to its folder. A scheduled task named **KnightLoader Update** does it instead,
once a day and five minutes after the computer starts, whether KnightLoader is
open or not. It replaces `KnightLoader.exe`, sets the version shown in the list
of installed apps and writes what it did, or why it did not, to
`%ProgramData%\KnightLoader\update.log`. There is one installation, so the
switch applies to everyone on the computer: it lives in
`%ProgramData%\KnightLoader\settings.json`, which every user may change, and the
task skips its run while it is off. An open window notices within ten minutes
when the task has put a new version in place and shows the note. **Update
now** starts the task at once, which the installer lets everyone signed in to
the computer do, and the task then updates whatever the switch says. Once the
new version is in place, KnightLoader restarts into it. Where signed-in users
may not start the task yet, as after an install by an older installer, Windows
asks for an administrator instead, and the task's next run opens it. The
replaced program waits beside the new one as `KnightLoader.exe.old`, and the new
version has the task remove it once the old one has closed.

**A portable copy** updates itself while it runs: a minute after it starts and
once a day after that, in its own folder, and it stays portable. The app on
macOS and Linux does the same, and an AppImage replaces its own file. A read-only folder, or a macOS app your account
cannot change, stays as it is, and the log says why.

#### Why the task runs as SYSTEM

Program Files belongs to the administrators. A program that replaces itself
there without asking anyone needs an account that may write there, and a
scheduled task under the system account is how Windows provides one; Firefox's
maintenance service and Chrome's updater task work the same way. The task
writes to three places and nowhere else: the installation folder, usually
`C:\Program Files\KnightLoader`; its entry in the list of installed apps, under
`HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\KnightLoader`; and
`%ProgramData%\KnightLoader`, for its log. It opens no
window, listens on no port and reads nothing from any user's profile. The folder
under ProgramData belongs to the administrators, and only `settings.json` in it
is open to other users. The installer gives the installation folder the same
rights as Program Files. That leaves no file a user could swap for one the
system account would run or write to.

You can install into another folder too. Many second drives let everyone
rename what sits at their top, and whoever can rename a folder above the
installation can swap it. On such a drive the task runs as the person who
installed KnightLoader, without administrator rights, and that person may
change the installation folder. Updates arrive the same way; only the version
in the list of installed apps stays at the one first installed. The task downloads only from GitHub over HTTPS and installs a file
only when it matches `checksums.txt`.

#### Uninstalling

Uninstalling KnightLoader from the list of installed apps asks for an
administrator and removes the program, its shortcuts and its entry, the
scheduled task and `%ProgramData%\KnightLoader` with the switch and the log. The
webview cache of the person uninstalling, `%APPDATA%\KnightLoader.exe`, goes as
well. Every user's settings and accounts in
`%APPDATA%\KnightLoader` stay, so a later install picks them up, and so do the
files you downloaded.

### Keeping the components current

KnightLoader itself updates as described above, and through a new image in a
container. The programs it starts, yt-dlp, ffmpeg and Deno, share one switch on
the Components card under Settings, Info: **Update components automatically**,
on from the start. While it is on, KnightLoader asks after a newer yt-dlp every
day and after the others once a week, and downloads only what is newer. Each
download is checked against its published checksum and started once before it
replaces the copy in use, and when anything fails the old copy keeps running.
ffmpeg's builds change every night, so the weekly check fetches a new one most
weeks. qBittorrent is left out of both: private trackers let in only the
versions on their list, so it stays at the version picked on its row until you
pick another.

**Update components** at the foot of the card does all of this at once,
whatever the switch says. KnightLoader itself is checked on the Version card
above it. An ffmpeg or Deno that
was on the computer already, or that came with the container image, is never
replaced. UnRAR ships inside KnightLoader: a weekly check in the repository
looks for a newer one, and each release brings it along.

### Building it from source

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
node scripts/desktop.mjs
```

The bundle lands in `desktop/build/bin`; `--installer` adds the installer for
Windows or Linux in `desktop/build/installer`, built from `desktop/installer`
with [PommelPorter](https://github.com/junkerderprovinz/pommelporter). It is a
dev build, which never updates itself;
only a build stamped with its version, as the release workflow makes, does (see
`desktop/README.md`). Windows and macOS need only their usual toolchains. Linux
needs GTK 3 and WebKit: `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` to build.
There, install the CLI with `go install -tags gtk3 ...` as well. Without the tag
the CLI looks for GTK 4, and the error names a missing package rather than the
tag.

## The Android app

Install it from
[F-Droid](https://f-droid.org/packages/knightloader.halleluja.design/),
which keeps it up to date, or take the APK from the
[latest release](https://github.com/junkerderprovinz/knightloader/releases/latest/download/knightloader-android.apk),
with the same version number as the server beside it.
It reaches an instance on your own network or, with the twelve words, from
anywhere else: see [Connecting instances and apps](connecting.md).

## The browser extension

Chrome, Brave, Opera and Vivaldi install it from the
[Chrome Web Store](https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf),
Edge from
[Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl)
and Firefox from
[Firefox Add-ons](https://addons.mozilla.org/addon/knightloader/).
Settings, Apps on a running instance has a button for each browser that opens
its listing, with the steps beside it:

1. Press **Add to Chrome** (in Edge **Get**, in Firefox **Add to Firefox**)
   and confirm. Opera first asks for its Install Chrome Extensions add-on.
2. Pin it. Chrome and Firefox do not put a new extension on the toolbar; it
   waits behind the puzzle-piece button at the right of the address bar.
3. Paste your connection phrase into the Remote access card on the options
   page, which opens by itself on a fresh install.

A Chromium browser without a store, or a build you want to test, takes the
ZIP from the
[latest release](https://github.com/junkerderprovinz/knightloader/releases/latest/download/knightloader-extension.zip):
unpack it, open `chrome://extensions`, switch on Developer mode and choose
**Load unpacked** with the unpacked folder.

Firefox installs only add-ons Mozilla has signed, so a build you want to test
loads through `about:debugging`, This Firefox, **Load Temporary Add-on** until
the next restart. What the extension does is in
[Bookmarklet, extension and share target](browser-tools.md).

## From a checkout

```sh
go run ./cmd/knightloader      # then open http://localhost:8749
```

The web interface is committed prebuilt in `web/dist` and embedded into the
binary, so a plain `go build` gives a working server.

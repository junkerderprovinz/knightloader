# Installing

KnightLoader runs as a container on a server or as a desktop app on your computer. The phone app and the browser extension connect to either.

| You have | Take |
|---|---|
| Unraid | [Community Applications](#unraid) |
| TrueNAS | [the app catalog](#truenas) |
| a server or NAS with Docker | [the container](#as-a-container) |
| Windows or macOS | [the desktop app](#desktop) |
| Linux on the desktop | [Flatpak](#the-flatpak), [AppImage](#the-appimage), [installer](#linux) or [Arch package](#the-arch-linux-package) |
| an Android phone | [the app](#android), beside one of the above |

After the installation, go on with the [first start](first-start.md).

## As a container {#as-a-container}

Replace `/path/to/appdata` with a folder for the settings and `/path/to/downloads` with your download folder. Leave the part after the colon as it is.

```sh
docker run -d --name knightloader \
  --restart unless-stopped \
  -p 8749:8749 \
  -v /path/to/appdata:/data \
  -v /path/to/downloads:/data/downloads \
  -e TZ=Europe/Berlin \
  ghcr.io/junkerderprovinz/knightloader:latest
```

Or as a Compose file:

```yaml
services:
  knightloader:
    image: ghcr.io/junkerderprovinz/knightloader:latest
    container_name: knightloader
    restart: unless-stopped
    ports:
      - "8749:8749"
    volumes:
      - /path/to/appdata:/data
      - /path/to/downloads:/data/downloads
    environment:
      TZ: Europe/Berlin
```

Then open `http://<host>:8749` in your browser. Put the IP address of your server in place of `<host>`, for example `http://192.168.1.20:8749`. The image runs on amd64 and arm64 and brings everything along except qBittorrent, which it fetches at the first start. To use KnightLoader from outside you don't have to open a port, see [Connecting](connecting.md).

### The user the files belong to {#user}

New files belong to the user and the group with the number 1000. If your own user cannot change or delete them, give KnightLoader that user's numbers. The command `id yourname` shows them on the server as `uid` and `gid`. Enter them as `PUID` and `PGID` beside `TZ`. `UMASK` sets the rights of new files. These values suit Unraid:

```sh
-e PUID=99 -e PGID=100 -e UMASK=000
```

A folder that Docker creates belongs to this user afterwards. A folder that already holds files keeps its owner. If KnightLoader cannot write to it, the log names the `chown` command that helps.

### Unraid {#unraid}

Go to **Apps**, search for KnightLoader and install it. The template sets the user and the rights for you.

### TrueNAS {#truenas}

Go to **Apps**, then **Discover Apps**, and search for KnightLoader. Its page is in the [app catalog](https://apps.truenas.com/catalog/knightloader_community/).

### Updating the container {#updating-the-container}

A container does not update itself. Pull the new image the way you installed it:

| Installation | Update |
|---|---|
| Unraid | the update in the **Docker** tab |
| TrueNAS | the update under **Apps** |
| Compose | `docker compose pull && docker compose up -d` |
| `docker run` | `docker pull ghcr.io/junkerderprovinz/knightloader:latest`, then `docker stop knightloader`, `docker rm knightloader` and your [`docker run` command](#as-a-container) once more |

Settings, accounts and downloads are in `/data` and stay. The **Version** card under **Settings > Info** tells you when there is something new.

<!-- Installed releases link to these names. -->
<a id="app-key"></a>
<a id="encryption-key"></a>
<a id="master-password"></a>
<a id="recovery-codes"></a>

### What the password encrypts {#what-the-password-encrypts}

One password protects the sign-in, the stored data and the backups. [Password and encryption](security.md) explains what it covers, [recovery codes](security.md#recovery-codes), [moving to another machine](security.md#move) and [locking the desktop app](security.md#desktop-lock).

## Behind a reverse proxy {#behind-a-reverse-proxy}

The proxy has to pass WebSockets through and send `X-Forwarded-Proto` when it handles HTTPS. **Settings > Network** checks both from your browser.

A host name of its own, such as `https://kl.example.com`, needs nothing else. With Caddy that is:

```
kl.example.com {
    reverse_proxy knightloader:8749
}
```

### In a folder of another site {#subfolder}

For an address such as `https://example.com/kl/`, KnightLoader has to know the folder. Set `KL_BASE_PATH=/kl`, or let the proxy strip the folder and name it in `X-Forwarded-Prefix`.

=== "nginx"

    With `KL_BASE_PATH=/kl`:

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

=== "Traefik"

    Nothing to set in KnightLoader, Traefik sends the header itself:

    ```yaml
    labels:
      - traefik.http.routers.knightloader.rule=Host(`example.com`) && PathPrefix(`/kl`)
      - traefik.http.routers.knightloader.middlewares=knightloader-strip
      - traefik.http.middlewares.knightloader-strip.stripprefix.prefixes=/kl
      - traefik.http.services.knightloader.loadbalancer.server.port=8749
    ```

=== "Caddy"

    With `KL_BASE_PATH=/kl`:

    ```
    example.com {
        redir /kl /kl/
        handle /kl/* {
            reverse_proxy knightloader:8749
        }
    }
    ```

The folder may hold letters, digits and `-._~`. It cannot begin with `/api`, `/relay` or `/dav`. Wherever you enter the address of this instance yourself, include the folder.

!!! warning
    Other applications on the same host name can call KnightLoader with your session. Use a host name of its own unless you trust all of them.

If the wrong passwords of one person lock everybody out, set [Trusted proxies](security.md#trusted-proxies).

## The desktop app {#desktop}

Take it from the [latest release](https://github.com/junkerderprovinz/knightloader/releases/latest). Take x64 for most computers and ARM64 for one with an ARM processor, such as a Snapdragon laptop. KnightLoader fetches the programs it needs for videos and torrents by itself. Only [on macOS](#macos) you install one of them by hand.

### Windows {#windows}

| Download | What it does |
|---|---|
| Installer | installs for everyone on the computer, asks for an administrator once and updates itself after that |
| Portable | a single file that runs from any folder and updates itself there |

Settings and accounts are in `%APPDATA%\KnightLoader`. They stay when you uninstall KnightLoader, and so do your downloads.

### macOS {#macos}

Unpack the zip and move KnightLoader to your applications. It runs on Intel and Apple silicon.

Videos also need ffmpeg, which joins picture and sound:

1. Install [Homebrew](https://brew.sh). It fetches programs from the terminal.
2. Open the program **Terminal** and enter this line:

    ```sh
    brew install ffmpeg
    ```

3. Restart KnightLoader.

### Linux {#linux}

The installer asks for no password and puts KnightLoader into your application menu:

```sh
chmod +x knightloader-linux-amd64-installer
./knightloader-linux-amd64-installer
```

The installer and the zip need `libwebkit2gtk-4.1-0`. The AppImage and the Flatpak bring it along. Settings are in `~/.config/KnightLoader`.

### The Flatpak {#the-flatpak}

```sh
flatpak remote-add --user --if-not-exists junkerderprovinz https://junkerderprovinz.github.io/flatpak/junkerderprovinz.flatpakrepo
flatpak install junkerderprovinz io.github.junkerderprovinz.knightloader
```

Updates come with `flatpak update` or your software center. [The page of the repository](https://junkerderprovinz.github.io/flatpak/) has an install button too, and every release has a `.flatpak` file for computers without access to it.

The Flatpak can save to your home folder and to drives under `/media`, `/run/media` and `/mnt`. Allow any other folder first:

```sh
flatpak override --user --filesystem=/srv/downloads io.github.junkerderprovinz.knightloader
```

Its data is in `~/.var/app/io.github.junkerderprovinz.knightloader/config/KnightLoader`. It cannot put the computer to sleep when the queue is done.

### The AppImage {#the-appimage}

One file for Ubuntu 22.04 and newer distributions. It updates itself in its folder:

```sh
chmod +x knightloader-linux-amd64.AppImage
./knightloader-linux-amd64.AppImage
```

### The Arch Linux package {#the-arch-linux-package}

Download `knightloader-aur.tar.gz` from the release. It needs `base-devel`:

```sh
tar xzf knightloader-aur.tar.gz
cd knightloader-bin
makepkg -si
```

pacman installs yt-dlp, FFmpeg, Deno and UnRAR with it and keeps them current. For a new KnightLoader, build the package again from the newer release.

## Updates {#updates}

| Installation | How it updates |
|---|---|
| Container | [you pull the new image](#updating-the-container) |
| Windows, macOS, Linux installer, portable version, zip, AppImage | by itself, once a day |
| Flatpak | `flatpak update` |
| Arch package | you build the newer one |
| Android app | F-Droid |
| Browser extension | the store |

A new version starts the next time KnightLoader starts. **Settings > Info** has **Check for updates**, **Update now** and the switch **Update automatically**.

On Windows, the scheduled task **KnightLoader Update** updates the installed copy, whether KnightLoader runs or not. It writes what it did to `%ProgramData%\KnightLoader\update.log`.

### Programs KnightLoader uses {#components}

For videos, KnightLoader uses yt-dlp, ffmpeg and Deno. Open **Settings > Info** and find the **Components** card. The switch **Update components automatically** keeps the three current, and **Update components** does it at once. qBittorrent stays at the version you pick, because private trackers allow only some versions.

On Linux, **Use the system's programs** takes them from your package manager instead and deletes the fetched ones.

## The Android app {#android}

Install it from [F-Droid](https://f-droid.org/packages/knightloader.halleluja.design/), or take the [APK of the latest release](https://github.com/junkerderprovinz/knightloader/releases/latest/download/knightloader-android.apk). It controls a KnightLoader at home, see [the Android app](connecting.md#android).

## The browser extension {#extension}

| Browser | Store |
|---|---|
| Chrome, Brave, Opera, Vivaldi | [Chrome Web Store](https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf) |
| Edge | [Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl) |
| Firefox | [Firefox Add-ons](https://addons.mozilla.org/addon/knightloader/) |

Then [connect it](browser-tools.md#extension) with your KnightLoader.

To build KnightLoader yourself, see [Building and testing](development.md#build).

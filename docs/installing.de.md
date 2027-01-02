# Installieren

KnightLoader läuft als Container auf einem Server oder als Desktop-App auf deinem Rechner. Mit beiden verbinden sich die Handy-App und die Browser-Erweiterung.

| Du hast | Nimm |
|---|---|
| Unraid | [Community Applications](#unraid) |
| TrueNAS | [den App-Katalog](#truenas) |
| einen Server oder ein NAS mit Docker | [den Container](#as-a-container) |
| Windows oder macOS | [die Desktop-App](#desktop) |
| Linux auf dem Desktop | [Flatpak](#the-flatpak), [AppImage](#the-appimage), [Installer](#linux) oder [Arch-Paket](#the-arch-linux-package) |
| ein Android-Handy | [die App](#android), zusätzlich zu einem der oberen |

Nach der Installation geht es mit dem [ersten Start](first-start.md) weiter.

## Als Container {#as-a-container}

Ersetz `/path/to/appdata` durch einen Ordner für die Einstellungen und `/path/to/downloads` durch deinen Download-Ordner. Was hinter dem Doppelpunkt steht, bleibt so.

```sh
docker run -d --name knightloader \
  --restart unless-stopped \
  -p 8749:8749 \
  -v /path/to/appdata:/data \
  -v /path/to/downloads:/data/downloads \
  -e TZ=Europe/Berlin \
  ghcr.io/junkerderprovinz/knightloader:latest
```

Oder als Compose-Datei:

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

Öffne danach im Browser `http://<host>:8749`. Für `<host>` setzt du die IP-Adresse deines Servers ein, zum Beispiel `http://192.168.1.20:8749`. Das Image läuft auf amd64 und arm64 und bringt alles mit außer qBittorrent, das es beim ersten Start holt. Damit du KnightLoader von außen erreichst, musst du keinen Port öffnen, siehe [Verbinden](connecting.md).

### Wem die Dateien gehören {#user}

Neue Dateien gehören dem Benutzer und der Gruppe mit der Nummer 1000. Kannst du sie mit deinem eigenen Benutzer nicht ändern oder löschen, gib KnightLoader dessen Nummern. Der Befehl `id deinname` zeigt sie auf dem Server als `uid` und `gid`. Trag sie als `PUID` und `PGID` neben `TZ` ein. `UMASK` bestimmt die Rechte neuer Dateien. Für Unraid passen diese Werte:

```sh
-e PUID=99 -e PGID=100 -e UMASK=000
```

Legt Docker einen Ordner neu an, gehört er danach diesem Benutzer. Liegen in einem Ordner schon Dateien, behält er seinen Besitzer. Kann KnightLoader dort nicht schreiben, steht der passende `chown`-Befehl im Log.

### Unraid {#unraid}

Geh zu **Apps**, such nach KnightLoader und installiere es. Benutzer und Rechte stellt die Vorlage für dich ein.

### TrueNAS {#truenas}

Geh zu **Apps**, dann zu **Discover Apps**, und such nach KnightLoader. Im [App-Katalog](https://apps.truenas.com/catalog/knightloader_community/) hat es eine eigene Seite.

### Den Container aktualisieren {#updating-the-container}

Ein Container aktualisiert sich nicht selbst. Hol das neue Image auf dem Weg, auf dem du ihn installiert hast:

| Installation | Update |
|---|---|
| Unraid | das Update im Tab **Docker** |
| TrueNAS | das Update unter **Apps** |
| Compose | `docker compose pull && docker compose up -d` |
| `docker run` | `docker pull ghcr.io/junkerderprovinz/knightloader:latest`, dann `docker stop knightloader`, `docker rm knightloader` und noch einmal dein [`docker run`-Befehl](#as-a-container) |

Einstellungen, Konten und Downloads liegen in `/data` und bleiben erhalten. Ob es etwas Neues gibt, zeigt die Karte **Version** unter **Einstellungen > Info**.

<!-- Installierte Versionen verlinken auf diese Namen. -->
<a id="app-key"></a>
<a id="encryption-key"></a>
<a id="master-password"></a>
<a id="recovery-codes"></a>

### Was das Passwort verschlüsselt {#what-the-password-encrypts}

Ein einziges Passwort schützt die Anmeldung, die gespeicherten Daten und die Sicherungen. Was alles dazugehört, steht unter [Passwort und Verschlüsselung](security.md). Dort geht es auch um [Wiederherstellungscodes](security.md#recovery-codes), den [Umzug auf ein anderes Gerät](security.md#move) und die [Sperre der Desktop-App](security.md#desktop-lock).

## Hinter einem Reverse-Proxy {#behind-a-reverse-proxy}

Der Proxy muss WebSockets durchlassen und `X-Forwarded-Proto` senden, wenn er HTTPS übernimmt. **Einstellungen > Netzwerk** prüft beides von deinem Browser aus.

Mit einem eigenen Hostnamen wie `https://kl.example.com` brauchst du sonst nichts. In Caddy sieht das so aus:

```
kl.example.com {
    reverse_proxy knightloader:8749
}
```

### In einem Ordner einer anderen Seite {#subfolder}

Bei einer Adresse wie `https://example.com/kl/` muss KnightLoader den Ordner kennen. Setz `KL_BASE_PATH=/kl`, oder lass den Proxy den Ordner abschneiden und in `X-Forwarded-Prefix` nennen.

=== "nginx"

    Mit `KL_BASE_PATH=/kl`:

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

    In KnightLoader ist nichts einzustellen, Traefik sendet den Header selbst:

    ```yaml
    labels:
      - traefik.http.routers.knightloader.rule=Host(`example.com`) && PathPrefix(`/kl`)
      - traefik.http.routers.knightloader.middlewares=knightloader-strip
      - traefik.http.middlewares.knightloader-strip.stripprefix.prefixes=/kl
      - traefik.http.services.knightloader.loadbalancer.server.port=8749
    ```

=== "Caddy"

    Mit `KL_BASE_PATH=/kl`:

    ```
    example.com {
        redir /kl /kl/
        handle /kl/* {
            reverse_proxy knightloader:8749
        }
    }
    ```

Der Ordnername darf Buchstaben, Ziffern und `-._~` enthalten. Mit `/api`, `/relay` oder `/dav` darf er nicht anfangen. Wo du die Adresse dieser Instanz selbst einträgst, gehört der Ordner immer dazu.

!!! warning "Achtung"
    Andere Anwendungen unter demselben Hostnamen können KnightLoader mit deiner Sitzung aufrufen. Nimm einen eigenen Hostnamen, wenn du nicht allen davon vertraust.

Sperren die falschen Passwörter einer Person alle anderen mit aus, trag deinen Proxy unter [Vorgeschaltete Proxys](security.md#trusted-proxies) ein.

## Die Desktop-App {#desktop}

Du findest sie in der [neuesten Version](https://github.com/junkerderprovinz/knightloader/releases/latest). Für die meisten Rechner ist x64 richtig, ARM64 für einen mit ARM-Prozessor, etwa einen Snapdragon-Laptop. Die Programme für Videos und Torrents holt KnightLoader selbst. Nur [unter macOS](#macos) installierst du eines davon von Hand.

### Windows {#windows}

| Download | Was er macht |
|---|---|
| Installer | installiert für alle am Rechner, fragt einmal nach einem Administrator und aktualisiert sich danach selbst |
| Portable | eine einzige Datei, die aus jedem Ordner läuft und sich dort selbst aktualisiert |

Einstellungen und Konten liegen in `%APPDATA%\KnightLoader`. Wenn du KnightLoader deinstallierst, bleiben sie erhalten, deine Downloads ebenso.

### macOS {#macos}

Entpack das Zip und zieh KnightLoader zu deinen Programmen. Es läuft auf Intel und Apple Silicon.

Für Videos brauchst du noch ffmpeg, das Bild und Ton zusammenfügt:

1. Installiere [Homebrew](https://brew.sh). Damit holst du Programme über das Terminal.
2. Öffne das Programm **Terminal** und gib diese Zeile ein:

    ```sh
    brew install ffmpeg
    ```

3. Starte KnightLoader neu.

### Linux {#linux}

Der Installer fragt nach keinem Passwort und legt KnightLoader in dein Anwendungsmenü:

```sh
chmod +x knightloader-linux-amd64-installer
./knightloader-linux-amd64-installer
```

Installer und Zip brauchen `libwebkit2gtk-4.1-0`. AppImage und Flatpak bringen es mit. Die Einstellungen liegen in `~/.config/KnightLoader`.

### Das Flatpak {#the-flatpak}

```sh
flatpak remote-add --user --if-not-exists junkerderprovinz https://junkerderprovinz.github.io/flatpak/junkerderprovinz.flatpakrepo
flatpak install junkerderprovinz io.github.junkerderprovinz.knightloader
```

Updates kommen mit `flatpak update` oder über deine Softwareverwaltung. Auch die [Seite der Paketquelle](https://junkerderprovinz.github.io/flatpak/) hat einen Knopf zum Installieren. Für Rechner ohne Zugang dazu liegt jeder Version eine `.flatpak`-Datei bei.

Das Flatpak darf in deinen persönlichen Ordner speichern und auf Laufwerke unter `/media`, `/run/media` und `/mnt`. Jeden anderen Ordner gibst du vorher frei:

```sh
flatpak override --user --filesystem=/srv/downloads io.github.junkerderprovinz.knightloader
```

Seine Daten liegen in `~/.var/app/io.github.junkerderprovinz.knightloader/config/KnightLoader`. Den Rechner in den Ruhezustand schicken, wenn die Warteschlange fertig ist, kann es nicht.

### Das AppImage {#the-appimage}

Eine einzige Datei für Ubuntu 22.04 und neuere Distributionen. Sie aktualisiert sich in ihrem Ordner selbst:

```sh
chmod +x knightloader-linux-amd64.AppImage
./knightloader-linux-amd64.AppImage
```

### Das Paket für Arch Linux {#the-arch-linux-package}

Lade `knightloader-aur.tar.gz` aus der neuesten Version herunter. Du brauchst dafür `base-devel`:

```sh
tar xzf knightloader-aur.tar.gz
cd knightloader-bin
makepkg -si
```

pacman installiert yt-dlp, FFmpeg, Deno und UnRAR mit und hält sie aktuell. Für ein neues KnightLoader baust du das Paket aus der neueren Version noch einmal.

## Updates {#updates}

| Installation | So kommt das Update |
|---|---|
| Container | [du holst das neue Image](#updating-the-container) |
| Windows, macOS, Linux-Installer, portable Version, Zip, AppImage | von selbst, einmal am Tag |
| Flatpak | `flatpak update` |
| Arch-Paket | du baust das neuere |
| Android-App | F-Droid |
| Browser-Erweiterung | der Store |

Eine neue Version läuft ab dem nächsten Start von KnightLoader. Unter **Einstellungen > Info** findest du **Nach Updates suchen**, **Jetzt aktualisieren** und den Schalter **Automatisch aktualisieren**.

Unter Windows aktualisiert die geplante Aufgabe **KnightLoader Update** die installierte Kopie, egal ob KnightLoader gerade läuft oder nicht. Was sie getan hat, schreibt sie in `%ProgramData%\KnightLoader\update.log`.

### Programme, die KnightLoader nutzt {#components}

Für Videos nutzt KnightLoader yt-dlp, ffmpeg und Deno. Öffne **Einstellungen > Info** und such die Karte **Komponenten**. Der Schalter **Komponenten automatisch aktualisieren** hält die drei aktuell, **Komponenten aktualisieren** erledigt das sofort. qBittorrent bleibt bei der Version, die du auswählst, weil private Tracker nur bestimmte Versionen erlauben.

Unter Linux kommen sie mit **Programme des Systems nutzen** stattdessen aus deiner Paketverwaltung, und die geholten werden gelöscht.

## Die Android-App {#android}

Installiere sie aus [F-Droid](https://f-droid.org/packages/knightloader.halleluja.design/) oder nimm die [APK der neuesten Version](https://github.com/junkerderprovinz/knightloader/releases/latest/download/knightloader-android.apk). Sie steuert ein KnightLoader zu Hause, siehe [die Android-App](connecting.md#android).

## Die Browser-Erweiterung {#extension}

| Browser | Store |
|---|---|
| Chrome, Brave, Opera, Vivaldi | [Chrome Web Store](https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf) |
| Edge | [Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl) |
| Firefox | [Firefox Add-ons](https://addons.mozilla.org/addon/knightloader/) |

[Verbinde sie](browser-tools.md#extension) danach mit deinem KnightLoader.

Wie du KnightLoader selbst baust, steht unter [Bauen und testen](development.md#build).

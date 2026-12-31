# Konfiguration

Fast alles stellst du in der Weboberfläche ein. Die Umgebungsvariablen hier sind für das, was vor dem Start feststehen muss. Keine davon ist Pflicht.

| Variable | Vorgabe | Bedeutung |
|---|---|---|
| `KL_ADDR` | `:8749` | Adresse und Port, unter denen KnightLoader erreichbar ist |
| `KL_BASE_PATH` | | Ordner, unter dem es hinter einem Reverse-Proxy liegt, z. B. `/kl`. Siehe [In einem Ordner einer anderen Seite](installing.md#subfolder) |
| `KL_DATA` | siehe [Datenordner](#data-folder) | Datenordner mit den Einstellungen, den Konten, der Datenbank und dem Schlüssel |
| `KL_CNL` | `9666` | Port für [Click'n'Load](clicknload.md) auf demselben Gerät (`127.0.0.1`), `0` schaltet es ab. Im Container ist es aus, bis du die Variable setzt |
| `TZ` | im Container UTC | Zeitzone für Zeitpläne und das Log, zum Beispiel `Europe/Berlin` |
| `PUID` | `1000` | Benutzer, als der der Container läuft und dem seine Dateien gehören. Gilt nicht, wenn du ihn mit `--user` startest |
| `PGID` | `1000` | die Gruppe, wie bei `PUID` |
| `UMASK` | die des Containers, meist `022` | wer neue Dateien und Ordner ändern darf. Bei `022` nur der Benutzer aus `PUID`, bei `000` jeder. Für Unraid passt `000` |
| `KL_YTDLP` | wird selbst gefunden | Pfad zu yt-dlp. Eine Kopie, die KnightLoader selbst geholt hat, geht vor |
| `KL_DENO` | wird selbst gefunden | Pfad zu Deno, das yt-dlp für YouTube braucht |
| `KL_UNRAR` | wird selbst gefunden | Pfad zu UnRAR von RARLAB. Ohne UnRAR entpackt KnightLoader RAR-Archive mit Bordmitteln |
| `KL_SYSTEM_PROGRAMS` | | `1` nimmt yt-dlp, FFmpeg, Deno und UnRAR vom System und holt keines davon selbst. Der Schalter in der Linux-App hat Vorrang, sobald er einmal benutzt wurde |
| `KL_QBITTORRENT` | `1` | Mit `0` holt und startet KnightLoader kein qBittorrent. Torrents schlagen dann fehl |
| `KL_QBITTORRENT_RELEASES` | `junkerderprovinz/knightloader` | GitHub-Repository mit den Windows- und macOS-Versionen von qBittorrent, für einen Fork, der seine eigenen baut |
| `KL_PACKAGED` | | `1` für ein Linux-Paket, damit die App Updates der Paketverwaltung überlässt |
| `KL_TORBOX` | | API-Schlüssel für TorBox |
| `KL_ALLDEBRID` | | API-Schlüssel für AllDebrid |
| `KL_REALDEBRID` | | API-Token für Real-Debrid |
| `KL_DEBRIDLINK` | | API-Schlüssel für Debrid-Link |
| `KL_PREMIUMIZE` | | API-Schlüssel für Premiumize.me |
| `KL_OFFCLOUD` | | API-Schlüssel für Offcloud |

Bei einem Container schreibst du sie in den [`docker run`-Befehl](installing.md#as-a-container), jede mit `-e` davor, zum Beispiel `-e PUID=1000`. In einer Compose-Datei sieht es so aus:

```yaml
    environment:
      TZ: Europe/Berlin
      PUID: 1000
      PGID: 1000
```

Auf Unraid klickst du im Tab **Docker** auf das Symbol von KnightLoader und dann auf **Edit**. Fehlt dort eine Variable, fügst du sie unten mit **Add another Path, Port, Variable, Label or Device** hinzu. **Apply** übernimmt alles.

Sonst legst du den Container nach einer Änderung neu an, ein Neustart reicht nicht. Was unter `/data` liegt, bleibt dabei erhalten:

- **Compose**: Gib `docker compose up -d` ein.
- **`docker run`**: Entfern den alten Container mit `docker stop knightloader` und `docker rm knightloader`. Führ dann den `docker run`-Befehl mit den neuen Werten aus.

Die Schlüssel der Debrid-Dienste sind auf der Seite [Konten](accounts.md) besser aufgehoben. Dort werden sie verschlüsselt gespeichert und gelten ohne Neustart.

Für das Passwort gibt es keine Variable. Den Wert von `KL_APP_KEY` aus alten Versionen übernimmt KnightLoader beim ersten Start, danach kannst du die Variable entfernen. Heb den Wert auf, wenn du noch [Sicherungen](backups.md#good-to-know) mit der Endung `.zip.sealed` hast.

## Wo der Datenordner liegt {#data-folder}

| Installation | Datenordner |
|---|---|
| Container | der Ordner auf dem Server, der mit `/data` verbunden ist, auf Unraid meist `/mnt/user/appdata/knightloader` |
| Windows | `%APPDATA%\KnightLoader` |
| macOS | `~/Library/Application Support/KnightLoader` |
| Linux | `~/.config/KnightLoader` |
| Flatpak | `~/.var/app/io.github.junkerderprovinz.knightloader/config/KnightLoader` |

Den Windows-Pfad kannst du so in den Explorer eingeben. `~` steht für deinen persönlichen Ordner.

## Jede Einstellung beim Namen {#advanced}

**Einstellungen > Erweitert** listet alle Einstellungen unter ihren internen Namen auf. Du kannst sie durchsuchen, ändern und sehen, welche von der Vorgabe abweichen. Einige wenige gibt es nur dort.

## Passwort vergessen {#a-forgotten-password}

Klick auf der Anmeldeseite auf **Passwort vergessen?** und lies den Code im Container-Log ab, bei der Desktop-App in einer Datei im Datenordner. Ein Code gilt 10 Minuten. Die einzelnen Schritte stehen unter [Passwort vergessen](security.md#forgotten).

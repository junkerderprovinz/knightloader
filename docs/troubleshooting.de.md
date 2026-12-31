# Fehlerbehebung

Sieh zuerst unter **Einstellungen > Zustand & Diagnose** nach. Dort prüft KnightLoader die Ordner, die Programme, das Netzwerk und die Konten und sagt dir, was nicht stimmt.

## Dein Problem finden {#find}

| Problem | Das hilft |
|---|---|
| Die Seite öffnet sich nicht | [Die Seite öffnet sich nicht](#page) |
| Dateien gehören dem falschen Benutzer, oder es lässt sich nichts schreiben | [Rechte der Ordner](#permissions) |
| Ein Download schlägt fehl oder wartet | [Ein Download startet nicht](#waiting) |
| Ein Hoster lehnt die Anmeldung ab | [Wenn eine Anmeldung nicht klappt](accounts.md#login-not-accepted) |
| Jedes Mal kommt ein Captcha | [Captchas](captchas.md) |
| Ein Video hat nur eine Qualität oder schlägt fehl | [Videos](#videos) |
| Ein Torrent startet nicht | [Torrents](#torrents) |
| Click'n'Load tut nichts | [Click'n'Load: Es klappt nicht](clicknload.md#problems) |
| Handy oder Erweiterung verbindet sich nicht | [Verbinden](connecting.md#relay) |
| Sonarr oder Radarr meldet einen Fehler | [Sonarr und Radarr](sonarr-radarr.md#help) |
| Ich habe das Passwort vergessen | [Passwort vergessen](security.md#forgotten) |

## Die Seite öffnet sich nicht {#page}

- Gib auf dem Server `docker ps` ein. In der Zeile von KnightLoader muss `0.0.0.0:8749->8749/tcp` stehen. Fehlt nur diese Angabe, leg den Container mit `-p 8749:8749` [neu an](installing.md#updating-the-container).
- Fehlt die ganze Zeile, starte den Container mit `docker start knightloader`.
- Geht er gleich wieder aus oder steht dort `Restarting`, gib `docker logs knightloader` ein. Die letzten Zeilen nennen den Grund.
- Nutzt du einen Reverse-Proxy, öffne KnightLoader einmal ohne ihn: Gib im Browser die IP-Adresse deines Servers mit Port 8749 ein, zum Beispiel `http://192.168.1.20:8749`. Klappt das, liegt es am Proxy, siehe [Hinter einem Reverse-Proxy](installing.md#behind-a-reverse-proxy).

## Rechte der Ordner {#permissions}

Der Container läuft als Benutzer und Gruppe 1000 oder mit den Werten aus [`PUID` und `PGID`](configuration.md). Auf Unraid sind `PUID=99`, `PGID=100` und `UMASK=000` üblich. Was gerade gilt, zeigt **Einstellungen > Zustand & Diagnose**.

Kann er in einen Ordner nicht schreiben, hilft ein Befehl, der mit `chown` anfängt:

1. Für Download-Ordner zeigt ihn **Ordner jetzt prüfen** unter **Einstellungen > Downloads**, für den Datenordner `/data` das Log des Containers.
2. Ersetz darin den Ordner durch den echten Ordner auf deinem Server, denn der Befehl nennt ihn so, wie er im Container heißt.
3. Führ den Befehl auf dem Server aus, nicht im Container.

## Ein Download startet nicht {#waiting}

Wartet ein Download, nennt die Spalte **Status** am Computer den Grund. Ist er fehlgeschlagen, steht der Grund unter seinem Namen, auch in der Handy-App. Ist der Text abgeschnitten, fahr mit der Maus darüber. Die häufigsten Gründe:

| Grund | Das hilft |
|---|---|
| Die Warteschlange ist gestoppt oder pausiert | Klick in der oberen Leiste auf **Wiedergabe**. |
| Das Volumen eines Kontos ist aufgebraucht | Warte oder füg ein zweites Konto hinzu. KnightLoader macht von selbst weiter. |
| Kein Konto kann den Link laden, und Free-Downloads sind aus | [Erlaub Free-Downloads](accounts.md#free-downloads) oder füg ein Konto hinzu. |
| Der Hoster lässt dich warten | KnightLoader zählt herunter und startet von selbst. |
| Die Platte ist voll | Schaff etwas Platz. |

Ist ein Download fehlgeschlagen, lies [Einen fehlgeschlagenen Download wiederholen](downloads.md#retry).

## Videos {#videos}

- Aktualisier zuerst yt-dlp, das Programm, das die Videos lädt. Öffne **Einstellungen > Info** und klick auf **Komponenten aktualisieren**.
- Für YouTube braucht yt-dlp ein zweites Programm, Deno. Ohne Deno gibt es weniger Qualitäten. Ob es da ist, siehst du auf derselben Seite unter **Komponenten**. Fehlt es, starte die Desktop-App neu, dann holt sie es selbst. Der Container bringt es mit.
- Ein Video für Mitglieder oder Erwachsene braucht deine Anmeldung, siehe [Mit deinem Browser anmelden](accounts.md#browser-sign-in).
- Ein Video, das in deinem Land gesperrt ist, kann über einen Proxy laufen, siehe [Wenn ein Video bei dir gesperrt ist](subscriptions.md#blocked).

## Torrents {#torrents}

KnightLoader bringt sein eigenes qBittorrent mit. Ob es läuft, zeigt **Einstellungen > Info** unter **Komponenten**. Fehlt es, konnte KnightLoader es beim ersten Start nicht herunterladen. Prüf, ob das Gerät GitHub erreicht, und starte KnightLoader neu.

## Einen Fehler melden {#bug-report}

1. Öffne **Einstellungen > Info** und klick auf **Fehlerbericht**. Du bekommst eine ZIP-Datei.
2. Öffne ein [Issue](https://github.com/junkerderprovinz/knightloader/issues/new/choose) und häng sie an.

In der Datei stehen Angaben zu deinem System, die Einstellungen ohne Passwörter und das Log. Sieh sie vorher durch, denn im Log können Namen von Dateien stehen, die du heruntergeladen hast.

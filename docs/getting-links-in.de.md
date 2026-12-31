# Links hinzufügen

Alles, was du herunterladen willst, beginnt im Linksammler. Füg dort einen Link ein oder nimm einen anderen Weg aus dieser Tabelle.

| Weg | Was er annimmt | Mehr dazu |
|---|---|---|
| Einfügen oder ablegen | Links, ganze Texte, Dateien | [Einfügen oder ablegen](#paste) |
| Container-Datei | Eine Datei mit einer Liste von Links: `.txt`, `.dlc`, `.rsdf`, `.ccf` | [Container-Dateien](#containers) |
| Linkschutz | Seiten von Filecrypt und Keeplinks | [Filecrypt und Keeplinks](#protectors) |
| Webseite | Jede Datei, auf die die Seite verlinkt | [Die Dateien einer Seite einsammeln](#pages) |
| Überwachter Ordner | Linklisten, Container, `.torrent`, `.nzb` | [Überwachter Ordner](#watch) |
| Browser-Erweiterung | Links, Downloads und Videos aus deinem Browser | [Browser-Werkzeuge](browser-tools.md) |
| Click'n'Load | Den CnL-Knopf auf einer Webseite | [Click'n'Load](clicknload.md) |
| Torrents | Magnet-Links und `.torrent`-Dateien | [Torrents](torrents.md) |
| Usenet | `.nzb`-Dateien | [Usenet](usenet.md) |
| Abos | Feeds, Kanäle und Suchen | [Abos](subscriptions.md) |
| Sonarr und Radarr | Was sie finden | [Sonarr und Radarr](sonarr-radarr.md) |
| Seedbox oder NAS | FTP-, SFTP- und WebDAV-Links | [Seedboxen](#seedboxes-ftp-sftp-webdav) |

Links zu Videos fügst du genauso ein. Das Programm yt-dlp holt sie in der Qualität, die du auswählst.

## Einfügen oder ablegen {#paste}

1. Öffne den **Linksammler**.
2. Füg deine Links in das Feld ein oder zieh Text oder eine Datei darauf.
3. Paketname, Ordner und Passwort gibst du bei Bedarf unter **Optionen** an.
4. Klick auf **Links hinzufügen**.

![Das Fenster Optionen mit dem Paketnamen, dem Ordner und den Feldern für Archiv- und Link-Passwort.](assets/screenshots/getting-links-in-paste.png)

Der Text darf unordentlich sein. KnightLoader findet Links mitten im Satz und setzt einen zusammen, den ein Mailprogramm auf zwei Zeilen verteilt hat. Links, die sich nicht hinzufügen ließen, stehen darunter mit dem Grund.

Verlangt der Hoster ein Passwort, trag es unter **Optionen** als **Link-Passwort** ein. Das **Archiv-Passwort** ist zum Entpacken da.

## Eine Container-Datei öffnen {#containers}

In einer Container-Datei steckt eine Liste von Links. Mit einem Docker-Container hat sie nichts zu tun.

Klick auf **Datei wählen** und such eine `.txt`, `.dlc`, `.rsdf` oder `.ccf` aus, oder zieh sie auf das Feld. Lässt sie sich nicht öffnen, nennt KnightLoader den Grund.

Für eine `.dlc` braucht es einen Schlüssel, der nur in den offiziellen Builds steckt. Ein selbst gebautes KnightLoader kann keine öffnen.

## Filecrypt und Keeplinks {#protectors}

Füg die Seite ein wie jeden anderen Link. Kurz darauf kommen ihre Links als ein Paket an.

| Die Seite verlangt | Was passiert |
|---|---|
| Ein Captcha | Es öffnet sich im Captcha-Fenster und in der Handy-App, und deine [Captcha-Konten](captchas.md) können es lösen. |
| Ein Passwort | KnightLoader probiert das **Link-Passwort**, dann deine **Archiv-Passwörter** und fragt dich danach bis zu dreimal. |
| Eine Browser-Prüfung oder ein Cutcaptcha | Klick im Captcha-Fenster auf **Seite öffnen** und lös die Aufgabe dort. Das klappt nur in der Weboberfläche. |

## Die Dateien einer Seite einsammeln {#pages}

1. Öffne **Einstellungen > Linksammler** und schalte **Seiten-Crawler** ein.
2. Füg die Adresse der Seite ein.

Jede Datei, auf die die Seite verlinkt, wird ein eigener Download. Bei einer **Crawl-Tiefe** von 2 öffnet KnightLoader auch die Seiten, zu denen ihre Links führen.

## Einen überwachten Ordner nutzen {#watch}

1. Öffne **Einstellungen > Linksammler** und schalte **Überwachter Ordner** ein.
2. Trag den **Ordner** ein, zum Beispiel `/watch`. Läuft KnightLoader im Container, muss es ein Ordner sein, den du eingebunden hast.
3. Leg eine Datei hinein.

Der Ordner nimmt `.txt`, `.magnet`, `.crawljob`, `.torrent`, `.nzb` und die Container-Dateien von oben. In einer `.crawljob` können Paketname, Ordner und Archiv-Passwort stehen.

| Dateiname | Bedeutung |
|---|---|
| `films.txt.done` | Übernommen |
| `films.dlc.opening` | Wird gerade gelesen. Nach einem Neustart kommt sie noch einmal dran. |
| `films.dlc` liegt noch da | KnightLoader konnte sie nicht öffnen. Warum, steht unter **Einstellungen > Zustand & Diagnose** in der Karte **Log**. |

Eine `.nzb` bleibt liegen, solange kein Usenet-Server oder passendes Konto eingetragen ist.

Der überwachte Ordner darf nicht in einem Ordner liegen, in den du herunterlädst oder entpackst, und umgekehrt auch nicht. KnightLoader speichert so einen Ordner nicht, denn sonst könnte ein fertiger Download von selbst neue Links hinzufügen. Das gilt auch für Ordner, die du bei Kategorien, [Packagizer-Regeln](rules.md#packagizer), Abos oder einzelnen Downloads einträgst. Hast du so einen Ordner schon in einer älteren Version eingestellt, funktioniert er weiter, und unter **Einstellungen > Linksammler** steht ein Hinweis.

## Torrents {#torrents}

Magnet-Links und `.torrent`-Dateien funktionieren ohne Konto, siehe [Torrents](torrents.md).

## Usenet {#usenet}

`.nzb`-Dateien gehen an deine Usenet-Server oder an einen Debrid-Dienst, siehe [Usenet](usenet.md).

## Sonarr und Radarr {#sonarr-and-radarr}

Beide nutzen KnightLoader als ihren Download-Client, siehe [Sonarr und Radarr](sonarr-radarr.md).

## Seedboxen (FTP, SFTP, WebDAV) {#seedboxes-ftp-sftp-webdav}

Eine Seedbox ist ein gemieteter Server, der Torrents für dich herunterlädt. KnightLoader holt die fertigen Dateien von dort ab, genauso von jedem anderen FTP-, SFTP- oder WebDAV-Server, etwa einem NAS.

1. Öffne **Konten** und klick auf **Eigener Server**.
2. Trag unter **Hostname** den Namen so ein, wie er in den Links steht, zum Beispiel `seedbox.example.net`.
3. Wähl das **Protokoll** und prüf den **Port**. Fügst du als Hostname einen ganzen Link ein, füllt sich beides von selbst aus.
4. Trag **Benutzername** und **Passwort** ein und klick auf **Speichern**.
5. Füg im Linksammler einen Link zu einer Datei oder einem Ordner ein:

    ```text
    sftp://seedbox.example.net/downloads/
    ```

![Das Fenster Seedbox hinzufügen mit Hostname, Protokoll, Port, Benutzername und Passwort.](assets/screenshots/getting-links-in-seedbox.png)

Bei einem Link zu einem Ordner kommen alle Dateien darin dazu, auch die aus Unterordnern.

| Gut zu wissen | |
|---|---|
| Links | `ftp://`, `ftps://`, `sftp://`, `webdav://` und `webdavs://`. WebDAV ist Dateizugriff über eine Webadresse. Hast du für einen Server und Port WebDAV-Zugangsdaten gespeichert, meldet sich KnightLoader damit auch bei `https://`-Links an und liest ihre Ordner aus. |
| Zwei Dienste auf einem Server | Leg für jeden eigene Zugangsdaten an. Sie gelten nur für ihr Protokoll und ihren Port, damit das Passwort nie an ein anderes Programm auf demselben Server geht. FTP und FTPS auf demselben Port teilen sich einen Eintrag. |
| Zugangsdaten aus älteren Versionen | Du musst nichts tun. Sie gelten zuerst für den ganzen Server, auch für `https://`-Links. Nach dem ersten fertigen Download gelten sie nur noch für dessen Protokoll und Port. |
| Passwort im Link | Wird abgelehnt, weil es sonst im Klartext in der Downloadliste stünde. |
| Falsches Passwort | Zeigt sich am Download, sobald er startet. Bei einem Ordner-Link siehst du nur einen einzigen Eintrag statt der Dateien darin. Speicher das richtige Passwort unter **Konten** und füg den Link noch einmal ein. |
| Server außerhalb deines Heimnetzes | Hast du für ihn Zugangsdaten gespeichert, läuft `ftp://` verschlüsselt, und `webdav://` wird abgelehnt. Nimm dann `webdavs://`. |
| Öffentliche FTP-Server | Brauchen keine Zugangsdaten. |
| SFTP meldet „host key changed“ | Der Server zeigt einen anderen SSH-Schlüssel als beim ersten Mal. Hast du ihn neu aufgesetzt, klick unter **Konten** an seinem Eintrag auf **SSH-Schlüssel vergessen** und starte den Download noch einmal. Wenn nicht, klick nicht darauf und frag den Betreiber, ob er den Schlüssel geändert hat. Vielleicht gibt sich ein fremder Rechner als dein Server aus. |

## Seiten, die eigene Header verlangen {#headers}

Manche Downloads klappen nur im Browser, weil die Seite deine Anmeldung prüft oder von welcher Seite du kommst. Am einfachsten [übergibt die Browser-Erweiterung](browser-tools.md#take-over) so einen Download.

Ohne sie legst du ein Header-Profil an. Header sind Angaben, die ein Browser bei jedem Abruf mitschickt, etwa `Referer` für die Seite, von der du kommst, oder `Cookie` für deine Anmeldung. Die Werte zeigt dir dein Browser: Drück F12, öffne den Tab **Netzwerk** (in Firefox **Netzwerkanalyse**) und starte den Download. Klick dann auf die Zeile mit dem Namen der Datei und kopier die Werte aus den Headern der Anfrage, nicht der Antwort.

1. Öffne **Einstellungen > Netzwerk** und klick unter **Header-Profile** auf **Profil anlegen**.
2. Füll **Profilname** aus und füg die Adresse der Seite unter **Seite** ein.
3. Trag unter **Header** jeweils **Name** und **Wert** ein, zum Beispiel `Referer` und `https://forum.example.org/`.
4. Klick auf **Profil speichern**.

Die Header gehen bei jedem Download von genau dieser Adresse mit. Eine Subdomain, ein anderer Port oder `http` statt `https` braucht ein eigenes Profil. KnightLoader speichert die Werte verschlüsselt, zeigt sie nie wieder an und gibt sie nicht weiter, wenn die Seite woandershin umleitet.

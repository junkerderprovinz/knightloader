# Wo die Dateien landen

Du legst einen Download-Ordner fest. Vorlagen und Kategorien sortieren alles, was ankommt, in eigene Ordner.

## Den Download-Ordner festlegen {#folder}

1. Öffne **Einstellungen > Downloads**.
2. Trag unter **Download-Ordner** einen vollständigen Pfad ein, etwa `/downloads`, oder such den Ordner dort aus. Läuft KnightLoader im Container, nimm nur Ordner, die du ihm [mit `-v` eingebunden](installing.md#as-a-container) hast, und schreib den Pfad hinter dem Doppelpunkt hin. Das gilt auch für die Ordner von Kategorien.
3. Schalte **Jedes Paket in einen eigenen Unterordner legen** ein, wenn du einen Ordner je Paket willst.

![Die Karte Speicherort mit dem Download-Ordner, dem Schalter für Paketordner und dem Arbeitsordner.](assets/screenshots/where-files-land-folder.png)

Ist an mehreren Stellen ein Ordner eingetragen, gilt der erste aus dieser Liste:

1. Der Ordner, den du für einen Link oder einen Schwung Links gesetzt hast
2. Eine [Packagizer-Regel](rules.md#packagizer)
3. Die [Kategorie](#categories)
4. Der Download-Ordner

Leg einen **Arbeitsordner** fest, wenn ein anderes Programm den Download-Ordner beobachtet, zum Beispiel eine Mediathek oder der Mover von Unraid. Ein Download liegt dann im Arbeitsordner, bis er vollständig ist. Danach verschiebt KnightLoader ihn in seinen endgültigen Ordner.

Ordner in seinem eigenen Datenordner lehnt KnightLoader ab, im Container ist das `/data`. Ausgenommen ist nur `/data/downloads`. Dorthin lädt KnightLoader, solange kein Download-Ordner gesetzt ist.

## Ordner per Vorlage benennen {#templates}

Variablen sind Platzhalter wie `<packagename>`, für die KnightLoader den echten Namen einsetzt. Schreib sie in das Feld **Download-Ordner** oder in den Ordner einer Kategorie, eines Abos oder eines einzelnen Links. So sieht das Ergebnis für das Paket `Holiday 2026` von `files.example` aus, hinzugefügt am 27. Dezember 2026:

| Vorlage | Ergebnis |
|---|---|
| `/downloads/<packagename>` | `/downloads/Holiday 2026` |
| `/downloads/<hoster>/<packagename>` | `/downloads/files.example/Holiday 2026` |
| `/downloads/<date>` | `/downloads/2026-12-27` |
| `/downloads/<year>/<month>` | `/downloads/2026/12` |
| `/downloads/<simpledate:yyyy-MM>/<packagename>` | `/downloads/2026-12/Holiday 2026` |

Auch `<filename>` und `<day>` funktionieren, und `<simpledate:...>` versteht die Buchstaben `yyyy MM dd HH mm ss`. Eine Variable mit Tippfehler bleibt so im Ordnernamen stehen, wie du sie geschrieben hast.

Eine Vorlage ersetzt **Jedes Paket in einen eigenen Unterordner legen**. Setz `<packagename>` an die Stelle, an der du diesen Ordner haben willst.

## Nach Kategorien sortieren {#categories}

Eine Kategorie hat ihren eigenen Ordner und auf Wunsch noch mehr: einen Ordner zum Entpacken, eine Priorität und eine Regel für Dateien, die es schon gibt.

1. Öffne **Einstellungen > Regeln & Kategorien** und klick auf **Kategorie hinzufügen**.
2. Füll **Name** und **Ordner** aus, zum Beispiel mit `/media/films` als Ordner.

Zu ihrer Kategorie kommen Links auf drei Wegen:

- Du wählst sie beim Hinzufügen der Links unter **Optionen**.
- Du klickst einen Link oder ein Paket mit rechts an und wählst **Kategorie**.
- Eine [Packagizer-Regel](rules.md#packagizer) setzt sie. Die Regel gewinnt gegen **Optionen**.

Ein Download, der schon läuft, behält seinen Ordner.

## Archive entpacken {#unpack}

KnightLoader entpackt zip, rar, 7z, tar, gz, bz2, xz und zst von selbst und wartet, bis alle Teile eines Archivs da sind. Einstellen kannst du das unter **Einstellungen > Archive**:

| Einstellung | Was sie bewirkt |
|---|---|
| **Entpacken nach** | Der Ordner für entpackte Dateien. Bleibt er leer, landen sie neben dem Archiv. |
| **Ein Ordner je Paket** | Legt unter **Entpacken nach** für jedes Paket einen Ordner an |
| **Entpackte Dateien verschieben nach** | Bringt die fertigen Dateien an einen anderen Ort, zum Beispiel in deine Mediathek |
| **Wenn eine Datei schon da ist** | **Überschreiben**, solange du nichts anderes wählst |
| **Das Archiv selbst** | Behalten, in einen Papierkorb-Ordner verschieben oder löschen |

![Die Seite Archive mit dem Ordner zum Entpacken, der Auswahl für vorhandene Dateien und der Passwortliste.](assets/screenshots/where-files-land-archives.png)

Soll ein Archiv oder ein ganzes Paket, also eine Gruppe zusammengehöriger Dateien, woanders hin, klick es in der Liste mit rechts an und wähl **Entpack-Ordner festlegen**. Die entpackten Dateien kommen dann direkt in diesen Ordner, ohne Unterordner je Archiv. Was schon entpackt ist, bleibt, wo es ist. Lässt du in diesem Fenster das Feld **Entpack-Ordner** leer, gilt wieder der Ordner aus den Einstellungen.

Passwörter, die du oft brauchst, kommen unter **Archiv-Passwörter**, eines pro Zeile. Gilt eines nur für einen Schwung Links, trag es beim Hinzufügen unter **Optionen** ein. Steht bei einem Archiv **Braucht ein Passwort**, klick es mit rechts an und wähl **Archiv-Passwort**. Danach wählst du **Archiv > Jetzt entpacken**.

Willst du Platz sparen, stell **Das Archiv selbst** auf Löschen. Ist ein Archiv fehlerfrei entpackt, verschwinden alle seine Teile. Klappt das Entpacken nicht, bleibt es liegen, und du musst es nicht noch einmal laden.

Scheitert das Entpacken, weil die Platte voll ist, versucht KnightLoader es von selbst noch einmal, sobald genug Platz da ist. Zusätzlich zum Platz, den die Einstellungen frei halten, muss so viel frei sein, wie das Archiv groß ist. Außerdem muss es mindestens 1 GB mehr sein als beim letzten Versuch.

Manche Linklisten kürzen lange Titel, und jeder Teil eines Archivs kommt als `Titel.rar` an. Steht die Nummer noch im Link, setzt KnightLoader sie wieder ein: `Titel.part1.rar`, `Titel.part2.rar`.

## Dateien auf Schäden prüfen {#checksums}

An einer Prüfsumme, einer kurzen Zeichenfolge, erkennt KnightLoader, ob eine Datei heil angekommen ist. Sie steht in einer `.sfv`-, `.md5`- oder `.sha`-Datei, die mitkam, oder im Dateinamen, etwa `film [1A2B3C4D].mkv`. Am fertigen Download liest du dann **Prüfsumme stimmt** oder **Prüfsumme stimmt nicht**. Gibt es keine Prüfsumme, steht dort nichts.

Die Prüfung ist von Anfang an eingeschaltet. Der Schalter heißt **Prüfsummen-Kontrolle** und liegt unter **Einstellungen > Downloads**.

## Wenn es eine Datei schon gibt {#exists}

Unter **Einstellungen > Downloads** wählst du bei **Wenn die Datei schon da ist**:

| Auswahl | Was passiert |
|---|---|
| **Beide behalten** | Die neue Datei heißt dann `name (2).ext`. Das ist die Voreinstellung. |
| **Überspringen** | Die vorhandene Datei bleibt, und es wird nichts geladen. |
| **Überschreiben** | Die neue Datei ersetzt die alte. |
| **Fragen** | Der Download wartet. Klick ihn doppelt an und entscheide, welche Datei bleibt, oder behalte beide. |

!!! warning "Achtung"
    **Überschreiben** löscht die alte Datei endgültig.

Videos von YouTube und vielen anderen Seiten holt das Programm yt-dlp. Bei ihnen wirken **Beide behalten** und **Überschreiben** nur, wenn du einen [Arbeitsordner](#folder) nutzt. Ohne ihn bleibt die vorhandene Datei, und das Video wird nicht noch einmal geladen.

## Eine Datei oder ein Paket umbenennen {#rename}

Klick mit der rechten Maustaste darauf und wähl **Umbenennen**, oder drück **F2**. Heißt der Ordner wie das Paket, bekommt er mit allem darin den neuen Namen, und laufende Downloads gehen dort weiter. Einen Ordner, den du von Hand oder per Regel gesetzt hast, lässt KnightLoader so, wie er ist.

| Das geht nicht bei | Weil |
|---|---|
| Einem einzelnen Torrent oder einem Teil eines Archivs | Ihre Dateien müssen ihre Namen behalten. |
| Einem Paket, das gerade entpackt oder verschoben wird | Warte, bis das fertig ist. |
| Einem Ordner, aus dem ein anderes Programm eine Datei offen hat | Schließ zuerst die Datei. |

Ein Paket mit einem Torrent, der gerade [seedet](torrents.md#seeding), also fertige Dateien an andere hochlädt, kannst du umbenennen. Der Torrent seedet danach weiter, und was er schon hochgeladen hat, zählt mit.

## Die Mediathek auffrischen {#media-library}

Sobald ein Paket vollständig ist und in seinem Ordner liegt, kann KnightLoader deinem Medienserver Bescheid geben.

1. Öffne **Einstellungen > Automatisierung**. Klick in der Karte **Mediathek anstoßen** auf **Adresse anlegen**.
2. Trag einen Namen ohne Leerzeichen und die Angaben zu deinem Server ein:

    | | Jellyfin | Plex |
    |---|---|---|
    | **Adresse** | `http://192.168.1.20:8096/Library/Refresh` | `http://192.168.1.20:32400/library/sections/all/refresh` |
    | **Methode** | POST | GET |
    | **Name der Kopfzeile** | `X-Emby-Token` | `X-Plex-Token` |
    | **Wert der Kopfzeile** | Ein API-Schlüssel aus dem Dashboard von Jellyfin, unter **API-Schlüssel** | Dein X-Plex-Token. Wo er steht, zeigt die [Hilfe von Plex](https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/). |

3. Klick auf **Adresse speichern** und dann auf **Testaufruf senden**.
4. Öffne **Einstellungen > Regeln & Kategorien** und wähl in jeder Kategorie, die Bescheid geben soll, die Adresse unter **Mediathek anstoßen**.

Pakete ohne Kategorie rufen nichts auf.

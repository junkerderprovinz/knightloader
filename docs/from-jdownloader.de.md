# Von JDownloader umziehen

KnightLoader liest die Einstellungen von JDownloader 2 und übernimmt deine Konten, Regeln, Archivpasswörter und die offene Downloadliste. Den Ordner von JDownloader liest es nur, dort läuft also alles weiter wie bisher.

## Alles übernehmen {#import}

1. Beende JDownloader und such in seinem Installationsordner den Ordner `cfg`.
2. Geh in KnightLoader zu **Einstellungen > Allgemein** und such dort **Umzug von JDownloader**.
3. Übergib den Ordner auf einem der zwei Wege:
    - Pack den Ordner `cfg` in ein Zip und wähl es mit **Zip auswählen**. Das geht von jedem Rechner aus.
    - Oder klick auf **Ordner auswählen** und such ihn auf dem Rechner, auf dem KnightLoader läuft. Läuft es im Docker-Container, nimm das Zip, denn dort sieht es nur die Ordner, die du beim Anlegen angegeben hast.
4. Sieh die Liste der Funde durch und schalte aus, was du nicht willst.
5. Klick unten auf **… übernehmen**. Auf dem Knopf steht, wie viele Einträge es sind. Von selbst startet dabei kein Download.

![Die Vorschau mit Konten, Regeln und Links aus JDownloader, jeder Eintrag mit einem Schalter.](assets/screenshots/from-jdownloader-preview.png)

Danach steht auf der Karte, was mitgekommen ist und was nicht, jeweils mit dem Grund.

!!! warning "Achtung"
    In dem Zip stehen deine Passwörter. Lösch es, wenn du fertig bist.

Die Vorschau gilt eine halbe Stunde oder bis KnightLoader neu startet. Lies den Ordner danach noch einmal ein.

## Was mitkommt {#what}

| Aus JDownloader | In KnightLoader |
|---|---|
| Hoster-Konten | eine Anmeldung je Hoster auf der Seite [Konten](accounts.md) |
| Debrid-Dienste | ein zweites Konto neben dem, das du vielleicht schon hast |
| Packagizer-Regeln | [Packagizer-Regeln](rules.md#packagizer), hinter deinen eigenen |
| Linkfilter-Regeln | [Filterregeln](rules.md#filter), Ausnahmen zuerst |
| Archivpasswörter | die Passwortliste |
| Download-Ordner | nur wenn du ihn einschaltest, denn der Pfad stammt vom anderen Rechner |
| Downloadliste | Pakete im [Linksammler](link-collector.md), die warten, bis du sie startest |

Was in JDownloader ausgeschaltet ist, kommt ausgeschaltet an.

## Was du selbst hinzufügen musst {#not}

- **Real-Debrid und Debrid-Link.** JDownloader speichert dafür keinen Schlüssel. Trag ihn unter **Konten** ein.
- **Dienste und Hoster, die KnightLoader nicht kennt.** Alle bekannten stehen in der [Liste](hosters.md).
- **Captcha-Dienste und Proxys.**
- **Links, die in JDownloader noch im Linksammler liegen.** Nur die aus seiner Downloadliste kommen mit.
- **Reconnect-Skripte.** Ein LiveHeader-Skript fügst du unter [Eine neue IP-Adresse holen](automation.md#reconnect) ein.
- **Links aus einer geschützten Container-Datei, etwa einer `.dlc`.** Füg die Datei noch einmal hinzu.
- **Fertige und ausgeschaltete Links.**

## Regeln, die zurückbleiben {#rules}

Eine Regel kommt nur mit, wenn KnightLoader alles darin prüfen kann. Ob eine von deinen zurückbleibt, zeigt dir die Vorschau mit dem Grund. An diesen Bedingungen scheitert es:

- woher ein Link kommt, ob er online ist, sein Kommentar oder ob er doppelt ist
- „enthält nicht“ oder „ist nicht gleich“ mit einem Platzhalter oder einem regulären Ausdruck, also einem Suchmuster
- eine Größe außerhalb eines Bereichs oder „ist nicht“ bei einem Dateityp
- ein regulärer Ausdruck, den nur Java versteht, etwa mit einem Lookbehind

Für manche Aktionen gibt es hier kein Gegenstück, etwa einen Link gleich zu starten oder eine Datei nach dem Download umzubenennen. Was eine Regel dadurch verliert, steht in der Vorschau.

## Variablen heißen anders {#variables}

Die Platzhalter in deinen Regeln werden für dich umgeschrieben. Wenn du eigene schreibst:

| JDownloader | KnightLoader |
|---|---|
| `<jd:packagename>` | `<packagename>` |
| `<jd:source:1>` | `<match:source:1>` |
| `<jd:orgfilename:1>` | `<match:filename:1>` |

Alle Variablen stehen unter [Variablen verwenden](rules.md#variables).

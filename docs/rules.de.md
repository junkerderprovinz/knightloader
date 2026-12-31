# Regeln

Regeln sortieren neue Links für dich. Der **Packagizer** legt Ordner, Paket, Kategorie oder Priorität eines Links fest, und der **Linkfilter** lehnt Links ab, die du nicht willst.

Beide findest du unter **Einstellungen > Regeln & Kategorien**. Sie greifen, sobald ein Link hinzukommt.

![Der Packagizer mit drei Regeln in der Reihenfolge, in der sie laufen.](assets/screenshots/rules-list.png)

## Links mit dem Packagizer sortieren {#packagizer}

1. Wähl unter **Regelsatz** den **Packagizer** und sieh nach, ob sein Schalter an ist.
2. Klick auf **Regel hinzufügen** und gib ihr einen Namen.
3. Klick unter **Wenn all das zutrifft** auf **Bedingung hinzufügen**. Wähl, was geprüft wird, wie verglichen wird und womit.
4. Trag unter **Dann** ein, was sich ändern soll. Was du leer lässt, bleibt, wie es ist.
5. [Teste die Regel](#test), bevor du echte Links hinzufügst.

![Das Fenster einer Regel mit einer Bedingung für den Dateinamen und einem Download-Ordner.](assets/screenshots/rules-edit.png)

| Gut zu wissen | |
|---|---|
| Mehrere Bedingungen | Alle müssen zutreffen. Für ein Entweder-oder legst du zwei Regeln an. |
| Keine Bedingung | Die Regel passt auf jeden Link. |
| Mehrere Regeln passen | Alle gelten. Setzen zwei dasselbe, gewinnt die untere. |
| **Bei der ersten passenden Regel aufhören** | Nur die erste passende Regel gilt. Der Schalter steht oben in der Karte **Regelsatz** und gilt für alle Regeln der Liste darunter. |
| Groß- und Kleinschreibung | Spielt keine Rolle, außer bei **passt auf Muster**. Setz `(?i)` vor ein Muster, damit sie auch dort egal ist. |
| Name oder Größe noch unbekannt | Manche Hoster nennen sie erst später. Der Packagizer geht den Link dann noch einmal durch, und was du selbst geändert hast, bleibt. |
| **Dateityp** mit **passt auf Muster** | Bietet fertige Listen wie **Video**, **Archive** oder **Untertitel** an. |

### Variablen verwenden {#variables}

Klick neben einem Feld auf **Variable einfügen**, um einen Teil des Links in einen Ordner oder Namen zu übernehmen.

| Variable | Wird zu |
|---|---|
| `<packagename>` | Das Paket, in dem der Link ankam |
| `<hoster>` | Der Hoster, ohne `www.` |
| `<orgfilename>` | Der Dateiname |
| `<orgfilenamewithoutext>` | Der Dateiname ohne Endung |
| `<year>`, `<month>`, `<day>` | Der Tag, an dem der Link hinzukam |
| `<source:1>`, `<source:2>` | Der erste und der zweite Teil im Pfad der Seite, auf der der Link stand |
| `<match:filename:1>` | Was das erste Klammerpaar in deinem Muster für den Dateinamen gefunden hat |

## Links mit dem Filter ablehnen {#filter}

1. Wähl unter **Regelsatz** den **Linkfilter**.
2. Klick auf **Regel hinzufügen** und füg deine Bedingungen hinzu.
3. Stell das **Urteil** auf **Link ablehnen** und schreib einen **Grund** dazu, wenn du magst.

Abgelehnte Links werden nicht gelöscht. Du findest sie im Linksammler und kannst sie [zurückholen](link-collector.md#rejected).

Soll etwas durchkommen, das eine spätere Regel ablehnen würde, setz eine Regel mit **Link annehmen** darüber. Schalte dann oben in der Karte **Regelsatz** den Schalter **Bei der ersten passenden Regel aufhören** ein.

## Eine Regel testen {#test}

1. Scroll zu **An einem Link ausprobieren**.
2. Gib einen Link und einen Dateinamen ein. Ohne Namen zählt der am Ende des Links. Prüft deine Regel auch Größe, Paket oder Quellseite, trag sie mit ein.
3. Lies das Ergebnis: welche Regeln passen und welches Paket, welchen Ordner und welchen Dateinamen der Link bekäme. Beim Filter steht dort **Genommen** oder **Abgelehnt**.

Dabei wird nichts heruntergeladen oder gespeichert. Mit **Beispiel hinzufügen** probierst du mehrere Links auf einmal.

![Die Karte „An einem Link ausprobieren“ mit einem Beispielnamen und dem Ordner, den die Regel ihm gibt.](assets/screenshots/rules-test.png)

## Beispiele {#examples}

| Du möchtest | Bedingung | Aktion |
|---|---|---|
| Jede Serie in ihrem eigenen Ordner | **Dateiname** passt auf Muster `(?i)^(.+?)[. ]S(\d+)E\d+` | **Download-Ordner** `/media/tv/<match:filename:1>/Season <match:filename:2>` |
| Musik in der Kategorie Musik | **Dateityp** passt auf Muster, Liste **Audio** | **Kategorie** Musik |
| Kleine Dateien zuerst | **Dateigröße** liegt zwischen, **Mindestens** leer, **Höchstens** `100 MB` | **Priorität** **Hoch** |
| Alles von einem Hoster in seinem eigenen Ordner | **Hoster** ist `files.example` | **Download-Ordner** `/downloads/<hoster>/<packagename>` |
| Reparaturdateien erst laden, wenn du sie selbst aktivierst | **Dateiname** enthält `.par2` | **Link aktiviert** Aus |
| Keine Samples | **Dateiname** enthält `sample`, und **Dateigröße** liegt zwischen, **Mindestens** leer, **Höchstens** `100 MB` | Filter: **Link ablehnen** |
| Keine Programme | **Dateityp** passt auf Muster, Liste **Programme und Pakete** | Filter: **Link ablehnen** |

Ein Muster beschreibt, wie ein Name aufgebaut ist. Das erste erkennt Serienfolgen und merkt sich in den runden Klammern den Namen der Serie und die Nummer der Staffel. So landet `Example.Show.S01E02.mkv` in `/media/tv/Example.Show/Season 01`.

Ersetz `/media/tv` und `/downloads` durch Ordner, die dein KnightLoader erreicht, im Container zum Beispiel `/data/downloads/tv`.

**Exportieren** unter der Liste speichert deine Regeln als Datei, **Importieren** lädt sie wieder. Ein Import ersetzt die ganze Liste.

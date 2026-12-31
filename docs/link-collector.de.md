# Linksammler

Jeder Link, den du hinzufügst, wartet zuerst hier. KnightLoader sieht nach, wie die Datei heißt, wie groß sie ist und ob es sie noch gibt. Heruntergeladen wird erst, wenn du startest.

## Deine Links prüfen {#check}

1. Öffne den **Linksammler**, füg deine Links in das Feld ein, einen pro Zeile, und klick auf **Links hinzufügen**. Die anderen Wege stehen unter [Links hinzufügen](getting-links-in.md).
2. Sieh zu, wie sich die Spalte **Status** füllt. Einen Link, den KnightLoader nicht herunterladen kann, lässt es mit dem Grund in der Liste stehen.
3. Willst du nur bestimmte Zustände sehen, öffne den Filterpfeil im Spaltenkopf **Status** und wähl **Online**, **Offline** oder **Nicht prüfbar**.
4. Willst du alle Links einer Seite entfernen, klick auf den kleinen Pfeil neben dem Spaltentitel **Hoster**. Ein Fenster zeigt alle Seiten aus deiner Liste. Klick darin auf das kleine Symbol am rechten Ende der Zeile dieser Seite. Fährst du mit der Maus darüber, steht dort **Die Links von … auswählen**. Klick danach in der Liste mit der rechten Maustaste auf einen der markierten Links und wähl **Entfernen**.
5. Willst du nur die Links einer Seite sehen, klick im selben Fenster auf ihren Namen. **Zurücksetzen** zeigt wieder alle.

![Der Linksammler mit dem Feld für neue Links, zwei Paketen und dem Knopf „Alle starten“.](assets/screenshots/link-collector-list.png)

Mit einem Rechtsklick auf einen Link und **Erneut prüfen** fragst du noch einmal nach. Für alle Links klickst du mit der rechten Maustaste auf die leere Fläche unter der Liste und wählst **Alle prüfen**. **Aufräumen > Offline entfernen** im selben Menü wirft die toten hinaus.

## Ordner oder Paket ändern {#change}

Bei neuen Links klickst du vor **Links hinzufügen** auf **Optionen**. Dort legst du Paket, Ziel, Kategorie, Priorität und Passwörter für den ganzen Stapel fest.

Stehen die Links schon in der Liste, klick sie oder ihr Paket mit der rechten Maustaste an:

| Du möchtest | Wähl |
|---|---|
| sie woanders speichern | **Download-Ordner festlegen** |
| sie woanders entpacken | **Entpack-Ordner festlegen** |
| sie einer Kategorie zuordnen | **Kategorie** |
| sie in einem Paket sammeln | **In ein Paket verschieben** |
| dem Paket oder der Datei einen anderen Namen geben | **Umbenennen** |
| einen auslassen | **Deaktivieren** |

[Regeln](rules.md) nehmen dir das jedes Mal ab.

## Die Downloads starten {#start}

Klick auf **Alle starten**. Sollen nur einige starten, wähl sie aus, klick mit der rechten Maustaste und nimm **Starten**.

Sind Links offline oder schon in deiner Liste, fragt ein Fenster, was mit ihnen passieren soll. Die anderen starten so oder so.

![Das Fenster „Welche Links sollen starten?“ mit einer Auswahl für Offline-Links und einer für Links, die schon da sind.](assets/screenshots/link-collector-start-question.png)

Setz den Haken bei **Nicht mehr nachfragen**, damit deine Antwort dauerhaft gilt. Ändern kannst du sie unter **Einstellungen > Linksammler** mit **Offline-Links beim Starten** und **Doppelte Links beim Starten**.

## Links von selbst starten lassen {#auto-start}

1. Öffne **Einstellungen > Linksammler** und schalte **Hinzugefügte Links sofort starten** ein.
2. Stell **Warten vor dem automatischen Bestätigen** ein. So viel Zeit hast du, um einen Stapel durchzusehen. Bei 0 geht es sofort los.

Für jeden Stapel läuft oben rechts ein Countdown. Mit **Countdown anhalten** bleiben seine Links im Linksammler. Offline-Links und doppelte bleiben ebenfalls dort, es sei denn, du hast für sie eine andere Antwort gewählt.

## Die Qualität eines Videos wählen {#quality}

Aus einem Video-Link werden bis zu fünf Zeilen: Video, Ton, Vorschaubild, Untertitel und Beschreibung. Zeilen, die du nicht brauchst, kannst du deaktivieren oder entfernen.

1. Warte, bis in der Spalte **Variante** die Qualitäten stehen.
2. Wähl in der Videozeile ein Format und eine Qualität, zum Beispiel **MP4 (H.264)** und **1080p**.
3. Wähl in der Tonzeile ein Format und eine Bitrate. Die Formate unter **Umwandeln in** gibt es auf der Videoseite nicht. KnightLoader lädt dann den Ton und wandelt ihn um.

![Ein Video im Linksammler mit seinen Zeilen und den Menüs für Format und Qualität in der Spalte „Variante“.](assets/screenshots/link-collector-quality.png)

Willst du das nicht bei jedem Link wiederholen, klick auf das Zahnrad am Paket. Unter **Variantenvorgaben** stellst du dort Zeilen, Format und Qualität für diese Seite ein. Format und Qualität gelten für neue Links, die Auswahl der Zeilen auch für die, die schon in der Liste stehen.

## Doppelte Links und Mirrors {#duplicates}

Solange ein Link wartet oder lädt, nimmt KnightLoader ihn kein zweites Mal an und sagt es dir. Ist er fertig oder gescheitert, kannst du ihn wieder hinzufügen. Ein anderer Link zur selben Datei ist ein Mirror. Was mit Mirrors passiert, bestimmt die Karte **Kopien derselben Datei** unter **Einstellungen > Linksammler**:

| Einstellung | Was sie macht |
|---|---|
| **Wann zwei Links dieselbe Datei sind** | **Gleicher Name und gleiche Größe**, solange du nichts änderst. **Nie** schaltet die Prüfung ab. |
| **Kopie behalten statt verwerfen** | Mirrors bleiben deaktiviert als Reserve in der Liste. |
| **Bei Ausfall auf die Kopie umschalten** | Eine Reservekopie springt ein, wenn der erste Link endgültig gescheitert ist. |
| **Schon heruntergeladene Links ablehnen** | Vergleicht neue Links auch mit deinem Download-Verlauf. Downloads, die du aus der Liste entfernt hast, zählen nicht. |

Reservekopien können auch [einen Download beschleunigen](downloads.md#sources).

## Einen abgelehnten Link zurückholen {#rejected}

Ein Link wird abgelehnt, wenn der [Linkfilter](rules.md#filter) ihn aussortiert oder wenn du ihn schon heruntergeladen hast und **Schon heruntergeladene Links ablehnen** an ist. Bei Torrents gibt es noch einen Grund: Ihr Tracker, also der Server, der die Teilnehmer zusammenbringt, steht auf deiner [Liste der gesperrten Tracker](torrents.md#trackers). Verloren ist der Link nicht: Ein Hinweis über der Liste zeigt jeden davon mit seinem Grund.

![Der Hinweis auf abgelehnte Links, jeder mit seinem Grund und einem Knopf zum Wiederherstellen.](assets/screenshots/link-collector-rejected.png)

- **Wiederherstellen** nimmt einen Link doch noch in die Liste auf. Hast du ihn schon heruntergeladen, heißt der Knopf **Trotzdem herunterladen**.
- **Alle wiederherstellen** holt sämtliche Links zurück.
- **Leeren** löscht sie aus dem Hinweis.

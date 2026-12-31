# Abos

Ein Abo prüft von selbst einen Feed, einen Kanal oder eine Suche und legt Neues in den Linksammler. Du findest deine Abos unter **Einstellungen > Downloads** in der Karte **Abos** und in der Handy-App unter **Einstellungen > Abos**.

## Ein Abo hinzufügen {#add}

1. Klick auf **Abo hinzufügen** und füg einen Link ein:

    | Link | Was du bekommst |
    |---|---|
    | RSS- oder Atom-Feed | Neue Einträge |
    | Webseite, etwa ein Blog oder Podcast | Den Feed, den sie nennt, oder bei mehreren eine Auswahl |
    | YouTube-Kanal, `@handle` oder Playlist | **Nur neue Videos** oder **Auch ältere Videos** |
    | Kanal auf einer anderen Videoseite | Neue Videos und auf Wunsch ältere. Ob es mit der Seite geht, zeigt **Testen**. |
    | Suche auf [MediathekViewWeb](https://mediathekviewweb.de/), aus der Adresszeile kopiert | Neue Sendungen von deutschen, österreichischen und Schweizer Sendern |

2. Klick auf **Testen**. Du siehst die ersten zehn Einträge und bei jedem, der übersprungen würde, den Grund. Hinzugefügt wird dabei nichts.
3. Stell Filter und Ordner so ein, wie du sie willst. Steht im Fenster der Knopf **Abo hinzufügen**, wie bei einem Kanal mit älteren Videos, klick zum Schluss darauf. Ohne diesen Knopf ist das Abo schon angelegt, und jede Änderung speichert sich von selbst.

![Die Karte Abos mit einem Feed, einem Kanal und einer Mediathek-Suche.](assets/screenshots/subscriptions-card.png)

Die erste Prüfung fügt nichts hinzu und merkt sich alles, was schon da ist, als gesehen. Bei einem Kanal kannst du unter **Ältere Videos** alle holen, die letzten paar oder die der letzten Tage. Das gilt nur für die erste Prüfung. Änderst du es später, bewirkt das nichts.

## Auswählen, was dazukommt {#filter}

| Einstellung | Was sie bewirkt |
|---|---|
| **Titelfilter** | Nimmt nur Titel, in denen dieser Text vorkommt, etwa `(?i)interview` |
| **Ausschlussfilter** | Lässt Titel aus, in denen dieser Text vorkommt, etwa `(?i)trailer` |
| **Mindestens**, **Höchstens** | Länge in Minuten, 0 heißt keine Grenze |
| **Was laden** | Video, Ton, Untertitel und Qualität oder **Nur Audio** |
| **Auch schon Heruntergeladenes nehmen** | Nimmt auch Wiederholungen. Sonst landen sie bei den abgelehnten Links. |
| **Startet von selbst** | Lädt sofort, ohne im Linksammler zu warten |

In beiden Filtern genügt ein einfaches Wort. Mit `(?i)` davor sind Groß- und Kleinschreibung egal. Wer reguläre Ausdrücke kennt, also Suchmuster mit Platzhaltern, kann auch die eingeben.

!!! warning "Nur für Feeds, denen du vertraust"
    Mit **Startet von selbst** kann jeder, der den Feed schreibt, auf deinem Rechner Downloads starten.

## Die Dateien sortieren {#folders}

- **Paketname**: Mit **Eintragstitel** bekommt jeder Eintrag ein eigenes Paket. Mit **Kanal oder Sendung** kommt alles in ein Paket und einen Ordner, die so heißen wie das Abo.
- **Bibliotheksaufbau**: **Serie** sortiert Videos für Jellyfin und Plex, mit einer Staffel pro Jahr und einer NFO-Datei zu jeder Folge. Das geht bei Videos, die das Programm yt-dlp lädt, etwa von YouTube, bei einer Mediathek-Suche nicht.

```text
Show/Season 2026/Show - S2026E112701 - Title.mkv
```

Die Folgennummer besteht aus Monat, Tag und einem Zähler für diesen Tag.

## Werbung von Sponsoren überspringen {#sponsorblock}

[SponsorBlock](https://sponsor.ajay.app/) weiß bei YouTube-Videos, wo Sponsorenwerbung und Intros sitzen. KnightLoader kann sie rausschneiden oder als Kapitel markieren. Was für alle Videos gilt, stellst du unter **Einstellungen > Resolver** in der Karte **SponsorBlock** ein. Soll ein Abo davon abweichen, wähl in diesem Abo **Eigene Wahl**.

## Ändern, wie oft geprüft wird {#interval}

Stell im Abo **Prüfen alle** ein, voreingestellt sind 15 Minuten. Auch beim Start von KnightLoader wird jedes Abo geprüft. Unter **Status** siehst du die letzte Prüfung und was dabei schiefging.

Willst du ein Abo pausieren, ohne es zu löschen, schalte es in seiner Zeile aus. Schaltest du es wieder ein, holt KnightLoader auch nach, was in der Zwischenzeit erschienen ist, solange der Feed es noch aufführt.

## Feeds aus einer anderen App mitnehmen {#opml}

Mit **Importieren** übernimmst du die Feeds aus der OPML-Datei eines Feedreaders oder einer Podcast-App. Was du schon abonniert hast, wird übersprungen. **Exportieren** speichert deine eigenen Feeds. Mediathek-Suchen und Kanäle außerhalb von YouTube haben keine Feed-Adresse und bleiben draußen. Die Handy-App lässt auch private Feeds weg, exportier die also über die Weboberfläche.

## Wenn ein Video bei dir gesperrt ist {#blocked}

**Hier gesperrt** heißt, dass der Sender das Video in deinem Land nicht ausliefert. Dann hilft eine Verbindung aus dem richtigen Land:

1. Füg unter **Einstellungen > Anbindungen** ein VPN hinzu.
2. Schalte **yt-dlp und Streams** unter **Was übers VPN läuft** ein. Für eine Mediathek-Suche schaltest du **Hoster und direkte Links** ein.

Ohne VPN geht es auch mit einem Proxy. Dateien aus einer Mediathek-Suche nehmen den, der auf der Seite **Netzwerk** unter **Ausgehende Verbindungen** steht. yt-dlp nimmt unter Windows und macOS den Proxy, der im System eingestellt ist. Unter Linux und im Container setzt du die [Umgebungsvariablen](configuration.md) `HTTP_PROXY` und `HTTPS_PROXY` auf die Adresse des Proxys, etwa `http://192.168.1.20:3128`.

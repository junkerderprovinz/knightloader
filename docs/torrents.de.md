# Torrents

KnightLoader lädt Magnet-Links und `.torrent`-Dateien mit einem eigenen qBittorrent, das im Hintergrund läuft. Dafür musst du nichts einrichten und brauchst kein Konto.

## Einen Torrent hinzufügen {#add}

1. Füg den Magnet-Link wie jeden anderen Link in den Linksammler ein oder zieh die `.torrent`-Datei darauf.
2. Bei einer `.torrent` mit mehreren Dateien öffnet sich die Dateiliste. Nimm den Haken bei allem weg, was du nicht willst.
3. Klick auf **Zum Linksammler hinzufügen** und starte den Torrent von dort.

Ein Torrent mit mehreren Dateien bekommt einen Ordner mit seinem Namen. Eine einzelne Datei kommt direkt in den Download-Ordner.

## Auswählen, welche Dateien geladen werden {#files}

Steht der Torrent schon in der Liste, klapp seine Zeile mit dem kleinen Dreieck vor dem Namen auf. Jede Datei hat einen Schalter, der auch funktioniert, während der Torrent lädt. Bei einem Magnet-Link erscheinen die Dateien, sobald andere Peers die Liste geschickt haben.

Willst du Samples und andere Beigaben immer auslassen, nimm die **Dateiauswahl** unter **Einstellungen > Torrents**:

| Feld | Was es bewirkt | Beispiel |
|---|---|---|
| **Mindestgröße einer Datei** | Überspringt kleinere Dateien | `50 MB` |
| **Nur diese Dateien** | Lädt nur Dateien, die passen | `\.mkv$` |
| **Nie diese Dateien** | Überspringt Dateien, die passen | `(?i)sample` |

Die beiden unteren Felder nehmen ein Muster pro Zeile, geschrieben als regulärer Ausdruck. `\.mkv$` trifft Dateien, die auf .mkv enden. Für eine andere Endung tauschst du `mkv` aus. `(?i)sample` trifft alles mit „sample“ im Namen oder Ordner, egal ob groß oder klein geschrieben.

Was du selbst anhakst, gewinnt immer. Bliebe gar nichts übrig, werden alle Dateien geladen. Eine Kategorie kann unter **Einstellungen > Regeln & Kategorien** ihre eigene Auswahl haben.

## Länger seeden {#seeding}

Seeden heißt, dass du einen fertigen Torrent weiter für andere hochlädst. Bei einer Ratio von 1 hast du so viel hochgeladen, wie der Torrent groß ist.

1. Öffne **Einstellungen > Torrents**.
2. Setz **Ziel-Ratio zum Seeden** und **Ziel-Dauer zum Seeden**. Das Seeden endet mit dem Ziel, das zuerst erreicht ist, und 0 schaltet ein Ziel ab.
3. Setz ein **Upload-Limit**, wenn das Seeden zu viel von deiner Leitung nimmt.

![Die Karte Seeden mit Ziel-Ratio, Ziel-Dauer und Upload-Limit.](assets/screenshots/torrents-seeding.png)

Voreingestellt seedet ein Torrent bis zu einer Ratio von 1 oder zwei Stunden lang. Mit **Seeden stoppen** und **Seeden starten** in der Zeile eines Torrents machst du es von Hand.

### Eine Version wählen, die dein privater Tracker erlaubt {#version}

Private Tracker lassen nur Clients zu, die auf ihrer Liste stehen. Die Version von qBittorrent wählst du mit **Verwendete Version** in der Karte **Komponenten** unter **Einstellungen > Info**. Nimmt dein Tracker nur ältere Clients, wie OPS es tut, wähl 4.6.7 oder 4.5.5.

## Torrents durch ein VPN schicken {#vpn}

Läuft auf dem System schon ein VPN, binde die Torrents an dessen Schnittstelle. Wähl dazu in **Einstellungen > Torrents** unter **Port & Weiterleitung** die passende **Netzwerkschnittstelle**, zum Beispiel `wg0` oder `tun0`. Solange sie fehlt oder getrennt ist, senden und empfangen Torrents nichts und warten.

![Die Karte Port & Weiterleitung mit der Netzwerkschnittstelle wg0 und der Adresse, über die Torrents laufen.](assets/screenshots/torrents-interface.png)

Willst du das eingebaute VPN von KnightLoader nutzen, richte es unter **Einstellungen > Anbindungen** ein und schalte unter **Was übers VPN läuft** die **Torrents** ein. Ist das VPN getrennt, warten die Torrents. Peers können dich auf diesem Weg nicht von sich aus erreichen, auch nicht mit weitergeleitetem Port. Für die Ratio auf privaten Trackern eignet sich deshalb ein VPN-Container besser.

## Torrents über einen Debrid-Dienst laden {#debrid}

Der Dienst lädt den Torrent, und du bekommst die Dateien von ihm wie einen normalen Download. Hat er den Torrent im Cache, also schon fertig bei sich liegen, geht es sofort los. Andere Peers sehen deine Adresse nicht, außer du [seedest den Torrent danach](#own-qbittorrent).

1. Trag den Dienst unter **Konten** ein.
2. Zieh ihn auf derselben Seite in der **Prioritätsreihenfolge Download** über **Torrent-Engine (qBittorrent)**.

| Dienst | Hat er den Torrent im Cache? | Dateien, die du ausgelassen hast |
|---|---|---|
| TorBox | KnightLoader fragt nach | Bleiben beim Dienst |
| Premiumize.me | KnightLoader fragt nach | Bleiben beim Dienst |
| Linksnappy | KnightLoader fragt nach | Bleiben beim Dienst |
| AllDebrid | Zeigt sich beim Hinzufügen | Bleiben beim Dienst |
| Real-Debrid | Zeigt sich beim Hinzufügen | Lädt der Dienst gar nicht erst |
| Debrid-Link | Zeigt sich beim Hinzufügen | Lädt der Dienst gar nicht erst |
| Deepbrid (nur Premium) | Zeigt sich beim Hinzufügen | Kommen immer mit |

Lehnt ein Dienst einen Torrent ab oder kommt er 10 Minuten lang nicht voran, übernimmt der nächste in der Reihenfolge, und in der Zeile steht der Grund. Die Zeit änderst du mit **Debrid-Dienst ohne Fortschritt aufgeben nach**.

- Ein als privat markierter Torrent oder ein Magnet-Link mit deinem Passkey geht nie an einen Dienst.
- Sobald die Dateien bei dir sind, wird ein Torrent beim Dienst gelöscht. Mit **Downloads auf dem Debrid-Dienst behalten** bleibt er dort.
- Ein Torrent, der schon vorher in deinem Konto lag, wird nie gelöscht. Premiumize.me lehnt so einen Torrent ab, deshalb übernimmt ihn der nächste in der Reihenfolge.

## Einen Dienst nur für gecachte Torrents nutzen {#cached}

Soll der Dienst nur Torrents bekommen, die er schon fertig bei sich hat, schalte **Nur gecachte Torrents an den Debrid-Dienst geben** unter **Einstellungen > Torrents** ein. Jeder andere Torrent geht an den nächsten Dienst oder an die Torrent-Engine.

Wo in der Tabelle „Zeigt sich beim Hinzufügen“ steht, fügt KnightLoader den Torrent dort hinzu und entfernt ihn wieder, wenn er nicht in wenigen Sekunden bereit ist.

![Die Karte Über einen Debrid-Dienst mit den Schaltern zum Behalten der Downloads, für gecachte Torrents und fürs Seeden.](assets/screenshots/torrents-debrid.png)

## Im eigenen qBittorrent seeden {#own-qbittorrent}

Torrents, die ein Debrid-Dienst geholt hat, kannst du seeden, sobald alle Dateien da sind:

1. Schalte **Seeden, was der Debrid-Dienst geholt hat** unter **Einstellungen > Torrents** ein.
2. Steht **Seeden in** auf **Torrent-Engine (qBittorrent)**, seedet KnightLoader selbst, und du bist fertig. Für die nächsten Schritte wählst du **Dein eigenes qBittorrent**.
3. Trag unter **qBittorrent-Adresse** ein, wo du seine Weboberfläche öffnest, etwa `http://192.168.1.10:8080`, und dazu die Zugangsdaten.
4. Sieht qBittorrent den Download-Ordner unter einem anderen Pfad, trag diesen Pfad unter **Download-Ordner in qBittorrent** ein, zum Beispiel `/data/downloads`.
5. Klick auf **Verbindung testen**.

Fehlt eine Datei oder ist sie beschädigt, wird der Torrent nicht geseedet, und in seiner Zeile steht der Grund.

### Auf deinen anderen Trackern cross-seeden {#cross-seed}

KnightLoader sucht jeden fertigen Torrent auf deinen anderen Trackern und seedet ihn dort aus denselben Dateien. Den Torrent vom anderen Tracker nennt es Zwilling.

1. Schalte **Fertige Torrents cross-seeden** unter **Einstellungen > Torrents** ein.
2. Bist du bei den Musik-Trackern RED oder OPS, trag deinen **API-Schlüssel** und deine **Announce-Adresse** ein. Den Schlüssel legst du dort in deinen Einstellungen an, mit Zugriff auf Torrents. Die Adresse steht auf der Upload-Seite.
3. Für andere Tracker klickst du auf **Indexer hinzufügen** und trägst Torznab-Adresse und API-Schlüssel aus Prowlarr oder Jackett ein.
4. Lass **Dateien für die Zwillinge** auf **Direkt**, dann seeden sie aus deinen Downloads. Soll jeder Tracker einen eigenen Ordner bekommen, nimm **Hardlinks**. Die Dateien stehen dann auch im **Link-Ordner**, ohne mehr Platz zu brauchen. Er muss auf demselben Laufwerk liegen wie die Downloads.

Ein Torrent mit ausgelassenen Dateien wird übersprungen. Für die Zwillinge gelten die Ziele zum Seeden nicht, sie seeden, solange ihr Torrent in der Liste steht. **Letzte Cross-Seeds** zeigt, was gefunden oder abgelehnt wurde.

### Dein eigenes cross-seed nutzen {#cross-seed-daemon}

Läuft bei dir schon [cross-seed](https://www.cross-seed.org/), trag unter **cross-seed-Daemon** seine Adresse, seinen API-Schlüssel und unter **Gemeinsamer Ordner** einen Ordner ein, den beide erreichen. Das Suchen überlässt KnightLoader dann ihm. Sieht cross-seed diesen Ordner als `/shared`, braucht seine Konfiguration:

```js
torrentDir: "/shared/torrents",
outputDir: "/shared/found",
action: "save",
useClientTorrents: false,
seasonFromEpisodes: null,
```

Ohne gemeinsamen Ordner muss cross-seed deine Downloads unter demselben Pfad sehen und braucht einen eigenen Torrent-Client.

## Tracker hinzufügen oder sperren {#trackers}

Beide Felder stehen in der Karte **Tracker** unter **Einstellungen > Torrents**.

- **Zusätzliche Tracker** helfen einem Torrent mit wenigen Peers. Trag eine Adresse pro Zeile ein, oder gib unter **Tracker-Liste** die Adresse einer öffentlichen Liste wie [ngosang/trackerslist](https://github.com/ngosang/trackerslist) an.
- **Gesperrte Tracker** halten jeden Torrent draußen, der sich bei ihnen meldet. Er wartet im Linksammler bei den abgelehnten Links, und dort kannst du ihn wiederherstellen.

!!! warning "Private Tracker ohne Passkey"
    Private Torrents bekommen nie zusätzliche Tracker. Die eine Ausnahme ist ein Magnet-Link von einem Tracker, der dich an deiner IP-Adresse erkennt, denn dem sieht KnightLoader nicht an, dass er privat ist. Nutzt du so einen Tracker, lass die zusätzlichen Tracker leer.

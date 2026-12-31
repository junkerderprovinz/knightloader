# Sonarr und Radarr

Sonarr, Radarr und Prowlarr können ihre Downloads an KnightLoader schicken. Für Torrents sehen sie es als qBittorrent, für Usenet als SABnzbd.

## KnightLoader vorbereiten {#prepare}

1. Öffne **Einstellungen > Sicherheit**.
2. Schalte **Download-Client für Sonarr und Radarr** ein.
3. Klick unter **API-Tokens** auf **Token erstellen**, wähl **Hinzufügen und lesen** und klick auf **Erstellen**. Kopier das Token.

![Die Seite Sicherheit mit eingeschaltetem Download-Client für Sonarr und Radarr.](assets/screenshots/sonarr-radarr-switch.png)

Leg für jede App ein eigenes Token an. Dann kannst du eins widerrufen, ohne die anderen auszusperren.

## Für Torrents einrichten {#torrents}

1. Öffne in Sonarr oder Radarr **Settings > Download Clients** und füg **qBittorrent** hinzu.
2. Füll die Felder aus:

    | Feld | Sonarr | Radarr |
    |---|---|---|
    | Host | etwa `192.168.1.20` | etwa `192.168.1.20` |
    | Port | `8749` | `8749` |
    | URL Base | `api/qbittorrent` | `api/qbittorrent` |
    | Username | beliebiger Name, aber nicht leer | beliebiger Name, aber nicht leer |
    | Password | das API-Token | das API-Token |
    | Category | `tv-sonarr` | `radarr` |

3. Teste die Verbindung und speichere.

Als Host trägst du die IP-Adresse oder den Namen des Geräts ein, auf dem KnightLoader läuft, etwa `192.168.1.20`, ohne `http://` und ohne Port.

In Prowlarr füllst du unter **Settings > Download Clients** dieselben Felder aus. Nimm als Category einen eigenen Namen, etwa `prowlarr`.

Zeigt deine Version bei qBittorrent ein Feld API Key, kannst du das Token dort eintragen und Username und Password leer lassen.

Nach dem Download lädt KnightLoader einen Torrent für andere hoch, das heißt Seeden. Wie lange, bestimmen die Ziele unter **Einstellungen > Torrents**, egal was du in Sonarr oder Radarr beim Indexer, also beim Suchdienst, eingetragen hast. Setz sie mindestens so hoch, wie deine Tracker es wollen, siehe [Torrents](torrents.md#seeding). Endet das Seeden, bevor die Ratio (hochgeladene Menge geteilt durch heruntergeladene) oder die Seedzeit des Indexers erreicht ist, räumen Sonarr und Radarr den Torrent nicht weg. Er bleibt in der Liste von KnightLoader, bis du ihn entfernst.

Einen Torrent, der schon in deiner Liste steht, lehnt KnightLoader ab.

## Für Usenet einrichten {#usenet}

Das klappt auch mit Indexern für Hoster-Links (DDL), deren `.nzb` nur eine Liste von Links enthält. Für echte `.nzb`-Dateien brauchst du einen Server oder ein Konto, siehe [Usenet](usenet.md).

1. Öffne in Sonarr oder Radarr **Settings > Download Clients** und füg **SABnzbd** hinzu.
2. Füll die Felder aus:

    | Feld | Sonarr | Radarr |
    |---|---|---|
    | Host | wie bei [Torrents](#torrents) | wie bei [Torrents](#torrents) |
    | Port | `8749` | `8749` |
    | URL Base | `api/sabnzbd` | `api/sabnzbd` |
    | API Key | das API-Token | das API-Token |
    | Category | `tv` | `movies` |

3. Teste die Verbindung und speichere.

Lässt sich ein Release nicht vollständig laden oder reparieren, steht es im Verlauf von Sonarr oder Radarr als fehlgeschlagen. Sie können es dann sperren und ein anderes suchen.

## Wo die Dateien landen {#categories}

Die Kategorie in Sonarr oder Radarr ist die gleichnamige Kategorie in KnightLoader. Gibt es sie noch nicht, legt KnightLoader sie mit einem eigenen Ordner an. Darin bekommt jeder Download seinen Ordner:

```text
/downloads/tv/Show.S01E01.1080p.WEB
```

Ordner und Priorität einer Kategorie änderst du unter **Einstellungen > Regeln & Kategorien**. Eine Packagizer-Regel kann einem solchen Download eine andere Kategorie geben, aber die Dateien nicht aus diesem Ordner verschieben.

Ist **Remove Completed** an, räumen Sonarr und Radarr einen Download weg, sobald er importiert und das Seeden beendet ist. In der Liste von KnightLoader bleibt er aber stehen, wenn dein Token nur **Hinzufügen und lesen** darf. Mit einem Token für **Vollzugriff** verschwindet er auch dort, samt seinen Dateien im Download-Ordner. Die importierte Datei in deiner Mediathek bleibt.

## Wenn es nicht klappt {#help}

| Was du siehst | Was du prüfst |
|---|---|
| 404 | Der Schalter unter **Einstellungen > Sicherheit** ist aus. |
| Ein Release kommt nicht an, und der Linksammler führt den Link als nicht hinzugefügt | Der Link oder der Tracker des Torrents liegt in deinem Heimnetz. Das nimmt KnightLoader von anderen Programmen nicht an. Füg den Link oder die `.torrent`-Datei selbst im Linksammler hinzu. |
| Die Anmeldung wird abgelehnt | Das Token wurde widerrufen, ihm fehlt **Hinzufügen und lesen**, oder Username ist leer. |
| Ein pausierter Torrent lässt sich nicht fortsetzen oder ein unfertiger nicht löschen | Das Token braucht **Vollzugriff**. |
| Ein Download-Ordner aus Sonarr oder Radarr wird abgelehnt | Das Token braucht **Vollzugriff**. Besser lässt du den Ordner leer und nimmst die Kategorie. |
| Torrents warten im Linksammler | In Sonarr oder Radarr steht beim Download-Client **Initial State** auf Stopped. Stell es auf Started. |

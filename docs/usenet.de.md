# Usenet

KnightLoader lädt `.nzb`-Dateien von deinen eigenen Usenet-Servern oder über ein Konto bei TorBox, Premiumize.me oder Deepbrid. Lade die Datei im Linksammler hoch, leg sie in den [überwachten Ordner](getting-links-in.md#watch) oder lass sie von [Sonarr und Radarr](sonarr-radarr.md) schicken. Eine `.nzb` darf bis zu 64 MB groß sein.

Hast du eigene Server und ein Konto bei einem dieser Dienste, kommen deine Server zuerst dran. Ändern kannst du das auf der Seite **Konten**, indem du die Zeilen unter **Prioritätsreihenfolge Download** verschiebst.

## Deinen Usenet-Server eintragen {#servers}

1. Öffne **Konten** und klick auf **Usenet-Server**.
2. Wähl deinen Anbieter oder **Anderer Server**, wenn er nicht in der Liste steht.
3. Trag Benutzername und Passwort für das Usenet ein. Sie können von den Zugangsdaten für die Website des Anbieters abweichen.
4. Setz **Verbindungen** auf die Zahl, die dein Tarif erlaubt.
5. Klick auf **Testen** und speicher dann.

![Das Fenster für einen Usenet-Server mit Adresse, Port, Verschlüsselung, Zugangsdaten und Zahl der Verbindungen.](assets/screenshots/usenet-server.png)

Hast du mehrere Server, entscheiden diese Felder, welcher gefragt wird:

| Feld | Was es bewirkt |
|---|---|
| **Stufe** | Stufe 0 wird zuerst gefragt. Höhere Stufen liefern nur die Artikel, also die Stücke einer Datei, die darunter fehlen. Gib einem Block-Konto, bei dem du ein festes Datenvolumen gekauft hast, deshalb Stufe 1 oder höher. |
| **Vorhaltezeit** | So viele Tage bewahrt der Server Artikel auf. Nach älteren wird er nicht gefragt. 0 heißt keine Grenze. |
| **Optional** | Der Server wird übersprungen, solange er nicht erreichbar ist. Bei jedem anderen Server wartet der Download. |

Ein pausierter oder unterbrochener Download geht dort weiter, wo er aufgehört hat, auch nach einem Neustart.

## Beschädigte und unvollständige Releases {#repair}

Repariert wird automatisch. Sobald alle Dateien da sind, prüft KnightLoader das Release mit seinen par2-Dateien, gibt Dateien mit Zufallsnamen ihre richtigen Namen zurück und baut beschädigte Teile neu auf. Vorher wird nichts entpackt.

| Was du siehst | Was es bedeutet |
|---|---|
| **Prüfen** oder **Reparieren** | Die Prüfung oder die Reparatur läuft. |
| Ausgeschaltete par2-Dateien | Wiederherstellungsdateien. Was eine Reparatur davon braucht, wird von selbst geladen. |
| Das Release wechselt zu einem Debrid-Konto | Deine Server konnten es nicht vervollständigen oder reparieren. |
| Der Download schlägt fehl und nennt fehlende Artikel oder Blöcke | Es fehlt zu viel, und kein Konto kann übernehmen. |

## Einen Debrid-Dienst nutzen {#debrid}

Trag dein Konto bei TorBox, Premiumize.me oder Deepbrid unter **Konten** ein. Mehr musst du nicht einstellen. Der Dienst lädt und entpackt das Release, danach kommen die Dateien wie bei jedem anderen Link zu dir.

| Dienst | Gut zu wissen |
|---|---|
| TorBox | Nimmt 60 `.nzb`-Dateien pro Stunde an. |
| Premiumize.me | Nimmt eine neue an, sobald dein Kontingent dort (die Fair-Use-Punkte) reicht und nicht zu viele Downloads gleichzeitig laufen. |
| Deepbrid | Braucht ein Premium-Konto. Lässt Dateien aus Archiven weg, die komprimiert, unvollständig oder mit einem ihm unbekannten Passwort geschützt sind. Welche das sind, steht im Log. |

Ist ein Dienst ausgelastet, nimmt das nächste Konto in der Reihenfolge die `.nzb`. Gibt es kein weiteres, wartet sie, und die Statusleiste zählt sie unter **Usenet** mit. Ein Konto, dessen Tarif kein Usenet enthält, wird übergangen.

Gibt ein Dienst eine `.nzb` auf, steht sie mit dem Grund bei den Links, die nicht hinzugefügt wurden. Nennt Deepbrid dort „proxy or VPN“, hält es den Rechner, auf dem KnightLoader läuft, für einen Proxy oder ein VPN. Bitte dann den Support von Deepbrid, dein Konto freizugeben.

## Deine Indexer durchsuchen {#indexers}

Mit einem Newznab-Indexer wie NZBgeek suchst du direkt in KnightLoader nach Releases.

1. Öffne **Konten** und klick auf **Usenet-Indexer**.
2. Trag einen Namen, die **API-Adresse** und deinen **API-Schlüssel** ein:

    | Indexer | API-Adresse |
    |---|---|
    | NZBgeek | `https://api.nzbgeek.info` |
    | Einer aus Prowlarr | `http://prowlarr:9696/1/api` |

    Prowlarr ist ein eigenes Programm, das deine Indexer verwaltet. Klick dort auf den Namen des Indexers und kopier die **Newznab Url**. Den API-Schlüssel findest du in Prowlarr unter **Settings > General**.

3. Klick auf **Indexer testen** und speicher dann.
4. Klick im Linksammler auf **Indexer durchsuchen**, gib den Namen des Release ein und wähl eine Art, etwa **Serien** oder **Filme**.
5. Klick neben dem Treffer, den du willst, auf **Hinzufügen**.

![Das Fenster Usenet-Indexer durchsuchen mit einer Trefferliste samt Größe, Datum und Indexer.](assets/screenshots/usenet-search.png)

In der Handy-App findest du dieselbe Suche dort, wo du Links hinzufügst. Antwortet ein Indexer nicht, steht er mit dem Grund über den Treffern. Treffer gelten eine Stunde lang, danach suchst du noch einmal.

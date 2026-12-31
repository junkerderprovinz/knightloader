# Verbinden

Zwölf Wörter verbinden alle deine KnightLoader-Instanzen, die Android-App und die Browser-Erweiterung. Du brauchst dafür kein Konto, keine Domain und keine Portweiterleitung.

## Mit den zwölf Wörtern verbinden {#twelve-words}

1. Öffne auf deiner ersten Instanz **Einstellungen > Kopplung** und klick auf **Phrase generieren**. Es erscheinen zwölf Wörter und ein QR-Code für die Android-App.
2. Klick auf **Kopieren**.
3. Öffne auf jeder anderen Instanz **Einstellungen > Kopplung**, klick auf **Phrase eingeben**, füg die Wörter ein und klick auf **Koppeln**.

![Die Seite Kopplung einer Instanz in einer Gruppe, mit der Karte für die Phrase und der Liste ihrer Instanzen und Handys.](assets/screenshots/connecting-pairing.png)

Die anderen erscheinen auf der Seite **Instanzen**, und dort steuerst du auch ihre Downloads. **Öffnen** zeigt die ganze Oberfläche einer anderen Instanz in einem Fenster. Hat die Instanz, die du öffnen willst, ein Passwort, dann klappt das nur, wenn auch die Instanz, auf der du gerade klickst, eins hat.

!!! warning "Achtung"
    Die zwölf Wörter sind der Schlüssel. Wer sie hat, kann eine Instanz in deine Gruppe bringen, ohne dass jemand sie freigibt. Gib sie niemandem weiter und setz unter **Einstellungen > Sicherheit** ein Passwort, denn ohne kann sie jeder lesen, der die Seite öffnet.

| Du siehst | Das hilft |
|---|---|
| **Noch allein**, und auf beiden wurde eine Phrase generiert | Klick auf **Drüben auch eine Phrase generiert?** und gib die Wörter der anderen Instanz ein. |
| **Noch allein**, und die andere hat noch keine Wörter | Klick auf **Drüben noch nichts eingegeben?** und gib die angezeigten Wörter auf der anderen Instanz ein. |
| **Relay nicht erreichbar** | Lies den Abschnitt über [das Relay](#relay). |

Mit **Phrase zeigen** siehst du die Wörter noch einmal. Soll eine Instanz aus der Gruppe heraus, klick auf ihr auf **Gruppe verlassen**.

## Ein Gerät freigeben oder entfernen {#approve}

Ein neues Handy oder ein neuer Browser kann nichts tun, bis du das Gerät freigibst:

1. Öffne **Einstellungen > Kopplung** auf einer deiner Instanzen. Das Gerät steht unter **Wartet auf Freigabe**.
2. Vergleich den Schlüssel dort mit dem, den das Gerät selbst zeigt. Am Handy steht er in der App unter **Einstellungen > Kopplung**, im Browser auf der Einstellungsseite der Erweiterung. Der Name beweist nichts, den sucht sich jedes Gerät selbst aus.
3. Sind beide Schlüssel gleich, klick auf **Freigeben**, sonst auf **Ablehnen**. Eine Entscheidung gilt für die ganze Gruppe.

Hast du einmal eine Instanz entfernt, warten auch neue Instanzen auf deine Freigabe. Ihren Schlüssel zeigen sie unter **Einstellungen > Kopplung**.

| | Ein freigegebenes Handy oder ein Browser |
|---|---|
| Kann | Downloads, Warteschlange und Abos sehen und steuern, Links hinzufügen, Captchas beantworten |
| Kann nur das Handy | nach einer Rückfrage heruntergeladene Dateien löschen. **Öffnen** auf der Karte einer anderen Instanz zeigt deren ganze Oberfläche samt Einstellungen und Konten, sobald du dich dort mit dem Passwort dieser Instanz anmeldest |
| Kann nicht | das Passwort ändern, API-Tokens erstellen, die zwölf Wörter sehen, außerhalb von **Öffnen** Einstellungen und Konten lesen |

Am Handy lehnt eine Instanz **Öffnen** ab, wenn sie kein Passwort hat oder **Anmeldung verlangen** aus ist.

Eine freigegebene Instanz darf mehr als ein Handy oder Browser. Wer auf ihr bei einer anderen Instanz auf **Öffnen** klickt, kann in dem Fenster auch deren Einstellungen sehen und ändern. Gesperrt bleiben dort nur Anmeldung, Kopplung, Relay, Sicherungen, Neustarts, Updates und die [Festung](mcp.md#fortress), also die Verbindung mit deinen anderen Apps. Gib deshalb nur frei, wem du so weit vertraust.

Zeigt die Handy-App eine deiner Instanzen als **Wartet auf Freigabe**, sind sich deine Instanzen nicht einig, wer zur Gruppe gehört. Vergleich dann den Schlüssel auf der Karte mit dem, den diese Instanz in ihrer Weboberfläche unter **Einstellungen > Kopplung** für sich selbst zeigt. Tipp danach auf die Karte, öffne den Tab **Sammler** und tipp auf den Plus-Knopf. In dem Menü wählst du:

- **Als Standard festlegen**, wenn beide Schlüssel gleich sind. Die App öffnet dann diese Instanz zuerst, und auf diesem Handy ist sie damit freigegeben.
- **Entfernen**, wenn sie verschieden sind.

In der Browser-Erweiterung wählst du die Instanz im Popup aus.

**Entfernen** nimmt ein Gerät auf allen Instanzen heraus. Mit den Wörtern kommt es nur als neues Gerät zurück, das auf Freigabe wartet.

## Im selben Netzwerk {#same-network}

Instanzen im selben Netzwerk finden sich von selbst, sobald sie dieselben Wörter haben, und sprechen direkt miteinander. In der Liste auf der Seite Kopplung steht dann **Direkt**.

Durch das normale Bridge-Netzwerk von Docker kommt diese Suche nicht. So ein Container ist stattdessen über das Relay erreichbar.

## Die Android-App {#android}

1. Installier die App, siehe [Installieren](installing.md).
2. Füg eine Verbindung hinzu und tipp auf **QR-Code scannen**. Den Code zeigt deine Instanz unter **Einstellungen > Kopplung** hinter **Phrase zeigen**.
3. Tipp auf **Alle übernehmen**. Auf dem Knopf steht auch, wie viele es sind.
4. Gib das Handy frei, wie [oben](#approve) beschrieben.

Du kannst die Wörter auch einfügen und auf **Verbinden** tippen. Hat deine Gruppe ein eigenes Relay, scann den Code oder nimm **Kopieren** auf der Instanz, denn beides bringt die Adresse des Relays mit.

Die App spricht mit deinen Instanzen über ein [Relay](#relay), also einen Vermittlungsserver, auch zu Hause. So kommen [Captcha-Antworten](captchas.md) und [geteilte Links](browser-tools.md#share) von überall an. Nur eine Datei, die du zu Hause abspielst oder speicherst, kommt direkt von der Instanz. Einen Port musst du dafür nicht öffnen.

## Die Browser-Erweiterung {#extension}

Gib dieselben zwölf Wörter auf der Einstellungsseite der Erweiterung ein und gib danach den Browser frei. Die Schritte stehen unter [Browser-Werkzeuge](browser-tools.md#extension).

## Wenn sich zwei nicht erreichen: das Relay {#relay}

Instanzen in verschiedenen Netzwerken wählen sich beide bei einem Relay ein und treffen sich dort. Das Projekt betreibt eins unter `parleyport.halleluja.design`, und jede Instanz nutzt es, ohne dass du etwas einrichtest. Es überträgt für jede Gruppe bis zu 5 MB/s und 2 GB am Tag. Direkte Verbindungen zählen nicht dazu und Downloads auch nicht, denn die holt sich jede Instanz selbst.

| Das Relay sieht | Das sieht es nie |
|---|---|
| einen Hash deiner zwölf Wörter, der sich nicht zurückrechnen lässt | die Wörter selbst |
| die IP-Adressen deiner Geräte | deine Links, Dateien und Dateinamen |
| für welche Instanz eine Nachricht ist, wie groß sie ist und wann sie ankommt | was in der Nachricht steht |

Welches Relay deine Instanz nimmt, wählst du unter **Einstellungen > Kopplung** auf der Karte **Relay**:

| Auswahl | Passt, wenn |
|---|---|
| **ParleyPort** | du nichts einrichten willst |
| **Selbstgehostet** | du [dein eigenes Relay](#own-relay) haben willst |
| **Diese Instanz** | [eine deiner Instanzen](#instance-relay) von außen erreichbar ist |

![Die Karte Relay mit der Auswahl ParleyPort, Selbstgehostet und Diese Instanz und dem Hinweis Verbunden.](assets/screenshots/connecting-relay.png)

Steht auf der Karte **Keine Verbindung**, prüf, ob die Instanz HTTPS-Verbindungen zu Port 443 öffnen darf. Eine Firewall oder ein DNS-Filter darf die Adresse des Relays nicht sperren. **Noch keine Gruppe** heißt, dass die Instanz noch keine Wörter hat.

## Ein eigenes Relay betreiben {#own-relay}

Dein Relay ist ein kleiner Container namens [ParleyPort](https://github.com/junkerderprovinz/parleyport) auf einem Rechner, den alle deine Geräte erreichen. Ein Datenlimit hat es nur, wenn du eins setzt.

Mit einer Domain holt und erneuert es sein Zertifikat selbst. Öffne dafür Port 443 für TCP und UDP. Ersetz im Befehl `relay.example.com` durch deine Domain und `/path/to/parleyport` durch einen Ordner auf diesem Rechner, in dem das Zertifikat liegen soll:

```sh
docker run -d --name parleyport --restart unless-stopped \
  -p 443:443 -p 443:443/udp \
  -e PARLEYPORT_DOMAIN=relay.example.com \
  -v /path/to/parleyport:/var/lib/parleyport \
  junkerderprovinz/parleyport:latest
```

Hinter einem Reverse-Proxy lauscht es auf Port 8760. Setz auch hier deine Domain ein:

```sh
docker run -d --name parleyport --restart unless-stopped \
  -p 8760:8760 -p 8760:8760/udp \
  -e PARLEYPORT_PUBLIC_URL=https://relay.example.com \
  junkerderprovinz/parleyport:latest
```

Der Proxy reicht `/relay/connect`, `/relay/bridge` und `/relay/ygg` an Port 8760 weiter und erlaubt dabei WebSocket-Upgrades. Leite auch den UDP-Port 443 an 8760/udp weiter, dann finden Instanzen einen direkten Weg am Relay vorbei.

Danach auf jeder Instanz:

1. Öffne **Einstellungen > Kopplung** und wähl auf der Karte **Relay** die Option **Selbstgehostet**.
2. Gib die Adresse ein, zum Beispiel `https://relay.example.com`. Die zwölf Wörter bleiben dieselben.

| Variable | Was sie bewirkt |
|---|---|
| `PARLEYPORT_DOMAIN` | Der Name für das Zertifikat. Mehrere trennst du mit Kommas, etwa solange du auf eine neue Adresse umziehst. |
| `PARLEYPORT_PUBLIC_URL` | Die Adresse, bei der sich deine Instanzen einwählen. Setz sie hinter einem Proxy. |
| `PARLEYPORT_TRUSTED_PROXIES` | Die Adresse des Proxys, wenn er in einem anderen Container oder auf einem anderen Rechner läuft. |
| `PARLEYPORT_BRIDGE_RATE`, `PARLEYPORT_BRIDGE_DAILY`, `PARLEYPORT_BRIDGE_MONTHLY` | Grenzen, zum Beispiel `5MB` oder `2GB`. |

!!! warning "Achtung"
    Bei einer Adresse mit `http://` oder `ws://` geht der Relay-Schlüssel unverschlüsselt durchs Netz. Nimm so eine nur in einem Netzwerk, dem du vertraust. Die Android-App und die Erweiterung lehnen sie ab und brauchen `https://` oder `wss://`.

## Eine Instanz als Relay nutzen {#instance-relay}

Hat eine Instanz schon eine Adresse im Internet, kann sie selbst das Relay sein:

1. Wähl auf dieser Instanz auf der Karte **Relay** die Option **Diese Instanz**.
2. Lass deinen Reverse-Proxy `/relay/connect`, `/relay/bridge` und `/relay/ygg` weiterreichen und WebSocket-Upgrades erlauben.
3. Leite für direkte Wege den UDP-Port 443 an den Port 8749/udp der Instanz weiter.
4. Öffne die Instanz einmal unter ihrer Adresse von außen, etwa `https://example.com` oder `https://example.com/kl`. Deine gekoppelten Instanzen finden das Relay dann von selbst.

Sie bedient nur deine eigene Gruppe. Findet eine Instanz das Relay nicht, wähl dort **Selbstgehostet** und gib die Adresse selbst ein.

## API-Tokens und ihre Rechte {#api-tokens-and-their-rights}

Ein Skript, Sonarr oder ein Dashboard meldet sich mit einem API-Token an statt mit deinem Passwort.

1. Öffne **Einstellungen > Sicherheit** und klick auf der Karte **API-Tokens** auf **Token erstellen**.
2. Gib ihm einen Namen und wähl seine **Rechte** und wie lange es gilt.
3. Kopier das Token. Du siehst es nur dieses eine Mal.

![Die Karte API-Tokens auf der Seite Sicherheit mit zwei Tokens und dem Knopf Token erstellen.](assets/screenshots/connecting-tokens.png)

| Rechte | Was das Token darf | Passt für |
|---|---|---|
| **Nur Festungs-Status** | den Zustand und das Ereignisprotokoll unter `/api/fortress/v1/status` und `/api/fortress/v1/log` lesen, sonst nichts | Homepage, Homarr |
| **Nur lesen** | Downloads, Warteschlange, Verlauf, Statistik und `/api/metrics` sehen | Überwachung, [rclone](debrid-drive.md) |
| **Hinzufügen und lesen** | dasselbe, dazu Links, Torrents, NZB-Dateien und Container hinzufügen | [Sonarr und Radarr](sonarr-radarr.md) |
| **Vollzugriff** | alles: Downloads anhalten, fortsetzen und entfernen, Captchas beantworten, Einstellungen und Konten ändern, den Download-Ordner wählen | deine eigenen Skripte |

Das Token schickst du als Header mit:

```sh
curl -X POST http://nas:8749/api/links \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"links": "https://example.com/file.zip", "package": "Example"}'
```

| Antwort | Bedeutung |
|---|---|
| `401` | Das Token fehlt, ist falsch, abgelaufen oder widerrufen. |
| `403` | Dem Token fehlt ein Recht. Welches, steht in der Antwort. `control` und `admin` gehören zum **Vollzugriff**. |
| `415` | Der Header `Content-Type: application/json` fehlt. |

`GET /api/help` listet jede Adresse auf und das Recht, das sie braucht.

!!! warning "Achtung"
    Ohne Passwort kann jeder, der den Port erreicht, die API auch ohne Token benutzen. Ein Token aus der Zeit vor deinem ersten Passwort wird ungültig, sobald du das Passwort setzt. Entfernst du das Passwort oder [setzt es zurück](configuration.md#a-forgotten-password), werden alle Tokens ungültig.

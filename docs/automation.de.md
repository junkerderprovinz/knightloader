# Automatisierung

KnightLoader kann nach der Uhr pausieren, langsamer laden, während du einen Film schaust, deine eigenen Programme starten und dir Nachrichten schicken. Wenn ein Abschnitt nichts anderes sagt, findest du alles unter **Einstellungen > Automatisierung**.

## Nach der Uhr pausieren oder langsamer laden {#timetable}

1. Klick in der Karte **Zeitpläne** auf **Zeitplan erstellen**.
2. Wähl die **Tage** und setz **Start** und **Ende**. Für eine Nacht trägst du ein Ende ein, das vor dem Start liegt, etwa 22:00 bis 06:00, und hakst den Tag an, an dem sie beginnt.
3. Wähl die **Aktion**.

![Zwei Zeitpläne, eine Pause am Abend und ein Tempolimit am Tag.](assets/screenshots/automation-timetable.png)

| Aktion | Was passiert |
|---|---|
| **Pausieren** | Es startet nichts Neues. Laufende Downloads werden fertig. |
| **Fortsetzen** | Downloads laufen, obwohl ein anderer Zeitplan gerade pausiert. Dieser hier muss dafür unter dem anderen stehen. Mit **Nach unten** in seiner Zeile schiebst du ihn dorthin. |
| **Geschwindigkeit begrenzen** | Alles zusammen bleibt unter dem Limit, das du setzt. |
| **Ruhemodus** | Es gelten die Limits aus dem [Ruhemodus](#quiet-mode). |
| **Linksammler starten** | Zur Startzeit startet alles, was im Linksammler liegt. |

Mit dem Schalter in der Zeile schaltest du einen Zeitplan aus, ohne ihn zu löschen. Überschneiden sich zwei Zeitpläne, gewinnt der untere. Es zählt die Uhr des Rechners, auf dem KnightLoader läuft. Mit **Zeitpläne aussetzen** legst du alle eine Weile still, zum Beispiel für drei Stunden oder bis Mitternacht.

## Langsamer laden, während du einen Film schaust {#quiet-mode}

Der Ruhemodus ist ein zweiter Satz Limits. Er kann sich selbst einschalten, während Plex, Jellyfin oder Emby etwas abspielt. Auch ein [Zeitplan](#timetable) kann ihn einschalten.

1. Setz in der Karte **Ruhemodus** das **Tempolimit**, die Zahl für **Gleichzeitige Downloads** und das **Torrent-Upload-Limit** für diese Zeit. Bei 0 bleibt das übliche Limit.
2. Schalte **Ruhemodus bei Wiedergabe** ein.
3. Klick auf **Medienserver hinzufügen**, wähl deinen aus und trag Adresse und Schlüssel ein:

    | Server | Adresse, zum Beispiel | Schlüssel |
    |---|---|---|
    | Plex | `http://192.168.1.20:32400` | Der X-Plex-Token vom Konto des Besitzers. Wo er steht, zeigt die [Hilfe von Plex](https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/). |
    | Jellyfin oder Emby | `http://192.168.1.20:8096` | Ein API-Schlüssel aus dem Dashboard des Servers, unter **API-Schlüssel** |

4. Klick auf **Server speichern** und dann zum Testen auf **Fragen, was läuft**.

![Die Karte Ruhemodus mit ihren drei Limits und einem Medienserver, der antwortet.](assets/screenshots/automation-quiet-mode.png)

| Gut zu wissen | |
|---|---|
| Anfang und Ende | Er beginnt nach etwa zehn Sekunden und endet etwa eine halbe Minute nach dem letzten Stream. |
| Welche Streams zählen | Alle. Hältst du einen Film an, zählt er noch 30 Minuten weiter. Mit **Streams zu Hause nicht mitzählen** zählen nur die von außerhalb. |
| Entpacken | Archive warten, bis der Stream zu Ende ist, außer du schaltest **Nur entpacken, wenn nichts läuft** aus. |
| **Für diesen Stream aus** | Holt die üblichen Limits zurück, bis der nächste Stream startet. |

**Stiller Modus** in den Schnelleinstellungen ist etwas anderes. Er blendet Benachrichtigungen aus.

## Ein eigenes Programm starten {#programs}

Dieses Beispiel führt eine Liste aller fertigen Downloads. Es ist für Linux, macOS und den Container. Unter Windows schreibst du statt des Skripts eine `.bat`-Datei.

1. Speicher dieses Skript als `finished.sh` und ersetz darin `/downloads` durch deinen Download-Ordner, im Container meist `/data/downloads`. Mach es in einem Terminal mit `chmod +x finished.sh` ausführbar. Läuft KnightLoader im Container, binde den Ordner des Skripts ein, zum Beispiel als `/scripts`.

    ```sh
    #!/bin/sh
    echo "$(date '+%F %T') $KL_PACKAGE: $KL_FILE" >> /downloads/finished.log
    ```

2. Klick in der Karte **Ereignisprogramme** auf **Programm hinzufügen**.
3. Trag unter **Programm** den vollständigen Pfad ein:

    ```text
    /scripts/finished.sh
    ```

4. Hak **Ein Download ist fertig** unter **Ereignisse** an.
5. Schalte **Dieses Programm ausführen** ein.

Die Karte zeigt den letzten Lauf und was er ausgegeben hat.

![Das Fenster eines Ereignisprogramms mit Pfad, Argumenten und dem Ereignis Ein Download ist fertig.](assets/screenshots/automation-program.png)

Weitere Ereignisse sind zum Beispiel ein fertiges Paket, ein entpacktes Archiv, ein fehlgeschlagener Download und eine leere Warteschlange. Dein Programm bekommt diese Variablen. Mit den Platzhaltern kommen dieselben Werte in die **Argumente**, ein Argument pro Zeile.

| Variable | Platzhalter | Inhalt |
|---|---|---|
| `KL_EVENT` | `%%event%%` | Das Ereignis, etwa `task.done`, `task.failed`, `package.done` oder `extract.done` |
| `KL_TASK_ID` | `%%task.id%%` | Die ID des Downloads |
| `KL_NAME` | `%%name%%` | Der Name des Downloads, Pakets oder Archivs |
| `KL_FILE` | `%%file%%` | Die Datei mit vollständigem Pfad |
| `KL_FOLDER` | `%%folder%%` | Der Ordner der Datei oder des Pakets, bei einem Archiv der Ordner, in den es entpackt wurde |
| `KL_PACKAGE` | `%%package%%` | Das Paket |
| `KL_CATEGORY` | `%%category%%` | Die Kategorie |
| `KL_EXTRACT_OK` | `%%extract.ok%%` | Nach dem Entpacken `true` oder `false`, sonst leer |
| `KL_EXTRACT_EVENT` | `%%extract.event%%` | Der Schritt beim Entpacken, wie in der [Liste für Skripte](#scripts) |

| Gut zu wissen | |
|---|---|
| Pipes und `>` | Sie funktionieren in einem Skript, unter **Argumente** nicht. |
| Variablen in einem Skript | Setz sie in doppelte Anführungszeichen, etwa `"$KL_FILE"`. |
| Windows | In einer `.bat`- oder `.cmd`-Datei liest du das erste Argument als `"%~1"`. |
| Fehlgeschlagenes Entpacken | Auch das startet das Programm. Prüf `KL_EXTRACT_OK`. |
| [Arbeitsordner](where-files-land.md#folder) gesetzt | Das Programm wartet bis zu 15 Minuten, bis die Dateien an ihrem Ziel liegen. |

## Ein eigenes Skript ausführen {#scripts}

Ein Skript sind ein paar Zeilen JavaScript, die KnightLoader ausführt, wenn etwas passiert. Dieses hier hält die Downloads an, solange ein Archiv entpackt wird, und lässt sie danach weiterlaufen.

1. Klick in der Karte **Ereignis-Skripte** auf **Skript hinzufügen** und gib ihm einen Namen.
2. Wähl unter **Läuft bei** den Eintrag **Jedes Entpack-Ereignis**.
3. Ersetz den Text unter **Code** durch diesen:

    ```js
    if (queue.unpacking > 0) {
      queue.stop();
    } else {
      queue.resume();
    }
    ```

Das Skript speichert sich selbst und ist ab dann eingeschaltet.

Diese Befehle gelten für die ganze Warteschlange:

| Befehl | Was er macht |
|---|---|
| `queue.pause()` | Startet nichts Neues. Laufende Downloads werden fertig. |
| `queue.stop()` | Hält auch die laufenden Downloads an. Kann der Hoster nicht fortsetzen, beginnt der Download später von vorn. |
| `queue.resume()` | Hebt ein `pause()` oder `stop()` aus einem Skript auf. Hast du selbst pausiert, bleibt es dabei. |

`queue.unpacking` ist die Zahl der Archive, die gerade entpackt werden oder darauf warten. Ein Skript, das bei **Jedes Entpack-Ereignis** läuft, kann außerdem das hier lesen:

| Variable | Inhalt |
|---|---|
| `extraction.event` | `queued` (eingereiht), `started` (begonnen), `done` (fertig), `failed` (fehlgeschlagen) oder `cancelled` (abgebrochen) |
| `extraction.name` | Das Archiv |
| `extraction.package` | Das Paket |
| `extraction.dir` | Der Ordner des Archivs. Ist es entpackt, der Ordner, in dem die Dateien liegen. |
| `extraction.password` | `true`, wenn es am fehlenden oder falschen Passwort lag |
| `extraction.error` | Was schiefging |

Willst du eine Benachrichtigung, wenn ein Passwort fehlt, leg ein zweites Skript an. Wähl unter **Läuft bei** wieder **Jedes Entpack-Ereignis** und füg das unter **Code** ein:

```js
if (extraction.event === "failed" && extraction.password) {
  notify(extraction.name + " braucht ein Passwort");
}
```

## Eine Nachricht bekommen {#messages}

1. Klick in der Karte **Ereignisziele** auf **Ziel hinzufügen** und wähl den Dienst.
2. Trag ein, was er braucht:

    | Dienst | Was er braucht |
    |---|---|
    | Discord | Die Webhook-Adresse aus den Einstellungen des Kanals, unter Integrationen |
    | Slack | Die Adresse eines eingehenden Webhooks |
    | Gotify | Die Adresse des Servers und das Token einer Anwendung |
    | ntfy | Die Adresse des Themas, etwa `https://ntfy.sh/my-downloads`, und ein Token, wenn es geschützt ist |
    | Matrix | Den Homeserver, den Raum und ein Zugangstoken |
    | E-Mail | Mailserver, Benutzername, Passwort, Absender und Empfänger |
    | Apprise | Deinen Apprise-Server. Er erreicht Telegram, Pushover und viele mehr. |
    | **Andere Adresse** | Einen Webhook, den du selbst schreibst |

3. Wähl unter **Senden** entweder **Wenn etwas schiefgeht** oder **Immer** und hak die Ereignisse an, die du willst. Ist nichts angehakt, zählt jedes Ereignis außer **Jedes Entpack-Ereignis**, denn das meldet sich bei jedem Archiv mehrmals.
4. Klick auf **Test senden** und schalte dann **An dieses Ziel senden** ein.

![Das Fenster eines Discord-Ziels mit der Webhook-Adresse, der Auswahl, wann gesendet wird, und den Ereignissen.](assets/screenshots/automation-target.png)

!!! warning "Achtung"
    Wer ein Thema auf einem öffentlichen ntfy-Server kennt, kann deine Nachrichten lesen. Nimm einen Namen, den niemand errät.

Der folgende Webhook meldet einen fertigen Download an eine Automatisierung in Home Assistant, die auf den Webhook `knightloader` wartet. Wähl als Dienst **Andere Adresse** und füll das Fenster so aus:

| Feld | Wert |
|---|---|
| **Adresse** | `http://homeassistant.local:8123/api/webhook/knightloader` |
| **Methode** | POST |
| **Kopfzeilen** | `Content-Type: application/json` |

In das Feld **Rumpfvorlage** kommt diese Zeile:

```json
{"title": "Download finished", "message": "%%task.name%% from %%task.host%%"}
```

Was zwischen `%%` steht, ist ein Platzhalter, den KnightLoader beim Senden ausfüllt. Alle Platzhalter stehen im Fenster.

## Eine neue IP-Adresse holen {#reconnect}

Manche Hoster lassen Nutzer ohne Premium-Konto warten und erkennen sie an ihrer Adresse. KnightLoader kann sich von deinem Router eine neue geben lassen und weitermachen.

1. Öffne **Einstellungen > Netzwerk** und schalte **Neuverbindung** ein.
2. Wähl die **Methode**:

    | Methode | Was sie tut | Was sie braucht |
    |---|---|---|
    | **UPnP** | Bittet den Router über das Netzwerk | Sonst nichts. Probier sie zuerst. |
    | **Anfragen** | Ruft die Adressen auf, die sonst dein Browser aufruft, wenn du auf der Webseite deines Routers neu verbindest | Diese Adressen, jede mit **Anfrage hinzufügen** eingetragen. Hast du für deinen Router schon ein LiveHeader- oder curl-Skript, füg es unter **Skript importieren** ein. |
    | **Befehl** | Startet ein Programm | Den vollständigen Pfad |
    | **Skript** | Führt ein Skript aus, das du einfügst | Einen Interpreter, etwa `/bin/sh` |

3. Trag unter **URL für die IP-Prüfung** eine Seite ein, die deine öffentliche Adresse anzeigt, oder wähl eine unter **Bekannte Dienste**.
4. Klick auf **Jetzt neu verbinden**. Hast du danach eine andere Adresse, hat es geklappt.

Ein Programm oder Skript findet alles Nötige in Umgebungsvariablen: In `KL_RECONNECT_ROUTER`, `KL_RECONNECT_USERNAME` und `KL_RECONNECT_PASSWORD` steht, was du für den Router eingetragen hast, in `KL_RECONNECT_IP` deine öffentliche Adresse vor dem Neuverbinden. Lies das Passwort von dort. Du kannst auch `%%password%%` in die Argumente schreiben, aber die Argumente eines laufenden Programms können andere Konten auf dem Computer sehen.

Von da an verbindet sich KnightLoader von selbst neu, wenn ein Hoster eine Wartezeit verlangt. Ist die Warteschlange pausiert oder gestoppt, passiert das nicht, ebenso wenig bei Downloads über einen Proxy oder das VPN.

!!! warning "Achtung"
    Beim Neuverbinden ist das Internet für alle im Haus kurz weg, und laufende Downloads brechen ab.

## Proxys benutzen {#proxies}

1. Öffne **Einstellungen > Netzwerk**. Klick in der Karte **Ausgehende Verbindungen** auf **Verbindung hinzufügen**, oder auf **Liste importieren**, wenn du mehrere hast.
2. Trag Typ, Host, Port und Zugangsdaten ein. In einer Liste steht eine Verbindung pro Zeile:

    ```text
    socks5://user:pass@proxy.example.org:1080
    ```

3. Klick auf **Testen**.

Downloads verteilen sich reihum auf deine Verbindungen, auf jede zwei gleichzeitig, solange du **Downloads gleichzeitig** nicht änderst. Mit einem **Host-Filter** ist eine Verbindung nur für die Hoster da, die du nennst. Eine Verbindung vom Typ **Direkt** mit Filter hält diese Hoster von jedem Proxy fern.

## Etwas tun, wenn die Warteschlange leer ist {#queue-empty}

Wähl in der Karte **Leerlauf** eine **Aktion am Ende der Warteschlange**:

| Aktion | Gut zu wissen |
|---|---|
| **Warteschlange pausieren** | Neue Links warten, bis du auf **Wiedergabe** drückst. |
| **Befehl ausführen** | **Befehl prüfen** sagt dir, ob er sich ausführen lässt. |
| **KnightLoader beenden** | Nur im Container. Ob er danach wieder startet, entscheidet seine Neustart-Regel. |
| **Diesen Rechner schlafen legen** | Nur in der Desktop-App |

Ein Countdown von 60 Sekunden lässt dir Zeit, auf **Abbrechen** zu klicken. Pausierte Links zählen als offene Arbeit, deaktivierte nicht.

## Den Rechner wach halten {#stay-awake}

Die Desktop-App hält deinen Rechner wach, solange sie Dateien herunterlädt, prüft, entpackt oder verschiebt. Der Bildschirm darf trotzdem ausgehen. Ausschalten kannst du das mit **Rechner beim Herunterladen wach halten** unter **Einstellungen > Aussehen**.

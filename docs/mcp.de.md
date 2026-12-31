# MCP-Server

Über den MCP-Server kann ein KI-Assistent wie Claude Code, Claude Desktop, Cursor oder VS Code deine Downloads lesen. Gibst du ihm die Rechte dazu, fügt er auch Links hinzu und steuert die Warteschlange. Der Server ist aus, bis du einen Client einrichtest.

## Einen Client einrichten {#setup}

1. Öffne **Einstellungen > Anbindungen** und klick auf der Karte **MCP-Server** auf **Client hinzufügen**.
2. Wähl deinen Assistenten. Steht er nicht in der Liste, nimm **Anderer Client**.
3. Gib dem Token einen Namen und wähl seine Rechte: **Nur lesen**, **Hinzufügen und lesen** oder **Lesen, hinzufügen und steuern**.
4. Klick auf **Verbinden**. Das Fenster zeigt das Token, die Konfiguration für diesen Assistenten und wo sie hingehört. Kopier das Token gleich, du siehst es nur dieses eine Mal.
5. Starte den Assistenten und frag ihn etwas, zum Beispiel „Was lädt KnightLoader gerade?“. Beim ersten Aufruf wird das Fenster grün.

![Die Karte MCP-Server auf der Seite Anbindungen mit zwei verbundenen Clients.](assets/screenshots/mcp-card.png)

Jeder Client hat sein eigenes Token, und nur so ein Token öffnet den MCP-Server. Mit einem Token von **Einstellungen > Sicherheit** geht es nicht. **Entfernen** sperrt einen Client sofort aus. Alle Clients verschwinden, wenn du zum ersten Mal ein Passwort vergibst oder ein vergessenes Passwort zurücksetzt. Füg sie danach neu hinzu.

!!! warning "Achtung"
    Was ein Assistent liest, geht an den KI-Anbieter dahinter. Dazu gehören die Namen deiner Downloads, aber nie die Passwörter und Zugangsdaten, die in einem Link stecken können.

## Was ein Assistent tun kann {#tools}

| Werkzeug | Was es tut | Recht |
|---|---|---|
| `get_status` | Zeigt die Warteschlange, das Tempo und seine Grenzen, was noch übrig ist und die Rechte dieses Tokens | lesen |
| `list_downloads` | Listet Downloads auf, nach Zustand, Paket oder Text | lesen |
| `list_collector` | Listet die Links im Linksammler auf | lesen |
| `list_history` | Listet fertige Downloads auf, die neuesten zuerst | lesen |
| `list_instances` | Listet deine anderen KnightLoader-Instanzen auf | lesen |
| `add_links` | Legt Links, Magnet-Links oder Text mit Links in den Linksammler | hinzufügen |
| `add_container` | Öffnet eine DLC-, RSDF-, CCF- oder Textdatei und legt ihre Links in den Linksammler | hinzufügen |
| `start_collector` | Startet Links, Pakete oder den ganzen Linksammler | steuern |
| `pause_downloads` | Hält Downloads an | steuern |
| `resume_downloads` | Setzt angehaltene Downloads fort | steuern |
| `remove_downloads` | Entfernt Einträge aus der Liste, die Dateien bleiben auf der Platte | steuern |
| `set_queue` | Startet die Warteschlange oder hält sie an und schaltet den [Ruhemodus](automation.md#quiet-mode), der langsamer lädt, ein oder aus | steuern |
| `stop_all` | Stoppt sofort jede Übertragung und hält die Warteschlange an | steuern |

Einstellungen, Konten, Passwörter, Tokens und Tempolimits kann ein Assistent nicht ändern. Er kann auch keine heruntergeladenen Dateien löschen und keine `.nzb`-Dateien hinzufügen.

## Die Festung {#fortress}

Eine Festung verbindet die Apps deines Haushalts, zum Beispiel KnightLoader und BombVault. Ein hier eingerichteter Client sieht dann auch die anderen Apps:

| Werkzeug | Was es tut | Recht |
|---|---|---|
| `fortress_members` | Listet die anderen Apps mit Version und Gerät auf und ob sie verbunden sind, nie eine Adresse | jedes |
| `fortress_status` | Zeigt, wie es jeder App geht und wo du gebraucht wirst | jedes |
| `fortress_log` | Zeigt die neuesten Log-Einträge der anderen Apps | jedes |

Vor den Werkzeugen der anderen Apps steht der Name der App, etwa `bombvault_start_backup`. Nur ein Client mit den Rechten **Lesen, hinzufügen und steuern** kann sie aufrufen, und die andere App prüft jeden Aufruf gegen ihre eigenen Grenzen. Läuft die App auf mehreren Geräten, sag dem Assistenten, welches du meinst.

Umgekehrt dürfen die anderen Apps hier `add_links`, `start_collector`, `pause_downloads`, `resume_downloads` und `set_queue` benutzen. Willst du das einer App verbieten, öffne **Einstellungen > Kopplung** und such auf der Karte **Berechtigungen** nach **Die Werkzeuge für KI-Assistenten nutzen**. Schalte dort die Zeile aus, unter der zum Beispiel „BombVault darf das in KnightLoader“ steht.

## Clients in der Cloud {#cloud}

Grok und Le Chat rufen KnightLoader aus dem Internet auf. Für sie braucht KnightLoader eine https-Adresse mit einem vertrauenswürdigen Zertifikat, zum Beispiel hinter einem Reverse-Proxy. Verlangt der Proxy eine Anmeldung, nimm die Adresse `/mcp` davon aus. Das Token prüft KnightLoader dort selbst.

ChatGPT und Claude auf claude.ai funktionieren nicht. Sie brauchen eine Anmeldung über OAuth, und die bietet KnightLoader nicht an.

## Andere Clients {#other-clients}

Jeder Client, der Streamable HTTP spricht, funktioniert. Trag ein:

| Feld | Wert |
|---|---|
| URL | deine Adresse und dahinter `/mcp`, zum Beispiel `http://192.168.1.10:8749/mcp` oder `https://example.com/kl/mcp` |
| Header | `Authorization: Bearer YOUR_TOKEN` oder `X-API-Key: YOUR_TOKEN` |

Schreibst du selbst einen Client, schick jede Nachricht als `POST` mit `Content-Type: application/json` und `Accept: application/json, text/event-stream`. Mehrere Nachrichten in einem Batch lehnt der Server ab.

## Wenn etwas nicht klappt {#troubleshooting}

| Du siehst | Das bedeutet es |
|---|---|
| `404` | Es ist kein Client eingerichtet, oder die Adresse endet nicht auf `/mcp`. |
| `401` | Das Token fehlt, ist vertippt oder entfernt, oder es stammt nicht von der Karte **MCP-Server**. Verwirft ein Proxy den Header `Authorization`, nimm `X-API-Key`. |
| `403` | Der Aufruf kam von einer Browserseite auf einer anderen Website. |
| `not_permitted` | Dem Token fehlt das Recht für dieses Werkzeug. Entfern den Client und füg ihn mit diesem Recht neu hinzu. |

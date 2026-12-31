# Passwort und Verschlüsselung

Ein einziges Passwort schützt KnightLoader. Du brauchst es bei der Anmeldung, es verschlüsselt, was KnightLoader speichert, und es sperrt die Sicherungen.

## Das Passwort setzen oder ändern {#password}

1. Öffne **Einstellungen > Sicherheit**.
2. Klick auf der Karte **Passwort** auf **Passwort setzen** oder **Ändern**.
3. Gib es ein und klick auf **Passwort speichern**.

Jede Länge geht, ab 12 Zeichen ist es schwer zu erraten. Mit **Passwort entfernen** nimmst du es wieder weg. Dann ist alles lesbar, was KnightLoader speichert, und deine Wiederherstellungscodes sind ungültig.

Gab es die [zwölf Wörter](connecting.md#twelve-words) zum Koppeln schon vor dem ersten Passwort, dann konnte jeder, der KnightLoader bis dahin geöffnet hat, die Wörter lesen. Sie gelten auch mit Passwort weiter, und wer sie kennt, kann sein eigenes KnightLoader mit deinem verbinden, deine Downloads steuern und Einstellungen ändern. Daran erinnert dich ein Hinweis oben unter **Einstellungen > Sicherheit**, und **Neue Wörter holen** bringt dich zur Seite **Kopplung**. Hatte sonst niemand Zugang, schließ den Hinweis mit dem X.

So änderst du die Wörter:

1. Klick auf der Seite **Kopplung** auf **Gruppe verlassen**, dann auf **Phrase generieren**.
2. Klick auf jeder anderen Instanz auch auf **Gruppe verlassen**, dann auf **Phrase eingeben**, und gib die neuen Wörter ein.
3. [Verbinde](connecting.md) deine Handys und Browser mit den neuen Wörtern noch einmal.

Ist KnightLoader einer [Festung](mcp.md#fortress) beigetreten, klickst du stattdessen auf **Phrase ändern**. Die anderen Apps ziehen dann von selbst mit, nur Handys und Browser verbindest du neu.

**Anmeldung verlangen** legt fest, ob Besucher das Passwort eingeben müssen. Ist das aus, kann jeder KnightLoader benutzen, der es erreicht. Die Daten bleiben trotzdem verschlüsselt.

## Was verschlüsselt ist {#encryption}

| Verschlüsselt | Lesbar |
|---|---|
| Einstellungen, gespeicherte Zugangsdaten und Schlüssel | die Dateien, die du herunterlädst |
| Verlauf, Datenbanken und Logs | die Liste der Torrents in qBittorrent |
| | das Profil des Browsers für Anmeldungen |
| | die Symbole der Hoster |

Kopiert jemand den [Datenordner](configuration.md#data-folder), etwa über eine Sicherung, kann er die linke Spalte nicht lesen.

Startet KnightLoader auf demselben Gerät neu, öffnet es seine Daten selbst. Meldet die Karte **Verschlüsselung** „Der Schlüssel liegt offen“, hat das Gerät nichts, womit sich der Schlüssel sperren lässt. KnightLoader läuft trotzdem normal, und einstellen kannst du dagegen nichts. Eine Kopie des Datenordners ist dann aber lesbar, also bewahr sie nur dort auf, wo sonst niemand hinkommt.

## Wiederherstellungscodes {#recovery-codes}

Ein Wiederherstellungscode hilft, wenn das Passwort weg ist oder das Handy mit der Authenticator-App. Dieselben fünf Codes gelten für alle diese Fälle:

| Was passiert ist | Wo du einen Wiederherstellungscode eingibst |
|---|---|
| Du hast das Passwort vergessen | auf der Anmeldeseite unter **Passwort vergessen?**, anstelle des Codes aus dem Log |
| Das Handy mit der Authenticator-App ist weg | bei der Anmeldung, anstelle des sechsstelligen Codes |
| Du bist [auf ein anderes Gerät umgezogen](#move) und kennst das Passwort nicht | auf der Seite, mit der KnightLoader dort startet, im Passwortfeld |

1. Öffne **Einstellungen > Sicherheit** und such die Karte **Verschlüsselung**.
2. Klick auf **Codes erstellen**. Die Desktop-App fragt vorher immer nach deinem Passwort, der Browser nur, wenn deine Anmeldung mehr als 10 Minuten her ist.
3. Speicher die fünf Codes in deinem Passwortmanager oder schreib sie auf Papier. Du siehst sie nur dieses eine Mal.

Jeder Code gilt nur einmal, egal wofür du ihn verwendest. Neue Codes ersetzen die alten.

!!! warning "Achtung"
    Ohne Passwort und ohne Code kann niemand die Daten auf einem anderen Gerät öffnen.

## Zwei-Faktor-Codes und Passkeys {#two-factor}

Beides findest du unter **Einstellungen > Sicherheit**, sobald ein Passwort gesetzt ist.

- Die **Zwei-Faktor-Authentifizierung** fragt nach dem Passwort noch nach einem sechsstelligen Code aus einer Authenticator-App. Ist das Handy weg, gibst du statt der sechs Ziffern einen [Wiederherstellungscode](#recovery-codes) ein. Hast du beim Einschalten keine unbenutzten Wiederherstellungscodes, bekommst du fünf. Codes, die du noch hast, gelten weiter.
- Über **Passkey hinzufügen** meldest du dich mit Fingerabdruck, Gesicht oder einem Sicherheitsschlüssel an. Passkeys brauchen einen Hostnamen mit HTTPS und funktionieren nicht mit einer IP-Adresse.

## Passwort vergessen {#forgotten}

1. Klick auf der Anmeldeseite auf **Passwort vergessen?**. KnightLoader schreibt einen Code an eine Stelle, die nur der Besitzer des Geräts lesen kann:

    | Installation | Wo der Code steht |
    |---|---|
    | Container | im Log des Containers, zum Beispiel mit `docker logs knightloader` |
    | Unraid | Tab **Docker**, KnightLoader-Symbol, **Logs** |
    | Dienst unter Linux | `journalctl -u knightloader` |
    | Desktop-App | `password-reset-code.txt` im [Datenordner](configuration.md#data-folder) |

2. Gib den Code und ein neues Passwort ein. Der Code aus dem Log gilt 10 Minuten. In dasselbe Feld passt auch einer deiner [Wiederherstellungscodes](#recovery-codes), egal wie alt er ist.

Du bist dann hier angemeldet und überall sonst abgemeldet. Die Zwei-Faktor-Authentifizierung, alle Passkeys und alle [API-Tokens](connecting.md#api-tokens-and-their-rights) sind entfernt. Was entfernt wurde, listet die Seite danach auf.

Setzt du das Passwort mit dem Code aus dem Log zurück, gilt keiner deiner Wiederherstellungscodes mehr. Erstell danach neue. Nach dem Zurücksetzen mit einem Wiederherstellungscode gelten die übrigen weiter.

Auch die zwölf Wörter zum Koppeln ändern sich. Die neuen findest du unter **Einstellungen > Kopplung**. Was du dann tust, hängt davon ab, woher die alten Wörter kamen:

| Die alten Wörter kamen von | Nach dem Zurücksetzen |
|---|---|
| **Phrase generieren** oder **Phrase eingeben** | Nur diese Instanz hat die neuen Wörter. [Verbinde](connecting.md) deine Handys, Browser und anderen Instanzen damit neu. |
| einer [Festung](mcp.md#fortress), der du beigetreten bist und die KnightLoader mit deinen anderen Apps wie BombVault verbindet | Die ganze Festung bekommt die neuen Wörter. Laufende Apps übernehmen sie von selbst. Deine Handys und Browser verbindest du neu. |

Ist eine App der Festung beim Zurücksetzen aus, übernimmt sie die neuen Wörter von selbst, wenn du sie innerhalb von 30 Tagen nach dem Zurücksetzen startest und noch eine andere App der Festung läuft. Sonst öffnest du in den Einstellungen dieser App die Festung, klickst auf **Phrase eingeben** und gibst die neuen Wörter einmal ein.

!!! warning "Achtung"
    Wer das Log des Containers lesen kann, kann auf diesem Weg die Instanz übernehmen. Das gilt auch für Log-Anzeigen wie Dozzle und für alles, was auf den Docker-Socket zugreift.

Deine [Skripte](automation.md#scripts) und die [Programme, die KnightLoader bei einem Ereignis startet](automation.md#programs), bleiben, wie sie sind. Hatte vielleicht jemand anderes Zugriff, sieh sie unter **Einstellungen > Automatisierung** durch und lösch, was nicht von dir ist.

## Auf ein anderes Gerät umziehen {#move}

1. Stopp KnightLoader und kopier den [Datenordner](configuration.md#data-folder) auf das neue Gerät.
2. Starte KnightLoader dort.
3. Öffne KnightLoader. Als Erstes fragt es nach dem Passwort. Gib das Passwort oder einen Wiederherstellungscode ein. Einen Code im Log gibt es hier noch nicht.
4. Danach kommt die Anmeldeseite. Kennst du das Passwort nicht, klick dort auf **Passwort vergessen?** und setz ein neues. Dafür brauchst du einen zweiten Wiederherstellungscode oder den Code aus dem Log.

Bis Schritt 3 erledigt ist, warten die Downloads. Auch ein neues Mainboard zählt als neues Gerät, ebenso ein Container, bei dem du die Docker-Option `--user` hinzufügst oder weglässt. Hast du sie nie gesetzt, betrifft dich das nicht.

## Die Desktop-App sperren {#desktop-lock}

Klick unter **Fenstersperre** auf **Jetzt sperren** oder überlass es **Sperren bei Untätigkeit**. Downloads laufen weiter, solange das Fenster gesperrt ist. Die Handy-App und die Browser-Erweiterung warten, bis du am Computer entsperrst.

## Hinter einem Reverse-Proxy {#trusted-proxies}

Nach ein paar falschen Passwörtern lässt KnightLoader die Adresse warten, von der sie kamen. Hinter einem Reverse-Proxy haben alle Besucher dieselbe Adresse. Rät einer, müssen also alle warten.

1. Öffne **Einstellungen > Sicherheit** über den Proxy. Dann erscheint das Feld **Vorgeschaltete Proxys**.
2. Gib die Adresse deines Proxys ein, eine pro Zeile, zum Beispiel `172.18.0.5` oder `10.10.0.0/28`.

Trag nur Proxys ein, die du selbst betreibst. Ein Bereich darf höchstens sechzehn Adressen haben, das ist `/28` bei IPv4 und `/124` bei IPv6. Kommt man auch ohne den Proxy an KnightLoader heran, trag keine Adresse ein, die auf `.1` endet, zum Beispiel `172.18.0.1`. Das ist meist Docker selbst (das Gateway) und nicht dein Proxy. Auch direkte Besucher können mit ihr ankommen und sich dann als eine andere Adresse ausgeben.

## Unter einem eigenen Namen öffnen {#host-names}

Solange sich niemand anmelden muss, weil kein Passwort gesetzt oder **Anmeldung verlangen** aus ist, fragt KnightLoader einmal nach, bevor es sich unter einem neuen Namen öffnet. Sonst könnte eine Website, die du besuchst, KnightLoader über deinen Browser bedienen. Diese Adressen gehen immer:

- die IP-Adresse und `localhost`
- Namen ohne Punkt, zum Beispiel `tower`
- Namen, die auf `.local`, `.lan`, `.home`, `.home.arpa`, `.internal`, `.localdomain`, `.fritz.box` oder `.ts.net` enden
- die Adressen, die du unter **Einstellungen > Kopplung** eingetragen hast

So erlaubst du einen anderen Namen, etwa `files.example.com`:

1. Öffne KnightLoader unter diesem Namen. Auf der Seite steht, dass KnightLoader den Namen noch nicht kennt.
2. Öffne KnightLoader über die IP-Adresse des Geräts, auf dem es läuft, zum Beispiel `http://192.168.1.20:8749`. Sie steht in der Geräteliste deines Routers. Klick dann in der **Übersicht** auf **Erlauben**. Der Hinweis dafür ist gerade erschienen.

Die Seite unter dem neuen Namen öffnet sich dann von selbst. Alle erlaubten Domains stehen auf der Karte **Erlaubte Domains** unter **Einstellungen > Sicherheit**. Dort kannst du auch welche eintragen oder entfernen.

Erreichst du KnightLoader nur über einen Proxy, erlaub den Namen auf der Kommandozeile:

```sh
docker exec knightloader knightloader allow-host files.example.com
```

Mit einem Passwort öffnet sich KnightLoader unter jedem Namen und fragt nach dem Passwort. Skripte mit einem [API-Token](connecting.md#api-tokens-and-their-rights), gekoppelte Geräte und [Click'n'Load](clicknload.md)-Knöpfe auf Webseiten funktionieren ebenfalls unter jedem Namen.

Ein vorgeschalteter Proxy muss den Namen aus dem Browser weitergeben, wie es Caddy und Traefik tun. nginx braucht dafür die Zeile `proxy_set_header Host $host;`. Fehlt die Zeile, erfährt KnightLoader den Namen nicht. Es öffnet sich dann ohne Nachfrage und ist vor fremden Websites nicht geschützt.

## Eine verschlüsselte Datei lesen {#unseal}

`knightloader unseal` gibt eine Datei aus dem Datenordner als lesbaren Text aus und ändert nichts:

```sh
docker exec knightloader knightloader unseal /data/settings.json
```

Auf einem Gerät, das die Daten nicht von selbst öffnet, setzt du `-it` hinter `docker exec` und gibst das Passwort oder einen Wiederherstellungscode ein.

## Zurück zu einer alten Version {#downgrade}

Versionen bis 3.2.0 können verschlüsselte Daten nicht lesen. Entfern das Passwort, bevor du eine davon installierst.

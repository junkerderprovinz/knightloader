# Sicherungen

Eine Sicherung ist eine Datei mit allem, was KnightLoader speichert: Einstellungen, Konten, Download-Liste, Verlauf, Regeln, Skripte und Kopplung. Deine heruntergeladenen Dateien sind nicht dabei.

## Von Hand sichern {#download}

1. Öffne **Einstellungen > Allgemein** und such die Karte **Automatische Sicherungen**.
2. Klick auf **Sicherung herunterladen**.

Hast du ein Passwort gesetzt, ist die Datei damit gesperrt. Ohne Passwort bleiben gespeicherte Passwörter, Schlüssel und die Kopplung draußen. Die Download-Liste ist immer dabei, und ihre Links können persönliche Schlüssel enthalten. Vergib deshalb ein Passwort, bevor du eine Sicherung herunterlädst.

## Nach Zeitplan sichern {#automatic}

1. Schalte auf derselben Karte **Automatisch sichern** ein.
2. Stell unter **Abstand** die Tage ein, dann die Uhrzeit und unter **Behalten** die Zahl der Sicherungen.
3. Wähl einen **Ordner**, am besten auf einer anderen Platte. Lässt du das Feld leer, ist es `backups` im [Datenordner](configuration.md#data-folder). Im Container muss der Ordner [eingebunden](installing.md#as-a-container) sein, sonst sind die Sicherungen beim nächsten Update weg.

![Die Karte Automatische Sicherungen mit Abstand, Uhrzeit, Zahl der Sicherungen und Ordner.](assets/screenshots/backups-card.png)

KnightLoader löscht nur die ältesten Sicherungen, die es selbst angelegt hat, nie andere Dateien im Ordner. Ist ein Passwort gesetzt, enthält jede Sicherung auch die gespeicherten Passwörter und Schlüssel, egal ob sie nach Zeitplan oder von Hand entsteht. Willst du das nicht, schalte **Zugangsdaten** aus. Eine fehlgeschlagene Sicherung steht unter **Einstellungen > Zustand & Diagnose**, und KnightLoader versucht es eine Stunde später noch einmal.

## Eine Sicherung einspielen {#restore}

1. Öffne **Einstellungen > Allgemein** und klick auf **Sicherung hochladen**.
2. Wähl die Datei. Ist sie gesperrt, gib das Passwort ein, das beim Sichern galt.
3. Lies, was ersetzt wird, und bestätige.
4. Starte KnightLoader neu.

!!! warning "Achtung"
    Eine eingespielte Sicherung ersetzt alles, was diese Instanz hat. Das lässt sich nicht rückgängig machen.

## Gut zu wissen {#good-to-know}

- Eine Sicherung behält ihr Passwort, auch wenn du deins später änderst.
- Fehlen in der Sicherung die gespeicherten Passwörter, behält KnightLoader die, die es hier schon hat. Das Fenster listet auf, was du neu eingeben musst.
- Passkeys sind nie in einer Sicherung.
- Stammt die Sicherung von einer gekoppelten Instanz, nimmt die wiederhergestellte deren Platz in der Gruppe ein. Stopp die alte dann und starte sie nicht mehr. Entfern die alte aber nicht aus der Gruppe: Für die Gruppe sind beide dasselbe Gerät, du würdest also auch die neue entfernen.
- Eine Datei mit der Endung `.zip.sealed` stammt von einer alten Version. Kommt sie von einer anderen Instanz, gib unter **Verschlüsselungsschlüssel der Sicherung** deren `KL_APP_KEY` ein. Das sind 64 Zeichen in den Einstellungen des alten Containers, zum Beispiel in seiner Compose-Datei.
- Für den Umzug auf ein neues Gerät kannst du auch [den Datenordner kopieren](security.md#move).

# Konten

Mit einem bezahlten Konto lädt KnightLoader schneller und meist ohne Captchas. Debrid-Dienste und Hoster-Anmeldungen fügst du auf der Seite **Konten** hinzu.

![Die Seite Konten mit den Kacheln zum Hinzufügen und der Liste deiner Konten.](assets/screenshots/accounts-overview.png)

## Einen Debrid-Dienst hinzufügen {#debrid}

Ein Debrid-Dienst ist ein bezahltes Konto, das viele Hoster abdeckt. Welche Dienste KnightLoader kennt, steht in der [Liste der Dienste](hosters.md).

1. Öffne **Konten** und klick auf **Debrid-Konto**.
2. Wähl deinen Dienst.
3. Füg den API-Schlüssel ein. Hat der Dienst keinen, gib deine Zugangsdaten ein. **Wo bekomme ich das her?** öffnet die richtige Seite.
4. Klick auf **Speichern**. KnightLoader prüft das Konto vorher.

Für ein zweites Konto beim selben Dienst wiederholst du die Schritte und füllst **Kontoname** aus.

Manche Dienste nehmen auch [Torrents](torrents.md#debrid) und [Usenet-Dateien](usenet.md#debrid).

## Eine Hoster-Anmeldung hinzufügen {#hosters}

Das ist der Weg für ein Premium-Konto bei einem einzelnen Hoster.

1. Öffne **Konten** und klick auf **Hoster-Konto**.
2. Wähl den Hoster. In der Liste stehen die, bei denen KnightLoader sich anmelden kann.
3. Gib **Benutzername** und **Passwort** ein und klick auf **Speichern**.
4. Verlangt der Hoster einen Zwei-Faktor-Code, erscheint im selben Fenster das Feld **Anmeldecode**. Gib den Code dort ein und klick noch einmal auf **Speichern**.

![Das Fenster für eine Hoster-Anmeldung mit Benutzername und Passwort.](assets/screenshots/accounts-hoster-login.png)

Der Code wird einmal benutzt und nicht gespeichert. In der Zeile siehst du den Tarif, wie lange er läuft und wie viel Volumen übrig ist. Bei ExtMatrix, Gofile, Nexus Mods und Pixeldrain fragt das Fenster nur nach einem **API-Schlüssel**. Wo du ihn findest, steht in den [Hinweisen zu Hostern](hoster-notes.md#steps).

Passwörter und Schlüssel liegen verschlüsselt auf deinem Rechner.

## Festlegen, welches Konto zuerst drankommt {#order}

Können mehrere Konten denselben Link laden, ist das oberste in der **Prioritätsreihenfolge Download** zuerst dran. Ist sein Volumen aufgebraucht, übernimmt das nächste.

1. Öffne **Konten**.
2. Zieh die Namen in der **Prioritätsreihenfolge Download** an ihren Platz. **Automatisch** stellt die Reihenfolge wieder her, die KnightLoader selbst wählt.

![Die Karte Prioritätsreihenfolge Download mit Debrid-Diensten, Hoster-Anmeldungen und dem Schalter für Free-Downloads.](assets/screenshots/accounts-order.png)

### Eine Regel für einen einzelnen Hoster {#per-hoster}

1. Öffne **Einstellungen > Netzwerk** und klick unter **Ausnahmen pro Hoster** auf **Hoster hinzufügen**.
2. Gib den Hoster ein, zum Beispiel `rapidgator.net`.
3. Wähl unter **Backend**, über welchen Weg seine Links zuerst laden, zum Beispiel über einen bestimmten Debrid-Dienst.
4. Schalte unter **Backends für diesen Hoster** die Wege aus, die er nie nehmen soll.

Für einen einzelnen Download wählst du das **Backend** in seinen **Eigenschaften**. Er geht dann nur dorthin.

## Free-Downloads abschalten {#free-downloads}

Ohne passendes Konto lädt KnightLoader kostenlos, wo der Hoster das erlaubt. Das ist langsam und bringt oft Captchas mit sich.

Schalte unter **Prioritätsreihenfolge Download** den Schalter **Free-Downloads erlauben** aus. Solche Links warten dann und starten, sobald ein Konto sie laden kann. Links von MEGA, Pixeldrain und Gofile laden dann nur noch über einen Debrid-Dienst, bei Pixeldrain und Gofile auch dann, wenn du dort einen Schlüssel hinterlegt hast.

Für eine Kategorie kannst du es anders regeln, mit **Free-Downloads** unter **Einstellungen > Regeln & Kategorien**.

## Mit deinem Browser anmelden {#browser-sign-in}

Patreon, Twitch, Vimeo und YouTube nehmen von einem Programm kein Passwort an. KnightLoader nutzt deshalb die Sitzung eines Browsers.

1. Öffne **Konten**, klick auf **Hoster-Konto** und wähl die Seite.
2. Melde dich auf einem dieser Wege an:

| Weg | Wo er geht | Was du machst |
|---|---|---|
| Dein eigener Browser | Desktop-App oder KnightLoader außerhalb eines Containers | Melde dich wie gewohnt auf der Seite an. KnightLoader findet die Sitzung. |
| Die [Browser-Erweiterung](browser-tools.md) | Überall, sobald sie verbunden ist | Klick auf **Erlauben**, wenn sie nach der Seite fragt, und melde dich dann an. |
| **Hier anmelden** | Container und Desktop-App | Melde dich in dem Fenster an und klick auf **Fertig**. |

![Der Anmelde-Browser in KnightLoader mit der Anmeldeseite einer Webseite.](assets/screenshots/accounts-sign-in-here.png)

**Hier anmelden** startet einen eigenen Browser von KnightLoader. Der Container bringt einen mit, die Desktop-App braucht Edge, Chrome, Brave oder Chromium. Google weist ihn manchmal ab. Nimm für YouTube dann die Erweiterung.

| Gut zu wissen | |
|---|---|
| Chrome unter Windows | Seine Cookies lassen sich nicht lesen. Nimm die Erweiterung oder **Hier anmelden**. |
| Wann die Sitzung benutzt wird | Bei Patreon für jeden Link. Bei Twitch, Vimeo und YouTube nur für Videos, die ohne Anmeldung nicht gehen. Konten, die viel herunterladen, fallen dort nämlich auf. |
| Für welche Links | Für Links, die du in der Weboberfläche, in der Desktop-App oder mit der Browser-Erweiterung hinzufügst. Bei Links aus der Handy-App, aus Abos, aus dem überwachten Ordner und von Tokens, die nur Links hinzufügen dürfen, benutzt KnightLoader die Sitzung nicht. |
| Abmelden | Meldest du dich in diesem Browser ab, ist auch KnightLoader abgemeldet. **Entfernen** im Menü der Zeile beendet die Sitzung, ohne deinen Browser anzufassen. |
| Sitzung abgelaufen | Das steht dann in der Zeile. Melde dich neu an, und der fehlgeschlagene Download startet von selbst wieder. |
| Immer noch „Nur für Mitglieder“ | Das Konto hat diese Mitgliedschaft nicht. |

### Andere Seiten {#other-sites}

Außerhalb eines Containers hilft KnightLoader auch, wenn irgendeine andere Seite eine Anmeldung verlangt. Es sucht in den Browsern auf demselben Rechner nach den Cookies dieser Seite und versucht es noch einmal. Läuft es in einem Container, schick den Link mit der Erweiterung, denn sie gibt die Cookies der Seite mit.

## Wenn eine Anmeldung nicht klappt {#login-not-accepted}

Was nicht stimmt, steht in der Zeile des Kontos. Um eine Anmeldung neu zu prüfen, schaltest du sie aus und wieder ein.

| In der Zeile steht | Was du machst |
|---|---|
| **Abgelehnt** | Lies die Zeile darunter. Oft ist die E-Mail-Adresse oder das Passwort falsch. |
| **Code nötig** | Öffne die Anmeldung und gib einen neuen Zwei-Faktor-Code ein. |
| **Anmeldung nötig** | Wähl im Menü der Zeile **Hier anmelden** und melde dich auf der Seite des Hosters an. |
| Der Hoster will ein Captcha gelöst haben | Melde dich in einem Browser im selben Netzwerk beim Hoster an und lös es dort. Schalte die Anmeldung danach aus und wieder ein. |
| Neue IP-Adresse | Bestätige sie über den Link, den dir der Hoster gemailt hat. Schalte die Anmeldung danach aus und wieder ein. |
| Nicht aktiviert | Öffne den Link in der Aktivierungsmail des Hosters. |

Schlägt nur ein Download fehl, steht der Grund in seiner Zeile, und die Anmeldung bleibt, wie sie ist. Ist das Volumen bei einem Hoster aufgebraucht, gehen seine Links an das nächste Konto in der Reihenfolge. Später versucht KnightLoader es wieder mit der Anmeldung.

## Wenn ein Hoster eine Browser-Prüfung verlangt {#browser-check}

Manche Hoster zeigen vor ihren Seiten „Just a moment...“. Bei denen, die dafür bekannt sind, etwa Florenfile, Daofile und ModDB, besteht KnightLoader die Prüfung im Hintergrund mit seinem eigenen Browser. Du musst nichts tun.

Soll ein Mensch ein Kästchen anklicken, kommt KnightLoader nicht durch. Der Link geht dann an das nächste Konto, das ihn laden kann, etwa einen Debrid-Dienst, oder er schlägt mit diesem Grund fehl.

Die Desktop-App braucht dafür Edge, Chrome, Brave oder Chromium.

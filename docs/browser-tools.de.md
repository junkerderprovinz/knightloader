# Browser-Werkzeuge

Schick Links direkt von der Seite, die du gerade offen hast, an KnightLoader, ohne sie vorher zu kopieren. Am meisten kann die Browser-Erweiterung. Für alles andere gibt es ein Bookmarklet und das Teilen-Menü deines Handys.

## Erweiterung installieren und verbinden {#extension}

1. Installiere sie aus dem [Chrome Web Store](https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf) (Chrome, Brave, Opera, Vivaldi), über [Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl) oder über [Firefox Add-ons](https://addons.mozilla.org/addon/knightloader/). Die Knöpfe unter **Einstellungen > Apps** führen auch dorthin.
2. Die Erweiterung zeigt ihre Einstellungsseite. Gib unter **Fernzugriff** deine [zwölf Wörter](connecting.md#twelve-words) ein und klick auf **Verbinden**. KnightLoader zeigt sie dir unter **Einstellungen > Kopplung** mit **Phrase zeigen**. Das Feld **Relay** lässt du leer, außer du betreibst ein [eigenes Relay](connecting.md#own-relay).
3. Öffne in KnightLoader **Einstellungen > Kopplung**. Unter **Wartet auf Freigabe** steht dein Browser. Klick in seiner Zeile auf **Freigeben**.

![Die Seite Apps mit der Karte Browsererweiterung und ihren Knöpfen für die einzelnen Browser.](assets/screenshots/browser-tools-apps.png)

Jedes KnightLoader, das bei dir läuft, etwa auf einem NAS, ist eine Instanz. Die Erweiterung braucht weder ihre Adresse noch ihr Passwort. Alles, was sie sendet, ist so verschlüsselt, dass nur deine Instanzen es lesen können.

## Einen Link senden {#send}

- Klick mit der rechten Maustaste auf eine Seite, einen Link, ein Bild oder markierten Text und wähl **Link an KnightLoader senden** oder den passenden Eintrag.
- Oder klick in der Symbolleiste auf den KnightLoader-Knopf und dann auf **Diese Seite senden**. Im Reiter **Linksammler** kannst du dort Links einfügen und Link-Dateien ablegen.

Sind mehrere Instanzen online, fragt die Erweiterung in ihrem Fenster, welche den Link bekommt. Klick dort eine mit der rechten Maustaste an und wähl **Als Standard festlegen**, dann ist sie vorausgewählt. An diese Standardinstanz geht auch alles, was die Erweiterung ohne Nachfrage schickt. Die Links warten dann im [Linksammler](link-collector.md).

## Was die Schalter machen {#switches}

Die Schalter findest du auf der Einstellungsseite der Erweiterung. Du öffnest sie mit dem KnightLoader-Knopf in der Symbolleiste und dann mit dem Zahnrad. Der Browser fragt erst nach dem Zugriff, wenn du einen einschaltest, nie bei der Installation.

| Schalter | Was er macht | Welchen Zugriff er braucht |
|---|---|---|
| **Click'n'Load-Knöpfe abfangen** | schickt die Links eines [Click'n'Load](clicknload.md)-Knopfs an deine Instanz | alle Webseiten |
| **Downloads an KnightLoader übergeben** | [übernimmt Downloads](#take-over) | Downloads, Cookies, Benachrichtigungen, alle Webseiten |
| **Video- und Audiostreams auflisten** | [findet Medien](#media) auf einer Seite | Webanfragen, Cookies, alle Webseiten |
| **Meine Anmeldungen an KnightLoader weitergeben** | [gibt Anmeldungen weiter](#sign-ins) | Cookies dieser Seiten |
| **Zwischenablage überwachen** | [schickt Links, die du kopierst](#clipboard) | Zwischenablage lesen |
| **Download-Knopf auf Videos** | zeigt einen [Knopf auf dem Player](#video-button) | YouTube, Vimeo, Dailymotion, Twitch, Bilibili und für **Alle anderen Seiten** alle Webseiten |

Schaltest du einen aus, gibt die Erweiterung den Zugriff zurück, den kein anderer Schalter braucht. Nur der Zugriff auf die fünf Videoseiten bleibt.

## Click'n'Load im Browser {#clicknload}

Auf der Einstellungsseite der Erweiterung steht nach der Installation die Karte **Click'n'Load braucht dein OK**. Klick dort auf **Zugriff erlauben**, dann funktionieren die Knöpfe mit einer Instanz auf jedem beliebigen Rechner. Klickst du auf einer Webseite auf so einen Knopf, meldet sich die Erweiterung und schickt die Links nach einem Countdown los. Wie lang er dauert, stellst du mit **Countdown vor dem Senden** ein.

Tabs, die schon offen waren, musst du neu laden. Tut ein Knopf nichts, hilft dir [Click'n'Load](clicknload.md#problems) weiter.

## Downloads übernehmen {#take-over}

Ist **Downloads an KnightLoader übergeben** an, geht ein Download, der im Browser startet, an deine Standardinstanz. Das klappt auch hinter einer Anmeldung, weil deine Cookies für diese Adresse mitgehen. Die Instanz behält sie nur für diesen einen Download im Arbeitsspeicher.

| Regel | Beispiel |
|---|---|
| **Dateitypen** | `zip, rar, 7z, iso, mkv`, leer für alle |
| **Mindestgröße** | kleinere Dateien bleiben im Browser, ebenso Dateien unbekannter Größe |
| **Diese Seiten in Ruhe lassen** | `example.com, video.example.org` |
| **Beim Klicken gedrückt halten, damit der Download im Browser bleibt** | **Alt** |

Nimmt deine Instanz den Download nicht an, läuft er im Browser weiter. Downloads von deinem eigenen Rechner, aus deinem Netzwerk und aus privaten Fenstern bleiben immer dort. Ein Link, der nur einmal funktioniert, lässt sich nicht übergeben, und ein Download, den ein Formular startet, auch nicht.

## Videos und Audio auf einer Seite finden {#media}

1. Schalte **Video- und Audiostreams auflisten** ein.
2. Geh auf die Seite und starte den Player.
3. Klick in der Symbolleiste auf den KnightLoader-Knopf. Unter **Medien auf dieser Seite** klickst du neben dem Stream auf **An KnightLoader senden**.

Warte damit nicht zu lange, denn bei manchen Streams läuft die Adresse ab.

## Der Download-Knopf auf Videos {#video-button}

Auf YouTube, Vimeo, Dailymotion, Twitch und Bilibili lädt ein kleiner Knopf auf dem Player das Video herunter, das du gerade ansiehst. Ein Klick schickt es an deine Standardinstanz, und die legt sofort los. Über den Pfeil daneben bekommst du andere Qualitäten, nur den Ton oder die ganze Playlist. Das Tastenkürzel ist **Alt+Shift+K**.

Auf der Einstellungsseite legst du für jede Seite fest, was ein Klick herunterlädt. **Alle anderen Seiten** setzt den Knopf auf jede Seite mit einem Video, das KnightLoader laden kann. Mit **Seite hinzufügen** nimmst du eine einzelne dazu. Dafür geht die Adresse der Seite einmal an deine eigene Instanz, während ein Video läuft. Cookies schickt der Knopf nie mit.

## Zwischenablage überwachen {#clipboard}

Ist **Zwischenablage überwachen** an, geht jeder Link, den du irgendwo kopierst, an deine Standardinstanz, solange der Browser läuft. Nur die Links verlassen den Browser, kein anderer Text.

Bei manchen Links fragt die Erweiterung erst in ihrem Popup nach: bei Magnet-Links, bei Links in dein Heimnetz, etwa `http://192.168.1.20/film.mkv`, und bei Links zu deinen eigenen Servern unter **Konten**. Eine Website kann dir nämlich unbemerkt einen Link in die Zwischenablage legen. Geht das Popup nicht von selbst auf, trägt das KnightLoader-Symbol in der Symbolleiste ein Schildchen mit drei Punkten. Klick auf das Symbol und antworte.

Auch die Desktop-App und die Weboberfläche können die Zwischenablage überwachen, unter **Einstellungen > Linksammler**, und stellen dieselbe Frage. Überwacht schon ein anderes Gerät die Zwischenablage, fragt die Erweiterung, ob sie die Überwachung dort ausschalten soll. Lässt du beide an, wird jeder Link zweimal geschickt. Doppelt hast du ihn nur, wenn die beiden an verschiedene Instanzen schicken, denn dieselbe Instanz nimmt ihn nur einmal in die Liste auf.

## Anmeldungen weitergeben {#sign-ins}

Bei Patreon, YouTube, Twitch und Vimeo gibt es manche Downloads nur, solange du angemeldet bist. Die Erweiterung kann die Anmeldung aus deinem Browser an deine Instanzen weitergeben:

1. Füg die Seite auf deiner Instanz unter [Konten](accounts.md) hinzu.
2. Klick im Hinweis der Erweiterung auf **Erlauben** oder schalte **Meine Anmeldungen an KnightLoader weitergeben** ein.
3. Melde dich in deinem Browser wie gewohnt auf der Seite an.

Die Erweiterung liest nur die Seiten, die du hinzugefügt hast, und nie ein privates Fenster. Deine Instanzen bekommen die Anmeldung verschlüsselt. Meldest du dich auf der Seite ab, vergessen sie sie ebenfalls. Verlässt der Browser seine Gruppe oder tritt er einer anderen bei, schickt die Erweiterung erst wieder Anmeldungen, wenn du noch einmal auf **Erlauben** klickst.

Du brauchst das, wenn KnightLoader in einem Container oder auf einem anderen Rechner läuft. Auf deinem eigenen Rechner liest es die Anmeldung selbst aus dem Browser, außer aus Chrome unter Windows.

## Das Bookmarklet {#bookmarklet}

Ein Bookmarklet ist ein Lesezeichen, das die aktuelle Seite sendet. Es ist für Browser ohne die Erweiterung gedacht.

1. Öffne **Einstellungen > Apps** und zieh den Knopf der Karte **Bookmarklet** in deine Lesezeichenleiste.
2. Klick auf einer beliebigen Seite darauf. Markierst du vorher Text, kommt er mit seinen Links mit.
3. Sieh dir die Links in dem kleinen Fenster an und klick auf **Hinzufügen**.

Das Bookmarklet merkt sich die Adresse, unter der du KnightLoader in Schritt 1 offen hattest. Nimm dafür also eine, die überall funktioniert, wo du es brauchst.

## Vom Handy aus teilen {#share}

Unter Android nimmst du die [KnightLoader-App](connecting.md#android): Tipp in einer beliebigen App auf **Teilen**, wähl KnightLoader und dann die Instanz.

Ohne die App installierst du die Weboberfläche:

1. Öffne im Browser des Handys deine Instanz und dort **Einstellungen > Apps**.
2. Tipp unter **Oder diese Seite als App installieren** auf **Installieren**. Den Knopf gibt es nur in Browsern wie Chrome und nur, wenn die Adresse mit `https://` beginnt, etwa [hinter einem Reverse-Proxy](installing.md#behind-a-reverse-proxy). Fehlt er, kopier den Link und füg ihn im Linksammler ein.
3. Tipp auf einer Seite auf **Teilen**, wähl KnightLoader, sieh dir den Link an und tipp auf **Hinzufügen**.

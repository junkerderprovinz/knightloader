# Downloads

Hier steht alles, was du gestartet hast. Du bestimmst, was zuerst drankommt, wie schnell es geht und wann Schluss ist.

![Die Downloadliste mit laufenden, wartenden und fertigen Paketen, oben in der Leiste Wiedergabe, Pause und Stopp.](assets/screenshots/downloads-list.png)

## Die Liste einrichten {#list}

| Du möchtest | So geht es |
|---|---|
| sortieren | Klick auf einen Spaltenkopf. |
| Spalten ein- oder ausblenden | Klick mit der rechten Maustaste auf einen Spaltenkopf. |
| etwas finden | Klick in die Liste und tipp los. |
| nur bestimmte Zustände sehen | Öffne den Filterpfeil im Spaltenkopf **Status** und wähl zum Beispiel **Fehlgeschlagen**. |
| eine Suche mit ihren Filtern behalten | Klick auf **Diese Ansicht speichern**. |
| alles über einen Download sehen | Klick ihn doppelt an. |

Die Suche nimmt mehrere Wörter und lässt weg, was ein Minus davor hat:

```text
holiday -sample >500mb older:7d
```

Das findet alles mit „holiday“ und ohne „sample“, das größer als 500 MB ist und seit mehr als sieben Tagen in der Liste steht.

Fertige Pakete und Torrents wandern in eigene Karten unter der Liste. Nach 30 Tagen verschwinden sie von dort, die Dateien bleiben. Beides änderst du unter **Einstellungen > Downloads**.

## Die Reihenfolge ändern {#order}

Zuerst zählt die Priorität, bei gleicher Priorität der Platz in der Warteschlange. Pakete warten in der Reihenfolge, in der du sie gestartet hast, und die Links eines Pakets laufen nach Namen. Die Liste ist anfangs nach Namen sortiert, und jede Sortierung ändert nur deine Ansicht. Willst du sehen, was als Nächstes drankommt, klick mit der rechten Maustaste auf die leere Fläche unter der Liste und wähl **Sortieren > Reihenfolge der Warteschlange**. Zeigt die Seite auch die Karten **Fertig** oder **Torrents**, heißt der Weg **Sortieren > Downloadliste > Reihenfolge der Warteschlange**.

- **Zieh** in dieser Ansicht einen Link oder ein Paket nach oben oder unten. Legst du ihn zwischen Links mit anderer Priorität ab, übernimmt er sie.
- Klick mit der rechten Maustaste und wähl eine **Priorität** von **Höchste** bis **Niedrigste**.
- Klick mit der rechten Maustaste und wähl **Verschieben > Nach ganz oben**.
- Klick mit der rechten Maustaste und wähl **Jetzt starten**, um die Warteschlange und ihre Limits zu überspringen. So laufen bis zu drei Downloads zusätzlich zu denen, die dein Limit erlaubt.

## Pausieren und stoppen {#pause}

| Wo | Wähl | Was passiert |
|---|---|---|
| Obere Leiste | **Pause** | Laufende Downloads werden fertig, neue starten nicht. |
| Obere Leiste | **Stopp** | Alle Downloads halten sofort an. Ein Fenster sagt vorher, wie viel neu geladen werden müsste. |
| Obere Leiste | **Wiedergabe** | Die Warteschlange läuft weiter. |
| Rechtsklick auf einen Download oder ein Paket | **Pausieren**, **Fortsetzen** | Nur dieser Eintrag wartet oder läuft weiter. |
| Rechtsklick auf einen Download | **Danach stoppen** | Die Warteschlange hält an, sobald dieser Download fertig ist. |
| Rechtsklick auf die leere Fläche | **Alle pausieren**, **Alle fortsetzen** | Alle Downloads warten oder laufen weiter. |

Startet KnightLoader neu, wartet die Warteschlange, bis du auf **Wiedergabe** drückst. Mit **Nach einem Neustart** unter **Einstellungen > Downloads** läuft sie auf Wunsch von selbst los. In beiden Fällen macht ein Download dort weiter, wo er war. Lässt der Server das nicht zu, fängt er bei null an.

Nach der Uhr pausierst du mit dem [Zeitplan](automation.md#timetable).

## Limits setzen {#limits}

Die Limits stehen unter **Einstellungen > Downloads**. Die gängigen findest du auch über den Knopf **Schnelleinstellungen** in der oberen Leiste.

| Einstellung | Ab Werk | Was sie begrenzt |
|---|---|---|
| **Gleichzeitige Downloads** | 4 | Alle Downloads zusammen |
| **Gleichzeitige Downloads pro Hoster** | 2 | Downloads von einem Hoster |
| **Verbindungen pro Download** | 0, automatisch | Verbindungen für eine Datei |
| **Tempolimit** | 0, kein Limit | Die Geschwindigkeit von allem zusammen |
| **Volumendeckel** | 0, kein Deckel | Wie viel du in einem Monat herunterlädst. **Wenn der Deckel erreicht ist** bestimmt, ob Downloads anhalten, langsamer werden oder weiterlaufen. |
| **Reserve pro Download** | 0,5 GB | Den Platz auf der Platte. So viel muss nach einem Download noch frei sein, sonst startet er nicht. Was laufende Downloads noch laden müssen, zählt als belegt. |

Braucht ein Hoster andere Werte, leg unter **Einstellungen > Netzwerk** auf der Karte **Ausnahmen pro Hoster** eine Zeile für ihn an.

## Eine Datei beim Herunterladen abspielen {#play}

1. Klick mit der rechten Maustaste auf ein Video oder Lied, das gerade lädt, und wähl **Abspielen**. Die Handy-App hat denselben Knopf.
2. Es öffnet sich in einem Browser-Tab, am Handy in einer Player-App.

KnightLoader holt zuerst den Teil, den du gerade ansiehst. Springst du nach vorn, wartet die Wiedergabe, bis dieser Teil da ist.

| Gut zu wissen | |
|---|---|
| Im Menü fehlt **Abspielen** | Die Datei ist weder Video noch Lied, der Download läuft nicht, oder die Liste zeigt eine andere Instanz, also ein anderes KnightLoader, mit dem du [verbunden](connecting.md) bist. |
| Torrent mit mehreren Dateien | Es läuft das größte Video oder Lied. |
| Handy unterwegs | Die Datei kommt über einen Vermittlungsserver, das [Relay](connecting.md#relay), statt direkt von deiner Instanz. |

## Eine Datei aus mehreren Quellen laden {#sources}

Das hilft, wenn ein Dienst die Geschwindigkeit eines einzelnen Links begrenzt. Lastet schon eine Quelle deine Leitung aus, bringt es nichts.

1. Öffne **Einstellungen > Downloads** und schalte **Mehrere Quellen für eine Datei nutzen** ein.
2. Füg unter **Konten** ein zweites Debrid-Konto hinzu oder behalte [Reservekopien](link-collector.md#duplicates) von anderen Hostern.

Eine Datei kommt dann von bis zu vier Stellen gleichzeitig. Dateien unter 64 MB, Torrents und Videos von Streaming-Seiten laden immer aus einer Quelle.

!!! warning "Achtung"
    Jede weitere Quelle verbraucht Traffic auf ihrem Konto, und manche Dienste rechnen gleich die ganze Datei an. Einige verbieten es, mit zwei Konten gleichzeitig zu laden. Lies vorher ihre Bedingungen.

## Einen fehlgeschlagenen Download wiederholen {#retry}

KnightLoader versucht einen fehlgeschlagenen Download bis zu dreimal erneut. Zuerst wartet es 15 Sekunden, dann jedes Mal länger, höchstens zehn Minuten. Die Zahl der Versuche änderst du mit **Automatische Wiederholungen** unter **Einstellungen > Downloads**.

| Rechtsklick auf | Wähl | Was passiert |
|---|---|---|
| einen Download, der auf den nächsten Versuch wartet | **Jetzt wiederholen** | Er versucht es sofort noch einmal. |
| irgendeinen Download | **Zurücksetzen** | Er fängt bei null an. |
| die leere Fläche | **Fehlgeschlagene zurücksetzen** | Alle fehlgeschlagenen Downloads fangen neu an. |
| die leere Fläche | **Nach Ursache zurücksetzen** | Nur die mit demselben Grund fangen neu an. |

Der Grund steht unter dem Namen des Downloads. Was dagegen hilft, steht unter [Fehlerbehebung](troubleshooting.md).

Einen Download, der bei 0 B/s hängt, kann KnightLoader in der Liste markieren und mit neuen Verbindungen versorgen. Schalte dafür **Downloads markieren, die stehenbleiben** unter **Einstellungen > Downloads** ein.

## Einen Download entfernen {#remove}

1. Wähl aus, was weg soll, und drück **Entf**, oder klick mit der rechten Maustaste und wähl **Entfernen**.
2. Liegen noch Dateien auf der Platte, entscheide, was gelöscht wird:

    | Auswahl | Wird gelöscht | Bleibt |
    |---|---|---|
    | **Nur der Link** | Die Zeile in der Liste | Alle Dateien |
    | **Link und entpackte Archive** | Archivdateien wie `.rar` und `.zip` mit allen Teilen, wenn sie ohne Fehler entpackt wurden | Alles, was daraus entpackt wurde, und Downloads, die nie entpackt wurden |
    | **Link und alle Dateien** | Die heruntergeladenen Dateien und was daraus entpackt wurde | Dateien, die vorher schon im Ordner lagen |

3. Klick auf **Entfernen**. Beim nächsten Mal ist deine Auswahl schon eingestellt.

![Das Fenster „3 Downloads entfernen?“ mit der Auswahl, was gelöscht wird, und der Größe der Dateien.](assets/screenshots/downloads-remove.png)

**Umschalt+Entf** öffnet das Fenster gleich mit **Link und alle Dateien**. Liegen keine Dateien auf der Platte, verschwindet die Zeile sofort. **Rückgängig** in der Meldung holt Zeilen zurück.

!!! warning "Achtung"
    Gelöschte Dateien lassen sich nicht zurückholen. **Rückgängig** bringt nur die Zeilen in der Liste wieder.

| Gut zu wissen | |
|---|---|
| Du hast etwas in den entpackten Ordner gelegt, etwa Untertitel | Der Ordner bleibt. |
| Die Liste zeigt eine andere Instanz | **Entfernen** behält alle Dateien. |

**Aufräumen** im Menü der leeren Fläche entfernt eine ganze Gruppe auf einmal: fertige, deaktivierte oder doppelte Links, solche, die offline sind, und unvollständige Archive.

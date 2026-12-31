# Captchas

Manche Hoster verlangen vor einem Free-Download oder einer Anmeldung ein Captcha. Du kannst es selbst lösen oder einem bezahlten Dienst überlassen.

## Ein Captcha beantworten {#answer}

In der Weboberfläche öffnet sich ein Fenster, und die Handy-App zeigt dasselbe Captcha. Tipp den Text ab, klick auf die Punkte oder lös die Prüfung. Antwortest du an einem Gerät, ist das Captcha auch auf den anderen erledigt. Ist die App geschlossen, [benachrichtigt sie dich](connecting.md) über ein neues Captcha.

![Das Captcha-Fenster mit einem Bild und dem Feld für die Antwort.](assets/screenshots/captchas-window.png)

Ein Turnstile, das Captcha von Cloudflare, kannst du nur in der Handy-App lösen. Am Computer öffnet sich trotzdem ein Fenster, es schickt dich aber zur App. Ohne die App brauchst du dafür ein Captcha-Konto.

Lädt eine Prüfung nicht, steht vielleicht ein Werbeblocker oder Netzwerkfilter im Weg. **Aktualisieren** versucht es noch einmal, **Abbrechen** überspringt das Captcha.

## Welcher Dienst was löst {#services}

| Dienst | Bild | Punkte anklicken | reCAPTCHA v2 | reCAPTCHA v3 | reCAPTCHA Enterprise | hCaptcha | Turnstile |
|---|---|---|---|---|---|---|---|
| 2Captcha | Ja | Ja | Ja | Ja | Ja | Nein | Ja |
| Anti-Captcha | Ja | Ja | Ja | Ja | Ja | Nein | Ja |
| CapMonster Cloud | Ja | Nein | Ja | Ja | Ja | Ja | Ja |
| CapSolver | Ja | Nein | Ja | Ja | Ja | Nein | Ja |
| 9kw.eu | Ja | Ja | Ja, außer unsichtbare | Nein | Nein | Ja | Nein |
| DeathByCaptcha | Ja | Nein | Ja | Ja | Nein | Nein | Ja |
| Solvecha | Ja | Nein | Nein | Nein | Nein | Nein | Nein |

Was ein Hoster verlangt, steht in den [Hinweisen zu Hostern](hoster-notes.md). Bei „reCAPTCHA“ gilt hier die Spalte v2, nur bei Mixdrop v3. Steht dort nur „Captcha“, kann es jede Art sein.

## Captcha-Konten hinzufügen und sortieren {#order}

1. Öffne **Konten** und klick auf **Captcha-Konto**.
2. Wähl den Dienst und gib seinen API-Schlüssel ein. Bei DeathByCaptcha sind es Benutzername und Passwort.
3. Klick auf **Speichern**. KnightLoader prüft das Konto vorher.
4. Hast du mehrere Konten, zieh sie unter **Prioritätsreihenfolge Captchas** in die gewünschte Reihenfolge.

Das erste Konto, das ein Captcha lösen kann, bekommt es. Lehnt es ab, ist das nächste dran. Hat ein Konto das Captcha angenommen und schickt dann keine Antwort, fragt KnightLoader kein weiteres, damit du nicht doppelt zahlst. Selbst antworten kannst du weiterhin.

## Nur zahlen, wenn niemand zuschaut {#nobody-watching}

Normalerweise legen die Captcha-Konten sofort los. Möchtest du selbst antworten, solange du da bist:

1. Öffne **Konten**.
2. Schalte unter **Prioritätsreihenfolge Captchas** den Schalter **Nur wenn niemand zuschaut** ein.
3. Stell **Auf eine Antwort warten** ein, von 10 bis 600 Sekunden.

![Die Karte Prioritätsreihenfolge Captchas mit zwei Diensten und dem Schalter Nur wenn niemand zuschaut.](assets/screenshots/captchas-order.png)

Die Konten warten dann, solange du KnightLoader vor dir hast, ob im Browser-Tab, in der Desktop-App oder in der Handy-App. Wechselst du weg oder läuft die Zeit ab, übernehmen sie. Bei einem Captcha, das du dort nicht beantworten kannst, warten sie nicht, etwa bei einem Turnstile ohne geöffnete Handy-App.

## Ein Test-Captcha senden {#test}

1. Öffne **Einstellungen > Zustand & Diagnose**.
2. Wähl unter **Test-Captcha** die **Art**.
3. Klick auf **Test-Captcha senden** oder **Auch an die Captcha-Konten senden**.

Du siehst, ob die Antwort richtig war. Kein Download wartet darauf. Die Dienste berechnen einen Test wie jedes andere Captcha.

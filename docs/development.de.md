# Bauen und testen

```sh
go test ./... -count=1        # Server
cd web && npm ci && npx tsc --noEmit && npm run build
node check-docs-claims.mjs    # die Zahlen, die README und Handbuch nennen
node check-queue-reach.mjs    # der Browser bietet die Befehle an, die der Server für die Warteschlange kennt
node flatpak/check-sources.mjs  # die Offline-Quellen des Flatpaks enthalten jede Abhängigkeit
```

Eine Handvoll Tests öffnet einen Socket auf einer echten Netzwerkschnittstelle statt auf Loopback: Die Gerätesuche tritt ihrer Multicast-Gruppe bei, und die Torrent-Tests erreichen einen echten Schwarm. Ohne `KNIGHTLOADER_NET_TESTS` werden sie übersprungen. Windows zeigt nämlich für jede neue Testdatei, die so weit lauscht, einen Firewall-Dialog und hält den Lauf an, bis ihn jemand wegklickt. Die CI setzt die Variable, dort laufen diese Tests also bei jedem Push. Willst du sie auch lokal laufen lassen, setz sie selbst.

Die Oberfläche wird nach `web/dist` gebaut. Der Ordner ist eingecheckt und wird ins Programm eingebettet, deshalb liefert schon ein normales `go build` einen lauffähigen Server. Englisch ist die Ausgangssprache, und jede andere ist dagegen typisiert. Fehlt ein Übersetzungsschlüssel oder ist einer zu viel, fällt das also bei `tsc` auf.

Ein Wert, der noch englisch ist, kommt an dieser Prüfung vorbei. Weboberfläche und App führen deshalb je eine Liste im selben Format, `web/untranslated.json` und `mobile/untranslated.json`: Unter `locales` steht, was noch auf eine Übersetzung wartet, unter `identical`, was geprüft ist und englisch bleibt. Deutsch wird von Hand geschrieben und taucht in keiner der beiden auf.

Das `check-untranslated.mjs` neben jeder Liste vergleicht sie mit den Sprachdateien, aber die beiden Prüfungen finden Unterschiedliches. Die der App schlägt bei jedem Wert an, der dem englischen gleicht und in keiner der beiden Rubriken steht. Ihre Liste nennt daher jeden englischen Wert außerhalb des Deutschen. Die der Weboberfläche schlägt nur bei einem ganzen englischen Satz an, den keine Rubrik nennt. Viele kurze Werte gleichen dort zu Recht dem englischen und wurden nie eingetragen, die Liste der Weboberfläche ist also nicht vollständig.

Fehlt ein Schlüssel in einer anderen Sprache als Deutsch, füllt `seed-untranslated.mjs` ihn mit dem englischen Text und trägt ihn als offen ein. Bei der App nimmt es auch englische Werte auf, die schon in einer Sprachdatei stehen und in keiner Rubrik vorkommen. `prune-untranslated.mjs` streicht offene Einträge, die inzwischen übersetzt sind, und Einträge unter `identical`, die ein eigenes Wort bekommen haben.

## Selbst bauen {#build}

### Aus dem Quellcode {#checkout}

```sh
go run ./cmd/knightloader      # danach http://localhost:8749 öffnen
```

### Die Desktop-App {#desktop}

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
node scripts/desktop.mjs
```

Das Ergebnis liegt in `desktop/build/bin`. Mit `--installer` kommt in `desktop/build/installer` das Installationsprogramm für Windows oder Linux dazu. Eine so gebaute App aktualisiert sich nie selbst, siehe `desktop/README.md`.

Linux braucht `libgtk-3-dev` und `libwebkit2gtk-4.1-dev`, und das CLI installierst du dort mit `go install -tags gtk3 ...`. Ohne das Tag sucht es GTK 4, und die Fehlermeldung nennt ein fehlendes Paket.

macOS braucht Xcode 26 oder neuer, das das Symbol der App kompiliert. Die Command Line Tools allein reichen nicht.

Jedes Release-Tag baut `windows/amd64`, `windows/arm64`, `darwin/universal`, `linux/amd64` und `linux/arm64` und hängt sie an das Release an.

### Das Container-Image {#image}

```sh
docker build --build-arg VERSION=preview --build-arg COMMIT="$(git rev-parse HEAD)" -t knightloader:preview .
```

Gib beide Argumente an. Der Build hat keinen Zugriff auf das Repository, ohne `COMMIT` weiß das Programm also nicht, aus welchem Stand es gebaut ist.

## Dieses Handbuch {#this-manual}

```sh
pip install -r docs-requirements.txt
mkdocs serve                  # danach http://127.0.0.1:8000 öffnen
```

Die CI baut es mit `mkdocs build --strict`. Ein Link auf eine Seite, die es nicht gibt, lässt den Build deshalb scheitern.

Jede Seite gibt es auf Englisch und auf Deutsch, etwa `rules.md` und `rules.de.md` mit den Bildern `rules-list.png` und `rules-list.de.png`. Ändere immer beide. Die Seiten mit den Hostern schreibt `node scripts/hosterlist/gen.mjs`.

## Screenshots {#screenshots}

`scripts/screenshots/shoot.mjs` macht die Bilder für das README. Es nimmt die gebaute Weboberfläche aus `web/dist` und füllt sie mit erfundenen Beispieldaten. `scripts/frame_screenshots.py` setzt die Bilder danach in ein Fenster oder eine Reihe von Handys, passend zur dunklen und zur hellen Seite von GitHub. Die Handybilder in `scripts/screenshots/phone` entstehen von Hand.

Führ in `scripts/screenshots` einmal `npm install` und `npx playwright install chromium` aus, danach `node shoot.mjs` oder für ein einzelnes Bild `node shoot.mjs rules`. Für die Rahmen brauchst du [uv](https://docs.astral.sh/uv/), das beim ersten Lauf Blender holt.

`node manual.mjs` im selben Ordner zeichnet die Bilder dieses Handbuchs nach `docs/assets/screenshots`, und `node manual.mjs rules-list` zeichnet eins davon. Mit `--lang de` vor dem Namen zeichnet es die deutschen.

## Logos der Hoster {#hoster-logos}

Für die meisten Hoster liegt ein Logo in `web/public/hosters` bei. Nur wenn eins fehlt, holt sich eine Instanz das Symbol von der Website des Hosters. Willst du die Sammlung auffrischen, leg die Logos als `<domain>.png` in einen Ordner, sortier leere Bilder und Logos der falschen Marke aus und führ das in `web` aus:

```sh
npm i --no-save sharp
node scripts/gen-hoster-logos.mjs <folder>
```

Das schreibt den Ordner und `src/lib/hosterLogos.ts` neu und legt eine Fläche hinter jedes Logo, das in einem der Farbschemata verschwinden würde. Ein Bild, das unter mehreren Domains ohne Bezug zueinander auftaucht, bleibt weg, denn das ist das Standardbild eines Hosting-Skripts. Mit `--update <folder>` ersetzt oder ergänzt es nur die Logos aus diesem Ordner und behält den Rest. Das passt, wenn du für ein paar Hoster ein schärferes Logo gefunden hast.

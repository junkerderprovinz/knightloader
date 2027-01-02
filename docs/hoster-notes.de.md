# Hinweise zu Hostern

Hier steht, was dich bei den Hostern erwartet, von denen KnightLoader selbst herunterlädt. Mit der Suche deines Browsers findest du deinen am schnellsten. Fehlt ein Hoster hier, brauchst du einen [Debrid-Dienst](accounts.md#debrid), der ihn abdeckt.

Wenn in der Zeile nichts anderes steht, gilt:

- **Ohne Konto** läuft der Download über eine Verbindung, oft nach einem Countdown und einem [Captcha](captchas.md). Lässt dich der Hoster zwischen zwei Dateien warten, zählt die Zeile in der Liste herunter, und der Download startet von selbst.
- **Mit einer Anmeldung** nutzt KnightLoader dein Premium-Konto ohne diese Wartezeiten. Wie du sie einträgst, steht unter [Eine Hoster-Anmeldung hinzufügen](accounts.md#hosters).
- **Ein Debrid-Dienst**, der den Hoster abdeckt, kommt vor einem Free-Download dran. Er holt auch, was in einer Zeile „nur per Debrid“ heißt.
- **Link-Passwort** ist ein Feld unter **Optionen** im Linksammler.
- **Turnstile, hCaptcha und reCAPTCHA** sind Arten von Captchas. Ein Turnstile löst du in der Handy-App oder überlässt es einem [Captcha-Konto](captchas.md#order).

In der Spalte **Konto nötig?** heißt **Nein**, dass du für den Hoster keine Anmeldung eintragen kannst. Steht daneben „Nur per Debrid“, brauchst du einen Debrid-Dienst. **Optional** heißt, es geht mit und ohne. Bei **Ja** lädt ohne Konto nichts, ein kostenloses reicht aber. Bei **Premium** lädt ohne Premium-Konto nichts.

## Hoster {#hosters}

| Hoster | Konto nötig? | Ohne Konto | Gut zu wissen |
|---|---|---|---|
| <a id="1fichier"></a>1fichier | Nein | Wartezeit zwischen Dateien, oft eine Stunde oder mehr | Gesperrte Dateien brauchen das **Link-Passwort**. Ordner-Links nur per Debrid. |
| <a id="4shared"></a>4shared | Nein | 20 Sekunden Countdown, kein Captcha | Ordner und alte Links mit einer langen Zahl nur per Debrid. Gesperrte Dateien gehen nicht. |
| <a id="alfafile"></a>Alfafile | Premium | Nur per Debrid | |
| <a id="archiveorg"></a>archive.org | Optional | Volle Geschwindigkeit | Eine Anmeldung brauchst du nur für Einträge, die eine verlangen. Füg einzelne Einträge ein, keine Sammlungen. Bücher zum Ausleihen gehen nicht. |
| <a id="buzzheavier"></a>BuzzHeavier | Nein | Kein Captcha, keine Wartezeit | Verlangt die [Browser-Prüfung](accounts.md#browser-check). Ordner lassen sich nicht öffnen. |
| [ddownload](#ddownload) | Optional | Turnstile, eine Minute Countdown, Wartezeit zwischen Dateien | Fragt bei jeder Anmeldung nach einem Turnstile. Zwei-Faktor geht. |
| <a id="dropbox"></a>Dropbox | Nein | Kein Captcha, keine Wartezeit | Ordner gehen. Gesperrte Links brauchen das **Link-Passwort**. |
| [ExtMatrix](#extmatrix) | Optional | Countdown und Turnstile | Du meldest dich mit einem API-Schlüssel an. |
| <a id="fikper"></a>Fikper | Nein | Nur per Debrid | KnightLoader kann keine Fikper-Anmeldung speichern. |
| <a id="fileboom"></a>FileBoom | Optional | Wie Keep2Share | Hat ein eigenes Konto, getrennt von Keep2Share. |
| <a id="filecat"></a>FileCat | Optional | Countdown und reCAPTCHA, Tageslimit | |
| <a id="filefactory"></a>FileFactory | Optional | Zwei Minuten Countdown, kein Captcha | Links mit einer zwölfstelligen Kennung sind tot. Gesperrte Dateien gehen nicht. |
| <a id="filemail"></a>Filemail | Nein | Kein Captcha | Gesperrte Transfers brauchen das **Link-Passwort**. Ein Transfer öffnet bis zu 1.000 Dateien. |
| <a id="filernet"></a>filer.net | Optional | hCaptcha, dann Wartezeit, wenige Dateien pro Stunde | Ordner-Links nur per Debrid. |
| <a id="filesfm"></a>Files.fm | Nein | Kein Captcha, keine Wartezeit | Ordner gehen, außer privaten und gesperrten. |
| <a id="fuckingfast"></a>FuckingFast | Nein | Kein Captcha | Verlangt die [Browser-Prüfung](accounts.md#browser-check). |
| <a id="gigapeta"></a>GigaPeta | Optional | Bild-Captcha, Wartezeit zwischen Dateien | Manche Dateien gibt es nur für angemeldete Nutzer. |
| [Gofile](#gofile) | Optional | Gastzugang, drei Verbindungen | Gesperrte Ordner brauchen das **Link-Passwort**. Du meldest dich mit einem Token an. |
| <a id="google-drive"></a>Google Drive | Nein | Kein Captcha, sechs Verbindungen | Ordner gehen, und Google-Dokumente kommen als Office-Dateien an. Eine zu oft geladene Datei versucht KnightLoader jede Stunde neu. |
| <a id="hitfile"></a>Hitfile | Optional | Wie Turbobit | Hat ein eigenes Konto, getrennt von Turbobit. |
| <a id="icerbox"></a>IcerBox | Premium | Nur per Debrid | Fragt bei der Anmeldung und manchmal vor einem Download nach einem reCAPTCHA. |
| <a id="icloud-drive"></a>iCloud Drive | Nein | Kein Captcha | Nur einzelne geteilte Dateien. Ordner und Foto-Links gehen nicht. |
| <a id="jumploads"></a>Jumploads | Nein | Eine Datei am Tag, kein Captcha | Lässt sich nicht fortsetzen. Ordner nur per Debrid, gesperrte Dateien gehen nicht. |
| <a id="keep2share"></a><a id="keep2share-fileboom-and-tezfiles"></a>Keep2Share | Optional | Bild-Captcha, eine halbe Minute Countdown, Wartezeit zwischen Dateien | Auch bei der Anmeldung kann ein Captcha kommen, meist aus einem neuen Netzwerk. |
| <a id="krakenfiles"></a>Krakenfiles | Nein | Turnstile, 5 GB am Tag | Die Dateiliste eines Profils nur per Debrid. |
| <a id="mediafire"></a>Mediafire | Nein | Kein Captcha, bis zu 15 Verbindungen | Ordner gehen. Gesperrte und als Schadsoftware markierte Dateien gehen nicht. |
| <a id="mega"></a>MEGA | Nein | Begrenzte Menge pro Adresse, dann Wartezeit | Kommt vor den Debrid-Diensten dran. Um das Limit zu umgehen, zieh deinen Debrid-Dienst in [der Reihenfolge](accounts.md#order) über **MEGA**. |
| <a id="mixdrop"></a>Mixdrop | Nein | Unsichtbares reCAPTCHA v3 | |
| <a id="moddb"></a>ModDB | Nein | Free-Download | Verlangt die [Browser-Prüfung](accounts.md#browser-check). |
| [Nexus Mods](#nexus-mods) | Premium | Nur per Debrid | Du meldest dich mit einem API-Schlüssel an. Ein Mod-Link fügt alle aktuellen Dateien der Mod hinzu. |
| <a id="nitroflare"></a>Nitroflare | Premium | Nur per Debrid | Fragt manchmal nach einem reCAPTCHA, bevor es die Anmeldung annimmt. |
| <a id="onedrive-and-sharepoint"></a>OneDrive und SharePoint | Nein | Kein Captcha | Ordner gehen. Freigaben mit Passwort oder nur für bestimmte Konten gehen nicht. |
| <a id="pcloud"></a>pCloud | Nein | Kein Captcha | Ordner gehen. Gesperrte Links brauchen das **Link-Passwort**. |
| [Pixeldrain](#pixeldrain) | Optional | 6 GB am Tag mit voller Geschwindigkeit, dann 1 MiB/s | Du meldest dich mit einem API-Schlüssel an. Listen gehen, `/d/`-Links nur per Debrid. |
| <a id="rapidgator"></a>Rapidgator | Optional | Countdown und Turnstile, Wartezeit zwischen Dateien, Größenlimit | Zwei-Faktor geht, und die Zeile sagt, wann ein neuer Code nötig ist. Ein Link zu einem öffentlichen Ordner holt alle Dateien darin samt Unterordnern, auch ohne Zugang. |
| <a id="sendspace"></a>Sendspace | Nein | Kein Captcha, Limit pro Stunde oder Tag | Ordner nur per Debrid. Gesperrte Dateien gehen nicht. |
| <a id="smash"></a>Smash | Nein | Kein Captcha | Gesperrte Transfers brauchen das **Link-Passwort**. Fragt der Absender nach deiner E-Mail-Adresse, nimm den Link aus der Mail von Smash. |
| <a id="streamtape"></a>Streamtape | Nein | Kein Captcha, keine Wartezeit | |
| <a id="swisstransfer"></a>SwissTransfer | Nein | Kein Captcha | Gesperrte Transfers brauchen das **Link-Passwort**. |
| <a id="tezfiles"></a>TezFiles | Optional | Wie Keep2Share | Hat ein eigenes Konto, getrennt von Keep2Share. |
| <a id="transferit"></a>transfer.it | Nein | Begrenzte Menge pro Adresse, dann Wartezeit | Gesperrte Transfers brauchen das **Link-Passwort**. |
| <a id="transfernow"></a>TransferNow | Nein | Kein Captcha | Gesperrte Transfers brauchen das **Link-Passwort**. |
| <a id="turbobit"></a><a id="turbobit-and-hitfile"></a>Turbobit | Optional | Captcha, meist Turnstile, ein Countdown, Wartezeit zwischen Dateien | Die Größe siehst du erst, wenn der Download läuft. Bei der Anmeldung kann ein Captcha kommen. |
| <a id="uploadhaven"></a>UploadHaven | Nein | Turnstile und 15 Sekunden, Wartezeit zwischen Dateien | |
| <a id="upstore"></a>Upstore | Optional | Countdown und hCaptcha, Wartezeit bis zu drei Stunden | Dateien über 2 GB brauchen Premium. Bei der Anmeldung kann ein Bild-Captcha kommen. |
| <a id="vikingfile"></a>VikingFile | Nein | Turnstile | Füg den Link von `vikingfile.com` ein, nicht den einer Spiegelseite. |
| <a id="webshare"></a>Webshare | Optional | Langsamer, kein Captcha | Die Anmeldung braucht VIP oder Guthaben. Gesperrte Dateien gehen nicht. |
| <a id="wetransfer"></a>WeTransfer | Nein | Kein Captcha | Gesperrte Transfers brauchen das **Link-Passwort**. Solche, bei denen du deine E-Mail-Adresse bestätigen musst, gehen nicht. |
| <a id="workupload"></a>Workupload | Nein | Kein Captcha | Lässt sich nicht fortsetzen. Gesperrte Dateien brauchen das **Link-Passwort**, Archiv-Links nur per Debrid. |
| <a id="yandex-disk"></a>Yandex Disk | Nein | Kein Captcha | Ordner gehen. Eine zu oft geladene Datei versucht KnightLoader jede Stunde neu. |

## XFileSharing-Hoster {#more-hosters-on-the-xfilesharing-client}

Sie alle laufen mit demselben Skript. Free-Downloads haben einen Countdown und ein Captcha, und gesperrte Dateien brauchen das **Link-Passwort**. Kommt eine Anmeldung nicht durch, wähl im Menü ihrer Zeile **Hier anmelden**.

| Hoster | Konto nötig? | Ohne Konto | Gut zu wissen |
|---|---|---|---|
| APKadmin | Optional | Ein paar Sekunden, kein Captcha | Lässt sich nicht fortsetzen. |
| BRupload | Optional | Dateien bis 1 GB | Keine Größe im Linksammler. |
| BtaFile | Optional | 45 Sekunden, das Captcha löst KnightLoader selbst | Lässt sich nicht fortsetzen. |
| <a id="clicknupload"></a>Clicknupload | Optional | Countdown und Captcha | Links auf allen aktuellen Domains gehen. |
| Cosmobox | Optional | Eine Minute und reCAPTCHA | Lässt sich nicht fortsetzen. |
| DailyUploads | Optional | Countdown und Captcha | |
| Daofile | Optional | Nur wenige Dateien sind kostenlos | Verlangt die [Browser-Prüfung](accounts.md#browser-check). Lässt sich nicht fortsetzen. |
| DataNodes | Optional | Ein paar Sekunden und Turnstile | |
| DataVaults | Optional | Countdown und reCAPTCHA | |
| Dosya.co | Optional | Ein paar Sekunden, kein Captcha | |
| DownloadWella | Optional | Kein Captcha, keine Wartezeit | |
| DownUp | Optional | Eine Minute und Turnstile | |
| DUpload | Optional | Kein Captcha, keine Wartezeit | |
| EliteFile | Optional | Nur wenige Dateien sind kostenlos | Fragt bei der Anmeldung nach einem reCAPTCHA. |
| Ex-Load | Optional | Countdown und hCaptcha | Manche Dateien brauchen Premium. Fragt bei der Anmeldung nach einem hCaptcha. |
| Fast Down | Optional | Eine halbe Minute und Turnstile | |
| FastBit | Premium | Nur per Debrid | Fragt bei der Anmeldung nach einem reCAPTCHA. |
| FastFile | Optional | Alles außer Videos | |
| File.al | Optional | Eine Minute und reCAPTCHA | Fragt bei der Anmeldung nach einem reCAPTCHA. |
| Filedot | Optional | Countdown und Captcha | Keine Größe im Linksammler. |
| <a id="filefox-and-hotlinkcc"></a>FileFox | Nein | hCaptcha und ein paar Minuten | Die meisten Dateien nur per Debrid. |
| FileQ | Optional | Countdown und Turnstile | |
| FileServe | Optional | Countdown und hCaptcha | |
| <a id="filespace"></a>FileSpace | Optional | Countdown und Captcha | |
| FileStore.me | Optional | Countdown und Captcha | Nicht dasselbe wie `filestore.to`, das nur per Debrid geht. |
| Filextras | Optional | Countdown und Captcha | |
| Filezz | Premium | Nur per Debrid | Eine Anmeldung, bei der du pro Datei zahlst, geht auch. |
| Florenfile | Optional | 90 Sekunden und hCaptcha | Verlangt die [Browser-Prüfung](accounts.md#browser-check). Free-Downloads lassen sich nicht fortsetzen. |
| Hexload | Optional | Eine halbe Minute und Turnstile | Fragt bei der Anmeldung nach einem Turnstile. |
| Hot4Share | Optional | Viele Dateien brauchen Premium | Keine Größe im Linksammler. Free-Downloads lassen sich nicht fortsetzen. |
| Hotlink.cc | Nein | Eine Datei am Tag, nach einer Minute | Videos nur per Debrid. Lässt sich nicht fortsetzen. |
| Isra.cloud | Premium | Nur per Debrid | Premium heißt dort Isra Pass. |
| <a id="katfile"></a>KatFile | Optional | Eine halbe Minute und ein Captcha, Wartezeit zwischen Dateien | Fragt bei der Anmeldung nach einem Turnstile, manchmal auch vor einem Premium-Download. |
| ModsBase | Optional | Ein paar Sekunden, kein Captcha | |
| RapidRAR | Optional | Countdown und Captcha | |
| SakuraFile | Optional | Countdown und reCAPTCHA | Lässt sich nicht fortsetzen. |
| <a id="sendnow"></a>Send.now | Nein | Tageslimit, jede Stunde ein neuer Versuch | Kurzlinks (`send.now/d/`) und Ordner nur per Debrid. |
| ShareMods | Optional | Kein Captcha | |
| SilkFiles | Optional | Zwei Minuten, Dateien bis 15 MB | Keine Größe im Linksammler. |
| TeraBytez | Ja | Nur per Debrid | Zeigt seine Dateien nur angemeldeten Nutzern. Name und Größe stehen im Linksammler, sobald du deine Anmeldung hinzugefügt hast. |
| UbiqFile | Optional | Alles außer Videos | |
| Up-4ever | Optional | Countdown und Turnstile | |
| Upload42 | Optional | Eine Minute | |
| <a id="uploadrar"></a>Uploadrar | Optional | Countdown und Captcha | |
| Uploady | Optional | Zwei Minuten und hCaptcha, 5 GB am Tag | Lässt sich nicht fortsetzen. |
| UsersDrive | Optional | Countdown und Turnstile | |
| WetaFiles | Optional | Kein Captcha, keine Wartezeit | Keine Größe und oft kein Name im Linksammler. |
| Xubster | Optional | Bild-Captcha | Größere Dateien brauchen Premium. |

## YetiShare-Hoster {#hosters-on-yetishare}

Free-Downloads haben einen Countdown und manchmal ein Captcha. Gesperrte Dateien gehen nicht.

| Hoster | Konto nötig? | Ohne Konto | Gut zu wissen |
|---|---|---|---|
| ASDocs | Optional | Etwa sechs Minuten Countdown | |
| BRFiles | Nein | Nur per Debrid | |
| Dr-FarFar | Nein | Nur per Debrid | |
| LoadedFiles | Optional | Countdown | |
| MegaDB | Optional | Countdown | |
| MegaUp | Optional | Countdown | |
| SharePlace | Optional | Countdown | |
| Sharing.wtf | Nein | Nur per Debrid | |
| WDfiles | Nein | Nur per Debrid | |

## Video- und Bildhoster {#video-and-image-hosters-on-the-xfilesharing-client}

Keiner davon braucht ein Konto oder zeigt ein Captcha. Player-, Embed- und Download-Links führen zur selben Datei.

| Hoster | Gut zu wissen |
|---|---|
| Abstream, CDNPlus, LuluStream, SaveFiles, StreamRuby, StreamWish, Upbolt, Uqload, VidHide, VidMoly, VidSpeed, VOE | Das Video ist ein Stream, den das Programm yt-dlp holt. Steht es unter **Einstellungen > Info** in der Karte **Komponenten** als **Nicht gefunden**, klick dort auf **Komponenten aktualisieren**. |
| DoodStream, mp4upload | Das Video kommt als Datei. |
| ImageTwist, Vipr | Du bekommst das Bild in voller Größe, nicht das Vorschaubild. |

### Seiten mit Kernel Video Sharing {#kernel-video-sharing-sites}

Viele Videoseiten laufen mit Kernel Video Sharing. KnightLoader holt von ihren Videoseiten die beste Qualität, ohne Konto. Welche Seiten das sind, steht in der [Hoster-Liste](hosters.md).

- Private Videos gehen nicht, und auch keine Videos, die die Seite nur in Stücken streamt. Versuch es bei denen mit yt-dlp: Stell in den **Eigenschaften** des Downloads das **Backend** um.
- 4K Porn, Love4Porn und Pisshamster verlangen die [Browser-Prüfung](accounts.md#browser-check).

## Schritte für einzelne Hoster {#steps}

Bei ExtMatrix, Gofile, Nexus Mods und Pixeldrain meldest du dich mit einem Schlüssel oder Token statt mit deinem Passwort an.

### ddownload {#ddownload}

Das Turnstile bei der Anmeldung muss deine Handy-App oder ein [Captcha-Konto](captchas.md) beantworten. Danach bleibt KnightLoader angemeldet.

1. Füg die Anmeldung unter **Konten > Hoster-Konto** hinzu.
2. Steht in der Zeile **Code nötig**, öffne die Anmeldung und gib die sechs Ziffern ein.
3. Steht dort **Anmeldung nötig**, wähl im Menü der Zeile **Hier anmelden** und melde dich auf der Seite von ddownload an.

### ExtMatrix {#extmatrix}

1. Kopier den API-Schlüssel aus deinem ExtMatrix-Konto.
2. Wähl unter **Konten > Hoster-Konto** ExtMatrix und füg den Schlüssel bei **API-Schlüssel** ein.

### Gofile {#gofile}

1. Kopier das Konto-Token von deiner Profilseite bei Gofile.
2. Wähl unter **Konten > Hoster-Konto** Gofile und füg das Token bei **API-Schlüssel** ein.

Damit gehen auch Inhalte, die nur mit Premium-Konten geteilt sind.

### Nexus Mods {#nexus-mods}

1. Öffne bei Nexus Mods in deinem Konto den Reiter **API access** und kopier den persönlichen API-Schlüssel.
2. Wähl unter **Konten > Hoster-Konto** Nexus Mods und füg den Schlüssel bei **API-Schlüssel** ein.

Dafür brauchst du eine Premium-Mitgliedschaft. Mit einem kostenlosen Konto lässt du den Schlüssel weg, dann gehen die Links an einen Debrid-Dienst. Ein Schlüssel erlaubt 2.500 Anfragen am Tag und danach 100 pro Stunde. Ist auch das aufgebraucht, wartet der Download.

### Pixeldrain {#pixeldrain}

1. Kopier einen Schlüssel von der Seite mit den API-Schlüsseln bei Pixeldrain.
2. Wähl unter **Konten > Hoster-Konto** Pixeldrain und füg den Schlüssel bei **API-Schlüssel** ein.

Mit einem bezahlten Tarif nutzen Downloads dann so viele Verbindungen, wie du eingestellt hast.

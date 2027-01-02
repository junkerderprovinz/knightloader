# Hoster notes

What to expect from each hoster KnightLoader downloads from itself. Use your browser's search to find one. A hoster that is not here needs a [debrid service](accounts.md#debrid) that carries it.

These rules apply unless a row says otherwise:

- **Without an account**, the download goes over one connection, often after a countdown and a [captcha](captchas.md). If the hoster makes you wait between files, the row in the list counts down and the download starts by itself.
- **With a login**, KnightLoader uses your premium account without those waits. Add it as described under [Add a hoster login](accounts.md#hosters).
- **A debrid service** that carries the hoster goes before a free download. It is also the way to fetch what a row calls "debrid only".
- **Link password** is a field under **Options** in the link collector.
- **Turnstile, hCaptcha and reCAPTCHA** are kinds of captcha. Solve a Turnstile in the phone app or leave it to a [captcha account](captchas.md#order).

Under **Account needed?**, **No** means you cannot enter a login for the hoster. If "Debrid only" stands beside it, you need a debrid service. **Optional** means it works with and without one. **Yes** means nothing downloads without one, and a free account is enough. **Premium** means nothing downloads without a premium account.

## Hosters {#hosters}

| Hoster | Account needed? | Without an account | Good to know |
|---|---|---|---|
| <a id="1fichier"></a>1fichier | No | Waits between files, often an hour or more | Locked files need the **Link password**. Folder links are debrid only. |
| <a id="4shared"></a>4shared | No | 20 seconds countdown, no captcha | Folders and old links with a long number are debrid only. Locked files do not work. |
| <a id="alfafile"></a>Alfafile | Premium | Debrid only | |
| <a id="archiveorg"></a>archive.org | Optional | Full speed | A login is only for items that ask for one. Paste items, not collections. Lent-out books do not work. |
| <a id="buzzheavier"></a>BuzzHeavier | No | No captcha, no wait | Needs the [browser check](accounts.md#browser-check). Folders do not open. |
| [ddownload](#ddownload) | Optional | Turnstile, a minute's countdown, waits between files | Asks for a Turnstile at every sign-in. Two-factor works. |
| <a id="dropbox"></a>Dropbox | No | No captcha, no wait | Folders open. Locked links need the **Link password**. |
| [ExtMatrix](#extmatrix) | Optional | Countdown and Turnstile | The login is an API key. |
| <a id="fikper"></a>Fikper | No | Debrid only | KnightLoader cannot store a Fikper login. |
| <a id="fileboom"></a>FileBoom | Optional | Like Keep2Share | Has its own account, separate from Keep2Share. |
| <a id="filecat"></a>FileCat | Optional | Countdown and reCAPTCHA, daily limit | |
| <a id="filefactory"></a>FileFactory | Optional | Two minutes countdown, no captcha | Links with a twelve-character id are dead. Locked files do not work. |
| <a id="filemail"></a>Filemail | No | No captcha | Locked transfers need the **Link password**. A transfer opens up to 1,000 files. |
| <a id="filernet"></a>filer.net | Optional | hCaptcha, then a wait, a few files an hour | Folder links are debrid only. |
| <a id="filesfm"></a>Files.fm | No | No captcha, no wait | Folders open, except private or locked ones. |
| <a id="fuckingfast"></a>FuckingFast | No | No captcha | Needs the [browser check](accounts.md#browser-check). |
| <a id="gigapeta"></a>GigaPeta | Optional | Picture captcha, waits between files | Some files are for signed-in users only. |
| [Gofile](#gofile) | Optional | Guest access, three connections | Locked folders need the **Link password**. The login is a token. |
| <a id="google-drive"></a>Google Drive | No | No captcha, six connections | Folders open, and Google documents arrive as Office files. A file downloaded too often is tried again every hour. |
| <a id="hitfile"></a>Hitfile | Optional | Like Turbobit | Has its own account, separate from Turbobit. |
| <a id="icerbox"></a>IcerBox | Premium | Debrid only | Asks for a reCAPTCHA at sign-in and sometimes before a download. |
| <a id="icloud-drive"></a>iCloud Drive | No | No captcha | Single shared files only. Folders and photo links do not work. |
| <a id="jumploads"></a>Jumploads | No | One file a day, no captcha | Cannot resume. Folders are debrid only, locked files do not work. |
| <a id="keep2share"></a><a id="keep2share-fileboom-and-tezfiles"></a>Keep2Share | Optional | Picture captcha, half a minute's countdown, waits between files | A sign-in can bring a captcha too, mostly from a new network. |
| <a id="krakenfiles"></a>Krakenfiles | No | Turnstile, 5 GB a day | A profile's file list is debrid only. |
| <a id="mediafire"></a>Mediafire | No | No captcha, up to 15 connections | Folders open. Locked files and ones flagged as malware do not work. |
| <a id="mega"></a>MEGA | No | Limited amount per address, then a wait | Goes before debrid services. To avoid the limit, drag your debrid service above **MEGA** in [the order](accounts.md#order). |
| <a id="mixdrop"></a>Mixdrop | No | Invisible reCAPTCHA v3 | |
| <a id="moddb"></a>ModDB | No | Free download | Needs the [browser check](accounts.md#browser-check). |
| [Nexus Mods](#nexus-mods) | Premium | Debrid only | The login is an API key. A mod link adds all current files of the mod. |
| <a id="nitroflare"></a>Nitroflare | Premium | Debrid only | Sometimes asks for a reCAPTCHA before it takes the login. |
| <a id="onedrive-and-sharepoint"></a>OneDrive and SharePoint | No | No captcha | Folders open. Shares with a password or for certain accounts do not work. |
| <a id="pcloud"></a>pCloud | No | No captcha | Folders open. Locked links need the **Link password**. |
| [Pixeldrain](#pixeldrain) | Optional | 6 GB a day at full speed, then 1 MiB/s | The login is an API key. Lists open, `/d/` links are debrid only. |
| <a id="rapidgator"></a>Rapidgator | Optional | Countdown and Turnstile, waits between files, size limit | Two-factor works, and the row says when it needs a new code. A link to a public folder adds every file in it, subfolders included, also without a login. |
| <a id="sendspace"></a>Sendspace | No | No captcha, hourly or daily limit | Folders are debrid only. Locked files do not work. |
| <a id="smash"></a>Smash | No | No captcha | Locked transfers need the **Link password**. If the sender asks for your email, use the link from Smash's mail. |
| <a id="streamtape"></a>Streamtape | No | No captcha, no wait | |
| <a id="swisstransfer"></a>SwissTransfer | No | No captcha | Locked transfers need the **Link password**. |
| <a id="tezfiles"></a>TezFiles | Optional | Like Keep2Share | Has its own account, separate from Keep2Share. |
| <a id="transferit"></a>transfer.it | No | Limited amount per address, then a wait | Locked transfers need the **Link password**. |
| <a id="transfernow"></a>TransferNow | No | No captcha | Locked transfers need the **Link password**. |
| <a id="turbobit"></a><a id="turbobit-and-hitfile"></a>Turbobit | Optional | Captcha, mostly Turnstile, a countdown, waits between files | The size shows once the download starts. A sign-in can bring a captcha. |
| <a id="uploadhaven"></a>UploadHaven | No | Turnstile and 15 seconds, waits between files | |
| <a id="upstore"></a>Upstore | Optional | Countdown and hCaptcha, waits up to three hours | Files over 2 GB need premium. A sign-in can bring a picture captcha. |
| <a id="vikingfile"></a>VikingFile | No | Turnstile | Paste the `vikingfile.com` link, not one of a mirror site. |
| <a id="webshare"></a>Webshare | Optional | Slower, no captcha | The login needs VIP or credits. Locked files do not work. |
| <a id="wetransfer"></a>WeTransfer | No | No captcha | Locked transfers need the **Link password**. Ones that want your email confirmed do not work. |
| <a id="workupload"></a>Workupload | No | No captcha | Cannot resume. Locked files need the **Link password**, archive links are debrid only. |
| <a id="yandex-disk"></a>Yandex Disk | No | No captcha | Folders open. A file downloaded too often is tried again every hour. |

## XFileSharing hosters {#more-hosters-on-the-xfilesharing-client}

These run the same script. Free downloads have a countdown and a captcha, and locked files need the **Link password**. If a login does not get through, choose **Sign in here** in its row menu.

| Hoster | Account needed? | Without an account | Good to know |
|---|---|---|---|
| APKadmin | Optional | A few seconds, no captcha | Cannot resume. |
| BRupload | Optional | Files up to 1 GB | No size in the link collector. |
| BtaFile | Optional | 45 seconds, no captcha for you | Cannot resume. |
| <a id="clicknupload"></a>Clicknupload | Optional | Countdown and captcha | Links on all its current domains work. |
| Cosmobox | Optional | A minute and reCAPTCHA | Cannot resume. |
| DailyUploads | Optional | Countdown and captcha | |
| Daofile | Optional | Few files are free | Needs the [browser check](accounts.md#browser-check). Cannot resume. |
| DataNodes | Optional | A few seconds and Turnstile | |
| DataVaults | Optional | Countdown and reCAPTCHA | |
| Dosya.co | Optional | A few seconds, no captcha | |
| DownloadWella | Optional | No captcha, no wait | |
| DownUp | Optional | A minute and Turnstile | |
| DUpload | Optional | No captcha, no wait | |
| EliteFile | Optional | Few files are free | Sign-in asks for a reCAPTCHA. |
| Ex-Load | Optional | Countdown and hCaptcha | Some files need premium. Sign-in asks for an hCaptcha. |
| Fast Down | Optional | Half a minute and Turnstile | |
| FastBit | Premium | Debrid only | Sign-in asks for a reCAPTCHA. |
| FastFile | Optional | Everything except videos | |
| File.al | Optional | A minute and reCAPTCHA | Sign-in asks for a reCAPTCHA. |
| Filedot | Optional | Countdown and captcha | No size in the link collector. |
| <a id="filefox-and-hotlinkcc"></a>FileFox | No | hCaptcha and a few minutes | Most files are debrid only. |
| FileQ | Optional | Countdown and Turnstile | |
| FileServe | Optional | Countdown and hCaptcha | |
| <a id="filespace"></a>FileSpace | Optional | Countdown and captcha | |
| FileStore.me | Optional | Countdown and captcha | Not the same as `filestore.to`, which is debrid only. |
| Filextras | Optional | Countdown and captcha | |
| Filezz | Premium | Debrid only | A login that pays per file works too. |
| Florenfile | Optional | 90 seconds and hCaptcha | Needs the [browser check](accounts.md#browser-check). Free downloads cannot resume. |
| Hexload | Optional | Half a minute and Turnstile | Sign-in asks for a Turnstile. |
| Hot4Share | Optional | Many files need premium | No size in the link collector. Free downloads cannot resume. |
| Hotlink.cc | No | One file a day, after a minute | Videos are debrid only. Cannot resume. |
| Isra.cloud | Premium | Debrid only | Premium is called Isra Pass there. |
| <a id="katfile"></a>KatFile | Optional | Half a minute and a captcha, waits between files | Asks for a Turnstile at sign-in, sometimes before a premium download too. |
| ModsBase | Optional | A few seconds, no captcha | |
| RapidRAR | Optional | Countdown and captcha | |
| SakuraFile | Optional | Countdown and reCAPTCHA | Cannot resume. |
| <a id="sendnow"></a>Send.now | No | Daily limit, tried again every hour | Short links (`send.now/d/`) and folders are debrid only. |
| ShareMods | Optional | No captcha | |
| SilkFiles | Optional | Two minutes, files up to 15 MB | No size in the link collector. |
| TeraBytez | Yes | Debrid only | Shows its files to signed-in users only. The link collector shows name and size once you have added your login. |
| UbiqFile | Optional | Everything except videos | |
| Up-4ever | Optional | Countdown and Turnstile | |
| Upload42 | Optional | A minute | |
| <a id="uploadrar"></a>Uploadrar | Optional | Countdown and captcha | |
| Uploady | Optional | Two minutes and hCaptcha, 5 GB a day | Cannot resume. |
| UsersDrive | Optional | Countdown and Turnstile | |
| WetaFiles | Optional | No captcha, no wait | No size and often no name in the link collector. |
| Xubster | Optional | Picture captcha | Bigger files need premium. |

## YetiShare hosters {#hosters-on-yetishare}

Free downloads have a countdown and sometimes a captcha. Locked files do not work.

| Hoster | Account needed? | Without an account | Good to know |
|---|---|---|---|
| ASDocs | Optional | About six minutes countdown | |
| BRFiles | No | Debrid only | |
| Dr-FarFar | No | Debrid only | |
| LoadedFiles | Optional | Countdown | |
| MegaDB | Optional | Countdown | |
| MegaUp | Optional | Countdown | |
| SharePlace | Optional | Countdown | |
| Sharing.wtf | No | Debrid only | |
| WDfiles | No | Debrid only | |

## Video and image hosters {#video-and-image-hosters-on-the-xfilesharing-client}

None of these needs an account or shows a captcha. Player, embed and download links lead to the same file.

| Hosters | Good to know |
|---|---|
| Abstream, CDNPlus, LuluStream, SaveFiles, StreamRuby, StreamWish, Upbolt, Uqload, VidHide, VidMoly, VidSpeed, VOE | The video is a stream, which the program yt-dlp fetches. If the **Components** card under **Settings > Info** lists it as **Not found**, click **Update components** there. |
| DoodStream, mp4upload | The video comes as a file. |
| ImageTwist, Vipr | You get the full picture, not the thumbnail. |

### Kernel Video Sharing sites {#kernel-video-sharing-sites}

Many video sites run on Kernel Video Sharing. KnightLoader takes the best quality from their video pages, without an account. The sites are on the [hoster list](hosters.md).

- Private videos do not work, and neither do videos the site only streams in pieces. Try yt-dlp for those: set the download's **Backend** in its **Properties**.
- 4K Porn, Love4Porn and Pisshamster need the [browser check](accounts.md#browser-check).

## Steps for single hosters {#steps}

For ExtMatrix, Gofile, Nexus Mods and Pixeldrain, you sign in with a key or token instead of your password.

### ddownload {#ddownload}

Your phone app or a [captcha account](captchas.md) has to answer the Turnstile at sign-in. After that KnightLoader stays signed in.

1. Add the login under **Accounts > Hoster account**.
2. If the row says **Needs a code**, open the login and enter the six digits.
3. If it says **Needs a sign-in**, choose **Sign in here** in the row's menu and sign in on ddownload's page.

### ExtMatrix {#extmatrix}

1. Copy the API key from your ExtMatrix account.
2. Under **Accounts > Hoster account**, pick ExtMatrix and paste the key under **API key**.

### Gofile {#gofile}

1. Copy the account token from your profile page on Gofile.
2. Under **Accounts > Hoster account**, pick Gofile and paste the token under **API key**.

It also opens content that is shared with premium accounts only.

### Nexus Mods {#nexus-mods}

1. On Nexus Mods, open the **API access** tab of your account and copy the personal API key.
2. Under **Accounts > Hoster account**, pick Nexus Mods and paste the key under **API key**.

This needs a premium membership. With a free account, leave the key out, so the links go to a debrid service. A key allows 2,500 requests a day and then 100 an hour. After that the download waits.

### Pixeldrain {#pixeldrain}

1. Copy a key from the API keys page on Pixeldrain.
2. Under **Accounts > Hoster account**, pick Pixeldrain and paste the key under **API key**.

With a paid plan, downloads then use as many connections as you have set.

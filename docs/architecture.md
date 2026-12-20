# Architecture

```
                    +------------------------------------------+
  browser --------> |  api      REST + WebSocket + embedded UI  |
  CnL button -----> |  cnl      127.0.0.1:9666                  |
  dropped file ---> |  watch    link lists, .torrent, .nzb      |
                    +--------------------+---------------------+
                                         |
                              +----------v----------+
                              |  app                |  tasks, scheduler,
                              |                     |  packages, retries
                              +----------+----------+
                                         |
              +--------------+-----------+-----------+--------------+
              |              |           |           |              |
        +-----v-----+  +-----v-----+ +---v----+ +----v-----+  +-----v-----+
        | crawler   |  | resolver  | | engine | | extract  |  | checksum  |
        | page ->   |  | direct    | | Gopeed | | zip rar  |  | sfv md5   |
        | files     |  | debrid    | | + rate | | 7z tar   |  | sha crc   |
        |           |  | torrent   | |  limit | | gz xz    |  |           |
        |           |  | yt-dlp    | |  proxy | | bz2 zst  |  |           |
        |           |  | headless  | |        | |          |  |           |
        |           |  | JD        | |        | |          |  |           |
        +-----------+  +-----------+ +--------+ +----------+  +-----------+
```

Every link goes to a resolver, which decides how it is fetched: a debrid
service such as TorBox, a hoster account, the torrent engine, yt-dlp, your own
FTP, SFTP or WebDAV server, MEGA, 1fichier, ddownload, KatFile, Clicknupload, FileSpace, Uploadrar, Send.now, Isra.cloud, DailyUploads, File.al, RapidRAR, FileStore.me, Filextras, UsersDrive, UbiqFile, Filedot, Hexload, Uploady, DataVaults, Ex-Load, FileQ, Up-4ever, FastBit, FastFile, ModsBase, ShareMods, EliteFile, Hot4Share, KenFiles, SubyShare, Upload42, DataNodes, FileKeeper, UploadHive, DL-file, APKadmin, Theuser.cloud, Cosmobox, Cloubix, Filezz, Filoz, BRupload, Dosya.co, FileBlade, FileServe, QtyFiles, RapidCloud, SakuraFile, TransFaze, UploadCloud, Xubster, ASFile.AL, CloudGhost, DownloadAni.me, DownloadWella, DUpload, EZVN, Fast Down, BtaFile, DownUp, TStorage, Filedd, Uploadao, Rarlink, Forafile, Mega4up, TheFilesLocker, SilkFiles, Florenfile, WayShare, Daofile, Novafile, FileFox, Hotlink.cc, Hxfile, Uplod.ir, UpZur, WetaFiles (the last seventy-seven on one XFileSharing client), Pixeldrain, Gofile, Mediafire, Krakenfiles, Workupload, Jumploads, ExtMatrix, VikingFile, Nexus Mods, ModDB, Mixdrop, Streamtape, Sendspace, 4shared, Files.fm, BuzzHeavier, FuckingFast, UploadHaven, MoonDL, Anonfile, Google Drive, Dropbox, OneDrive and SharePoint, WeTransfer, SwissTransfer, transfer.it, TransferNow, Filemail, Yandex Disk, pCloud, iCloud Drive, the Kernel Video Sharing video sites, Rapidgator, Keep2Share, FileBoom, TezFiles, Nitroflare, filer.net, Turbobit, Hitfile, GigaPeta, Upstore, Webshare, Alfafile, IcerBox, FileFactory and twenty-six hosters on one YetiShare client, FileFactory, FileCat and twenty-six hosters on one YetiShare client, such as MegaUp, SharePlace and Fireload, on your premium login, the direct path, or the headless JDownloader as the
catch-all. When more than one service can take the same link, the order on the
Accounts page decides; that includes a magnet link, which a debrid service that
takes torrents can fetch in place of the torrent engine. JDownloader, yt-dlp and the direct download always come
last, because which of them fits depends on the link.

A login KnightLoader signs in with itself is kept from JDownloader, so the
hoster sees one sign-in. When KnightLoader's own client cannot use it, the
login goes back to JDownloader and the hoster's links follow it there, until a
check with KnightLoader's client works again (`internal/ownlogin`). Without a
login, the free downloads of Rapidgator, the Keep2Share family, filer.net,
Turbobit, Hitfile, GigaPeta, Upstore and Webshare go through the same package: the captcha is asked through the phone app and
the captcha accounts, and the countdown and the pause between free downloads
run on the same wait loop as every other hoster wait.

The rate limit lives in a loopback proxy because the embedded engine offers no
hook for one. Everything else is a plain Go package with its own tests.

Built on [Gopeed](https://github.com/GopeedLab/gopeed) (download engine),
[yt-dlp](https://github.com/yt-dlp/yt-dlp) (media),
[JDownloader](https://jdownloader.org/) (hoster catch-all, via its local API),
[Wails](https://github.com/wailsapp/wails) (desktop) and
[React](https://react.dev) with [Tailwind](https://tailwindcss.com).

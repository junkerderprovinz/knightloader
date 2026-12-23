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
        +-----------+  +-----------+ +--------+ +----------+  +-----------+
```

Every link goes to a resolver, which decides how it is fetched: a debrid
service such as TorBox, a hoster account, the torrent engine, yt-dlp, your own
FTP, SFTP or WebDAV server, MEGA, 1fichier, ddownload, KatFile, Clicknupload, FileSpace, Uploadrar, Send.now, Isra.cloud, DailyUploads, File.al, RapidRAR, FileStore.me, Filextras, UsersDrive, UbiqFile, Filedot, Hexload, Uploady, DataVaults, Ex-Load, FileQ, Up-4ever, FastBit, FastFile, ModsBase, ShareMods, EliteFile, Hot4Share, Upload42, DataNodes, APKadmin, Cosmobox, Filezz, BRupload, Dosya.co, FileServe, SakuraFile, Xubster, DownloadWella, DUpload, Fast Down, BtaFile, DownUp, SilkFiles, Florenfile, Daofile, FileFox, Hotlink.cc, WetaFiles (the last forty-eight on one XFileSharing client), Pixeldrain, Gofile, Mediafire, Krakenfiles, Workupload, Jumploads, ExtMatrix, VikingFile, Nexus Mods, ModDB, Mixdrop, Streamtape, Sendspace, 4shared, Files.fm, BuzzHeavier, FuckingFast, UploadHaven, Google Drive, Dropbox, OneDrive and SharePoint, WeTransfer, SwissTransfer, transfer.it, TransferNow, Filemail, Smash, Yandex Disk, pCloud, iCloud Drive, archive.org, the Kernel Video Sharing video sites, Rapidgator, Keep2Share, FileBoom, TezFiles, Nitroflare, filer.net, Turbobit, Hitfile, GigaPeta, Upstore, Webshare, Alfafile, IcerBox, FileFactory, FileCat and five hosters on one YetiShare client, such as MegaUp and SharePlace, on your premium login, or the direct path. A hoster without a client of its
own goes to a debrid service that carries it. When more than one service can take the same link, the order on the
Accounts page decides; that includes a magnet link, which a debrid service that
takes torrents can fetch in place of the torrent engine. yt-dlp and the direct
download always come last, because which of them fits depends on the link.

A hoster login is stored only for a hoster KnightLoader has a client for, and
that client signs in with it (`internal/ownlogin`). Without a login, the free downloads of Rapidgator, the Keep2Share family, filer.net,
Turbobit, Hitfile, GigaPeta, Upstore and Webshare go through the same package: the captcha is asked through the phone app and
the captcha accounts, and the countdown and the pause between free downloads
run on the same wait loop as every other hoster wait.

The rate limit lives in a loopback proxy because the embedded engine offers no
hook for one. Everything else is a plain Go package with its own tests.

Built on [Gopeed](https://github.com/GopeedLab/gopeed) (download engine),
[yt-dlp](https://github.com/yt-dlp/yt-dlp) (media),
[Wails](https://github.com/wailsapp/wails) (desktop) and
[React](https://react.dev) with [Tailwind](https://tailwindcss.com).

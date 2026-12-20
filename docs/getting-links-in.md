# Getting links in

Pasting works, and so does dropping text onto the collector. The text need not
be tidy: a link is found inside a sentence, beside others on one line, and
where a mail client broke it across two lines. Beyond that:

- **[Click'n'Load](clicknload.md)**: a site's own CnL button hands its links
  straight over. Every site addresses `127.0.0.1`, and a container's loopback is
  not the browser's, so when KnightLoader runs on a NAS there are two ways to
  bridge that gap: the [browser extension](browser-tools.md), which catches the
  submission in the page itself and routes it through the relay to whichever
  instance you pick, or the same binary run as a bridge on your desktop
  (`knightloader -bridge http://nas:8749`) for a browser with no extension in it.
- **Watched folder**: drop a `.txt`, a `.magnet` or a JDownloader `.crawljob`
  onto a share and the box picks it up, with its package name, destination and
  archive password. A `.torrent`, a container and an `.nzb` are taken too, and
  go where an upload of the same file would. A file that has been taken is
  renamed to `.done`. Until then a `.torrent`, a container or an `.nzb` carries
  an `.opening` suffix, since JDownloader can take minutes to crawl a
  container, and if the box restarts before it is done, the file is taken
  again. One this instance cannot open stays where it is, and the log says
  why. An `.nzb` left there for want of an account is taken once you add one.
  Point Settings at the folder to switch it on.
- **A page**: paste one with the Page crawler on under Settings, Link
  collector, and the files it links to are staged instead of the page.
- **A container file**: upload a `.txt`, `.dlc`, `.ccf` or `.rsdf`. A link
  list, a DLC, an RSDF and a CCF are read on the spot. One that will not open
  here is handed to the JDownloader backend, which is provisioned on first run
  by default (`KL_PROVISION_JD`). With no backend at all, such a file is
  refused, with the missing backend named as the reason.
- **A Filecrypt or Keeplinks page**: paste it like any other link.
  KnightLoader opens the page itself in the background, and a moment later
  the links behind it arrive in the collector, packaged under the folder's
  name. On Filecrypt it takes the Click'n'Load data where the page has it,
  then the DLC, and only then the single links, one request at a time. A
  captcha on the way comes up in the captcha window and the phone app, and
  your captcha accounts can answer it too, just as they do for a hoster.
  The web interface shows picture, click, reCAPTCHA and hCaptcha captchas.
  A Cloudflare Turnstile shows only in the phone app. For a folder password
  it tries the **Link password** from the add-links form first, then your
  archive password list, and after that it asks in the captcha window, up to
  three times. The password that opens the folder also becomes the archive
  password of its files. Filecrypt often answers anything that is not a
  browser with Cloudflare's browser check. Then the captcha window offers to
  open the page in KnightLoader's own browser, where you get past the check
  and the folder's captcha and password yourself, and KnightLoader reads the
  links from that browser. The phone app cannot show this browser and points
  you to the web interface. A page KnightLoader cannot read goes to the
  JDownloader backend if one is set up: one behind the browser check where
  there is no browser to open it in, one with a captcha it cannot show such
  as Filecrypt's Cutcaptcha, or a layout it does not know. Without a backend
  it is listed under the links that were not added, along with the reason.
- **An `.nzb`**: upload it the same way and it goes to Usenet, see below.
- **A seedbox**: see below.
- **Sonarr and Radarr**: they hand their grabs over as if KnightLoader were
  qBittorrent or SABnzbd. See below.

## Torrents

Paste a magnet link like any other link, or drop a `.torrent` file onto the
collector. A `.torrent` with more than one file opens its file list first, so
you can untick what you do not want.

**File selection** on the Torrents page picks the files when nobody has picked
them by hand: a minimum size, and regular expressions for files to fetch and
files to skip. They are matched against a file's path inside the torrent, the
way "matches pattern" works in a Packagizer rule, so `(?i)sample` catches a
sample folder as well as a sample file. The choice is made when a torrent
starts. For a magnet that is once the swarm has sent its file list; a
`.torrent` opens its file list with the choice already ticked. Whatever you
tick yourself wins, and if the selection would leave nothing, every file is
fetched. A category can have a file selection of its own instead, for example
a music category where the small files are the album. It applies to every
torrent filed there, whether you picked the category or a Packagizer rule did.

**A torrent's files** can be changed after it was added. Once its file list is
known, the torrent's row in the collector and in Downloads opens with the small
triangle in front of its name, the way a package does. Each file then gets a
row of its own with its path inside the torrent, its size, how much of it is
here and a switch. Switching a file on or off while the torrent downloads
changes what it fetches straight away, and nothing already downloaded is
fetched again. At least one file stays on. A magnet shows its files once the
swarm has sent the list, and a finished torrent shows them without switches.
The phone app lists them inside the torrent's card.

**Where a torrent lands**: one with several files gets a folder named after
it, and a single file goes straight into the download's folder. If that name
is already taken there, by a folder, a file or another torrent that is just
starting, the torrent goes into a new folder with `.1`, `.2` and so on after
the name, so two torrents never write into each other's files. A magnet link
can name the torrent differently, or not at all, and the torrent's real name
only comes with its file list. If that name is taken, the magnet is not
downloaded. A torrent that starts again, after a restart or by hand, carries
on where it was. Removing a torrent with its files deletes the files it
downloaded, what KnightLoader unpacked from them, and any folders that end up
empty. Anything else in its folder stays. Removing works the same after a
restart, since the download keeps a magnet's file list once the swarm has sent
it.

**qBittorrent in the background**: KnightLoader fetches qBittorrent and runs
it out of sight, with no window, on `127.0.0.1` behind a login only
KnightLoader knows, the way it runs its JDownloader. The Components card under
Settings, Info shows it with its version. Private trackers let in only the
clients on their list, so qBittorrent stays at the version you pick there.
Until you pick one it runs 5.0.5, the newest. Some private trackers let in only
older clients, OPS for one lists up to 4.5.x, so pick 4.6.7 or 4.5.5 for
those. Neither the automatic update nor "Update components" moves a version you
picked. Picking another version fetches it and
restarts qBittorrent, and if the fetch fails, the one running carries on. The
Linux build and the container take the static build of
[userdocs/qbittorrent-nox-static](https://github.com/userdocs/qbittorrent-nox-static),
the Windows and macOS apps one built for KnightLoader, which every
KnightLoader release carries with its sources, and every download is
checked against the SHA-256 that ships with KnightLoader before it runs.
qBittorrent keeps its settings and torrents in `qbittorrent` in the data
folder. `KL_QBITTORRENT=0` leaves it off, and torrents then fail with that
reason.

Every torrent runs in this qBittorrent, which private trackers know. Their
rows, totals and seeding badges work as before: KnightLoader reads every
torrent it added, tagged `knightloader`, every three seconds. It still decides
where a torrent lands, which files it fetches and when its seeding ends, and
stops it in qBittorrent at your targets. qBittorrent's own ratio limits and
queue stay off. A torrent qBittorrent kept across a restart is taken up where
it is, so nothing is checked or fetched twice. Torrents from a version of
KnightLoader before it ran qBittorrent move over on the first start: a file
that was still downloading loses the `.part` at the end of its name, so
qBittorrent finds the bytes, and a finished torrent is checked piece by piece
first and seeds without being read again.

**Through a debrid service**: when TorBox, Real-Debrid, AllDebrid,
Premiumize.me, Debrid-Link, Linksnappy or Deepbrid ranks above "Torrent engine
(qBittorrent)" on the Accounts page, that service fetches the torrent and the
files come here over HTTP. The file selection counts there as well: Real-Debrid
and Debrid-Link are told which files to fetch, and from the other services only
those files come here. Deepbrid does not list a torrent's files, so it always
sends the whole torrent, and it takes torrents only from a premium account. A
torrent from a private tracker stays with the torrent engine, because its
passkey would go to the service with it. A `.torrent` says whether it is
private. A magnet link counts as private when its own tracker address carries
a passkey, the same test the extra trackers below use.

A service that makes no progress on a torrent for 10 minutes, whether the
torrent waits in its queue or the service is still reading the magnet link,
has the torrent deleted there, and it goes to the next service or the
torrent engine. "Give up on a debrid service after" under Settings,
Torrents sets the minutes, and 0 turns it off. A torrent pinned to the
service is left alone.

**Seeding what a debrid service fetched**: with "Seed what the debrid service
fetched" on under Settings, Torrents, a torrent the service fetched is seeded
once all its files are here, which helps with cross-seeding. Nothing is
downloaded for it. KnightLoader first checks that every file is there at the
size the torrent gives, and for a `.torrent` file every piece as well. A magnet
link carries no pieces, so for a magnet only the sizes are checked. "Seed in"
picks the client. The torrent engine seeds under the seeding targets.
Your own qBittorrent is handed the torrent through its Web UI with the files where they
are, so tools that watch it, such as cross-seed or qui, find it there. It needs
its address, the login and, if you like, a category. qBittorrent is told not to
check the files again, because KnightLoader already has, so it has to reach
them at the same path. When the two run in separate containers that mount the
download folder under different paths, set "Download folder in qBittorrent" to
where qBittorrent sees it, for example `/data/downloads` for a folder
KnightLoader has at `/downloads`. A torrent whose folder is outside the download
folder cannot be mapped that way and is not handed over. "Test connection" logs
in and shows qBittorrent's version. Once qBittorrent has a torrent, KnightLoader
does nothing more with it. A torrent that fails the check, or that qBittorrent
does not take, is not seeded anywhere, and its row says why.

**Cross-seeding** seeds a finished torrent on your other trackers as well,
from the files you already have. Switch it on under Settings, Torrents,
Cross-seeding. For RED and OPS, give your API key and your own announce
address with the passkey. A torrent from one of the two sites differs from its
twin on the other only in a tag, so KnightLoader asks the other site's API for
that twin, at most five times in ten seconds. Other trackers are searched
through Prowlarr or Jackett: add each Torznab feed with its address and API
key, and a result counts only when its files have the same names and sizes.
Each tracker is asked about each torrent once: when the torrent finishes, and
for the torrents already done when you switch cross-seeding on or change a
key. `cross-seed-asked.json` in the data folder remembers every answer, and a
tracker that failed is asked again once its key or address changes. Removing
a task forgets its answers, so a torrent you add again is asked about again. A torrent
with files left out is skipped, since its twin needs every file.

A twin goes into KnightLoader's qBittorrent with its check skipped, tagged
`cross-seed` and filed under the category you set. "Files for the twins" picks
where it seeds from. In place uses your files as they are. Hardlinks and
reflinks go into a folder of each tracker's name in the link folder and need
it on the same drive as the downloads, and KnightLoader refuses a twin across
drives with that reason. Symlinks work across drives. The twins are not tasks.
They seed as long as their task is in the list, whatever the seeding targets
say, and leave qBittorrent with it, their linked files too when the task's
files go. The totals on the overview count only the tasks. "Recent
cross-seeds" lists the last twins that were added, refused or failed, with the
reason, and `cross-seed.jsonl` in the data folder keeps them all. "Test key",
"Test indexer" and "Test daemon" each ask once.

If you run [cross-seed](https://www.cross-seed.org/) yourself, give its address
and API key instead. KnightLoader then hands it each finished torrent through
its webhook and searches nothing itself. The daemon cannot reach
KnightLoader's qBittorrent, so give both a shared folder, one the daemon can
reach as well, and set five of the daemon's options: `torrentDir` to
`torrents` in that folder, `outputDir` to `found` in it, `action` to
`save`, `useClientTorrents` to `false` and `seasonFromEpisodes` to `null`.
cross-seed 6 refuses to start with a torrent folder and no torrent client
otherwise. KnightLoader makes both folders when you save the daemon or test
it, so the daemon finds its torrent folder at its first start. "Test daemon"
checks the API key as well. KnightLoader puts each finished torrent's
`.torrent` into `torrents`, readable by the daemon's user too, and hands the
daemon its info hash. Every 30 seconds it looks into `found`:
a twin with exactly the files of one of your finished torrents goes into
qBittorrent like the twins KnightLoader finds itself, and one that matches
none, such as a partial match, is refused and logged. Either way the file
leaves `found`. Removing a task takes its `.torrent` out of `torrents`.

Without a shared folder, the daemon gets the path of the files instead, so it
has to see your downloads under the same path, and what it finds has to go to
a torrent client of its own. A torrent added by magnet link always goes by its
path, since KnightLoader has no `.torrent` of it.

**Extra trackers** help a torrent with few peers. Type addresses in, or give
the address of a public list such as
[ngosang/trackerslist](https://github.com/ngosang/trackerslist), which is
fetched at most once a day. If a fetch fails, the last good list stays in use.
A `.torrent` marked private never gets them. A magnet link cannot say it is
private before its metadata arrives, and by then its trackers are set, so a
magnet whose own tracker address carries a passkey counts as private too. A
private tracker that knows its members by their IP address instead of a
passkey cannot be told apart this way: leave the extra trackers empty if you
take magnet links from one.

**Banned trackers** keep a torrent out. One that announces to a banned host is
rejected with the reason, next to the links the link filter rejects, and a ban
added later still stops it from starting. Restoring it lets it past the line
that caught it, not past one added afterwards. It is refused rather than
stripped of that tracker: the rest of the torrent would still announce the same
info hash, and a private torrent without its tracker finds no peers.

**Network interface** under Settings, Torrents ties qBittorrent to one
interface, such as `wg0` or `tun0` from a VPN, through its own "Network
interface" setting. Peers, trackers and the DHT then use that interface only,
and while it is missing or down qBittorrent sends and receives nothing and the
torrents wait. The list offers the interfaces the system has, with their
addresses, and "Any interface", which is the default. A change applies to
running torrents at once. On Windows qBittorrent knows an interface by its
adapter's internal name, such as `ethernet_32769`, so KnightLoader looks the
name from the list up in qBittorrent's own list. An interface qBittorrent
does not list keeps the torrents waiting rather than leaving by another one.
Torrents a debrid service fetches are not affected: they come over HTTP from
the service.

The VPN that KnightLoader connects itself runs inside KnightLoader, where
qBittorrent cannot reach it on its own. While torrents go through it,
qBittorrent connects through a SOCKS5 proxy that KnightLoader runs on
`127.0.0.1` with a login of its own, and the proxy sends everything into the
tunnel. Trackers, peers, web seeds and UDP trackers all go that way, host
names included. qBittorrent is tied to loopback, so nothing can leave by
another way, and the DHT, uTP, local peer discovery and port mapping are off.
The DHT would look up its first nodes with the system's name servers, outside
the tunnel. While the tunnel is down the proxy refuses and the torrents wait.
Torrents only connect outwards that way, so peers cannot connect to you and a
port the provider forwards does not reach torrents
([#112](https://github.com/junkerderprovinz/knightloader/issues/112) brought
forwarded ports to the torrents of earlier versions). For ratio on private
trackers, a VPN container of your own or your own qBittorrent works better.

## Usenet

An `.nzb` is fetched from your own Usenet servers, or by a debrid service that
has Usenet access: TorBox, Premiumize.me or Deepbrid. Which goes first is the
order of their rows under Accounts, Download priority order. Your own servers
rank first until you move them.

### Your own Usenet servers

Add your provider's server under Accounts, Usenet servers: the address, the
port, whether to use TLS, your username and password, and how many connections
your plan allows. Test, in the form and in the row's menu, logs in and asks
the server for an article, so a wrong password shows up before the first
download. The
password is stored encrypted on the instance and never shown again.

Each file of the `.nzb` becomes a download of its own in the release's package
straight away. Its articles are fetched over all connections at once and
written into place, so the file grows from the middle as well as from the
start, and a `.klpart` file with a `.segments` map beside it records which
articles are already there. A paused or interrupted download, a restart
included, asks only for the rest. The speed limit counts these downloads like
any other.

Servers on level 0 are asked first. When one says it does not have an article,
the next server on the same level is asked, then the servers on level 1, and
so on, which is how a block account fills the gaps of the main one. An article
that arrives damaged is fetched again from the same server a few times before
the next one is asked. A server marked optional is skipped while it cannot be
reached; for any other server the article waits and is asked for again, since
that server might have it. A server with a retention in days is not asked for
older articles.

When some articles are on none of your servers and the release comes with
par2 files, the file is finished with gaps where those articles belong, and the
par2 check below fills them in. Without par2 files the release goes to the next
account in the priority order, TorBox, Premiumize.me or Deepbrid, if you have
one. Files your servers have already finished stay where they are and are not
fetched again. The other downloads from your servers are removed, and the
service fetches those files instead. Without such an account the file fails,
and the error names how many articles are missing.

### Checking and repairing with par2

Once every file of a release is here, KnightLoader checks it against its par2
files. A file posted under a random or a wrong name is recognised by its
content and renamed to the name the par2 set gives it. A file whose articles
all arrived intact is not read again; the others are checked block by block.
Until the release has passed, the list shows its files as Verifying or
Repairing, Sonarr sees the same, and nothing of the release is unpacked or
moved out of the working folder.

The par2 recovery files of a release are listed but switched off, with a note
that they load only when needed, and they do not count as unfinished. When the
check finds damaged blocks, just enough of them are switched on and downloaded
to rebuild those blocks, and the repair writes them back into the files. A
file whose download failed, for example because a server stayed unreachable,
is rebuilt too when the recovery files hold enough, and its row then counts as
done. A repair uses half of the processor cores and at most 256 MB of memory
at a time.

When more blocks are damaged than all the recovery files of the release can
rebuild, the release goes to the next account, or fails with both numbers in
the error. Once the par2 index is here this shows while the files are still
downloading, and the rest of the release is not fetched for nothing.

### Through TorBox, Premiumize.me or Deepbrid

Add the account under Accounts; there is nothing else to set up. TorBox goes
before Premiumize.me, and Premiumize.me before Deepbrid, unless you move them.
The next account also takes over
when TorBox turns the file down or is not taking new ones for the moment. The
service downloads the articles, repairs and unpacks them, and hands back
ordinary files, which then download into the package's folder like any other
link. A release that unpacks into folders keeps them, so a subtitle in
`Subs/` lands in `Subs/` inside the package's folder. An `.nzb` can come from
the upload button, the watched folder, or Sonarr and Radarr, and may be up to
64 MB, which covers a release of about 450 GB.

TorBox takes at most 60 NZBs an hour per API key. When it is at that limit or
says it is busy, the next `.nzb` goes to your Premiumize.me account if you
have one, and otherwise waits and goes out once TorBox takes files again, so
nothing fails for being one too many. An `.nzb` also waits when Premiumize.me
says the account has used up its fair-use points or already runs as many
transfers as it may. A download TorBox queues because every slot of the
account is taken is followed until it starts. An account whose plan does not
include Usenet is passed over for an hour once it has said so. With no
account that can take it, a real `.nzb` is refused, with that as the reason.
A DDL indexer's "nzb" that is really a list of links is read for its links
either way.

Deepbrid reads an `.nzb` the moment it gets it and serves the files straight
out of the release's archives, so they start downloading at once. A file it
cannot serve that way, from an archive that is missing volumes, packed with
compression or locked with a password it does not have, is left out, and the
log names it. Deepbrid takes an `.nzb` only from a premium account. When it
takes your server for a proxy or a VPN, the `.nzb` goes to the next account,
and Deepbrid's support can allow the account. An `.nzb` you had uploaded to
Deepbrid yourself stays there after the download. KnightLoader deletes only
what it uploaded.

While an `.nzb` waits for an account or is being fetched by a service, the
status strip counts it under Usenet. One the service gives up on is listed
with the links that were not added, together with the service's reason.

### Searching your indexers

KnightLoader can search your Newznab indexers itself, so you do not have to
open the indexer's site to find an `.nzb`. Add each one under Accounts, Usenet
indexers: a name, the API address and your API key. The address is the one
Sonarr asks for, such as `https://api.nzbgeek.info`, and `/api` is added when
it is missing. A feed from Prowlarr works too, with the address Prowlarr shows
for it, such as `http://prowlarr:9696/1/api`. The key is stored encrypted on
the instance and never shown again, and it stays with the address it was saved
for: change the address and you enter the key again. "Test indexer" asks the
indexer what it can do, which checks the address and the key with one call.

With at least one indexer switched on, the link collector's card has a
**Search indexers** button, and the Add links screen of the phone app has the
same search. It asks every switched-on indexer at once, each for at most 15
seconds, and lists what they found newest first, with the indexer, the size,
the date and, where the indexer counts them, the grabs. TV and Movies use the
indexers' TV and movie search, Music and Books their standard categories. An
indexer that does not answer or refuses the search is named above the results
with its reason, and the others' results are shown all the same.

**Add** fetches the result's `.nzb` from the indexer and hands it on like an
uploaded one: to your own Usenet servers or the first debrid account that
takes it, with the package name from the add form. The links of the results
carry your API key, so they never leave the instance. The browser and the app
only see an id, which stays valid for an hour; after that, search again.

## Seedboxes (FTP, SFTP, WebDAV)

A seedbox is a rented server that downloads torrents for you, and KnightLoader
fetches the finished files from it. Paste an `ftp://`, `ftps://`, `sftp://`,
`webdav://` or `webdavs://` link and the file is staged, named and sized before
it starts. Any other server you reach over FTP, SFTP or WebDAV, a NAS for
example, works the same way.

**Credentials live in Accounts, never in the link.** Open **Add a seedbox** on the
**Seedboxes** card of the Accounts page and enter the seedbox's **hostname**,
for example `seedbox.example.net`, with the username and password. A pasted link
is looked up by that name, so a login stored under anything else is never found.
If you paste a whole link into the field, only the hostname is kept. A password
written into a URL is refused rather than quietly stripped, because it would be
saved to the task list in plain text. KnightLoader logs in only when it
downloads, so a wrong password shows up on that download and not when you save
the login.

**A stored password crosses the internet only encrypted.** For a seedbox outside
your local network, an `ftp://` link with a stored login is fetched over FTPS,
and a plain `webdav://` link with a stored login is refused. Use `webdavs://`
instead. On your local network and on this machine, plain FTP and WebDAV work
as before, and an anonymous FTP login needs no encryption anywhere.

A plain `https://` link is claimed as WebDAV only when an account exists for that
exact host, so no ordinary download is ever taken over. Public FTP archives need
no account at all.

A link to a **folder** stages one task per file inside it, subfolders included,
the way a torrent's file list does. Paused downloads continue where they stopped:
FTP restarts at an offset with `REST`, SFTP reads at an offset directly, and
WebDAV uses HTTP byte ranges. A server that cannot do it says so and the download
fails loudly instead of quietly writing a corrupt file.

The first time an SFTP server is seen, its host key is written to
`known_hosts` in the data directory and has to match on every connection after
that, the same rule `ssh` follows once you have answered its prompt.

## MEGA

A `mega.nz` file or folder link needs no account and no JDownloader.
KnightLoader asks MEGA for the file, decrypts it as it arrives and checks it
against the checksum in the link's key before keeping it. A file that fails the
check is deleted, and the next try starts over. A folder link stages one task per file,
named and sized, and each subfolder becomes a package of its own. The older
`#!` and `#F!` links and `mega.co.nz` work too.

Without an account, MEGA allows each address a limited amount of downloading.
Once that is used up, the download waits as long as MEGA says and then carries
on where it stopped, sooner if a reconnect is set up and brings a new address.
A debrid service that carries MEGA has no such limit: drag it above **MEGA** on
the priority card on the Accounts page to use it first. A MEGA login in
JDownloader goes first anyway. With **Allow free downloads** off, a MEGA link
waits for one of those, since MEGA's own client downloads for free.

## 1fichier

A free `1fichier.com` link needs no JDownloader either, and neither do the
other domains 1fichier answers under, such as `dl4free.com` or `megadl.fr`.
KnightLoader reads the file page, so the link collector shows the name, the
size and whether the file is still there, and it fetches the file over one
connection, which is all a free download gets.

Between two free downloads 1fichier makes each address wait, often for an hour
or more. The task keeps running through that wait and its row shows the time
left, and once it is over the file starts by itself. Pausing or removing the
task calls the wait off. When 1fichier is holding back free downloads as a
whole, KnightLoader asks again every five minutes, five times, before it
gives up. A link protected by a password needs the download password set on it,
which goes into 1fichier's password field. A folder link goes to
JDownloader.

A debrid service that carries 1fichier and a 1fichier login in JDownloader
have no such waits, so both go first. With **Allow free downloads** off, a
1fichier link waits for one of them.

## When KnightLoader cannot use a login

Rapidgator, Keep2Share, FileBoom, TezFiles, Nitroflare, filer.net, Turbobit,
Hitfile, GigaPeta, Upstore, Webshare, Alfafile, IcerBox, FileFactory, FileCat,
ddownload, KatFile, Clicknupload, FileSpace and Uploadrar logins stay with
KnightLoader. When its own client cannot use one of them, because the hoster
answers in a way the client does not understand or keeps failing three times
in a row without saying why, the login goes back to JDownloader, which signs in
through its own plugin. The login's row then shows what JDownloader says about it, with a note that JDownloader
has taken over, and the hoster's links go to JDownloader again. A download
that was on its way moves on to the next backend on the priority card instead
of failing, and its row says why.

A hoster that turns the login down, for a wrong password for instance, keeps
the login with KnightLoader and shows it on the row. JDownloader would be
turned down too, and a hoster blocks an address that keeps trying. A hoster
that cannot be reached at all changes nothing either.

While JDownloader has the login, KnightLoader's free client for the hoster
stands aside too, so the links go out on the login rather than for free.

To give KnightLoader another try, save the login again or switch it off and on.
KnightLoader checks it once more and takes it back if its client works with it.

## When a hoster asks for a browser check

Some hosters sit behind Cloudflare or DDoS-Guard, which at times answer with
a browser check ("Just a moment...") that only a browser running the page's
scripts can pass. For the hosters that are known to do this, such as
Florenfile, WayShare, Daofile, ModDB and some Kernel Video Sharing sites,
KnightLoader then opens the page in its own browser in the background, lets
the check run there and reads that hoster's pages through the browser for
the next half hour. Nothing shows in the web interface, and the downloads,
captchas and logins run as they do for any other hoster. The browser is the
one behind **Sign in here** (see
[Sites signed in through the browser](#sites-signed-in-through-the-browser)),
with a profile of its own for the hosters. Where there is none, the check is
not tried.

KnightLoader leaves a check alone when it wants a person to tick a box, or
when the hoster is not one it reads through its browser. The download then
moves on to the next backend on the priority card, such as JDownloader
or a debrid service that carries the hoster, and its row says that the hoster
asked for a browser check. If no other backend can take the link, the
download fails with that message. A stored login stays where it is, since the
check says nothing about it.

## Sites signed in through the browser

Some sites only show yt-dlp a post or a video when you are signed in, and
they do not take a user name and password from a program: Patreon wants a
captcha and a code it mails you. So KnightLoader borrows the sign-in of your
own browser instead.

This works for Patreon, YouTube, Twitch and Vimeo. Add the site under **Hoster accounts** like any account:
click **Add an account** on the card and pick it from the list, where it shows its
domain under its name. Its window opens right away. Sign in to the site in
your browser as you always do, and KnightLoader picks the sign-in up by
itself, a sign-in from before included. The row then says who you are signed
in as and where the sign-in came from, such as "from Firefox
(default-release)" or "from the browser extension". Without a sign-in it says
"Not signed in" and what to do. A site you have not added stays out of it.
An install that had a Patreon or YouTube sign-in before keeps those rows.

Where it comes from depends on where KnightLoader runs:

- **The desktop app, or KnightLoader outside a container,** reads the
  sign-in from the browsers on the same computer. Signing out of the site in
  that browser signs KnightLoader out too. A few browsers keep their cookies
  where no other program can read them, Chrome on Windows for one. The hoster
  card names those, and the KnightLoader browser extension in that browser
  passes the sign-in on instead.
- **The container** has no browser of its own, so the extension in the
  browser you use passes the sign-in on. Once the extension has joined your
  group, its popup and settings page ask once to let it read the cookies of
  the sites you added. Click **Allow**, and again when you add another site. If taking over downloads or finding
  media is already on, it has that access and asks nothing. From then on the
  extension hands a new sign-in over whenever you sign in, and tells
  KnightLoader when you sign out. Private windows are never read. Signed in
  inside a Firefox container? That works too: the extension reads the
  container that is signed in. **Pass my sign-ins to KnightLoader** in the
  extension's settings turns it off again.

In both places, **Sign in here** in the site's window or its row menu signs
you in inside KnightLoader itself, with no extension and no browser of yours
signed in. It opens the login page in a browser KnightLoader runs and shows
it live in the window. In the container that is the image's own Chromium. The
desktop app runs a Chromium-based browser installed on the computer, with a
profile of its own that never touches the profile you browse with: Microsoft
Edge on Windows, and on macOS and Linux the first of Google Chrome, Microsoft
Edge, Brave and Chromium it finds. Without any of them the button says so.
Click and type in it as you would anywhere, Tab, Enter and umlauts included,
and choose **Done** once you are signed in. KnightLoader keeps the session
that browser holds, never what you typed, and the row says "from
KnightLoader's sign-in browser". A sign-in there also takes back a
**Remove**, and signing out of the site in that window signs KnightLoader out
too. The window opens only the site and the pages it signs you in with, such
as Google, Apple or Facebook for Patreon, and never an address in your own
network. It closes after five minutes without input. Google sometimes turns a
browser away that it does not know. The window then says so, and YouTube's
sign-in works through the extension.

Patreon's session goes along with every Patreon link, because Patreon lists
and plays posts only for a signed-in account. The others' do not. These sites
flag accounts that download a lot while signed in, so their links load
without your session first. Only a video that asks for a sign-in (members
only, age-restricted, private, or "confirm you're not a bot") is tried once
more with it, right away.

Want KnightLoader off a site but stay signed in in your browser? Choose
**Remove** in the site's row menu, the same as for any account. KnightLoader
forgets the sign-in, drops the row, leaves your browser alone and stops
reading the browser's sign-in for that site, even when a download asks for
one. To use the site again, add it once more, and the browser's sign-in
counts again at once.

A session runs out after a while. The row then says so, and a download that
fails on that site because it wants a signed-in account, a membership or a
passed bot check offers **Sign in to Patreon** (or **Sign in again**). Sign in on the site, and the
download starts again once KnightLoader has the new sign-in. If it still says
members only after that, the account itself does not have the membership.

The session is used only by yt-dlp for that site's links. It never shows up
in the settings, a log or the diagnostics bundle.

Your sessions are yours, so they only go along with links that you added
yourself: signed in to KnightLoader, through an API token with the admin
right, or with the browser extension. A link from a token that may only add
and read (a friend's, an automation's), from the phone app, from a
[subscription](subscriptions.md) or from the watch folder is fetched as
anybody would see it. That way nobody who can only add links gets at what
your accounts open.

## Other sites that want you signed in

In the desktop app and outside a container, this works for every site yt-dlp
downloads from, not only the sites you added. When a download fails because
the site wants you signed in (a private or age-restricted video, a members'
post, a login page), KnightLoader looks for that site's cookies in the
browsers on the same computer. If one of them looks signed in, the download is
tried once more with those cookies, right away, as long as you added the link
yourself (see above). Nothing is stored, and the log names the browser the
session came from. In a container, a link that the
extension sends from a page brings that page's cookies along instead.

## Rapidgator

With your Rapidgator premium login saved under **Hoster accounts** on the
Accounts page, a Rapidgator link needs no JDownloader. KnightLoader signs in
through Rapidgator's own API, asks it for the download link and fetches the
file over up to five connections, one for a small file. The domains
`rapidgator.net`, `rg.to` and `rapidgator.asia` all work, and the login may be
saved under any of them. The login stays with KnightLoader and is not handed to
JDownloader, so Rapidgator sees one sign-in for the account rather than two.
The login's row shows what Rapidgator says about it: premium or free, when the
plan runs out and how much traffic is left.

An account with two-factor sign-in works too. When you save the login,
Rapidgator asks for the code, and the window shows one more field for the six
digits from your authenticator app. KnightLoader signs in with the code once
and never stores it. It keeps the session for as long as Rapidgator accepts
it, rather than signing in again every 45 minutes as it does for a login
without a second factor. The session is sealed in the same encrypted store as
your passwords, so it survives a restart of KnightLoader, and it is forgotten
when you remove the login or change its password. Once Rapidgator ends the
session, the login's row and the overview ask for a new code, and Rapidgator
links go to the next backend until you enter one. KnightLoader
never retries the password on its own meanwhile, since Rapidgator locks
accounts that keep trying.

The link collector names every Rapidgator link as soon as it arrives, with its
size and whether it is still online. With the login it asks the API, which
knows the size to the byte. Without one it reads the public file page, which
rounds the size.

A download fails with a clear reason when Rapidgator turns the login down, when
the account has no premium, when its traffic has run out or does not cover the
file, and when the file is gone. Once the traffic has run out, Rapidgator links
go to the next backend on the priority card for an hour, and then the login is
tried again. When Rapidgator asks for a pause
between sign-ins, the task waits five minutes and shows it.

Against a debrid service that carries Rapidgator, the login's row on the
priority card decides which goes first.

Without a premium login a Rapidgator link downloads for free, still without
JDownloader. KnightLoader opens the file page, sits out the countdown it
starts, which shows on the task, and then asks for the Cloudflare Turnstile
captcha on Rapidgator's captcha page. The phone app or one of your captcha
accounts can answer it, since a Turnstile captcha only runs on Rapidgator's
own address. The file then comes over one connection. When Rapidgator makes
the address wait between free downloads, the task keeps running, shows the
time left and starts again once it is over. A file too large for a free
download, or one kept for premium accounts, fails with that reason. The free
client ranks below every debrid service and above JDownloader's free mode, and
with **Allow free downloads** off a Rapidgator link waits for a login or a
debrid service.

## Keep2Share, FileBoom and TezFiles

Keep2Share, FileBoom and TezFiles are three sites on one API, and each keeps
its own accounts. With your premium login for one of them saved under
**Hoster accounts** on the Accounts page, that site's links need no
JDownloader. KnightLoader signs in through the site's own API, asks it for the
download link and fetches the file over up to ten connections. Keep2Share
links work under `k2s.cc`, `keep2share.cc`, `keep2s.cc`, `k2share.cc` and
`keep2.cc`, FileBoom links under `fileboom.me` and `fboom.me`, and TezFiles
links under `tezfiles.com` and `publish2.me`. The login may be saved under any
of a site's domains. It stays with KnightLoader and is not handed to
JDownloader, so the site sees one sign-in for the account. KnightLoader keeps
the session for as long as the site accepts it, because signing in too often
makes the site ask for a captcha. The login's row shows what the site says
about it: premium or free, when the plan runs out and how much traffic is left
for today.

The link collector names every link of these sites as soon as it arrives, with
its size to the byte and whether it is still online, with or without a login.
A whole paste goes out as one question.

A download fails with a clear reason when the site turns the login down, when
the account has no premium, when today's traffic or download limit is used up,
when only some accounts may fetch the file, such as a private one, and when the
file is gone or blocked. Once the traffic is used up, that site's links go to
the next backend on the priority card for an hour, and then the login is tried
again. When the site has counted too many sign-ins, the task waits half an
hour and shows it.

Now and then a site asks for a captcha at sign-in, mostly from a new network.
KnightLoader cannot answer it, and the login's row says so. Sign in to the site
once in a browser on the same network and solve the captcha there, then switch
the login off and on again.

Against a debrid service that carries the site, the login's row on the
priority card decides which goes first.

Without a premium login a link of these sites downloads for free through the
same API. The site shows an image captcha, which the phone app or one of your
captcha accounts can answer, then makes the download wait, mostly half a
minute, and the task shows the time left. The file comes over one connection.
When the site makes the address wait between free downloads, the task sits
that out as well. A file only premium accounts may download, or one too large
for a free download, fails with that reason. The free client ranks below every
debrid service and above JDownloader's free mode.

## Nitroflare

With your Nitroflare premium login saved under **Hoster accounts**, a
Nitroflare link needs no JDownloader. KnightLoader asks Nitroflare's own API
for the download link and fetches the file over as many connections as you
have set, since Nitroflare puts no limit on a premium download. Links under
`nitroflare.com`, `nitroflare.net` and `nitro.download` all work, and the login
may be saved under any of them. The login stays with KnightLoader and is not
handed to JDownloader. Nitroflare's API keeps no session and wants the email
address and password with every call. They go over HTTPS, and KnightLoader
keeps them out of its logs and error messages. The login's row shows what
Nitroflare says about it: premium or free, when the plan runs out and how much
traffic is left.

The link collector names every Nitroflare link as soon as it arrives, with its
size and whether it is still online, with or without a login.

A download fails with a clear reason when Nitroflare turns the login down, when
the account has no premium, when its traffic has run out and when the file is
gone. Once the traffic has run out, Nitroflare links go to the next backend on
the priority card for an hour, and then the login is tried again.

Nitroflare's API sometimes asks for a captcha before it takes a login.
KnightLoader cannot answer it, and the login's row and the failed download say
so. Open `https://nitroflare.com/api/v2/solveCaptcha?user=` followed by the
account's email address in a browser, solve the captcha there, then switch the
login off and on again.

Free Nitroflare links stay with JDownloader, which waits out Nitroflare's
countdown and answers its captcha. Against a debrid service that carries
Nitroflare, the login's row on the priority card decides which goes first.

## filer.net

With your filer.net premium login saved under **Hoster accounts**, a
`filer.net/get/…` link needs no JDownloader. KnightLoader asks filer.net's own
API for the download link and fetches the file over one connection, as
JDownloader does for filer.net. The login stays with KnightLoader and is not
handed to JDownloader. filer.net's API keeps no session and takes the email
address and password with every call, over HTTPS. The login's row shows what
filer.net says about it: premium or free, when the plan runs out and how much
traffic is left.

The link collector names every filer.net link as soon as it arrives, with its
size to the byte and whether it is still online, with or without a login. A
whole paste goes out as one question.

A download fails with a clear reason when filer.net turns the login down, when
the account has no premium, when its traffic has run out or does not cover the
file, when the file sits in a folder locked with a password and when the file
is gone. Once the traffic has run out, filer.net links go to the next backend
on the priority card for an hour, and then the login is tried again. A folder
link goes to JDownloader.

Without a premium login a filer.net link downloads for free, the way
filer.net's own download page does it: an hCaptcha, which the phone app or one
of your captcha accounts can answer, then the wait filer.net sets, shown on the
task, then the file over one connection. When filer.net lets an address have
only so many free downloads an hour, the task waits out the hour. The free
client ranks below every debrid service and above JDownloader's free mode.

## Turbobit and Hitfile

Turbobit and Hitfile belong to one company and run the same website, but each
keeps its own accounts. With your premium login for one of them saved under
**Hoster accounts** on the Accounts page, that site's links need no
JDownloader. KnightLoader signs in the way the site's own pages do, asks for
the download link and fetches the file over as many connections as you have
set. Turbobit links work under `turbobit.net`, `turbobit.cc`, `turb.to`,
`turb.cc`, `turb.pw`, `turbo.to`, `trbt.cc`, `trbbt.net`, `turbobif.com`,
`torbobit.net`, `tourbobit.net` and `wayupload.com`, Hitfile links under
`hitfile.net`, `hil.to`, `hitf.to`, `hitf.cc`, `htfl.net`, `htfl.to` and
`htfl.cc`. The login stays with KnightLoader and is not handed to
JDownloader. KnightLoader keeps the session for as long as the site accepts
it, because signing in too often makes the site ask for a captcha. When it
does, the phone app or one of your captcha accounts can answer it. The
login's row shows what the site says about it: premium or free, when the plan
runs out and how much of today's traffic is left.

The link collector names every link of these sites as soon as it arrives and
says whether it is still online, with or without a login. A whole paste goes
out as one question. The site's link checker names no size, so the size shows
once the download starts.

A download fails with a clear reason when the site turns the login down, when
the account has no premium, when today's or this month's traffic is used up
or does not cover the file, when the site has blocked premium on the account
for now, and when the file is gone. Once the traffic is used up, that site's
links go to the next backend on the priority card until the site says the
traffic is back, or for an hour when it does not say.

Without a premium login a link of these sites downloads for free, the way the
site's free download page does it: a captcha, mostly Cloudflare Turnstile,
which the phone app or one of your captcha accounts can answer, then the
countdown the site sets, shown on the task, then the file over one
connection. When the site makes the address wait between free downloads, the
task keeps running, shows the time left and starts again once it is over. A
wait of more than three hours fails the download, which is tried again once
the wait is over. A file only premium accounts may download fails with that
reason. The free client ranks below every debrid service and above
JDownloader's free mode.

Fikper logins still go to JDownloader. Fikper's API did not answer while
KnightLoader's client was being written.

## GigaPeta

A `gigapeta.com/dl/…` link needs no JDownloader. GigaPeta has no API, so
KnightLoader reads its pages the way a browser does. The link collector shows
the name, the size and whether the file is still there.

With your GigaPeta premium login saved under **Hoster accounts**, KnightLoader
signs in itself, keeps the session and downloads over up to six connections.
The login is not handed to JDownloader, and its row shows whether GigaPeta
calls the account premium and when the plan runs out.

Without a premium login the download is free: GigaPeta shows a picture with
six digits, which the phone app or one of your captcha accounts can read, and
then the file comes over one connection. When GigaPeta makes an address wait
before its next free download, or takes only one free download at a time, the
task waits with the time on its row and then tries again. A file GigaPeta
hands out to signed-in users only waits for a login or a debrid service.

## Upstore

An `upstore.net/…` link needs no JDownloader, and neither does one on
`upsto.re`. Upstore has no API, so KnightLoader goes through its pages as a
browser does, and the link collector shows the name, the size and whether
the file is still there.

With your Upstore premium login saved under **Hoster accounts**, KnightLoader
signs in itself and the login does not go to JDownloader. When Upstore asks
for the picture captcha of its sign-in form, the phone app or one of your
captcha accounts can answer it. The login's row shows premium or free, when
the plan runs out and how much of the daily traffic is left. A premium
download opens as many connections as the task allows. Once the daily traffic
is used up, Upstore links go to the next backend on the priority card for an
hour, and then the login is tried again.

Without a premium login the download is free and slow: KnightLoader accepts
Upstore's terms as its download page asks, sits out the countdown with the
time on the task's row, and then asks for an hCaptcha through the phone app or
your captcha accounts. The file comes over one connection. When Upstore makes
an address wait between free downloads, the task waits that long, up to three
hours. A file Upstore keeps for premium accounts, such as one larger than
2 GB, waits for a premium login or a debrid service.

## Webshare

A `webshare.cz` link needs no JDownloader, with or without a login. Links
written as `webshare.cz/#/file/…`, `webshare.cz/file/…` and the short form
all work. KnightLoader asks Webshare's own API, the one its website runs on,
so the link collector names every Webshare link with its size and whether it
is still there as soon as it arrives.

With your Webshare login saved under **Hoster accounts**, KnightLoader signs
in itself, the same way Webshare's website does, and keeps the session, so a
restart needs no new sign-in. The login stays with KnightLoader and is not
handed to JDownloader. Its row shows the VIP time left, or the credits of an
account without VIP, which Webshare also downloads at full speed. Without VIP
or credits the login does not take the links.

Without a login a Webshare link downloads for free through the same API, over
one connection and at the speed Webshare gives free downloads. The free client
ranks below every debrid service and above JDownloader's free mode. A file
locked with a password fails with that reason, and a deleted file fails as
gone.

## Alfafile

With your Alfafile premium login saved under **Hoster accounts**, an
`alfafile.net/file/…` link needs no JDownloader. KnightLoader signs in through
Alfafile's own API, asks it for the download link and fetches the file over up
to five connections, as JDownloader does on a premium account. The login stays
with KnightLoader and is not handed to JDownloader. Its row shows premium or
free, when the plan runs out and how much traffic is left.

The link collector names Alfafile links through Alfafile's own link checker,
with or without a login, fifty links to a question.

A download fails with a clear reason when Alfafile turns the login down, when
the account has no premium, when its traffic does not cover the file and when
the file is gone. Once the traffic has run out, Alfafile links go to the next
backend on the priority card for an hour, and then the login is tried again.
Alfafile's API serves premium accounts only, so free Alfafile links stay with
JDownloader.

## IcerBox

With your IcerBox premium login saved under **Hoster accounts**, an
`icerbox.com` link needs no JDownloader. KnightLoader signs in through the API
IcerBox's website runs on, asks it for a download ticket and fetches the file.
The login stays with KnightLoader and is not handed to JDownloader. Its row
shows premium or free, when the plan runs out and how much traffic is left for
the day.

The link collector names every IcerBox link with its size and whether it is
still there, with or without a login.

IcerBox asks for a reCAPTCHA at sign-in and sometimes before a download. The
phone app or one of your captcha accounts can answer it. A download fails with
a clear reason when IcerBox turns the login down, when the account has no
premium, when its traffic does not cover the file and when the file is gone.
IcerBox gives files to premium accounts only, so without a login an IcerBox
link waits for a debrid service or for JDownloader.

## FileFactory

A `filefactory.com/file/…` link needs no JDownloader. KnightLoader reads the
file page for the name and the size, asks FileFactory's download API for the
link and fetches the file. The link collector names every FileFactory link as
soon as it arrives and marks the ones that are gone. Links from before
FileFactory's relaunch, with twelve-character ids, are all gone.

With your FileFactory premium login saved under **Hoster accounts**, the
download skips the countdown and goes over as many connections as you
have set.
The login stays with KnightLoader and is not handed to JDownloader. The
login's row shows what FileFactory says about it: premium or free and when the
plan runs out.

Without a premium login the download is free, the way FileFactory's own page
does it: a countdown of about two minutes, shown on the task, then the file
over one connection. FileFactory asks no captcha for it. When FileFactory has
had enough downloads from your address, the task waits an hour. A file
FileFactory keeps for premium accounts and a file locked with a password fail
with that reason. The free client ranks below every debrid service and above
JDownloader's free mode.

## FileCat

A `filecat.net/f/…` link needs no JDownloader. KnightLoader asks FileCat's API
for the name, the size and whether the file is still there, so the link
collector shows them right away.

With your FileCat premium login saved under **Hoster accounts**, KnightLoader
signs in itself with the email address and password, keeps the session and
downloads over as many connections as the task allows. The login is not
handed to JDownloader, and its row shows whether FileCat calls the account
premium and when the plan runs out.

Without a premium login the download is free: FileCat counts down with the
time on the task's row, then asks for a reCAPTCHA through the phone app or
your captcha accounts, and the file comes over one connection. When FileCat
turns a free download down over its daily limit, the task waits a quarter of
an hour and asks again, up to three times, and after that KnightLoader tries
again later. A file FileCat keeps for premium accounts waits for a premium
login or a debrid service.

## ddownload

A `ddownload.com` or `ddl.to` link needs no JDownloader. KnightLoader reads
the file page, so the link collector shows the name, the size and whether the
file is still there, and it fetches the file over one connection, which is all
ddownload serves.

With a ddownload login saved under hoster accounts on the Accounts page,
KnightLoader signs in itself and downloads on your premium. The login's row
shows the plan, the day it runs out and the traffic left. ddownload asks for a
Cloudflare Turnstile captcha at every sign-in, which the phone app or one of
your captcha accounts can answer, since a Turnstile captcha only runs on
ddownload's own address. KnightLoader keeps the session, so a restart needs
no new sign-in and no new captcha. The login stays with KnightLoader and does
not go to JDownloader.

An account with two-factor sign-in works too. When ddownload asks for the
code, the login's row reads **Needs a code** and its window shows a field for
the six digits. KnightLoader puts them into ddownload's own code form, in the
session the password opened, so ddownload sends no second code, and a code it
turns down asks for the next one. The code is used once and stored nowhere.
An account that is not activated yet says so on its row and points you to the
link in ddownload's welcome mail.

Where the code form also asks for a captcha, the row reads **Needs a sign-in**
instead. Choose **Sign in here** in its row menu or in its window, sign in on
ddownload's page in the sign-in browser with your password and the code, and
KnightLoader takes the session from there. It keeps that session like any
other, and once ddownload ends it the row asks for a new sign-in rather than
KnightLoader trying the password again, also after a restart. **Sign in here**
is there for every login of these sites, so you can use it whenever a sign-in
from here does not get through.

Without premium the download is free, and ddownload shows the same captcha
before each file and a countdown of about a minute. Between two free
downloads ddownload makes each address wait. The task keeps running through
that wait and its row shows the time left, and once it is over the file
starts by itself. Pausing or removing the task calls the wait off. A link
protected by a password needs the download password set on it.

A wrong login, a premium that ran out, traffic used up for the day, a deleted
file and a file kept for premium accounts each stop the download with their
own message. A premium login ranks where its row sits on the priority card,
right where a ddownload login in JDownloader would. A debrid service that
carries ddownload goes before a free download. With **Allow free downloads**
off, a ddownload link waits for a premium login or a debrid service.

## KatFile

A `katfile.com` link needs no JDownloader, and neither does one of KatFile's
other domains such as `katfile.cloud` or `katfile.online`. The link collector
shows the name, the size and whether the file is still there.

With a KatFile login saved under hoster accounts, KnightLoader signs in itself
and downloads on your premium over two connections. KatFile asks for a
Turnstile captcha at every sign-in and sometimes before a premium download,
and the phone app or one of your captcha accounts can answer it. Without
premium the download is free over one connection: the file page counts down
for about half a minute, the next page asks for a captcha and may count down
again, and the wait KatFile sets between free downloads shows on the task.
Everything else works as for ddownload.

## Clicknupload

Clicknupload moves from domain to domain, and KnightLoader takes links of all
the ones JDownloader knows, such as `clicknupload.click`, `clicknupload.co`,
`clicknupload.org` and `clicknupload.name`. It reads the name, the size and
whether the file is still there from the file page, as for KatFile.

A saved Clicknupload login is signed in without a captcha, and a premium
download uses up to five connections. A free download goes over one
connection, with the countdown and the captcha Clicknupload shows before it
hands out the file. Everything else works as for ddownload.

## FileSpace

A `filespace.com` or `spaceforfiles.com` link needs no JDownloader either,
and the link collector names and sizes it like the others. FileSpace serves every download over one connection, free or premium. A saved
FileSpace login is signed in without a captcha. A free download sits out
FileSpace's countdown and answers its captcha first. Everything else works as
for ddownload.

## Uploadrar

An `uploadrar.com` link needs no JDownloader either, and the link collector
names and sizes it like the others. Uploadrar's file page carries an advert
dressed up as the download button, which KnightLoader leaves alone. A
saved Uploadrar login is signed in without a captcha, and a premium download
uses up to four connections. A free download goes over one connection, with
Uploadrar's countdown and captcha. Everything else works as for ddownload.

## Send.now

A `send.now` link needs no JDownloader, and neither does one of the domains
Send.now went by before, such as `send.cm`, `tusfiles.com` or
`userscloud.com`. The link collector shows the name, the exact size and
whether the file is still there. Send.now's file page goes straight to its
download form, and KnightLoader downloads for free over one connection. When
Send.now says an address has used up its free downloads for the day, the task
keeps running, waits an hour with the reason on its row and then tries again.

A Send.now login stays with JDownloader, whose plugin signs in with Send.now's
API key, so with a premium login there JDownloader goes first, and so does a
debrid service that carries Send.now. A short link (`send.now/d/…`) and a
folder go to JDownloader as well.

## More hosters on the XFileSharing client

These hosters run on the same client as ddownload, so their links need no
JDownloader either. The link collector shows the name, the size and whether
the file is still there. KnightLoader signs in with a login saved under
hoster accounts, and the login does not go to JDownloader. Without premium
the download is free, with the hoster's countdown and captcha. Everything
else works as for ddownload.

| Hoster | Domains | What is different |
| --- | --- | --- |
| Isra.cloud | `isra.cloud` | Every file is kept for premium accounts, which Isra.cloud calls Isra Pass. Without a login the link collector still names and sizes the file, and the download waits for a premium login or a debrid service. The sign-in asks for the site's own digit captcha, which KnightLoader reads off the page. A premium download uses up to two connections. |
| DailyUploads | `dailyuploads.net`, `dailyuploads.im`, `dailyuploads.io`, `dailyuploads.vip` | One connection, free or premium. |
| File.al | `file.al` | The sign-in asks for a reCAPTCHA. A free download counts down for a minute and asks for a reCAPTCHA on the file page itself. |
| RapidRAR | `rapidrar.com` | One connection, free or premium. |
| FileStore.me | `filestore.me` | One connection, free or premium. A `filestore.to` link belongs to another hoster and still goes to JDownloader. |
| Filextras | `filextras.com` | One connection, free or premium. |
| UsersDrive | `usersdrive.com` | The file page counts down and asks for a Turnstile captcha straight away. Two connections, free or premium. |
| UbiqFile | `ubiqfile.com` | Videos are kept for premium accounts. |
| Filedot | `filedot.sc`, `filedot.to`, `filedot.xyz`, `filedot.st`, `filedot.top` | The file page shows no size, so the link collector shows the name only. |
| Hexload | `hexload.com`, `hexupload.net`, `hexupload.com` | The second form counts down half a minute and asks for a Turnstile captcha. The sign-in asks for one too. One connection, free or premium. |
| Uploady | `uploady.io`, `uploady.to` | A free download counts down two minutes on the file page, then the second form asks for an hCaptcha. A free download cannot resume. One connection, free or premium. |
| DataVaults | `datavaults.co` | The second form counts down and asks for a reCAPTCHA. One connection, free or premium. |
| Ex-Load | `ex-load.com` | The file page counts down and asks for an hCaptcha straight away. Some files are kept for premium accounts. The sign-in asks for an hCaptcha. Two connections, free or premium. |
| FileQ | `fileq.net` | The file page counts down and asks for a Turnstile captcha straight away. One connection, free or premium. |
| Up-4ever | `up-4ever.net`, `up-4ever.org`, `up-4ever.com`, `upload-4ever.com`, `up-4.net` | The free download counts down and asks for a Turnstile captcha. One connection, free or premium. |
| FastBit | `fastbit.cc` | Every file is kept for premium accounts. Without a login the link collector still names and sizes the file, and the download waits for a premium login or a debrid service. The sign-in asks for a reCAPTCHA. |
| FastFile | `fastfile.cc` | The site turns a free download of a video away as premium only, so it waits for a premium login or a debrid service. One connection, free or premium. |
| ModsBase | `modsbase.com`, `uploadfiles.eu` | The file page counts down a few seconds, without a captcha. One connection, free or premium. |
| ShareMods | `sharemods.com` | No captcha on the free download. KnightLoader signs in on the site's plain sign-in form, since its usual sign-in page sits behind Cloudflare's browser check. One connection, free or premium. |
| EliteFile | `elitefile.net`, `elfile.net` | Files are usually kept for premium accounts, so a download waits for a premium login or a debrid service. The sign-in asks for a reCAPTCHA. |
| Hot4Share | `hot4share.com` | The file page shows no size, so the link collector shows the name only. Many files are kept for premium accounts and wait for a premium login or a debrid service. A free download uses one connection without resume. |
| KenFiles | `kenfiles.com` | The second form counts down and asks for a Turnstile captcha. A free download uses one connection without resume, a premium one up to two. |
| SubyShare | `subyshare.com` | The second form counts down and asks for a picture captcha of six characters. A file over the free size limit waits for a premium login or a debrid service. One connection, free or premium. |
| Upload42 | `upload42.com` | The file page counts down a minute straight away. One connection, free or premium. |
| DataNodes | `datanodes.to` | The second form counts down a few seconds and asks for a Turnstile captcha. A free download uses one connection, a premium one as many as the settings allow. |
| FileKeeper | `filekeeper.net` | The download page counts down a few seconds before the link. A free download uses one connection, a premium one as many as the settings allow. |
| UploadHive | `uploadhive.com` | No captcha and no countdown on the free download, which uses one connection. A premium download uses as many as the settings allow. |
| DL-file | `dl-file.com` | No captcha and no countdown on the free download. One connection, free or premium. |
| APKadmin | `apkadmin.com` | The file page counts down a few seconds, without a captcha. A free download cannot resume. One connection, free or premium. |
| Theuser.cloud | `theuser.cloud` | The captcha is a row of digits on the page, which KnightLoader reads by itself. A free download uses one connection, a premium one as many as the settings allow. |
| Cosmobox | `cosmobox.org` | The second form counts down a minute and asks for a reCAPTCHA. A free download cannot resume. One connection, free or premium. |
| Cloubix | `cloubix.com` | The second form counts down a few seconds and asks for a Turnstile captcha. A free download uses one connection, a premium one as many as the settings allow. |
| Filezz | `filezz.cloud` | Files go to premium accounts or to a login that pays the file's price. Without a login the link collector still names and sizes them, and the download waits for your login or a debrid service. |
| Filoz | `filoz.net` | Every file link sends a visitor without a login to the sign-in page, so a Filoz link is checked and downloaded on your login only. |
| BRupload | `brupload.net` | The file page shows no size, so the link collector shows the name only. Without premium the site hands out files up to 1 GB, and a bigger one waits for a premium login or a debrid service. A free download uses one connection. |
| Dosya.co | `dosya.co` | The file page counts down a few seconds straight away, without a captcha. |
| FileBlade | `fileblade.com` | An owner can keep files over 1 MB from free downloads, and such a file waits for a premium login or a debrid service. |
| FileServe | `fileserve.com` | The second form counts down and asks for an hCaptcha. |
| QtyFiles | `qtyfiles.com` | No captcha and no countdown on the free download, which uses one connection without resume. A premium download uses up to ten. |
| RapidCloud | `rapidcloud.cc` | The file page counts down a minute and asks for an hCaptcha straight away. A file the site sells on its own waits for a premium login or a debrid service. One connection, free or premium, and a free download cannot resume. |
| SakuraFile | `sakurafile.com` | The second form counts down and asks for a reCAPTCHA. One connection, free or premium, and a free download cannot resume. |
| TransFaze | `transfaze.com` | The second form counts down a minute, without a captcha. A free download uses one connection. |
| UploadCloud | `uploadcloud.pro` | The second form counts down and asks for an hCaptcha. One connection, free or premium, and a free download cannot resume. |
| Xubster | `xubster.com` | The second form asks for a picture captcha. Bigger files are kept for premium accounts and wait for a premium login or a debrid service. A free download uses one connection, a premium one two. |
| BtaFile | `btafile.com` | The second form counts down 45 seconds and shows the script's own digits, which KnightLoader types in itself. One connection, free or premium, and a free download cannot resume. |
| DownUp | `downup.me`, `downup.space`, `dwp.la` | The second form counts down a minute and asks for a Turnstile captcha. |
| TStorage | `tstorage.info` | The file page holds the second form straight away, without a captcha. A free download uses one connection. |
| Filedd | `filedd.com` | The site answers on plain HTTP only. The file page counts down two minutes and shows the script's own digits, which KnightLoader types in itself. A file over the free size limit waits for a premium login or a debrid service. One connection, free or premium, and a free download cannot resume. |
| Uploadao | `uploadao.com` | The second form counts down a minute and asks for a Turnstile captcha. |
| Rarlink | `rarlink.com` | The second form counts down two minutes and asks for a Turnstile captcha. One connection, free or premium, and a free download cannot resume. |
| Forafile | `forafile.com` | The file page holds the second form straight away, with no captcha and no countdown. |
| Mega4up | `mega4upload.net`, `mega4upload.com`, `mega4up.org` | The second form counts down half a minute and asks for a Turnstile captcha. One connection, free or premium, and a free download cannot resume. |
| TheFilesLocker | `thefileslocker.net`, `thefileslocker.com` | The file page shows no size, so the link collector shows the name only. The second form counts down ten seconds and asks for a reCAPTCHA. Up to eight connections, free or premium. |
| SilkFiles | `silkfile.com`, `silkfiles.com` | The file page shows no size, so the link collector shows the name only. The second form counts down two minutes and shows the script's own digits, which KnightLoader types in itself. A file over 15 MB waits for a premium login or a debrid service. |
| Florenfile | `florenfile.com`, `lafile.com` | The site sits behind Cloudflare's browser check. The second form counts down ninety seconds and asks for an hCaptcha. A free download uses one connection without resume, a premium one up to four. |
| WayShare | `wayshare.cc` | The site sits behind Cloudflare's browser check. Most files are videos kept for premium accounts, which wait for a premium login or a debrid service. One connection, free or premium. |
| Daofile | `daofile.com`, `dsht.link` | The site sits behind Cloudflare's browser check. Most files are kept for premium accounts, which wait for a premium login or a debrid service. One connection, free or premium, and a free download cannot resume. |
| ASFile.AL | `asfile.al` | The file page counts down a minute and asks for a reCAPTCHA straight away. Without premium the site hands out files up to 999 MB, and a bigger one waits for a premium login or a debrid service. A free download uses one connection, a premium one up to ten. |
| CloudGhost | `cloudghost.net` | The file page shows no size, so the link collector shows the name only. No captcha and no countdown on the free download. A file over the free size limit waits for a premium login or a debrid service. |
| DownloadAni.me | `downloadani.me` | The second form counts down three minutes and asks for an hCaptcha. A free download uses one connection without resume. |
| DownloadWella | `downloadwella.com` | The file page holds the second form straight away, with no captcha and no countdown. |
| DUpload | `dupload.net` | The file page holds the second form straight away, with no captcha and no countdown. A free download uses one connection. |
| EZVN | `ezvn.net` | The file page shows no size, so the link collector shows the name only. The second form counts down a minute and asks for a Turnstile captcha. Files over 200 MB, and many smaller ones, are kept for premium accounts and wait for a premium login or a debrid service. |
| Fast Down | `down.fast-down.com` | The second form counts down half a minute and asks for a Turnstile captcha. A free download uses one connection, a premium one as many as the settings allow. |
| Uplod.ir | `uplod.ir` | The file page counts down ten seconds straight away, without a captcha. One connection, free or premium. |
| UpZur | `upzur.com` | No captcha and no countdown on the free download, which uses one connection. |
| WetaFiles | `wetafiles.com` | No captcha and no countdown on the free download, which uses one connection. The file page shows no size and cuts a long name short, so the link collector names a file only when its name fits. |

## Novafile, FileFox, Hotlink.cc and Hxfile

These four run on the XFileSharing client too, so a free download needs no
JDownloader. The link collector shows the name, the size and whether the file
is still there. Their logins stay with JDownloader, so with a premium login
there JDownloader goes first, and so does a debrid service that carries the
hoster. Without either, KnightLoader downloads for free with the hoster's
countdown and captcha.

| Hoster | Domains | What is different |
| --- | --- | --- |
| Novafile | `novafile.org`, `novafile.com` | The file page asks for an hCaptcha first and then counts down a minute and a half. One connection. |
| FileFox | `filefox.cc` | The file page asks for an hCaptcha first and then counts down a few minutes. Most files are kept for premium accounts and wait for a premium login or a debrid service. One connection. |
| Hotlink.cc | `hotlink.cc` | Now and then a script checks a visitor before the file page, and KnightLoader passes it the way the script does. The second form counts down a minute. Videos are kept for premium accounts, and an address gets one free download a day. One connection without resume. |
| Hxfile | `hxfile.co` | The file page counts down a few seconds and asks for a reCAPTCHA straight away. Its sign-in page sits behind Cloudflare's browser check, which is why the login stays with JDownloader. One connection. |

## Hosters on YetiShare

These hosters run YetiShare, a file hosting script, and KnightLoader
downloads from all of them on one client, so their links need no JDownloader.
The link collector shows the name, the size and whether the file is still
there.

Without a login the download is free, the way the site's own page does it:
the countdown, shown on the task, then the captcha the site asks for, then
the file over one connection. When a site makes your address wait between
free downloads, or says its free downloads are used up, the task waits. A file
the site keeps for premium or registered members fails with that reason, and
so does a file locked with a password.

With a premium login saved under **Hoster accounts**, KnightLoader signs in on
the site's sign-in form, answers a captcha there when the site shows one, and
downloads over as many connections as you have set, unless the table says
otherwise. The login stays with KnightLoader and is not handed to JDownloader.
The login's row shows premium or free and when the plan runs out.

| Hoster | Domains | What is different |
| --- | --- | --- |
| MegaUp | `megaup.net` | The file page puts the download link together in a script, and KnightLoader builds it the same way. |
| 1Cloud File | `1cloudfile.com` | The file page writes the download link in code, which KnightLoader decodes. |
| 1FileSharing | `1filesharing.com` | None. |
| ASDocs | `asdocs.net`, `asdfiles.com` | A free download counts down about six minutes. |
| BippUpload | `bippupload.com` | None. |
| BowFile | `bowfile.com` | None. |
| Cnubis | `cnubis.com` | None. |
| Devdrive | `devdrive.cloud` | A free download counts down ten seconds, then asks for a reCAPTCHA. |
| FHScript | `fhscript.com` | The demo site of the YetiShare script itself. |
| FileKnot | `fileknot.io` | None. |
| Fireload | `fireload.com` | None. |
| GFXFile | `gfxfile.com` | One connection, free or premium. |
| ImgPorn | `imgporn.to`, `thotdrive.com` | The download button asks the site for the link with the file's hash, and KnightLoader does the same. |
| iOSddl | `iosddl.net` | A premium download uses up to two connections. |
| iwara.zip | `iwara.zip` | None. |
| LoadedFiles | `loadedfiles.net`, `loadedfiles.org`, `loadedfiles.st` | None. |
| Mediafile | `mediafile.cc`, `mediafiles.cc`, `mediafile.cloud`, `mediafiles.club` | None. |
| MegaDB | `megadb.net` | The site shows a file page only to a visitor coming from its own pages, and KnightLoader asks that way. |
| MundoFile | `mundofile.com` | The site's HTTPS does not work, so KnightLoader talks to it over plain HTTP. One connection, free or premium. |
| SBUpload | `sbupload.com`, `usersdownload.com` | The sign-in asks for a reCAPTCHA. |
| SharePlace | `shareplace.org`, `shareplace.com` | A premium download uses up to ten connections. |
| SQZFILE | `sqzfile.com` | One connection, free or premium. |
| Syncs Online | `syncs.online` | One connection, free or premium. |
| udrop | `udrop.com` | None. |
| UltimBox | `ultimbox.org`, `ultimbox.com` | None. |
| Xenupload | `xenupload.com` | None. |

Sharing.wtf, BRFiles, WDfiles and Dr-FarFar also run YetiShare and stay with
JDownloader: Sharing.wtf lets only signed-in members download, BRFiles
shows pages of its own to premium members only, WDfiles asks every visitor to
click a button of a given colour, and Dr-FarFar's browser check wants a
person to tick a box.

## Video and image hosters on the XFileSharing client

Some video and image hosters run the XFileSharing script too, and
KnightLoader reads their links on the same client. Links to the file page, the
player page (`/e/…`, `/embed-…`) and the download page (`/d/…`) all lead to the
same video. The link collector shows the video's name and whether it is still
there.

KnightLoader reads the player: a video file goes to the download engine with
the player page as referer, and an HLS stream goes to yt-dlp, which has to be
running. Where the player only plays an advert, KnightLoader takes the site's
own video download instead, which hands out the uploaded file in its best
quality. Some sites show the player only after a short wait on the file page,
which KnightLoader sits out. On an image host KnightLoader takes the full-size
picture, not the thumbnails around it. When a page shows nothing
KnightLoader can read, or the video is a stream while yt-dlp is off, the link
goes on to JDownloader. These hosters need no login.

| Hoster | Domains | Notes |
| --- | --- | --- |
| BigWarp | `bigwarp.pro`, `bigwarp.io`, `bigwarp.art`, `bigwarp.cc` | The player only plays an advert, so the video comes through the site's own download, which waits five seconds before it hands out the link. |
| LuluStream | `lulustream.com`, `luluvdo.com`, `luluvid.com`, `lulu.st`, `lulu0.ovh`, `luluvdoo.com`, `lulust.com`, `luluvido.com`, `lplaygo.com`, `luplaylu.com` | The player plays an HLS stream, which yt-dlp fetches. |
| mp4upload | `mp4upload.com` | The video comes from the player page, which skips the file page's countdown. Two connections. |
| IMGPV | `imgpv.com` | The picture is saved under its title on the page. |
| StreamWish | `embedwish.com`, `streamwish.com`, `streamwish.to`, `awish.pro`, `wishembed.pro`, `vidcloud.top`, `gdplry.online`, `jwplayerhls.com`, `wishonly.site`, `dwish.pro`, `cloudwish.xyz`, `playerwish.com`, `rapidplayers.com`, `streamhg.com`, `hlsflex.com`, `swiftplayers.com`, `ultpreplayer.com`, `recordplay.biz`, `hgplaycdn.com`, `hailindihg.com`, `auvexiug.com`, `davioad.com`, `habetar.com`, `hglink.to`, `kravaxxa.com`, `zuvioeb.com`, `tryzendm.com`, `yuguaab.com`, `xenolyzb.com`, `guxhag.com`, `dumbalag.com`, `haxloppd.com`, `medixiru.com`, `hgcloud.to`, `hgplayer.sbs`, `audinifer.com`, `vibuxer.com`, `hanerix.com`, `masukestin.com`, `playnixes.com`, `hglamioz.com`, `niramirus.com`, `huntrexus.com` | The player plays an HLS stream, which yt-dlp fetches. |
| VidHide | `vidhideplus.com`, `vidhide.com`, `vidhidepro.com`, `vidhidehub.com`, `moflix-stream.click`, `javplaya.com`, `filelions.to`, `filelions.com`, `filelions.online`, `filelions.site`, `alions.pro`, `vidhidepre.com`, `dlions.pro`, `playrecord.biz`, `mycloudz.cc`, `nikaplayer.com`, `niikaplayerr.com`, `vidhidefast.com`, `seraphinapl.com`, `taylorplayer.com`, `dinisglows.com`, `dingtezuni.com`, `dintezuvio.com`, `dhtpre.com`, `callistanise.com`, `mivalyo.com`, `minochinos.com`, `morencius.com` | The player moves to the site's current mirror, and its HLS stream goes to yt-dlp. |
| Uqload | `uqload.vc`, `uqload.is`, `uqload.bz`, `uqload.cx`, `uqload.net`, `uqload.ws`, `uqload.to`, `uqload.io`, `uqload.co`, `uqload.com`, `uqload.cc` | The player plays an HLS stream, which yt-dlp fetches. |
| Abstream | `abstream.to` | The player plays an HLS stream, which yt-dlp fetches. |
| AnaFast | `anafast.org` | The player plays an HLS stream, which yt-dlp fetches. |
| CDNPlus | `cdnplus.org`, `cdnplus.buzz` | The player moves to `cdnplus.buzz`, and its HLS stream goes to yt-dlp. |
| Fastream | `fastream.to` | The file page waits five seconds before it shows the player, whose HLS stream yt-dlp fetches. |
| ImageTwist | `imagetwist.com`, `croea.com`, `imageshimage.com`, `imagexport.com`, `imagenpic.com`, `phun.imagetwist.com` | The full picture is saved under its own file name. |
| media.cm | `media.cm`, `cloudvideo.tv` | The player plays the uploaded file, which the download engine fetches. |
| NowPlay | `nowplay.to` | The player plays an HLS stream, which yt-dlp fetches. |
| 1VID | `1vid.xyz` | The player plays an HLS stream, which yt-dlp fetches. |
| StreamRuby | `streamruby.com` | The player plays an HLS stream, which yt-dlp fetches. |
| VidMoly | `vidmoly.net`, `vidmoly.me`, `vidmoly.biz`, `vidmoly.to` | The player plays an HLS stream, which yt-dlp fetches. |
| Vidoba | `vidoba.org`, `vidroba.com`, `vidoba.net` | The player plays an HLS stream, which yt-dlp fetches. |
| Vipr | `vipr.im` | The full picture is saved under its own file name. |
| vTube | `vtube.network`, `vtube.to`, `vtplayer.net`, `vtbe.to` | The player plays an HLS stream, which yt-dlp fetches. |
| VidSpeed | `vidspeed.space`, `vidspeed.org`, `vidspeeds.com`, `vidspeed.net`, `vidspeeds.org` | The player plays an HLS stream, which yt-dlp fetches. |
| DoodStream | `doodstream.com`, `dood.re`, `doods.pro`, `dood.so`, `dood.to`, `doodapi.com`, `dood.watch`, `dood.cx`, `doodstream.co`, `dood.la`, `dood.ws`, `dood.pm`, `dood.sh`, `dood.one`, `dood.tech`, `dood.wf`, `dood.yt`, `dooood.com`, `ds2play.com`, `ds2video.com`, `d0o0d.com`, `do0od.com`, `d0000d.com`, `d000d.com`, `dood.li`, `dood.work`, `dooodster.com`, `vidply.com`, `do7go.com`, `all3do.com`, `doply.net`, `vide0.net`, `vvide0.com`, `d-s.io`, `dsvplay.com`, `myvidplay.com`, `playmogo.com`, `my3cloud.com` | The player asks the site for the file's address with a token from the page, and the download engine fetches the MP4 file. |
| VOE | `voe.sx` | The player page sends the browser on to a mirror, which keeps the player's settings encoded. KnightLoader decodes them, and yt-dlp fetches the HLS stream. |
| SaveFiles | `savefiles.com` | The player page loads the player only once play is pressed, which KnightLoader does for you. yt-dlp fetches the HLS stream. |
| Upbolt | `upbolt.to` | The player page loads the player only once play is pressed, which KnightLoader does for you. yt-dlp fetches the HLS stream. |

## Pixeldrain

A Pixeldrain file link (`pixeldrain.com/u/…`) needs no JDownloader, and
neither does a list (`pixeldrain.com/l/…`), which stages one task per file
under the list's title. The other domains Pixeldrain answers under, such as
`pixeldrain.net` or `pixeldra.in`, work the same. KnightLoader asks
Pixeldrain's API about all the files of a paste in one go, so the link
collector shows their names, sizes and whether they are still there right
away. A link into Pixeldrain's file system (`/d/…`) goes to JDownloader.

A free download gets one connection. After 6 GB in a day Pixeldrain slows a
free address down to 1 MiB/s, and the download carries on at that pace. When
Pixeldrain says an address has used up its downloads for the moment or has too many
open at once, the task keeps running, its row says why and how long it waits,
and then it tries again. A file Pixeldrain hands out only after a captcha on
its own page, or a download it takes for hotlinking, fails and says so.

To use a Pixeldrain account, add a Pixeldrain login under **Hoster accounts**
on the Accounts page with an API key from Pixeldrain's API keys page as the
password. The user name does not matter. The key stays with KnightLoader and
is not handed to JDownloader. KnightLoader's own client sends it along, and
with a paid plan the download opens as many connections as the task allows.
With a key stored, Pixeldrain links rank where the login's row sits on the
priority card, as a Pixeldrain login in JDownloader would, so a debrid service
that carries Pixeldrain comes after it unless the card says otherwise.
Without a key, such a debrid service goes first. With **Allow free
downloads** off, a Pixeldrain link waits for a debrid service.

## Gofile

A `gofile.io/d/…` link needs no JDownloader. A folder stages one task per
file, subfolders included, and each subfolder becomes a package of its own. A
link to a single file stages that file. Gofile lets its documented API list a
folder for premium accounts only, so KnightLoader reads a folder the way
Gofile's own website does: it opens a guest account and signs each request
with the script Gofile's pages use. It fetches that script again every hour,
since Gofile changes it from time to time. A file comes over up to three
connections.

A folder locked with a password opens with the **Link password** given in the
add-links form, and every file of it downloads with the same password. When
Gofile turns away a burst of requests, KnightLoader pauses a few seconds and
asks again, and if that does not help the task waits a minute with the reason
on its row.

A Gofile login under **Hoster accounts** takes the account token from the
profile page on Gofile as the password, and KnightLoader then uses it in place
of a guest account, which also opens content shared with premium accounts
only. As with Pixeldrain, the token stays with KnightLoader, and the login's
row on the priority card decides whether Gofile links go before a debrid
service that carries Gofile. With **Allow free downloads** off, a Gofile link
waits for such a debrid service.

## Mediafire

A `mediafire.com` file or folder link needs no JDownloader, and neither does
`mfi.re`. KnightLoader asks Mediafire's public API for the names, sizes and
state of a paste's files in one go and opens a folder through the same API,
one task per file with each subfolder as a package of its own. When the
download starts it reads the file's page for the link behind its download
button. A free download may open up to 15 connections, and the task's own
setting decides how many it uses.

When Mediafire limits an address for a while, or has a download unavailable
for the moment, the task keeps running, its row says how long it waits, and
then it reads the page again. A file Mediafire removed or blocked fails as
gone. A file locked with a password, one Mediafire wants a captcha for and one
it flagged as malware fail and say so, since only JDownloader's plugin or
Mediafire's own website get past those.

A debrid service that carries Mediafire and a Mediafire login in JDownloader
go first. With **Allow free downloads** off, a Mediafire link waits for one of
them.

## Krakenfiles

A `krakenfiles.com/view/…/file.html` link needs no JDownloader. KnightLoader
asks Krakenfiles for the name, the size and the state of each file as soon as
it arrives. Before a free download Krakenfiles wants a Cloudflare Turnstile
captcha, and the phone app or one of your captcha accounts can answer it while
the task's row says what it is waiting for. The download then goes over one
connection. When an address has used up the 5 GB of free transfer Krakenfiles
gives it a day, the task waits an hour at a time with the reason on its row.

A profile's file list (`krakenfiles.com/profiles/…`) and a Krakenfiles login
stay with JDownloader. A Krakenfiles login there and a debrid service that
carries Krakenfiles go first. With **Allow free downloads** off, a Krakenfiles
link waits for one of them.

## Workupload

A `workupload.com/file/…` link needs no JDownloader. Workupload puts a robot
check in front of its pages, a small puzzle KnightLoader solves itself, so
nobody has to answer anything. The link collector shows the name, the size
and whether the file is still there. A file locked with a password opens with
the **Link password** given in the add-links form. The download goes over one
connection, since Workupload's servers do not resume. When Workupload has a
download unavailable for the moment, the task waits half an hour with the
reason on its row and then tries again.

An archive link (`workupload.com/archive/…`) goes to JDownloader, and a debrid
service that carries Workupload goes first. With **Allow free downloads** off,
a Workupload link waits for one.

## ExtMatrix

An `extmatrix.com/files/…` link needs no JDownloader, in the old form and in
the `/v2/files/…` form of ExtMatrix's new site. The link collector asks
ExtMatrix's link checker about a whole paste at once and shows each file's
name, size and state.

To use an ExtMatrix premium account, add an ExtMatrix login under **Hoster
accounts** with the API key from your ExtMatrix account as the password. The
user name does not matter. KnightLoader asks ExtMatrix's API for the download
link with it, and the key is not handed to JDownloader. With a key stored,
ExtMatrix links rank where the login's row sits on the priority card.

Without a key, or when the API hands out no link for it, the download is free:
ExtMatrix's countdown runs first, then a Cloudflare Turnstile captcha goes to
the phone app or one of your captcha accounts, and the file comes over one
connection. When ExtMatrix says an address has had its free downloads for now,
the task waits with the reason on its row. A file ExtMatrix keeps for premium
accounts waits for a key or a debrid service.

## VikingFile

A `vikingfile.com/f/…` link needs no JDownloader. KnightLoader asks
VikingFile's API for the name, the size and the state of every file in a
paste. Before a download VikingFile wants a Cloudflare Turnstile captcha,
which the phone app or one of your captcha accounts can answer, and the file
then comes over one connection.

VikingFile opens its file pages on mirror domains that change from time to
time. KnightLoader follows a `vikingfile.com` link there, but leaves a link
written with a mirror domain to the other backends. A VikingFile login stays
with JDownloader, and a debrid service that carries VikingFile goes first.

## Nexus Mods

Nexus Mods links need no JDownloader with a premium membership. Add a Nexus
Mods login under **Hoster accounts** on the Accounts page with the personal
API key from the API access tab of your Nexus Mods account as the password.
The user name does not matter. The key stays with KnightLoader and is not
handed to JDownloader.

A file link (`nexusmods.com/…/mods/…?tab=files&file_id=…`) downloads from the
server you put first in your Nexus Mods download settings, and the link
collector shows its name and size. A mod link (`nexusmods.com/…/mods/…`)
stages one task per current file of the mod under the mod's name, leaving out
old and archived versions as the mod page does. With a key stored, Nexus Mods
links rank where the login's row sits on the priority card.

Nexus Mods hands out download links through its API to premium members only,
and a free member starts each download on the website. With a free account,
leave the key out: the links then go to a debrid service that carries Nexus
Mods or to JDownloader. A key Nexus Mods refuses, or a free member's key,
fails the download and says so. Each key may make 2,500 API requests a day
and then 100 an hour. When they run out, the task waits until the hour is
over, with the reason on its row.

## ModDB

A ModDB file link (`moddb.com/mods/…/downloads/…`, the same below a game or
an addon, and the `moddb.com/downloads/start/…` link of its download button)
needs no JDownloader. KnightLoader reads the file's page for its name and
size, then the page that starts the download, and follows the mirror link
there to the file. ModDB sits behind Cloudflare, so its pages are read
through KnightLoader's browser when the check comes up (see
[When a hoster asks for a browser check](#when-a-hoster-asks-for-a-browser-check)).
A file that was removed fails as gone.

A debrid service that carries ModDB goes first. With **Allow free
downloads** off, a ModDB link waits for one.

## Jumploads

A `jumploads.com/file/…` link needs no JDownloader, and neither does one
written with the old `goloady.com` domain. The link collector shows the name,
the size and whether the file is still there. The free download takes the
link Jumploads' own page holds, without a captcha or a wait, and goes over one
connection, since Jumploads' servers do not resume a free download. Jumploads
allows an address one free file a day; after that the task waits six hours
with the reason on its row. A file Jumploads keeps for premium accounts, a
private file and a file locked with a password fail with that reason.

A folder link goes to JDownloader, and so does a Jumploads login. A login
there and a debrid service that carries Jumploads go first. With **Allow free
downloads** off, a Jumploads link waits for one of them.

## Mixdrop

A Mixdrop link needs no JDownloader, in its file form (`mixdrop.ag/f/…`) and
its embed form (`/e/…`), and on any of the many domains Mixdrop moves
between, such as `mixdrop.co`, `mxdrop.to` or `m1xdrop.bz`. KnightLoader asks
for every link at `mixdrop.ag`, which sends it on to wherever the site lives
now. The link collector shows the name, the size and whether the file is
still there.

Before a download Mixdrop runs an invisible reCAPTCHA. It comes up in the
captcha window and the phone app, and your captcha accounts can answer it
too. The file then comes over one connection. A debrid service that carries Mixdrop goes first, and with
**Allow free downloads** off a Mixdrop link waits for one.

## Streamtape

A Streamtape link (`streamtape.com/v/…` or `/e/…`, also on its other domains
such as `streamtape.cc` or `strcloud.link`) needs no JDownloader. The link
collector shows the video's name, its size and whether it is still there.
Streamtape asks no captcha and no wait. Its page builds the download link in
a script, and KnightLoader builds it the same way. A debrid service that
carries Streamtape goes first, and with **Allow free downloads** off a
Streamtape link waits for one.

## Sendspace

A `sendspace.com/file/…` link needs no JDownloader. The link collector shows
the name, the size and whether the file is still there, and the download
takes the link on the page's own button over one connection, with no captcha
and no wait. When Sendspace says an address has had its free downloads for
the day or the hour, the task waits as long as Sendspace says, with the
reason on its row. A file locked with a password fails with that reason.

A folder link goes to JDownloader, and so does a Sendspace login. A login
there and a debrid service that carries Sendspace go first. With **Allow free
downloads** off, a Sendspace link waits for one of them.

## 4shared

A 4shared file link (`4shared.com/file/…`, and the `audio`, `video`, `mp3`,
`get` and other forms, also on `4s.io`) needs no JDownloader. The link
collector shows the name, the size and whether the file is still there. The
download sits out the page's countdown of about twenty seconds and then takes
the link the page holds for a free download, with no captcha. When 4shared
says the address has used up its free traffic, the task waits an hour and
tries again.

A file locked with a password, or one 4shared lets only signed-in users
download, fails with that reason. Folder links, the old links with a long
number in them and a 4shared login go to JDownloader. A login there and a
debrid service that carries 4shared go first. With **Allow free downloads**
off, a 4shared link waits for one of them.

## Files.fm

A Files.fm file link (`files.fm/f/…`) or folder link (`files.fm/u/…`) needs
no JDownloader, and neither do the same links on `failiem.lv` or on a
language address such as `es.files.fm`. The link collector reads each file's
page for its name, its size and whether it is still there. A folder stages
one task per file, subfolders included, and each subfolder becomes a package
of its own. Files.fm's listing does not name the folder itself, so its
package carries the folder's code from the link. A file comes over one
connection, with no captcha and no wait.

For visitors without an account, Files.fm holds back each listing request
for about two seconds, so a folder with many subfolders takes a moment to
open. A folder its owner keeps private or locks with a password fails and
says so, since only Files.fm's website can open it. A link that holds
nothing any more fails as gone.

A debrid service that carries Files.fm goes first. With **Allow free
downloads** off, a Files.fm link waits for one.

## BuzzHeavier

A `buzzheavier.com/…` link needs no JDownloader, and neither does one written
with `bzzhr.co` or `bzzhr.to`. BuzzHeavier's pages sit behind a Cloudflare
check, so KnightLoader reads them through its own browser (see
[When a hoster asks for a browser check](#when-a-hoster-asks-for-a-browser-check)).
The link collector shows the name and whether the file is still there. The
download asks no captcha and no wait: KnightLoader takes the link of the
page's faster server, and the file comes straight from BuzzHeavier's download
server. When BuzzHeavier says it gets too many requests from your address, the
task waits ten minutes.

A folder link is not opened. A debrid service that carries BuzzHeavier goes
first, and with **Allow free downloads** off a BuzzHeavier link waits for one.

## FuckingFast

A `fuckingfast.co/…` link needs no JDownloader. FitGirl's repacks often come
as a long list of these links, one per part, with the part's file name after
the `#`. KnightLoader names every part after its link as soon as it arrives,
before it asks the site anything, and the link collector then shows the size
and whether the part is still there. FuckingFast's pages sit behind a
Cloudflare check, so KnightLoader reads them through its own browser (see
[When a hoster asks for a browser check](#when-a-hoster-asks-for-a-browser-check)).
There is no captcha. KnightLoader presses the page's download button the way
the page does and hands the file's address to the download engine. When
FuckingFast says the address sends too many requests, the task waits five
minutes and tries again.

A debrid service that carries FuckingFast goes first, and with **Allow free
downloads** off a FuckingFast link waits for one.

## UploadHaven

An `uploadhaven.com/download/…` link needs no JDownloader. The link collector
shows the name, the size and whether the file is still there. A free download
starts with a Cloudflare Turnstile captcha, which the phone app or one of your
captcha accounts can answer, and a countdown of some fifteen seconds. The file
then comes over one connection. UploadHaven makes an address wait between free
downloads by running the countdown longer. When it runs past two minutes, the
task waits that long and tries again.

An UploadHaven login stays with JDownloader. A login there and a debrid
service that carries UploadHaven go first, and with **Allow free downloads**
off an UploadHaven link waits for one of them.

## MoonDL and Anonfile

MoonDL and Anonfile run the newer XFileSharing front end, which builds its
pages in the browser from the site's own JSON calls. KnightLoader makes the
same calls, so a `moondl.com` or `anonfile.de` link needs no JDownloader. The
link collector shows the name, the size and whether the file is still there.

| Hoster | Domains | What is different |
| --- | --- | --- |
| MoonDL | `moondl.com` | The free download counts down half a minute and asks for a reCAPTCHA. One connection without resume. A premium login stays with JDownloader or a debrid service. |
| Anonfile | `anonfile.de` | The free download counts down a few seconds and asks for a code of digits, which KnightLoader reads itself. The site spaces free downloads out by a couple of minutes, and the task waits that out. One connection. |

## Google Drive

A Google Drive file link needs no JDownloader, in any of its forms:
`drive.google.com/file/d/…`, `drive.google.com/uc?id=…`, `drive.google.com/open?id=…`
and `drive.usercontent.google.com/download?id=…`. KnightLoader asks Drive's
download server for the first byte of each file, so the link collector shows
its name and size right away. A file too large for Google to scan for viruses
comes with a warning page first, and KnightLoader goes past it the way the
**Download anyway** button does. A download opens up to 6 connections.

A folder link (`drive.google.com/drive/folders/…`) stages one task per file,
subfolders included, and each subfolder becomes a package of its own.
KnightLoader reads the folder through the files API that Drive's own folder
page calls, with the key that page carries, so no Google API key is needed. A
Google document, spreadsheet or presentation downloads as a Word, Excel or
PowerPoint file, in a folder as well as linked on its own from
`docs.google.com`. Forms, maps and sites have no file and are left out. An
older link that names a `resourcekey` keeps it.

When Drive says a file has been downloaded too often lately, the task keeps
running, its row says so, and it tries again after an hour. A file Drive no
longer has fails as gone. A file or folder shared with some Google accounts
only, and a file Drive found a virus in, fail and say so.

A debrid service that carries Google Drive and a Google login in JDownloader go
first. With **Allow free downloads** off, a Google Drive link waits for one of
them.

## Dropbox

A Dropbox file link (`dropbox.com/scl/fi/…`, or the older `dropbox.com/s/…`)
needs no JDownloader, whether it ends in `dl=0`, `dl=1` or `raw=1`.
KnightLoader follows the link with `dl=1` to Dropbox's content server and reads
the file's name and size from its first byte. The download then comes from
there over one connection, as it does in JDownloader.

A folder link (`dropbox.com/scl/fo/…` or `dropbox.com/sh/…`) stages one task
per file, subfolders included, each subfolder as a package of its own.
KnightLoader lists it the way Dropbox's own folder page does. If Dropbox does
not list the folder, the link stays one task and downloads as the zip Dropbox
makes of the whole folder.

A link locked with a password opens with the **Link password** given in the
add-links form. When Dropbox pauses a link for drawing too much traffic, the
task keeps running, its row says so, and it tries again later. A link Dropbox
no longer has fails as gone.

A debrid service that carries Dropbox and a Dropbox login in JDownloader go
first. With **Allow free downloads** off, a Dropbox link waits for one of them.

## OneDrive and SharePoint

Share links from OneDrive (`1drv.ms/…`, `onedrive.live.com/…`) and from any
SharePoint site (`….sharepoint.com/:u:/…`, `/:f:/…` and the other kinds) need
no JDownloader. KnightLoader opens a share the way a browser does, which gives
it a guest session on the site, and downloads with that session. A shared file
is named and sized in the link collector as soon as it arrives. A shared folder
stages one task per file, subfolders included, each subfolder as a package of
its own, and KnightLoader lists it through SharePoint's REST API, which answers
the guest too. Personal OneDrive shares go the same way, since Microsoft keeps
them on SharePoint as well.

When OneDrive throttles requests, the task keeps running and waits as long as
OneDrive asks. A share that was removed fails as gone. A share for some
Microsoft accounts only fails and says so, and so does a share locked with a
password, which only OneDrive's website takes.

A debrid service that carries OneDrive goes first. With **Allow free
downloads** off, a OneDrive link waits for one.

## WeTransfer

A WeTransfer link (`wetransfer.com/downloads/…`, also on a company's own
`….wetransfer.com`) and a short link (`we.tl/…`) need no JDownloader. A
transfer stages one task per file, and the folders it was sent in become
packages. KnightLoader asks WeTransfer's public download API, the one its own
download page uses, for the transfer's files and for each file's download
link. A file comes over one connection, as it does in JDownloader. A transfer
link that stays one task downloads as the zip WeTransfer makes of the whole
transfer.

A transfer locked with a password opens with the **Link password** given in
the add-links form. An expired or deleted transfer fails as gone. A transfer
whose sender wants every recipient to confirm their email first fails and says
so, since only WeTransfer's website can do that.

A debrid service that carries WeTransfer goes first. With **Allow free
downloads** off, a WeTransfer link waits for one.

## SwissTransfer

A SwissTransfer link (`swisstransfer.com/dl/…`) needs no JDownloader. A
transfer stages one task per file, read from the transfer's own page, and the
folders it was sent in become packages. When a download starts, KnightLoader
asks SwissTransfer's API for the file's signed link, which works for an hour,
and asks for a fresh one if the download outlasts it.

A transfer locked with a password opens with the **Link password** given in
the add-links form. An expired transfer, and one downloaded as often as its
sender allowed, fail as gone.

A debrid service that carries SwissTransfer goes first. With **Allow free
downloads** off, a SwissTransfer link waits for one.

## transfer.it

A transfer.it link (`transfer.it/t/…`) needs no JDownloader. transfer.it is
MEGA's transfer service, and KnightLoader asks MEGA's API about the transfer
the way transfer.it's own page does. A transfer stages one task per file, and
the folders it was sent in become packages. MEGA serves each file already
decrypted, and KnightLoader opens at most five connections for it.

A transfer locked with a password opens with the **Link password** given in
the add-links form. An expired or deleted transfer fails as gone. When MEGA's
transfer quota for your address is used up, the task waits as long as MEGA
says, or half an hour, and tries again. A debrid service that carries
transfer.it goes first. With **Allow free downloads** off, a transfer.it link
waits for one.

## TransferNow

A TransferNow link (`transfernow.net/dl/…`, also on a sender's own
`….transfernow.net` address and in the older `dltransfer?utm_source=…` form
of TransferNow's emails) needs no JDownloader. A transfer stages one task per
file under the transfer's name. TransferNow's pages sit behind a browser
check and its API does not, so KnightLoader reads the transfer from the API
and asks it for each file's signed link when the download starts.

A transfer locked with a password lists its files without one, and they
download with the **Link password** given in the add-links form. A transfer
that has expired or was deleted fails as gone.

A debrid service that carries TransferNow goes first. With **Allow free
downloads** off, a TransferNow link waits for one.

## Filemail

A Filemail link (`filemail.com/d/…`, also on `app.filemail.com` and the
`/t/…` links a company account sends) needs no JDownloader. A transfer stages
one task per file in a package named after the transfer's subject.
KnightLoader asks the API Filemail's own download page reads, for the
transfer and its file list, and each file downloads from the link that list
hands out. A transfer opens into at most 1,000 files, as many as the download
page lists at once.

A transfer locked with a password opens with the **Link password** given in
the add-links form. After several wrong passwords Filemail only opens the
transfer in a browser, past a captcha, and the task fails and says so. An
expired or deleted transfer fails as gone, and one whose sender closed it to
downloads fails and says so.

A debrid service that carries Filemail goes first. With **Allow free
downloads** off, a Filemail link waits for one.

## Yandex Disk

A Yandex Disk link (`disk.yandex.ru/d/…`, also on `disk.yandex.com`,
`disk.yandex.net` and the short `yadi.sk`) needs no JDownloader. KnightLoader
asks Yandex's public Disk API, which needs no login and shows none of the
captchas the website does. A shared folder stages one task per file, and its
subfolders become packages. The link collector names every file as it
arrives, and a deleted share fails as gone.

When Yandex says a file has been downloaded too often for the day, the task
waits an hour and tries again. A debrid service that carries Yandex Disk goes
first. With **Allow free downloads** off, a Yandex Disk link waits for one.

## pCloud

A pCloud public link (`u.pcloud.link/publink/show?code=…`, also on
`e.pcloud.link`, `my.pcloud.com` and the other pCloud hosts) needs no
JDownloader. KnightLoader asks pCloud's public link API, which needs no login
and no captcha. Links from pCloud's European region go to its European API. A shared folder stages one task per file, and its subfolders become
packages. The link collector names every file as it arrives, and a deleted or
expired link fails as gone.

A link locked with a password opens with the **Link password** given in the
add-links form. When pCloud stops a link for its traffic, the task waits an
hour and tries again. A debrid service that carries pCloud goes first. With
**Allow free downloads** off, a pCloud link waits for one.

## iCloud Drive

A file shared from iCloud Drive with a public link
(`icloud.com/iclouddrive/…`) needs no JDownloader and no Apple account.
KnightLoader asks iCloud the way its own web page does, for the file's name,
its size and a download link. The link collector asks about a whole paste at
once, and a share that has been taken back fails as gone. A shared folder
fails with that reason, and photo links on `icloud.com` still go to
JDownloader.

## Kernel Video Sharing sites

Many video sites run on Kernel Video Sharing (KVS), and a link to a video
page on one of them needs neither JDownloader nor yt-dlp. KnightLoader reads
the page, takes the links the page hands its player and fetches the best
quality that answers. Some sites scramble those links with the site's licence
code, and KnightLoader puts them right the way the player does. A few sites
keep their videos on ok.ru and pass them through a relay of their own that
only answers a browser's player. For those KnightLoader asks ok.ru for the
qualities itself, with the key the page gives its player. A page that shows
its player in an embed frame is read through that frame. The link collector
names every video as it arrives and marks the ones that are gone. 4K Porn,
Love4Porn and Pisshamster sit behind a browser check, which KnightLoader
passes in its own browser (see
[When a hoster asks for a browser check](#when-a-hoster-asks-for-a-browser-check)).

A private video fails with a note that it needs a signed-in account, and a
video the site only streams in pieces fails as well, so you can hand it to
yt-dlp. The sites are listed on the [hoster page](hosters.md). A debrid
service that carries one of them goes first.

## Sonarr and Radarr

Sonarr, Radarr and Prowlarr can use KnightLoader as a download client. It speaks
two protocols they already know: qBittorrent's for torrents, and SABnzbd's for
what a Usenet or DDL indexer hands over. One switch opens both, **Download client
for Sonarr and Radarr**, on the Security page. It is off on a fresh install.

Both need an API token of this instance that can add and read, which you
create with the **Add and read** preset on the Security page (see
[API tokens and their rights](connecting.md#api-tokens-and-their-rights)). With
a token for each app you can revoke one without cutting off the others.

The category Sonarr or Radarr sends is a KnightLoader category, through either
door. A grab is filed in the category of the same name, whatever the case.
When there is none, one is created with its own folder inside the download
folder, so `tv` lands in `/downloads/tv`, and the log says it was created.
You can change its folder and priority under Settings > Rules & categories.

Inside the category's folder every grab gets a folder of its own, named after
the release, so an episode sent under `tv` lands in
`/downloads/tv/Show.S01E01.1080p.WEB`. If that name is taken, `.1`, `.2` and so
on are added, as SABnzbd does. It works this way whether **Put each package in
its own subfolder** is on or off, and a Packagizer rule cannot move the files
out of that folder. A rule that files them in another category still changes
their category. Sonarr and Radarr need this, because once they have imported a
download they delete the folder its client named, with everything in it. When
they remove a download and ask for its files to go, KnightLoader deletes that
download's files and what unpacking them wrote, and then the folder, as long
as nothing else is left in it.

### Torrents through qBittorrent's API

In Sonarr or Radarr, open Settings > Download Clients, add qBittorrent and fill
it in like this:

| Field | Value |
|---|---|
| Host and Port | KnightLoader's address and port, 8749 by default |
| URL Base | `api/qbittorrent` |
| Username | any name, it is not checked, but Sonarr skips the login when it is empty |
| Password | an API token |
| Category | what the app suggests: `tv-sonarr` in Sonarr, `radarr` in Radarr |

If your Sonarr shows an API Key field for qBittorrent, you can put the token
there instead and leave Username and Password empty.

When Sonarr tests the connection, it creates its category if this instance
does not have it yet, as described above, and finds it listed with its folder.
Torrents go through the normal intake, the same as a magnet you paste,
and KnightLoader reports each one under its info hash, which is how Sonarr
recognises its own grabs. Sonarr only ever sees the torrents it handed over. A
torrent that is already in your list is refused, as qBittorrent refuses it, so
Sonarr never takes over a download of yours.

Sonarr imports a download once all of its files are on disk and unpacked. With
Remove Completed switched on, it removes the download afterwards, once
KnightLoader has stopped seeding it. When an indexer in Sonarr has a seed ratio
or a seed time, Sonarr sends it along and waits until the torrent has reached
it. KnightLoader itself seeds every torrent to the targets under Settings >
Torrents, so set those at least as high as your trackers ask. A torrent that
stops short of its indexer's ratio or seed time stays in the list until you
remove it.

When a link to a `.torrent` file arrives instead of a magnet, as it can from
Prowlarr, KnightLoader fetches the file first. A link that leads to no torrent,
such as an indexer's error or login page, is refused rather than downloaded.
Sonarr's Initial State "Stopped" leaves the torrent in the collector, even with
**Start added links immediately** switched on.

A login lasts an hour and ends as soon as you revoke its token. Sonarr logs in
again by itself.

### Usenet and DDL indexers through SABnzbd's API

Add SABnzbd instead, with this instance's address, the URL Base `api/sabnzbd`
and an API token as its API key. A real `.nzb` goes to Usenet as described
above. While your own servers or a service fetch an `.nzb`, Sonarr's queue
shows it downloading, and verifying or repairing during the par2 check. A
release your servers cannot complete or repair, with no debrid account to take
it, lands in Sonarr's history as failed with the reason, so Sonarr can block
it and search for another. The par2 recovery
files that stay switched off do not hold a release back. Once the files are here it follows
them, and its history names the folder to import from. A download that fails
with a retry still to come stays in the queue, so Sonarr does not give up on
a release that is about to arrive.

Anything else Sonarr uploads is scanned for links, the way a paste is, so a
DDL indexer whose "NZB" is really a list of links works.

Sonarr accepts only a category it finds under exactly the name it has, so
this door offers each of this instance's categories under its name and its id,
plus the defaults Sonarr and Radarr come with: `tv` and `movies`, and
`tv-sonarr` and `radarr` from their qBittorrent settings.

## Sites that want their own headers

Some links only work with something extra on the request: a forum that checks
the referrer, a private Nextcloud behind basic auth, a page that needs the
cookie your browser already has. A **header profile** stores that per host, in
the same encrypted store as the account credentials, and you can paste a cookie
block or a whole `curl` line in and have the headers pulled out of it.

Two rules make this safe to use, and the code enforces both. A
stored header **never appears anywhere it could be read back**: not in a log,
not in an error message, not in a diagnostic bundle, and not in
`settings.json`, where a Packagizer rule only ever names the profile it wants.
And a header **never follows a redirect off its own site**: a forum that hands
you on to a CDN does not get to pass your session token along with you.

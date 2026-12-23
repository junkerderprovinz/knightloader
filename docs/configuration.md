# Configuration

Almost everything is set in the web interface and stored in the data
directory. The environment variables below cover what the process needs before
the interface is up, plus a few service keys that can be set here instead of on
the Accounts page. None of them is required.

| Var | Default | Meaning |
|---|---|---|
| `KL_ADDR` | `:8749` | listen address |
| `KL_BASE_PATH` | | path the interface and the API are served under behind a reverse proxy, e.g. `/kl` for `https://example.com/kl/`. Unset means the root, or the prefix a proxy sends in `X-Forwarded-Prefix`; see [Behind a reverse proxy](installing.md#behind-a-reverse-proxy) |
| `KL_DATA` | user config dir | data directory (database, settings, accounts and `key.json`, the key they are encrypted with). See [What the password encrypts](installing.md#what-the-password-encrypts) |
| `KL_YTDLP` | the desktop app's fetched copy, else `yt-dlp` (PATH) | path to the yt-dlp binary; media links route through it when present. A copy fetched by the installer, by **Update components** on the Components card or by the automatic update is started ahead of this one, and that card says so |
| `KL_DENO` | the desktop app's fetched copy, else `deno` (PATH) | path to the Deno binary yt-dlp runs YouTube's player code in; without one yt-dlp still works and YouTube offers fewer formats. The container image brings Deno and sets this. The desktop app fetches its own and keeps it current, and that copy is handed to yt-dlp ahead of this one |
| `KL_UNRAR` | the copy beside the program, else `unrar` (PATH) | RARLAB's UnRAR, which unpacks RAR sets; without one the built-in reader does. The container image and the desktop app for Windows, Linux on x86-64 and macOS on Apple silicon bring it |
| `KL_TORBOX` | | TorBox API key. The Accounts page is the better place: it stores the key encrypted and applies it without a restart |
| `KL_ALLDEBRID` | | AllDebrid API key, as above |
| `KL_REALDEBRID` | | Real-Debrid API token, as above |
| `KL_DEBRIDLINK` | | Debrid-Link API key, as above |
| `KL_PREMIUMIZE` | | Premiumize.me API key, as above |
| `KL_OFFCLOUD` | | Offcloud API key, as above |
| `KL_CNL` | `9666` | Click'n'Load listener port on `127.0.0.1`; `0` disables it. A container opens it only when this is set |
| `KL_QBITTORRENT` | `1` | fetches qBittorrent at the version held under Settings, Info, Components and runs it in the background on `127.0.0.1`, where every torrent runs; `0` opts out, and torrents then fail |
| `KL_QBITTORRENT_RELEASES` | `junkerderprovinz/knightloader` | the GitHub repository whose KnightLoader releases carry the Windows and macOS builds of qBittorrent, for a fork that builds its own; Linux and the container fetch [userdocs/qbittorrent-nox-static](https://github.com/userdocs/qbittorrent-nox-static) |
| `UMASK` | the container's own, usually `022` | octal mask for every file and folder KnightLoader and the programs it starts create, read the way linuxserver.io images read it: `000`, `002`, `022`. Downloads are created 0666 and folders 0777 before the mask. `000` is the Unraid convention and lets the SMB account move and delete downloads. A value that is not octal is logged and ignored |
| `PUID` | `1000` | the user id KnightLoader works as and every file it writes belongs to. The container starts as root, gives the empty folders Docker has just created to `PUID`:`PGID` and then switches to that account. It goes back to root only to read the identifier of the mainboard. `0` and a value that is not a number stop the start. Not read when the container is started with `--user`. See [Installing](installing.md#as-a-container) |
| `PGID` | `1000` | the group id KnightLoader works as, as for `PUID` |

## The password

There is no variable for a password or a key. One password, set under Settings,
Security, is asked for at the sign-in, encrypts the data directory and locks the
backups. `KL_APP_KEY` from older versions is taken over at the first start and
can then be removed. See
[What the password encrypts](installing.md#what-the-password-encrypts), which
also covers moving to another machine, recovery codes and `knightloader unseal`.

## Services without a variable

Linksnappy and the smaller multihosters (BestDebrid, Boxbit, CocoLeech,
ComprarPremium, CoolDebrid, DailyLeech, DebridItalia, Deepbrid, DropX, eSoubory,
FakirDebrid, gb7.pl, GeT24, High-Way, LinksVIP, Mega-Debrid, MultiUp, MyDebrid,
NeoDebrid, NoPremium, Opdeb, pliko.pl, premium.to, Prembox, ProLeech, Rapidb.it,
Rapideo, Rapids.pl, RPNet, Simply-Premium, Storage Portal, tb7.pl, TwojLimit,
Uploaded Premium Link, xt7.pl, Zapisz.se and Zevera) are entered on the Accounts
page only. Linksnappy, Boxbit, ComprarPremium, DebridItalia, eSoubory, gb7.pl,
GeT24, LinksVIP, Mega-Debrid, MultiUp, MyDebrid, NeoDebrid, NoPremium, pliko.pl,
Prembox, Rapidb.it, Rapideo, Rapids.pl, tb7.pl, TwojLimit and xt7.pl take the
login the website takes. High-Way takes the separate login it shows for download
managers, and DailyLeech, premium.to, ProLeech and RPNet take the two values
their API page shows. The full
list of services, and where each one issues its key, is
[`internal/accounts/catalogue.go`](https://github.com/junkerderprovinz/knightloader/blob/main/internal/accounts/catalogue.go).

## Sign-ins read from the browser

No variable switches this. The desktop app, and a server started outside a
container, read the sign-ins of the sites added under Hoster accounts from the browsers of the
user KnightLoader runs as, and for any other site when a download there asks
for one. A container reads no browser and takes the session from the browser
extension instead. See
[Getting links in](getting-links-in.md#sites-signed-in-through-the-browser).

## Trusted proxies

After a run of failed sign-ins KnightLoader makes the address, and the
account, wait before it takes the next one. The right password is refused too
while they wait, and a wrong password gets the same answer however close it
was. Behind a reverse proxy every request arrives from the proxy, so one
person guessing makes everybody wait.

**Trusted proxies** under Settings > Security, beside the password, fixes that.
The field shows up once a request has come through a proxy in the last day,
told by its `X-Forwarded-For`, `Forwarded` or `X-Real-IP` header, and stays
while the list has entries.
Enter the proxy's address, one IP address or CIDR range per line, such as
`172.18.0.5` or `10.10.0.0/28`. For a request from one of them, KnightLoader
counts the right-most address in `X-Forwarded-For` that is not itself a
trusted proxy. List only proxies you run: every machine on the list can put
any address it likes into that header, and with it guess without ever being
made to wait. A range must cover your proxies and no one who signs in. If
KnightLoader's port is also published directly, leave out the gateway of its
Docker network, because a visitor on that port can arrive from the gateway.
KnightLoader refuses a range wider than `/28` for IPv4 or `/124` for IPv6,
sixteen addresses either way, so a whole home network such as a `/24` never
counts as a proxy. A wider range an
earlier version took stays in the list, is not used, and is named under the
field until you change it.
Empty, the default, means every request counts for the address it connected
from. The relay an instance serves under Pairing reads the same list for its
own count of failed handshakes.

## A forgotten password

**Forgot password?** on the sign-in page has KnightLoader write a code where
only somebody with access to the machine can read it:

- In a container, to the container log. On Unraid: Docker tab, KnightLoader
  icon, **Logs**. Elsewhere `docker logs` followed by the name of the container.
- A server started from a terminal or as a service, to its own output: that
  terminal, or the service's journal (`journalctl -u` followed by the name of
  the service).
- The desktop app, and a server whose output goes nowhere, to the file
  `password-reset-code.txt` in the data directory. On Linux and macOS only
  the user KnightLoader runs as can read it; on Windows it takes the
  permissions of the data directory, which by default is your own profile.
  The file is removed once the code is used or has run out.

Enter the code and a new password on the sign-in page and you are signed in. A
code is valid for 10 minutes, and a new one is written at most once a minute.
It has twelve characters, so wrong guesses do not use it up, and nobody can
keep you from resetting by guessing. The new password switches two-factor
authentication off, removes every passkey and every API token, signs out every
other browser and ends every session made before. An instance in a pairing group
leaves it: it gets new connection words that nobody else holds, and every
phone, browser extension and other
instance has to pair again with the new words, which Settings > Pairing shows
once you are signed in. For 30 days it tells the devices that still hold the
old words that it was reset, in an answer signed with its old key, and on a
relay it serves itself the old words reach this instance and nobody else (see
[Connecting](connecting.md)). The page after the reset lists what
was removed.
Settings that run something, such as event
programs, scripts and the end-of-queue action, are left as they are: if
somebody else may have had access, look through them.

The code is never sent over the network, and it appears neither on the log
page, in the log file nor in a diagnostics bundle. Somebody who only reaches
the web interface cannot reset anything.

Anybody who can read the container log or the service's output can reset the
password and take the instance over. That is root on the host, anybody who can
use the Docker socket, even only to read from it, and access that is otherwise
read-only: a log viewer such as Dozzle, or a log shipper and everybody who
reads what it collects. Keep that access to people who may own this instance.

A code works only where KnightLoader has opened its data directory. After a move
to another machine it takes the password or a
[recovery code](installing.md#recovery-codes).

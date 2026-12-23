# Connecting

Four things can talk to a KnightLoader: the web UI it serves itself, a desktop
build, the Android app, and the browser extension. Any of them can also talk to
a *second* KnightLoader. This is how each of those connections is made, and what
happens when one of them cannot be.

The short version: twelve words connect every instance you run, on one
network and across networks alike. The relay section after that is for anyone
who wants to run the relay themselves.

## On one network

Instances pair with the twelve words alone, described in the next section.
Once they share a phrase, the ones on one network find each other by
themselves. Each announces itself every five seconds over UDP multicast, to an
administratively-scoped group that routers do not forward off the local
network.

A member tags its announce with a MAC over everything in it, its time
included, under a key derived from the phrase
(`SHA-256("knightloader/peer-auth/v1" || secret)`). Another member recognises
the tag and files the announcer as a member it can call directly; to anyone
else the tag is noise and says nothing about the phrase. An announce older
than two minutes does not pass, so one played back later does not bring a
departed member back. Members on one network call each other over plain HTTP
at `/api/group/call`: every call is sealed under the frame key, as over the
relay, signed with the peer-auth key and refused when it is stale or has run
before. The relay only carries what cannot go directly.

Nothing in an announce is trusted. Anything on the network can send one, so the
fields are length-capped on arrival and the list is bounded. Multicast blocked,
or no network at all, only means the members reach each other through the
relay.

Older releases could also add an instance by its address. Such instances are
gone from the Instances page after the update, which names them once, and they
join the group with the phrase like any other.

## Across networks: the connection phrase

**Settings → Pairing → Generate phrase** on the first instance. Twelve
words come back, in a window beside the QR code for the Android app, with Copy
next to Close. On every other KnightLoader you run, press **Enter phrase** in
the same place and paste them into the window it opens, and they find each
other on one network and, through the relay, across networks and behind NAT,
with no port forward, no domain and no account. The **Pairing** button on the Instances page leads
there, and stands in the middle of that page while there is no group yet.

The section opens with the same three steps as numbered cards. The field for the
words takes a paste as it comes: one word per line, numbered, or separated by
commas. Twelve numbered slots fill as you type, a word that is not on the list
is named with its position straight away, and **Pair** stays off until all
twelve are known words. **Paste** beside it reads the clipboard into the field
the same way. A browser that will not hand the clipboard to the page, outside
HTTPS or with the permission refused, gets one line asking to paste with
Ctrl+V or a long press instead.

A badge at the end of the phrase card's first line says where the instance
stands. How the relay is doing is on the relay card, not here.

| Badge | When |
| --- | --- |
| New group | right after **Generate phrase**, while the next instance has not come |
| Searching | the first minute after entering the phrase, or while members that came are out of reach |
| Still alone | a minute has passed and no other instance or phone has shown up |
| Paired | another instance of the group, or the Android app, is there right now |

Below the badge the card lists the group, one row each and all of one height:
this instance, the other instances with Direct or Via relay, and the phones
that are connected. **Show phrase** opens the words in the same window
**Generate phrase** does, after the login password if one is set.

The server keeps when the instance joined its group and whether anyone has
come since, so the minute counts on its clock and survives a reload. A group
from a build before this counts as joined when the instance starts.

**Still alone** comes with what to do, in two tiles side by side. **Nothing
entered over there yet?** opens the window with the twelve words. **Generated
a phrase over there too?** is the usual cause, two instances that each
started a group of their own: it opens the window **Enter phrase** opens, and
**Pair** there joins the other group in one step, since nobody is in this
one. Without a relay the card
adds that an instance on another network cannot find this one. With a relay
that cannot be reached, one line says so and **What to check** lists it:
outgoing HTTPS on port 443 to `parleyport.halleluja.design`, a firewall or DNS
filter, and for your own relay whether it runs and its address is right.

Before the instance has a phrase it dials no relay, since the relay key comes
from the words, so the relay card says **No group yet** rather than Not
connected. **Generate phrase** pressed by mistake is undone with **Enter
phrase** under "Already have a phrase?", which leaves the empty group and
opens the window for the words.

Every instance tells its group where its web interface is: its first known
domain (the addresses you type under **Settings → Pairing**; a name a request
arrived on is never added there), else its address on its
network, such as `192.168.20.86:8749`. The address travels in the announce
members already send, sealed on the relay and signed on the network. An
instance drops it from an announce that comes from outside the group. **Open**
on the Instances page goes there. No page shows it, and neither does the phone
or the browser extension.

The words *are* the credential. Whoever has them reaches every instance in the
group, so keep that in mind before you read them out over the phone.

The words carry a 128-bit secret and nothing else: no address, no name. The
default relay is `parleyport.halleluja.design`, run by the project, and its
address is compiled into every build, which is what keeps this to twelve words
instead of a URL plus a key. An instance on a relay of its own puts that
relay's address in the QR code beside the words and into what **Copy** gives,
so the Android app finds the group there (see
[The Android app](#the-android-app)). Another instance that gets such a copy
pasted reads the words and leaves the address out.

The list they are drawn from is BIP39's, the one hardware wallets use. That
has nothing to do with cryptocurrency, and the UI never calls this a wallet
seed: those
2048 words were chosen so no two share their first four letters, none are
near-homophones and none carry accents, which is what makes a phrase safe to
read down a phone line and to type on a mobile keyboard. Four checksum bits
ride along, so a mistyped or swapped word is refused on the spot, naming the
word and its position, rather than becoming a connection that silently never
finds its sibling.

**The relay never learns the phrase.** What an instance sends is
`SHA-256("knightloader/relay/group-key/v1" || secret)`. The relay matches
connections that present the same derived key and forwards frames between
them; it has no account list, no registration step and no database. So whoever
runs it (us at `parleyport.halleluja.design`, or you) cannot reconstruct anybody's
words.

**And it cannot read what it forwards.** A *second* key comes out of the same
secret under its own domain, `SHA-256("knightloader/relay/frame-key/v1" ||
secret)`, and every proxy frame is sealed with AES-256-GCM under it. The relay
sees which instance a frame is addressed to and which request it answers,
because it routes on those, and nothing else: not the path, not the body, not
who is asking. The two domains are what makes this work: the
relay is handed the group key in every hello frame, so a frame key derived
from *that* would be one it already holds.

The routing fields are bound into the seal as additional data, so a relay
cannot take a frame addressed to one instance and deliver it as another's. The
one field it does author is the error it returns when nobody is connected
under a target id, which it has to, holding no key. That lets a hostile relay
claim an instance is absent (a denial of service it could equally perform by
dropping the frame), but not fabricate an answer: a response with no sealed
payload is never mistaken for one.

Instances pair by the phrase alone. Older releases also took a relay key typed
in by hand, whose frame key came from the relay key itself, so the relay
operator could read the traffic. An instance paired that way stands alone
after the update, and its Pairing page asks to pair it again with the words.

**Every member signs its own calls.** The words are shared, so a sealed frame
only proves that its sender holds them. On top of that, every instance, the
Android app and the browser extension make an Ed25519 key of their own when
they join a group, and sign every call with it, inside the seal. A member's id
is made from its key: the hex of the key's SHA-256, after `phone-` for the
app and `browser-` for the extension, and its first 40 hex digits for an
instance. An instance takes a call only when the id it names is the one its
key makes, so nobody holding the words can sign in under another device's id,
not even one that has not called yet, and the owner never approves a stranger
under a known name. The shapes differ by kind, so no device can be listed,
approved, refused or removed under an instance's id, and no instance under a
device's. A call without a signature is refused with a message that says so:
a phone or a browser that cannot make a key, or still runs a build from
before keys, is told to update. An instance remembers each member's key the
first time it signs a call there.

Limits count per key, so one member cannot use up another's share. Each key
can have 16 calls waiting on an instance at once. An instance takes at most 64
new keys an hour, no more than 2 of them through one relay connection or one
address on your network, and keeps 64 in all, of which at most 16 wait for
approval. Once the hour's 64 are taken, or 16 keys wait, new keys wait until
there is room again, and a key that waits for approval is never dropped to
make room for another: refuse the ones you do not know on the Pairing card.
When the list is full, a phone's or a browser's key that was approved and has
not been used for 30 days makes room. Approving counts as use, on every
instance the approval reaches, and an instance's key never makes room. A
request id is used up
only for the key that sent it, and only once the instance knows that key, so
nobody can block a member's calls by sending their ids first or by filling the
record with keys of their own.

**Another instance needs only the words.** Entering them puts it in the
fortress of the phrase, and the instances there take it in within a second or
two, with nobody approving it. Whoever has the words can add an instance of
their own that way, so give them to nobody else.

**A new phone or browser waits for approval.** One that enters the words is
listed under **Waiting for approval** on the Pairing card of every instance it
reaches, with its name, its kind and the start of its key's hash, and can do
nothing in the group until somebody approves it there with **Approve**. So
does an instance outside the fortress: one on a version before 3.2.0, one that
left it with **Leave fortress**, or one that enters the words after an
instance was removed. The name is whatever the device announced, so compare
the key instead: every device shows its own in the same four groups, an
instance on its Pairing card, the Android app under Settings, Pairing,
and the extension on its options page under Group. Without a login password
anyone who opens the page can approve. The approval, or **Refuse**, reaches
the other instances of the group, so one decision is enough. The device itself says that it waits and where to
approve it: the app and the extension with a message, an instance with a line
on its own Pairing card, even before its owner approved the other instance.
Two instances outside the fortress approve each other both ways, each on its
own Pairing card. While that card is open, an instance calls the others it
sees in the group, so each lists the other as waiting as soon as both cards
are open.

**Removing a device**, or refusing it, takes back its key on every instance
the decision reaches, and that key is never accepted there again. Like an
approval, a removal is made on one instance's Pairing page and passed on to
the others. A removed phone or browser cannot use its old id again either. An
instance that was removed forgets the words, and from then on they let no new
instance in by themselves. Whoever still has them can come back with a new
key, and so under a new id, but only as a new device that waits for approval.
After **Change phrase** on the fortress card the old words let nobody new in.

The **Relay** card under the phrase card picks the relay: **Project relay**,
**Own relay**, **Instance as relay** or **No relay**, with a badge that says
Connected, Not reachable or No relay. The phrase card shows the same badge
beside its state. **Instance as relay** makes this instance the relay of the
group, which works for any instance that can be reached from outside. For
your own relay the card names the two ways to run one, the
[ParleyPort](https://github.com/junkerderprovinz/parleyport) container or an
instance that serves as the relay, and takes its address, which every
instance in the group needs;
the same phrase then works against it, because the phrase carries the secret
and not the address. An address starting with `ws://` or `http://` is allowed,
for a relay on your own network, with a warning that the relay key then
crosses the network unencrypted. The Android app and the browser extension do
not follow such a relay: they only connect over TLS. **What the relay sees** opens the route
picture, what the relay sees next to what it never sees, and how the traffic
is encrypted. The same fields are `relayMode`, `relayUrl` and `relayServe`
under **Settings → Advanced**.

**No relay** keeps the group to one network: its members still find and call
each other there, but nothing outside it reaches them. The Android app and
the browser extension always come through a relay, so they need one.

**A login password is recommended, not required.** Without one the phrase
card says that anyone who can open this web interface can control it, and
through it the downloads of every instance in the group, with a button to the
Security page, where the password is set. The note can be closed, and stays
closed in that browser. Without a password **showing the phrase again** opens
the words straight away, with a warning above them that anyone who can open the
page can see them and a button to the Security page. The desktop app's own
window, which nobody else can reach, shows them without that warning. With a
password set, **showing the phrase again** asks for it once more. A live
session is not enough: it may have been opened hours ago on a screen nobody is
sitting at, and what is behind that button is not this instance's password but
the key to every instance in the group.

**Leaving** forgets the secret and stops dialling. The other instances keep
going without it; a phrase is a group, not a pairing.

**A password reset leaves the group too.** The instance gets new twelve words
that nobody else holds, so every phone, browser extension and other instance
pairs again with them. For 30 days after the reset it stays on the old group's
relay key and answers every call made with the old words with "this instance
was reset", which the app and the extension show as a sentence telling you to
pair again with the new words. It signs that answer with the key it had in
the old group, so nobody else holding the old words can send it. On a relay
the instance serves, a connection announces the instance's id on the old key
only when it proves that key. It keeps only
that key and the two keys derived from the old words for this, never the
words themselves, and runs nothing such a call asks for. If the instance
serves the relay itself, the old relay key reaches only this instance there,
so the old words cannot be used to meet anybody else on it. See [A forgotten password](configuration.md#a-forgotten-password).

## When neither can reach the other: the relay

Both ends dial *out* to a relay and meet there, so neither needs a public
address, a port forward or a domain. Traffic is JSON frames over one WebSocket
each.

This is the same machinery the connection phrase uses, reached the manual way:
a URL and a key you choose and type into both ends, rather than twelve words
that carry the key and already know the address. The phrase is the shorter
road to the same place; this one exists for anyone who wants to name the relay
and the key themselves.

There is an official relay, `wss://parleyport.halleluja.design/relay/connect`,
which is what a phrase points at unless you override it, and running your own
is a first-class option, not a fallback. Run [ParleyPort](https://github.com/junkerderprovinz/parleyport) anywhere both ends
can reach, put the same key in both, done. Set `PARLEYPORT_DOMAIN` and it
terminates TLS itself, getting and renewing its own certificate over
TLS-ALPN-01: no reverse proxy, no certbot, no renewal cron, and no port 80. The
challenge completes inside a handshake on 443, so the firewall in front of it
opens one port.

The project relay carries up to 5 MB/s and 2 GB a day for each group, since
all groups share it. Only what goes through the relay counts. Instances on one
network use none of it, and neither do instances that connect to each other
straight through their routers. KnightLoader needs little of the allowance:
its instances exchange lists, links and the pages of a remote window, and each
one fetches its downloads itself. Your own relay has no limit unless you set
one with `PARLEYPORT_BRIDGE_RATE`, `PARLEYPORT_BRIDGE_DAILY` or
`PARLEYPORT_BRIDGE_MONTHLY`.

`PARLEYPORT_DOMAIN` takes a comma-separated list, and the certificate covers
every name in it. That is for one situation and it is worth knowing before you
need it: moving a relay to a new address. Old clients keep dialling the old
name, and a whitelist of one would stop issuing a certificate for it the moment
you switch, so those clients fail in the handshake instead of moving across.
Run both names for as long as anything still dials the old one, then drop it.

Older releases came with a relay image of their own, which is no longer
published. ParleyPort took its place and reads the same `KL_RELAY_…` settings,
so pointing that container at `junkerderprovinz/parleyport` is all it takes.
Only the certificate folder moves, from `/var/lib/knightloader-relay/certs` to
`/var/lib/parleyport/certs`: mount your volume there, or ParleyPort simply
fetches a new certificate.

The relay takes all of its settings from the environment. Its one flag,
`-version`, prints the version and the commit it was built from and exits
without opening a port. Any other flag or argument is refused, so a mistyped
flag cannot start a relay. `knightloader -version` does the same
for the server.

### Or let one instance be the relay

**Settings → Pairing → Relay → Instance as relay**
(`relayServe`). The relay then answers under `/relay/connect` on the address
that instance already uses, behind the same reverse proxy and the same
certificate, and the other instances put that address in their own relay
address field. It needs no second container, no second port and no second
certificate. Beside the socket, `/relay/bridge` carries a stream between two
members that reach each other through the relay alone, sealed end to end like
everything else, and `/relay/ygg` links the members' Yggdrasil nodes to the one
the relay runs for their group, so a proxy in front passes all three paths with
WebSocket upgrades allowed.

For direct links between the members, the relay also answers STUN on the UDP
port of the address the others dial, which is 443 for an `https://` address.
Forward that UDP port to the instance's own port, 8749/udp in the container.
Without it the members still link over Yggdrasil, only through the relay.

For an instance a proxy serves under a path, enter the address with the path,
such as `https://example.com/kl`, and the others dial `/relay/connect` below
it. A `relayUrl` whose path already ends in `/connect` is dialled as it stands,
for a relay a proxy has mounted somewhere else.

It admits only the relay key that instance's group dials with, so switching it
on does not turn a published address into a meeting place for whoever finds
it. With the switch off, `/relay/connect`, `/relay/bridge` and `/relay/ygg`
answer 404 and STUN gets no answer, the same as any build that never had the
feature.

What this does *not* change is the one requirement a relay has: it is the third
point both sides dial out to, so it has to be reachable by both. Turning it on
inside a desktop install that nothing can reach from outside gives the other
instances nothing to dial. The instance that hosts it is the one with the
address (a server, a NAS, anything already behind a domain), and the ones
behind NAT are what it exists to connect.

The relay operator carries your frames, so they see who is talking and when,
and a relay you do not run is a relay you are trusting with that. Run your own
if it matters. They cannot read your phrase: they only ever receive a hash of
it.

**Being on the relay is what authenticates a sibling.** A request arriving
this way came off a socket the relay only joins to other connections
presenting the same group key, so the sender has already proved it holds the
phrase before any handler runs. There is no second credential to exchange,
which is what retired the pairing code: whoever can present the group key
could have joined the group and been handed one anyway.

That makes the reachable surface the thing to bound, and it is an allowlist
of routes rather than a property each route happens to have. A sibling may
read and drive **tasks, links and the queue**, answer or skip the captchas
holding them up, load a widget captcha's page for the phone and say when it
will not load, and may read whether a password is set,
who else is in the group, and the instance's own accent and corner shape. It
cannot read the settings or the accounts, change the password, mint an API
token, or ask for the phrase back. A route added later is outside the list
until somebody puts it in. Anything off the list answers 403 with the code
`ownLoginNeeded`, which the web interface and the app turn into "sign in on
that instance's own web interface"; a path no route serves answers 404.

Opening an approved instance in a window goes further than that list. The
window shows its whole interface, the settings included, and changes them as you
would at its own address. Its sign-in, the fortress, pairing, backups, restarts
and updates stay closed there. Approve an instance only if you trust it that
far.

Some things stay with the instance's owner even on the allowed routes. A
member picks a download folder only inside the download folder or a
category's folder, removes rows but erases the files behind them only from an
approved phone, where the app asks first, and reads the tasks without their
archive and download passwords, without a sign-in or a passkey inside a link,
and with each tracker cut to its host.
Approving, refusing and removing a device start on an instance's own Pairing
page. The other instances take such a decision only from an instance that
signs with an approved key, so a phone or the extension cannot approve,
remove or make an instance leave. Leaving the group is done on the instance's
own page alone. A phone or extension that was removed drops the whole group
the next time it calls an instance that knows.

**A group call carries no token, and its answer is signed.** A phone, the
extension or another instance calling a member sends no API token: its own
key signs the call. The instance that answers signs the answer with its key
too, and the caller takes it only when that key is the one the instance's id
is made from, and, on another instance, only once that instance was approved
there. The signature covers the call it answers, by a hash of that call as it
arrived, sealed, so an answer the instance gave to somebody else's call, or to
this call changed on the way, counts for nobody else, and an instance answers "removed" only to a call
signed by the key the removed id is made from. Whoever holds the words can
seal an answer, but cannot sign one, so nobody who takes an instance's place
on the relay or on your network can answer for it, tell a phone it was
removed or reset, or read a credential from the calls. On the relay, a
connection takes over an id that is already connected only when its hello
proves the key behind that id, which is how an instance or a phone whose old
socket the relay still holds gets back in. The relay opens every connection
with random bytes of its own that the proof signs, so a hello somebody saw
proves nothing on another connection. A relay you run yourself needs a
current ParleyPort for this.

The proof also names the relay the device dialled, by its host name without
the port, and a relay takes it only under a name of its own. So a relay a
device dials with the same key cannot pass another relay's random bytes on to
it and use the proof there. An instance that serves the relay goes by the name
a connection reached it under, when it answers on that name, and by its known
domains. A ParleyPort relay goes by the address the instances dial it at,
set in `PARLEYPORT_PUBLIC_URL` such as `https://relay.example.com` (several
separated by commas), and by the names in `PARLEYPORT_DOMAIN`. With neither set
it goes by the Host header each connection arrives with, which whoever opens
the connection writes, so a relay that can be reached from outside your network
needs one of the two. Behind a reverse proxy, set `PARLEYPORT_PUBLIC_URL`.

A relay peer is never written to disk. It exists for as long as the relay sees
it, and one remembered across a restart would be a peer that cannot be reached
and cannot be explained.

## The Android app

- **The phrase** is the one way in, as it is in the browser extension: twelve
  words, typed or scanned from the QR the web UI shows beside them, and every
  instance in the group appears at once, with no address, no token and nothing
  to look up. The phone derives the same key its siblings do and dials the same
  relay, which is what authenticates it, so a password on an instance costs
  nothing extra here. The field reads a paste the way the web UI's does: twelve
  numbered slots fill as the words arrive, a word not on the list is named with
  its position, and **Connect** stays off until all twelve are known words.
- **The relay's address comes with the words.** An instance set to its own relay
  adds that relay's address to its QR code and to a copied phrase, on a line
  under the words, and the app pairs there. Words without an address pair on
  the default relay, so scan the code or paste the copy when your group runs its
  own. Where the phone cannot scan and the instance offers no **Copy**, paste
  the words with the address behind them, such as
  `wss://relay.example.com/relay/connect`. The app takes only an address that
  starts with `wss://`, and says so otherwise. On the default relay the code
  holds the twelve words alone, so every build of the app reads it; a build too
  old for the second line refuses the longer code because it counts thirteen
  words.
- **The phone has a card of its own** on the Instances page of every instance
  in the group: the device name Android reports, Connected or Not reachable,
  and when it was last seen. It announces itself on the relay with that name
  and the kind `mobile`, which keeps it apart from the instances and from the
  browser extension. A connected phone counts as somebody in the group, so an
  instance whose only partner is a phone shows Paired.
- **A connection saved by address** in an earlier build of the app leaves the
  list on the first start after the update, and the app names it once and asks
  for the phrase. Those builds took the address
  typed in, scanned from the QR code the Security page showed then or found with **Find on this
  network**, plus a token where the instance had a password.

  Find on this network, in those builds, asks every address on the phone's own
  /24 for `/api/health` over HTTP and fills in the address of anything that
  answers as a KnightLoader. React Native has no UDP socket, so the app cannot
  join the multicast group the servers use.

  That route is frozen because of this. It answers `{"status":"ok","version":…}`
  on a 200 for as long as the process is up, whatever is actually wrong with the
  instance, and those builds compare that string literally, so an instance that
  answered `degraded` would stop being findable by every phone still running
  one, and phones update on their own schedule rather than with the
  container. The container's own `HEALTHCHECK` and the Click'n'Load bridge read
  it the same way. New fields may be added to it; the two that are there may not
  move, and the status may not stop being `ok`.

  The real state is a second, session-guarded readout: `GET /api/health/detail`
  answers every part of the instance with a state of its own, the queue by why
  it is waiting and why it failed, room on the target folders and how long the
  process has been up. `GET /api/metrics` is the same reading as Prometheus
  exposition text and answers 404 until the switch on the Advanced settings page
  is turned on. Neither is open, and neither is forwarded to a peer over the
  federation or the relay: both describe *this* machine's disks and sidecar, and
  a row of them drawn under a peer's name would name the wrong box.
- **Captchas** are answered on the phone. A card on the instance's downloads,
  a count on its overview card and a banner over the open screen lead to a list
  of what is waiting, and picture and click captchas are answered right there.
  reCAPTCHA, hCaptcha and Cloudflare Turnstile open in a window of their own.
  The app fetches the instance's widget page over the relay and shows it under
  the address of the hoster's page the captcha came from. The captcha service
  then sees the hoster's website, as it would in a browser on that page. Many
  hosters tie their captcha to their own domains, and every Turnstile key is
  tied that way, so anywhere else the service refuses to run.
  The banner also says when a captcha timed out or was answered somewhere else,
  as the web UI's messages do.

  The app watches the instance it has open, and only while it is in front; the
  overview counts what waits on the others. A captcha that arrives while the
  app is in the background is announced when you come back to it, as long as
  Android has kept the app in memory. After Android has closed it, the card on
  the downloads still shows what is waiting, but no banner comes up. The app
  also keeps its own connection in the background and posts a notification for
  a new captcha, even when it is closed and after the phone restarts. With
  **Stay connected** switched off in its **Notifications** settings, it does so
  only while one of your instances is busy. The background connection does not count as watching.
  While the app watches, the instance
  counts you as watching for the captchas the app can answer, which is every
  kind except a captcha service KnightLoader does not know. With **Only when
  nobody is watching** switched on on the Accounts page, the captcha
  accounts wait for your answer on those first, and a captcha the app cannot
  answer does not wait for it. Nor does a widget captcha that will not load in
  the app, until Refresh loads it after all. The card
  says what the captcha accounts are doing, as the web UI's captcha window does.

## The browser extension

The extension takes the same twelve words, and the relay's address when the
group runs its own. There is no instance address field, no token field and no
sync button on the options page any more. The extension carries its own relay client (`extension/src/relay.js`) and derives
the group key from the phrase with a WebCrypto port of `kit/phrase`
(`extension/src/phrase.js`), so it is a group member in its own right rather
than a guest of one configured instance.

That replaces the whole previous shape and everything that hung off it:

- **The roster is read live**, when a window opens, instead of being stored and
  synced. An instance that is switched off is not offered; one that came online
  a minute ago is. Nothing tells this browser anything. It asks.
- **A peer with no address of its own** (a desktop build, or one reachable
  only through a relay) is now reached *directly* through the relay, not
  forwarded on its behalf by a sibling that happens to have an address.
- **Sends are `POST /api/links` over the relay**, admitted because membership
  is the credential. No window opens, no session cookie is involved, and the
  `sameOrigin` guard is not worked around, because it is not on that path.
- **Which relay** is the **Relay** field under the phrase. Left empty it is the
  project relay. For an own relay or an instance serving as the relay it takes
  the address the instances have, `https://` or `wss://`, and dials
  `/relay/connect` below it as they do. A phrase copied from an instance on its
  own relay fills it in when pasted. A `ws://` or `http://` address is
  refused. An instance serving the relay takes the extension's socket although
  its `Origin` is the extension's own (`chrome-extension://`, `moz-extension://`,
  `safari-web-extension://`), on `/relay/connect` alone. Any other site is
  still refused there.

The extension asks for no site access at install time. Click'n'Load, taking
over downloads and finding media each ask for it when switched on; see
`docs/browser-tools.md`.

## API tokens and their rights

A script, Sonarr or a dashboard signs in with an API token: **Settings →
Security → API tokens → New token**. Every token has a name, can be revoked on
its own, and carries some of four rights:

| Right | What it covers |
|---|---|
| Read | the download list, the queue, the history, the statistics, the health readout and the live stream |
| Add | links, torrents, NZB files handed over by Sonarr or Radarr, and containers |
| Control | pausing, resuming, removing and reordering downloads, the queue's own switches, captchas, unpacking, and the accent, corners and rainbow the apps take over |
| Admin | settings, accounts, tokens, instances, scripts, the logs, backups and restarts, and picking the folder a download goes to |
| Fortress status | how the instance is doing and its event log at `/api/fortress/v1/status` and `/api/fortress/v1/log`, and nothing else |

The window that creates a token offers five presets: **Full access** (every
right), **Add and read**, **Read only**, **Fortress status only**, and
**Custom**, which shows one switch per right.

**Fortress status only** is the one for a dashboard such as Homepage or
Homarr. It reads what the other apps of a fortress read: the state, what needs
you, the running downloads and the log, with texts in the language the
dashboard asks for (`?lang=de` or its `Accept-Language`). A token with Read
opens these two addresses as well. Without any token they answer 401, also on
an instance without a password.

**Add and read** is enough for Sonarr and Radarr, through either of their
doors. Through SABnzbd's they send their key in the address (`?apikey=`), where
it ends up in the log of any proxy in between, and a key that can only add and
read is a smaller loss than one that can change the password. When Sonarr clears a finished download after importing it, the
bridge stops reporting it. The download itself stays in your list unless the
token also has Control; then it is removed, with its files if Sonarr asks for
that. Removing a download that is still running needs Control: without it
Sonarr shows the refusal, and the download carries on and stays in Sonarr's
queue.

Through qBittorrent's door Sonarr also resumes every torrent right after adding
it, which Add covers as long as nothing in the torrent was paused. Resuming a
paused torrent needs Control, and so do the qBittorrent settings in Sonarr that
act on a torrent after the add: Priority "First", Initial State "Force Started"
and a Post-Import Category. With Add and read the torrent stays as it was.

Such a key cannot pick where files land either. A `dir` in `POST /api/links`
or `POST /api/tasks/options`, or a save path in qBittorrent's `torrents/add`
or `torrents/createCategory`, needs Admin, whatever the route needs otherwise,
because a folder of the caller's choosing could be any folder the instance can
write to. Without one, links go where the download folder, a category or a
Packagizer rule puts them.

**Read only** suits a dashboard, or a monitoring system reading `/api/metrics`.
The switch of the Sonarr bridge and the one for `/api/metrics` warn in their
(i) when no token has the rights they need.

A play link comes from `POST /api/tasks/{id}/play`, which needs Read. A player
app opens the link without a token, so the link itself is the key: it opens
that one file and nothing else, for twelve hours, and anyone who has it can
play the file in that time.
The link stops working before that when the instance restarts, when the token
that asked for it is revoked, and when you change the password or sign out
everywhere. For a torrent of several files that is the
file Play picked, not the rest of the torrent. The answer also gives the
file's `size` and `type`.

`GET /api/tasks/{id}/range?from=…&length=…` sends that many bytes of the file
from `from` on as a plain 200, at most 4 MiB at a time, and needs Read too. The
phone app plays a file through it, because neither the relay nor a stream on
the local network carries a `Range` header.

A call the token has no right to is answered with a 403 that names the missing
right:

```json
{"error": "this API token does not have the \"control\" right", "code": "tokenScope", "params": {"scope": "control"}}
```

The SABnzbd door puts the same sentence in SABnzbd's own error document,
because that is what Sonarr shows, and the qBittorrent door sends it as the
text of its 403. `GET /api/help` lists the right each route
needs as its `scope`. The table behind it is `internal/api/scopes.go`, and a
test fails for any route missing from it, so a new route cannot be reached with
a narrowed token until somebody has decided which right it needs.

Only tokens are narrowed. A browser signed in with the password, a sibling that
came in over the relay with the phrase, and the tokens instances hand each
other when they pair all have every right. A token made before tokens had
rights keeps all four, so scripts and apps set up earlier keep working. A token
that may manage tokens can only issue ones with rights it holds itself. A call
a token forwards to another instance is checked here, against the right it
would need on this instance, before it leaves; forwarding needs no right of its
own, so a token that may only add can add links on a peer too.

A call that changes something and carries a body sends it as JSON, with
`Content-Type: application/json`; any other body is answered with 415, so
`curl` needs `-H 'Content-Type: application/json'` next to `-d`. A form on
another website can only post the other kinds, which is what this closes. The
uploads take a multipart form, and the SABnzbd and qBittorrent doors take what
Sonarr and Radarr send, each with its own credential. A request the browser
marks as started by another site (`Sec-Fetch-Site: cross-site`) gets a 403 on
every route.

Without a password set, the API is open to whoever reaches the port, under any
name. Set a password once someone other than you can reach the port.

The rights are kept in `token-scopes.json` beside `tokens.json` in the data
directory. A token stays as narrow as it was even after going back to a
release without rights for a while and upgrading again.

The secret is shown once, when the token is made. The instance keeps a hash of
it and never sends it back.

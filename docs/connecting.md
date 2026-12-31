# Connecting

Twelve words connect all your KnightLoader instances, the Android app and the browser extension. You need no account, no domain and no port forward.

## Connect with the twelve words {#twelve-words}

1. On your first instance, open **Settings > Pairing** and click **Generate phrase**. Twelve words appear, with a QR code for the Android app.
2. Click **Copy**.
3. On every other instance, open **Settings > Pairing**, click **Enter phrase**, paste the words and click **Pair**.

![The Pairing page of an instance in a group, with the phrase card and the list of its instances and phones.](assets/screenshots/connecting-pairing.png)

The others show up on the **Instances** page, where you control their downloads. **Open** shows the whole interface of another instance in a window. If the instance you want to open has a password, this only works when the instance you click on has one too.

!!! warning
    The twelve words are the key. Whoever has them can add an instance to your group without anyone approving it. Give them to nobody else, and set a password under **Settings > Security**, because without one everybody who opens the page can read them.

| You see | What to do |
|---|---|
| **Still alone**, with a phrase generated on both | Click **Generated a phrase over there too?** and enter the words of the other instance. |
| **Still alone**, with no words on the other one | Click **Nothing entered over there yet?** and enter the words it shows on the other instance. |
| **Relay not reachable** | See [the relay](#relay). |

To see the words again, click **Show phrase**. To take an instance out, click **Leave group** on it.

## Approve or remove a device {#approve}

A new phone or browser can do nothing until you approve it:

1. Open **Settings > Pairing** on one of your instances. The device is listed under **Waiting for approval**.
2. Compare the key shown there with the one the device shows for itself. On a phone it is in the app under **Settings > Pairing**, in a browser on the extension's settings page. The name is no proof, since a device picks its own.
3. If the two keys match, click **Approve**, otherwise **Refuse**. One decision counts for the whole group.

After you removed an instance, new instances wait for approval too. They show their key under **Settings > Pairing**.

| | An approved phone or browser |
|---|---|
| Can | see and control downloads, the queue and subscriptions, add links, answer captchas |
| Can only on a phone | delete downloaded files, after a question. **Open** on the card of another instance shows its whole interface, settings and accounts included, once you sign in there with the password of that instance |
| Cannot | change the password, make API tokens, see the twelve words, read the settings and accounts outside of **Open** |

On a phone, **Open** is refused by an instance without a password or with **Require sign-in** off.

An approved instance can do more than a phone or browser. Whoever clicks **Open** there for another instance can also see and change the settings of that one in the window. Only the sign-in, pairing, the relay, backups, restarts, updates and the [fortress](mcp.md#fortress), the link with your other apps, stay closed there. Approve only what you trust that far.

If the phone app shows one of your instances as **Waiting for approval**, your instances disagree about who belongs to the group. Compare the key on the card with the one that instance shows for itself in its web interface, under **Settings > Pairing**. Then tap the card, open the **Collector** tab and tap the plus button. In that menu, choose:

- **Make default** if the keys match. The app then opens this instance first, and it is approved on this phone.
- **Remove** if they differ.

In the browser extension, choose that instance in the popup.

**Remove** takes a device out on every instance. With the words it can only come back as a new device that waits for approval.

## On one network {#same-network}

Instances on the same network find each other by themselves once they share the words, and talk directly. The list on the Pairing page then says **Direct**.

This search does not get through Docker's default bridge network. Such a container is reached through the relay instead.

## The Android app {#android}

1. Install the app, see [Installing](installing.md).
2. Add a connection and tap **Scan the QR code**. On your instance the code is under **Settings > Pairing**, behind **Show phrase**.
3. Tap **Add all**.
4. Approve the phone, see [above](#approve).

You can also paste the words and tap **Connect**. If your group runs its own relay, scan the code or use **Copy** on the instance, because both bring the relay's address along.

The app talks to your instances through a [relay](#relay), a server that passes messages on, even at home. That way [captcha answers](captchas.md) and [shared links](browser-tools.md#share) arrive from anywhere. Only a file you play or save at home comes straight from the instance. You need no open port for it.

## The browser extension {#extension}

Enter the same twelve words on the extension's settings page, then approve the browser. The steps are in [Browser tools](browser-tools.md#extension).

## When neither reaches the other: the relay {#relay}

Instances on different networks both dial out to a relay and meet there. The project runs one at `parleyport.halleluja.design`, and every instance uses it without any setup. It carries up to 5 MB/s and 2 GB a day for each group. Direct connections do not count, and neither do downloads, since every instance fetches its own.

| The relay sees | It never sees |
|---|---|
| a hash of your twelve words, which cannot be turned back | the words themselves |
| the IP addresses of your devices | your links, files and file names |
| which instance a message is for, how big it is and when it arrives | what the message says |

You pick the relay under **Settings > Pairing**, on the **Relay** card:

| Choice | Use it when |
|---|---|
| **ParleyPort** | you want no setup |
| **Self-hosted** | you want [your own relay](#own-relay) |
| **This instance** | [one of your instances](#instance-relay) can be reached from outside |

![The Relay card with the choices ParleyPort, Self-hosted and This instance and the badge Connected.](assets/screenshots/connecting-relay.png)

If the card says **No connection**, check that the instance may open HTTPS connections to port 443. A firewall or DNS filter must not block the relay's address. **No group yet** means the instance has no words so far.

## Run your own relay {#own-relay}

Your relay is a small container, [ParleyPort](https://github.com/junkerderprovinz/parleyport), on a machine all your devices can reach. It has no data limit unless you set one.

With a domain, it fetches and renews its own certificate. Open port 443 for TCP and UDP. In the command, replace `relay.example.com` with your domain and `/path/to/parleyport` with a folder on this machine that will hold the certificate:

```sh
docker run -d --name parleyport --restart unless-stopped \
  -p 443:443 -p 443:443/udp \
  -e PARLEYPORT_DOMAIN=relay.example.com \
  -v /path/to/parleyport:/var/lib/parleyport \
  junkerderprovinz/parleyport:latest
```

Behind a reverse proxy, it listens on port 8760. Put in your domain here too:

```sh
docker run -d --name parleyport --restart unless-stopped \
  -p 8760:8760 -p 8760:8760/udp \
  -e PARLEYPORT_PUBLIC_URL=https://relay.example.com \
  junkerderprovinz/parleyport:latest
```

The proxy passes `/relay/connect`, `/relay/bridge` and `/relay/ygg` to port 8760 with WebSocket upgrades allowed. Forward UDP port 443 to 8760/udp as well, so instances can find a direct path past the relay.

Then, on every instance:

1. Open **Settings > Pairing** and choose **Self-hosted** on the **Relay** card.
2. Enter the address, such as `https://relay.example.com`. The twelve words stay the same.

| Variable | What it does |
|---|---|
| `PARLEYPORT_DOMAIN` | The name for the certificate. Several are separated by commas, for example while you move to a new address. |
| `PARLEYPORT_PUBLIC_URL` | The address your instances dial. Set it behind a proxy. |
| `PARLEYPORT_TRUSTED_PROXIES` | The proxy's address, when it runs in another container or on another machine. |
| `PARLEYPORT_BRIDGE_RATE`, `PARLEYPORT_BRIDGE_DAILY`, `PARLEYPORT_BRIDGE_MONTHLY` | Limits, such as `5MB` or `2GB`. |

!!! warning
    An address with `http://` or `ws://` sends the relay key unencrypted, so use one only on a network you trust. The Android app and the extension refuse it and need `https://` or `wss://`.

## Let one instance be the relay {#instance-relay}

An instance that already has an address on the internet can be the relay itself:

1. On that instance, choose **This instance** on the **Relay** card.
2. Let your reverse proxy pass `/relay/connect`, `/relay/bridge` and `/relay/ygg` with WebSocket upgrades allowed.
3. For direct paths, forward UDP port 443 to the instance's port 8749/udp.
4. Open the instance once at its outside address, such as `https://example.com` or `https://example.com/kl`. Your paired instances then find the relay by themselves.

It serves only your own group. If an instance does not find the relay, choose **Self-hosted** there and enter the address yourself.

## API tokens and their rights {#api-tokens-and-their-rights}

A script, Sonarr or a dashboard signs in with an API token instead of your password.

1. Open **Settings > Security** and click **Create a token** on the **API tokens** card.
2. Give it a name, choose its **Rights** and how long it is valid.
3. Copy the token. It is shown only once.

![The API tokens card on the Security page with two tokens and the button Create a token.](assets/screenshots/connecting-tokens.png)

| Rights | What the token may do | Good for |
|---|---|---|
| **Fortress status only** | read the state and the event log at `/api/fortress/v1/status` and `/api/fortress/v1/log`, nothing else | Homepage, Homarr |
| **Read only** | see downloads, queue, history, statistics and `/api/metrics` | monitoring, [rclone](debrid-drive.md) |
| **Add and read** | the same, and add links, torrents, NZB files and containers | [Sonarr and Radarr](sonarr-radarr.md) |
| **Full access** | everything: pause, resume and remove downloads, answer captchas, change settings and accounts, choose the download folder | your own scripts |

Send the token as a header:

```sh
curl -X POST http://nas:8749/api/links \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"links": "https://example.com/file.zip", "package": "Example"}'
```

| Answer | Meaning |
|---|---|
| `401` | The token is missing, wrong, expired or revoked. |
| `403` | The token lacks a right. The answer names it. `control` and `admin` come with **Full access**. |
| `415` | The header `Content-Type: application/json` is missing. |

`GET /api/help` lists every address and the right it needs.

!!! warning
    Without a password, everybody who reaches the port can use the API without a token. A token made before you set the first password stops working once you set it. Removing or [resetting](configuration.md#a-forgotten-password) the password ends every token.

# Password and encryption

One password protects KnightLoader. It is asked for at the sign-in, it encrypts what KnightLoader keeps, and it locks the backups.

## Set or change the password {#password}

1. Open **Settings > Security**.
2. On the **Password** card, click **Set a password** or **Change**.
3. Type it and click **Save password**.

Any length works, and 12 characters or more are hard to guess. **Remove password** takes it away again. Everything KnightLoader keeps is then readable, and your recovery codes stop working.

If this instance already had its [twelve words](connecting.md#twelve-words) for pairing before the first password, everybody who opened KnightLoader until then could read them. They keep working after you set the password, and whoever knows them can connect a KnightLoader of their own to yours, control your downloads and change settings. A notice at the top of **Settings > Security** reminds you, and **Get new words** takes you to the **Pairing** page. Close the notice with the X if nobody else had access.

To change the words:

1. On the **Pairing** page, click **Leave group**, then **Generate phrase**.
2. On every other instance, click **Leave group** too, then **Enter phrase**, and enter the new words.
3. [Connect](connecting.md) your phones and browsers again with the new words.

If KnightLoader joined a [fortress](mcp.md#fortress), click **Change phrase** instead. The other apps then follow by themselves, and you only connect phones and browsers again.

**Require sign-in** decides whether visitors have to type it. With it off, everyone who reaches KnightLoader can use it, and the data stays encrypted all the same.

## What is encrypted {#encryption}

| Encrypted | Readable |
|---|---|
| settings, stored logins and keys | the files you download |
| history, databases and logs | the list of torrents in qBittorrent |
| | the profile of the sign-in browser |
| | the hosters' icons |

Somebody who copies the [data folder](configuration.md#data-folder), for example through a backup, cannot read the left column.

KnightLoader opens its data by itself when it restarts on the same machine. If the **Encryption** card says that the key is not protected, the machine offers nothing to lock the key with. KnightLoader still runs as usual, and there is no setting that changes it. A copy of the data folder can be read then, so keep copies where nobody else gets to them.

## Recovery codes {#recovery-codes}

A recovery code helps when the password or the phone with the authenticator app is gone. The same five codes work in all of these cases:

| What happened | Where you enter a recovery code |
|---|---|
| You forgot the password | on the sign-in page under **Forgot password?**, instead of the code from the log |
| The phone with the authenticator app is gone | at the sign-in, instead of the six-digit code |
| You [moved to another machine](#move) and do not know the password | on the page KnightLoader opens with there, in the password field |

1. Open **Settings > Security** and find the **Encryption** card.
2. Click **Create codes**. The desktop app always asks for your password first, a browser only if you signed in more than 10 minutes ago.
3. Save the five codes in your password manager or on paper. They are shown once.

Each code works a single time, whatever you use it for. New codes replace the old ones.

!!! warning
    Without the password and without a code, nobody can open the data on another machine.

## Two-factor codes and passkeys {#two-factor}

Both are under **Settings > Security**, once a password is set.

- **Two-factor authentication** asks for a six-digit code from an authenticator app after the password. If the phone is gone, a [recovery code](#recovery-codes) takes the place of the six digits. When you switch it on and have no unused recovery codes, you get five. Codes you still have stay valid.
- **Add a passkey** lets you sign in with your fingerprint, your face or a security key. Passkeys need a host name with HTTPS and do not work on an IP address.

## I forgot the password {#forgotten}

1. Click **Forgot password?** on the sign-in page. KnightLoader writes a code to a place only the owner of the machine can read:

    | Installation | Where the code is |
    |---|---|
    | Container | the container log, for example `docker logs knightloader` |
    | Unraid | **Docker** tab, KnightLoader icon, **Logs** |
    | Service on Linux | `journalctl -u knightloader` |
    | Desktop app | `password-reset-code.txt` in the [data folder](configuration.md#data-folder) |

2. Enter the code and a new password. The code from the log is valid for 10 minutes. One of your [recovery codes](#recovery-codes) works in the same field, however old it is.

You are then signed in here and signed out everywhere else. Two-factor authentication, all passkeys and all [API tokens](connecting.md#api-tokens-and-their-rights) are removed. The page after the reset lists what was removed.

A reset with the code from the log also ends all recovery codes, so create new ones afterwards. After a reset with a recovery code the other recovery codes stay valid.

The twelve words for pairing change too. You find the new ones under **Settings > Pairing**. What you do next depends on where the old words came from:

| The old words came from | After the reset |
|---|---|
| **Generate phrase** or **Enter phrase** | Only this instance has the new words. [Connect](connecting.md) your phones, browsers and other instances with them again. |
| a [fortress](mcp.md#fortress) you joined, which links KnightLoader with your other apps such as BombVault | The whole fortress gets the new words. Its running apps take them by themselves. Connect your phones and browsers again. |

An app of the fortress that is switched off during the reset takes the new words by itself if you start it within 30 days of the reset while another app of the fortress is running. Otherwise, open the fortress in the settings of that app, click **Enter phrase** and enter the new words once.

!!! warning
    Everyone who can read the container log can take over the instance this way. That includes log viewers such as Dozzle and everything with access to the Docker socket.

Your [scripts](automation.md#scripts) and the [programs KnightLoader starts on an event](automation.md#programs) stay as they are. If somebody else may have had access, look through them under **Settings > Automation** and delete what is not yours.

## Move to another machine {#move}

1. Stop KnightLoader and copy the [data folder](configuration.md#data-folder) to the new machine.
2. Start KnightLoader there.
3. Open KnightLoader. It asks for the password before anything else. Enter the password or a recovery code. There is no code in the log yet.
4. The sign-in page follows. If you do not know the password, click **Forgot password?** there and set a new one. That takes a second recovery code or the code from the log.

The downloads wait until you have done step 3. A new mainboard counts as a new machine too, and so does adding or removing the Docker option `--user` on a container. If you never set it, this does not concern you.

## Lock the desktop app {#desktop-lock}

Under **Window lock**, click **Lock now**, or let **Lock when idle** do it. Downloads keep running while the window is locked. The phone app and the browser extension wait until you unlock it at the computer.

## Behind a reverse proxy {#trusted-proxies}

After a few wrong passwords, KnightLoader makes that address wait. Behind a reverse proxy all visitors share one address, so one person guessing makes everybody wait.

1. Open **Settings > Security** through the proxy. The field **Trusted proxies** appears.
2. Enter the address of your proxy, one per line, for example `172.18.0.5` or `10.10.0.0/28`.

List only proxies you run. A range can hold at most sixteen addresses, which is `/28` for IPv4 and `/124` for IPv6. If people can also reach KnightLoader without the proxy, do not enter an address that ends in `.1`, for example `172.18.0.1`. It is usually Docker itself (the gateway) and not your proxy. Direct visitors can arrive with it too and then pass themselves off as another address.

## Open it under a name of your own {#host-names}

While nobody has to sign in, because no password is set or **Require sign-in** is off, KnightLoader asks once before it opens under a new name. Otherwise a website you visit could control KnightLoader through your browser. These addresses always work:

- the IP address and `localhost`
- names without a dot, such as `tower`
- names ending in `.local`, `.lan`, `.home`, `.home.arpa`, `.internal`, `.localdomain`, `.fritz.box` or `.ts.net`
- the addresses you entered under **Settings > Pairing**

To allow another name, such as `files.example.com`:

1. Open KnightLoader under that name. The page says that KnightLoader doesn't know the name yet.
2. Open KnightLoader at the IP address of the machine it runs on, for example `http://192.168.1.20:8749`. Your router lists it among its devices. Then click **Allow** in the notice that has appeared on the **Overview**.

The page under the new name then opens by itself. The card **Allowed domains** under **Settings > Security** lists all of them. You can add and remove domains there too.

If you can only reach KnightLoader through a proxy, allow the name from the command line:

```sh
docker exec knightloader knightloader allow-host files.example.com
```

With a password, KnightLoader opens under every name and asks for the password. Scripts with an [API token](connecting.md#api-tokens-and-their-rights), paired devices and [Click'n'Load](clicknload.md) buttons on websites work under any name too.

A proxy in front has to pass on the name from the browser, as Caddy and Traefik do. nginx needs the line `proxy_set_header Host $host;` for it. If that line is missing, KnightLoader never learns the name. It then opens without asking and is not protected from other websites.

## Read an encrypted file {#unseal}

`knightloader unseal` prints a file of the data folder in plain text and changes nothing:

```sh
docker exec knightloader knightloader unseal /data/settings.json
```

On a machine that does not open the data by itself, add `-it` after `docker exec` and enter the password or a recovery code.

## Go back to an old version {#downgrade}

Versions up to 3.2.0 cannot read encrypted data. Remove the password before you install one of them.

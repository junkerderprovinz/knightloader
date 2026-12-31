# Accounts

With an account you pay for, KnightLoader downloads faster and mostly without captchas. You add debrid services and hoster logins on the **Accounts** page.

![The Accounts page with the tiles for adding an account and the list of your accounts.](assets/screenshots/accounts-overview.png)

## Add a debrid service {#debrid}

A debrid service is one paid account that covers many hosters. The [list of services](hosters.md) shows the ones KnightLoader knows.

1. Open **Accounts** and click **Debrid account**.
2. Pick your service.
3. Paste the API key, or enter your login if the service has no key. **Where do I get this?** opens the right page.
4. Click **Save**. KnightLoader checks the account first.

For a second account at the same service, repeat the steps and fill in **Account name**.

Some services also take [torrents](torrents.md#debrid) and [Usenet files](usenet.md#debrid).

## Add a hoster login {#hosters}

Use this for a premium account at a single hoster.

1. Open **Accounts** and click **Hoster account**.
2. Pick the hoster. The list holds the ones KnightLoader can sign in to.
3. Enter **Username** and **Password** and click **Save**.
4. If the hoster wants a two-factor code, the field **Sign-in code** appears in the same window. Enter the code there and click **Save** again.

![The window for a hoster login with the username and the password.](assets/screenshots/accounts-hoster-login.png)

The code is used once and not stored. The row shows the plan, how long it runs and the traffic left. For ExtMatrix, Gofile, Nexus Mods and Pixeldrain the window asks only for an **API key**. [Hoster notes](hoster-notes.md#steps) shows where to find it.

Passwords and keys are stored encrypted on your machine.

## Choose which account goes first {#order}

When several accounts can load the same link, the one at the top of **Download priority order** goes first. Once its volume is used up, the next one takes over.

1. Open **Accounts**.
2. Drag the names in **Download priority order**. **Automatic** brings back the order KnightLoader picks itself.

![The Download priority order card with debrid services, hoster logins and the switch for free downloads.](assets/screenshots/accounts-order.png)

### Set a rule for one hoster {#per-hoster}

1. Open **Settings > Network** and click **Add hoster** under **Per-host exceptions**.
2. Enter the hoster, for example `rapidgator.net`.
3. Under **Backend**, pick the way its links load first, for example through a certain debrid service.
4. Under **Backends for this hoster**, switch off the ways it must never take.

For a single download, choose the **Backend** in its **Properties**. It then goes only there.

## Stop free downloads {#free-downloads}

Without a suitable account, KnightLoader downloads for free where the hoster allows it. That is slow and often brings captchas.

Switch off **Allow free downloads** under **Download priority order**. Such links then wait and start as soon as an account can load them. Links from MEGA, Pixeldrain and Gofile then load only through a debrid service. For Pixeldrain and Gofile that is so even if you stored a key.

A category can differ, with **Free downloads** under **Settings > Rules & categories**.

## Sign in with your browser {#browser-sign-in}

Patreon, Twitch, Vimeo and YouTube take no password from a program, so KnightLoader uses the session of a browser.

1. Open **Accounts**, click **Hoster account** and pick the site.
2. Sign in one of these ways:

| Way | Works where | What to do |
|---|---|---|
| Your own browser | Desktop app, or KnightLoader outside a container | Sign in to the site as usual. KnightLoader finds the session. |
| The [browser extension](browser-tools.md) | Everywhere, once it is connected | Click **Allow** when it asks for the site, then sign in. |
| **Sign in here** | Container and desktop app | Sign in inside the window, then click **Done**. |

![The sign-in browser inside KnightLoader with a site's login page.](assets/screenshots/accounts-sign-in-here.png)

**Sign in here** runs a browser of KnightLoader's own. The container brings one along, the desktop app needs Edge, Chrome, Brave or Chromium. Google sometimes turns it away, so use the extension for YouTube then.

| Good to know | |
|---|---|
| Chrome on Windows | Its cookies cannot be read. Use the extension or **Sign in here**. |
| When the session is used | On Patreon for every link. On Twitch, Vimeo and YouTube only for videos that do not work without a sign-in, because these sites flag accounts that download a lot. |
| For which links | Links you add in the web interface, in the desktop app or with the browser extension. KnightLoader does not use the session for links from the phone app, subscriptions, the watched folder and tokens that may only add links. |
| Signing out | Signing out in that browser signs KnightLoader out too. **Remove** in the row's menu ends it without touching your browser. |
| Session ran out | The row says so. Sign in again, and the failed download restarts by itself. |
| Still "members only" | The account does not have that membership. |

### Other sites {#other-sites}

Outside a container, KnightLoader also helps when any other site wants a sign-in. It looks for that site's cookies in the browsers on the same computer and tries once more. In a container, send the link with the extension, which brings the page's cookies along.

## When a login does not work {#login-not-accepted}

The account's row says what is wrong. To check a login again, switch it off and on.

| The row says | What to do |
|---|---|
| **Rejected** | Read the line below it. Often the email address or password is wrong. |
| **Needs a code** | Open the login and enter a new two-factor code. |
| **Needs a sign-in** | Choose **Sign in here** in the row's menu and sign in on the hoster's own page. |
| The hoster wants a captcha solved | Sign in to the hoster in a browser on the same network, solve it there, then switch the login off and on. |
| New IP address | Confirm it through the link the hoster emailed you, then switch the login off and on. |
| Not activated | Open the link in the hoster's activation mail. |

If only a download fails, the reason is on its row and the login stays as it is. Once a hoster's traffic is used up, its links go to the next account in the order, and KnightLoader tries the login again later.

## When a hoster asks for a browser check {#browser-check}

Some hosters show "Just a moment..." before their pages. For the ones known to do this, such as Florenfile, Daofile and ModDB, KnightLoader passes the check in its own browser in the background. You do nothing.

KnightLoader cannot pass a check that wants a person to tick a box. The link then goes to the next account that can load it, such as a debrid service, or fails with that reason.

The desktop app needs Edge, Chrome, Brave or Chromium for this.

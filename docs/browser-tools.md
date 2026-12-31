# Browser tools

Send links to KnightLoader from the page you are looking at, without copying them first. The browser extension does the most. For everything else there are a bookmarklet and your phone's share menu.

## Install and connect the extension {#extension}

1. Install it from the [Chrome Web Store](https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf) (Chrome, Brave, Opera, Vivaldi), [Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl) or [Firefox Add-ons](https://addons.mozilla.org/addon/knightloader/). The buttons under **Settings > Apps** lead there too.
2. The extension shows its settings page. Under **Remote access**, enter your [twelve words](connecting.md#twelve-words) and click **Connect**. KnightLoader shows them under **Settings > Pairing** with **Show phrase**. Leave the field **Relay** empty unless you run [your own relay](connecting.md#own-relay).
3. In KnightLoader, open **Settings > Pairing**. Your browser is listed under **Waiting for approval**. Click **Approve** in its row.

![The Apps page with the Browser extension card and its buttons for each browser.](assets/screenshots/browser-tools-apps.png)

Every KnightLoader you run, for example on a NAS, is an instance. The extension needs neither its address nor its password. Everything it sends is encrypted for your instances alone.

## Send a link {#send}

- Right-click a page, link, image or selected text and choose **Send link to KnightLoader** or the matching entry.
- Or click the KnightLoader button in the toolbar and then **Send this page**. The **Collector** tab there takes pasted links and link files.

With several instances online, the extension asks in its window which one gets the link. Right-click one there and choose **Make default** to have it preselected. This default instance also gets everything the extension sends without asking. The links wait in the [link collector](link-collector.md).

## What each switch does {#switches}

The switches are on the extension's settings page. To open it, click the KnightLoader button in the toolbar and then the gear. The browser asks for access when you switch one on, never at the installation.

| Switch | What it does | Access it asks for |
|---|---|---|
| **Catch Click'n'Load buttons** | sends the links of a [Click'n'Load](clicknload.md) button to your instance | all websites |
| **Hand downloads to KnightLoader** | [takes over downloads](#take-over) | downloads, cookies, notifications, all websites |
| **List video and audio streams** | [finds media](#media) on a page | web requests, cookies, all websites |
| **Pass my sign-ins to KnightLoader** | [passes sign-ins on](#sign-ins) | cookies of those sites |
| **Watch the clipboard** | [sends links you copy](#clipboard) | reading the clipboard |
| **Download button on videos** | shows a [button on the player](#video-button) | YouTube, Vimeo, Dailymotion, Twitch, Bilibili, and all websites for **All other sites** |

Switching one off gives back the access no other switch needs. Only the access to the five video sites stays.

## Click'n'Load in the browser {#clicknload}

After the installation, the extension's settings page shows the card **Click'n'Load needs your OK**. Click **Allow access** there, and the buttons work with an instance on any machine. A caught button brings up the extension, which sends the links after a countdown. Change its length with **Countdown before sending**.

Reload tabs that were already there. If a button does nothing, see [Click'n'Load](clicknload.md#problems).

## Take over downloads {#take-over}

With **Hand downloads to KnightLoader** on, a download that starts in the browser goes to your default instance instead. It works behind a login too, because your cookies for that address go along. The instance keeps them in memory for this one download only.

| Rule | Example |
|---|---|
| **File types** | `zip, rar, 7z, iso, mkv`, empty for all |
| **Minimum size** | smaller files stay in the browser, and so do files of unknown size |
| **Leave these sites alone** | `example.com, video.example.org` |
| **Hold while clicking to keep a download in the browser** | **Alt** |

If your instance does not take the download, it carries on in the browser. Downloads from your own computer or network and from private windows always stay there. A link that works only once, or a download started by a form, cannot be handed over.

## Find videos and audio on a page {#media}

1. Switch on **List video and audio streams**.
2. Go to the page and start the player.
3. Click the KnightLoader button in the toolbar. Under **Media on this page**, click **Send to KnightLoader** next to the stream.

Send it soon, since some streams have an address that expires.

## The download button on videos {#video-button}

A small button on the player downloads the video you are watching on YouTube, Vimeo, Dailymotion, Twitch and Bilibili. One click sends it to your default instance, which starts right away. The arrow next to it offers other qualities, the audio alone or the whole playlist. The keyboard shortcut is **Alt+Shift+K**.

On the settings page you choose what a click downloads on each site. **All other sites** puts the button on every page with a video KnightLoader can download, and **Add site** adds a single one. For that, the page's address goes to your own instance once while a video plays. The button never sends cookies.

## Watch the clipboard {#clipboard}

With **Watch the clipboard** on, every link you copy anywhere goes to your default instance while the browser is running. Only the links leave the browser, no other text.

For some links the extension first asks in its popup: magnet links, links into your home network, such as `http://192.168.1.20/film.mkv`, and links to your own servers under **Accounts**. A website can put a link on your clipboard without you noticing. If the popup does not open by itself, the KnightLoader icon in the toolbar shows a badge with three dots. Click the icon to answer.

The desktop app and the web interface can watch too, under **Settings > Link collector**, and ask the same question. If another device already watches the clipboard, the extension asks whether to switch the watch off there. With both on, each link is sent twice. You only get it twice if the two send to different instances, because one instance puts it in the list once.

## Pass sign-ins on {#sign-ins}

Patreon, YouTube, Twitch and Vimeo let some downloads through only while you are signed in. The extension can pass the sign-in of your browser on to your instances:

1. Add the site on the [Accounts](accounts.md) page of your instance.
2. Click **Allow** in the extension's notice, or switch on **Pass my sign-ins to KnightLoader**.
3. Sign in to the site in your browser as always.

It reads only the sites you added, never a private window, and sends the sign-in encrypted to your instances. When you sign out on the site, your instances forget it too. When the browser leaves its group or joins another one, the extension stops sending your sign-ins until you click **Allow** again.

You need this when KnightLoader runs in a container or on another machine. On your own computer it reads the sign-in from the browser itself, except from Chrome on Windows.

## The bookmarklet {#bookmarklet}

A bookmarklet is a bookmark that sends the current page, for a browser without the extension.

1. Go to **Settings > Apps** and drag the button of the **Bookmarklet** card onto your bookmarks bar.
2. On any page, click it. If you select text first, that text comes along with its links.
3. Check the links in the small window and click **Add**.

It uses the address you were on in step 1, so do that at an address that works everywhere you need it.

## Share from a phone {#share}

On Android, use the [KnightLoader app](connecting.md#android): tap **Share** in any app, choose KnightLoader and pick the instance.

Without the app, install the web interface:

1. Go to your instance in the phone's browser, then to **Settings > Apps**.
2. Tap **Install** under **Or install this page as an app**. The button is there only in browsers such as Chrome, and only if the address starts with `https://`, for example [behind a reverse proxy](installing.md#behind-a-reverse-proxy). If it is missing, copy the link and paste it into the link collector.
3. Tap **Share** on a page, choose KnightLoader, check the link and tap **Add**.

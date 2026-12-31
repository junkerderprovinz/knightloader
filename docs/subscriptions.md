# Subscriptions

A subscription checks a feed, a channel or a search by itself and puts what is new into the link collector. You find them under **Settings > Downloads** in the **Subscriptions** card, and in the phone app under **Settings > Subscriptions**.

## Add a subscription {#add}

1. Click **Add subscription** and paste a link:

    | Link | What you get |
    |---|---|
    | RSS or Atom feed | New entries |
    | Web page, such as a blog or podcast | The feed it names, or a choice if it names several |
    | YouTube channel, `@handle` or playlist | **New videos only** or **Older videos too** |
    | Channel on another video site | New videos, and older ones if you want. **Test** shows whether the site works. |
    | Search on [MediathekViewWeb](https://mediathekviewweb.de/), copied from the address bar | New programmes from German, Austrian and Swiss broadcasters |

2. Click **Test** to see the first ten entries and why any would be skipped. Nothing is added.
3. Set the filters and folders you want. If the window has the button **Add subscription**, as for a channel with older videos, click it at the end. Without that button the subscription is already there, and every change saves itself.

![The Subscriptions card with a feed, a channel and a Mediathek search.](assets/screenshots/subscriptions-card.png)

The first check adds nothing and marks everything that is there as seen. For a channel, **Older videos** can bring in all of them, the last few, or those of the last days. This only applies to the first check. Changing it later has no effect.

## Choose what gets added {#filter}

| Setting | What it does |
|---|---|
| **Title filter** | Takes only titles that contain this text, such as `(?i)interview` |
| **Exclude filter** | Leaves out titles that contain this text, such as `(?i)trailer` |
| **Shortest**, **Longest** | Length in minutes, 0 for no limit |
| **What to fetch** | Video, audio, subtitles and quality, or **Audio only** |
| **Also take what was downloaded before** | Takes repeats too. Otherwise they go to the rejected links. |
| **Starts on its own** | Downloads at once instead of waiting in the link collector |

A plain word is enough in both filters. With `(?i)` in front, upper and lower case make no difference. If you know regular expressions, which are search patterns with wildcards, you can enter those too.

!!! warning "Only for feeds you trust"
    With **Starts on its own**, whoever writes the feed can start downloads on your machine.

## Sort the files {#folders}

- **Package name**: **Entry title** gives every entry its own package. **Channel or show** puts everything into one package and folder, named after the subscription.
- **Library layout**: **Series** sorts videos for Jellyfin and Plex, with a season per year and an NFO file for each episode. It works for videos the program yt-dlp downloads, such as those from YouTube, not for a Mediathek search.

```text
Show/Season 2026/Show - S2026E112701 - Title.mkv
```

The episode number is the month, the day and a counter for that day.

## Skip sponsor spots {#sponsorblock}

For YouTube videos, [SponsorBlock](https://sponsor.ajay.app/) knows where sponsor spots and intros are. KnightLoader can cut them out or mark them as chapters. Set what applies to all videos under **Settings > Resolvers** in the **SponsorBlock** card. If one subscription should differ, choose **Own choice** in that subscription.

## Change how often it checks {#interval}

Set **Check every** in the subscription, 15 minutes by default. Every subscription is also checked when KnightLoader starts. **Status** shows the last check and what went wrong.

To pause a subscription without deleting it, turn off the switch in its row. Once you turn it on again, KnightLoader also picks up what appeared in the meantime, as long as the feed still lists it.

## Move feeds from another app {#opml}

**Import** adds the feeds of an OPML file from a feed reader or podcast app and skips those you already follow. **Export** saves yours. Mediathek searches and channels outside YouTube have no feed address and are left out. The phone app also leaves out private feeds, so export those from the web interface.

## When a video is blocked where you are {#blocked}

**Blocked here** means the broadcaster does not serve the video in your country. A connection from the right country helps:

1. Add a VPN under **Settings > Integrations**.
2. Under **What goes through the VPN**, switch on **yt-dlp and streams**. For a Mediathek search, switch on **Hosters and direct links**.

Without a VPN, a proxy works too. Files of a Mediathek search use the one under **Outbound connections** on the **Network** page. On Windows and macOS, yt-dlp uses the proxy set up in the system. On Linux and in a container, set the [environment variables](configuration.md) `HTTP_PROXY` and `HTTPS_PROXY` to the address of the proxy, such as `http://192.168.1.20:3128`.

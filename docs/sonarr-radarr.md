# Sonarr and Radarr

Sonarr, Radarr and Prowlarr can send their downloads to KnightLoader. They see it as qBittorrent for torrents and as SABnzbd for Usenet.

## Prepare KnightLoader {#prepare}

1. Open **Settings > Security**.
2. Switch on **Download client for Sonarr and Radarr**.
3. Under **API tokens**, click **Create a token**, choose **Add and read** and click **Create**. Copy the token.

![The Security page with Download client for Sonarr and Radarr switched on.](assets/screenshots/sonarr-radarr-switch.png)

Make one token per app, so you can revoke one without cutting off the others.

## Add it for torrents {#torrents}

1. In Sonarr or Radarr, open **Settings > Download Clients** and add **qBittorrent**.
2. Fill it in:

    | Field | Sonarr | Radarr |
    |---|---|---|
    | Host | such as `192.168.1.20` | such as `192.168.1.20` |
    | Port | `8749` | `8749` |
    | URL Base | `api/qbittorrent` | `api/qbittorrent` |
    | Username | any name, but not empty | any name, but not empty |
    | Password | the API token | the API token |
    | Category | `tv-sonarr` | `radarr` |

3. Test and save.

For Host, enter the IP address or the name of the device KnightLoader runs on, such as `192.168.1.20`, without `http://` and without the port.

In Prowlarr, fill in the same fields under **Settings > Download Clients**. Use a name of its own as Category, such as `prowlarr`.

If your version shows an API Key field for qBittorrent, you can put the token there and leave username and password empty.

After the download, KnightLoader uploads a torrent to others, which is called seeding. The targets under **Settings > Torrents** decide for how long, whatever you set in Sonarr or Radarr for the indexer (the search service). Set them at least as high as your trackers want, see [Torrents](torrents.md#seeding). If seeding ends before the indexer's ratio (amount uploaded divided by amount downloaded) or seed time is reached, Sonarr and Radarr do not clear the torrent. It stays in KnightLoader's list until you remove it.

A torrent that is already in your list is refused.

## Add it for Usenet {#usenet}

This also works with indexers for hoster links (DDL), whose `.nzb` only holds a list of links. For real `.nzb` files you need a server or an account, see [Usenet](usenet.md).

1. In Sonarr or Radarr, open **Settings > Download Clients** and add **SABnzbd**.
2. Fill it in:

    | Field | Sonarr | Radarr |
    |---|---|---|
    | Host | as for [torrents](#torrents) | as for [torrents](#torrents) |
    | Port | `8749` | `8749` |
    | URL Base | `api/sabnzbd` | `api/sabnzbd` |
    | API Key | the API token | the API token |
    | Category | `tv` | `movies` |

3. Test and save.

A release that cannot be completed or repaired shows up as failed in the history of Sonarr or Radarr. They can then block it and search for another.

## Where the files land {#categories}

The category in Sonarr or Radarr is a KnightLoader category of the same name. If there is none, KnightLoader creates it with its own folder. Every download gets a folder inside it:

```text
/downloads/tv/Show.S01E01.1080p.WEB
```

Change a category's folder or priority under **Settings > Rules & categories**. A Packagizer rule can change the category of such a download, but it cannot move the files out of that folder.

With **Remove Completed** on, Sonarr and Radarr clear a download after the import and once seeding has ended. It stays in KnightLoader's list, though, if your token only has **Add and read**. With a **Full access** token it goes from there too, along with its files in the download folder. The imported file in your media library stays.

## When it does not work {#help}

| What you see | What to check |
|---|---|
| 404 | The switch under **Settings > Security** is off. |
| A release does not arrive, and the link collector lists its link as not added | The link, or the tracker of the torrent, is in your home network. KnightLoader does not accept that from other programs. Add the link or the `.torrent` file yourself in the link collector. |
| The login is refused | The token was revoked or lacks **Add and read**, or the username is empty. |
| A paused torrent cannot be resumed, or an unfinished one deleted | The token needs **Full access**. |
| A download folder set in Sonarr or Radarr is refused | The token needs **Full access**. Better leave the folder empty and use the category. |
| Torrents wait in the link collector | In Sonarr or Radarr, **Initial State** of the download client is set to Stopped. Set it to Started. |

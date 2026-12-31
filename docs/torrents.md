# Torrents

KnightLoader downloads magnet links and `.torrent` files with its own qBittorrent, which runs in the background. It needs no setup and no account.

## Add a torrent {#add}

1. Paste the magnet link into the link collector like any other link, or drop the `.torrent` file onto it.
2. A `.torrent` with more than one file opens its file list. Untick what you do not want.
3. Click **Add to the link collector** and start it from there.

A torrent with several files gets a folder named after it. A single file goes straight into the download folder.

## Choose which files to download {#files}

For a torrent in the list, open its row with the small triangle in front of the name. Each file has a switch that works even while the torrent is downloading. A magnet link shows its files once other peers have sent the list.

To skip samples and other extras every time, use **File selection** under **Settings > Torrents**:

| Field | What it does | Example |
|---|---|---|
| **Minimum file size** | Skips smaller files | `50 MB` |
| **Only these files** | Fetches only files that match | `\.mkv$` |
| **Never these files** | Skips files that match | `(?i)sample` |

The two lower fields take one pattern per line, written as a regular expression. `\.mkv$` matches files that end in .mkv. For another ending, replace `mkv`. `(?i)sample` matches anything with "sample" in its name or folder, in capitals or not.

What you tick yourself always wins, and if nothing would be left, every file is fetched. A category can have its own selection, under **Settings > Rules & categories**.

## Seed for longer {#seeding}

Seeding means you keep uploading a finished torrent for others. At a ratio of 1 you have uploaded as much as the torrent is large.

1. Open **Settings > Torrents**.
2. Set **Seed ratio target** and **Seed duration target**. The one reached first ends the seeding, and 0 switches a target off.
3. Set **Upload limit** if seeding takes too much of your line.

![The Seeding card with the seed ratio target, the seed duration target and the upload limit.](assets/screenshots/torrents-seeding.png)

Out of the box a torrent seeds to a ratio of 1 or for two hours. **Stop seeding** and **Start seeding** on a torrent's row do it by hand.

### Pick a version your private tracker allows {#version}

Private trackers let in only the clients on their list. Choose the qBittorrent version with **Version to run**, in the **Components** card under **Settings > Info**. If your tracker only takes older clients, as OPS does, pick 4.6.7 or 4.5.5.

## Send torrents through a VPN {#vpn}

If a VPN already runs on the system, tie torrents to its interface. In **Settings > Torrents**, under **Port & mapping**, set **Network interface** to it, for example `wg0` or `tun0`. While that interface is missing or down, torrents send and receive nothing and wait.

![The Port & mapping card with the network interface wg0 chosen and the address torrents go out from.](assets/screenshots/torrents-interface.png)

To use the VPN built into KnightLoader, add it under **Settings > Integrations** and switch on **Torrents** under **What goes through the VPN**. Torrents wait while the VPN is down. Peers cannot connect to you this way, even with a forwarded port, so for ratio on private trackers a VPN container works better.

## Download torrents through a debrid service {#debrid}

The service downloads the torrent, and you get the files from it like a normal download. If it has the torrent cached, meaning finished and ready on its servers, that starts at once. Other peers do not see your address unless you [seed the torrent afterwards](#own-qbittorrent).

1. Add the service under **Accounts**.
2. In **Download priority order** on the same page, drag it above **Torrent engine (qBittorrent)**.

| Service | Has it cached? | Files you left out |
|---|---|---|
| TorBox | KnightLoader asks | Stay on the service |
| Premiumize.me | KnightLoader asks | Stay on the service |
| Linksnappy | KnightLoader asks | Stay on the service |
| AllDebrid | Found out by adding it | Stay on the service |
| Real-Debrid | Found out by adding it | Not fetched by the service |
| Debrid-Link | Found out by adding it | Not fetched by the service |
| Deepbrid (premium only) | Found out by adding it | Always come along |

When a service turns a torrent down or makes no progress for 10 minutes, the next one in the order takes it and the row says why. **Give up on a debrid service with no progress after** changes the time.

- A torrent marked private, or a magnet link with your passkey in it, never goes to a service.
- A torrent is deleted on the service once its files are here. **Keep downloads on the debrid service** leaves it there.
- A torrent that was already on your account is never deleted. Premiumize.me turns such a torrent down, so the next in the order takes it.

## Use a service only for cached torrents {#cached}

To give the service only torrents it already has finished, switch on **Send only cached torrents to the debrid service** under **Settings > Torrents**. Any other torrent goes to the next service or to the torrent engine.

Where the table says "found out by adding it", KnightLoader adds the torrent and removes it again if it is not ready within a few seconds.

![The card Through a debrid service with the switches for keeping downloads, cached torrents and seeding.](assets/screenshots/torrents-debrid.png)

## Seed in your own qBittorrent {#own-qbittorrent}

Torrents a debrid service fetched can be seeded once all files are here:

1. Under **Settings > Torrents**, switch on **Seed what the debrid service fetched**.
2. With **Seed in** on **Torrent engine (qBittorrent)**, KnightLoader seeds by itself and you are done. For the next steps, choose **Your own qBittorrent**.
3. Under **qBittorrent address**, enter where you open its web interface, such as `http://192.168.1.10:8080`, and add the login.
4. If qBittorrent sees the download folder under another path, enter that path in **Download folder in qBittorrent**, for example `/data/downloads`.
5. Click **Test connection**.

If a file is missing or damaged, the torrent is not seeded and its row says why.

### Cross-seed on your other trackers {#cross-seed}

KnightLoader looks for each finished torrent on your other trackers and seeds it there from the same files. It calls the torrent from the other tracker a twin.

1. Under **Settings > Torrents**, switch on **Cross-seed finished torrents**.
2. If you are on the music trackers RED or OPS, enter your **API key** and your **Announce address**. You make the key in your settings there, with access to torrents. The address is on the upload page.
3. For other trackers, click **Add indexer** and enter the Torznab address and API key from Prowlarr or Jackett.
4. Leave **Files for the twins** on **In place**, and they seed from your downloads. To give each tracker a folder of its own, choose **Hardlinks**. The files then also appear in the **Link folder** without taking more space. It has to be on the same drive as the downloads.

A torrent with files left out is skipped. The twins ignore the seed targets and seed as long as their torrent is in the list. **Recent cross-seeds** shows what was found or refused.

### Use your own cross-seed {#cross-seed-daemon}

If you run [cross-seed](https://www.cross-seed.org/), enter its address, API key and a **Shared folder** both can reach under **cross-seed daemon**. KnightLoader then leaves the searching to it. For a folder that cross-seed sees as `/shared`, its configuration needs:

```js
torrentDir: "/shared/torrents",
outputDir: "/shared/found",
action: "save",
useClientTorrents: false,
seasonFromEpisodes: null,
```

Without a shared folder, cross-seed has to see your downloads under the same path and needs a torrent client of its own.

## Add or ban trackers {#trackers}

Both fields are in the **Trackers** card under **Settings > Torrents**.

- **Extra trackers** help a torrent with few peers. Enter one address per line, or put the address of a public list such as [ngosang/trackerslist](https://github.com/ngosang/trackerslist) into **Tracker list**.
- **Banned trackers** keep out every torrent that announces to them. It waits with the rejected links in the link collector, where you can restore it.

!!! warning "Private trackers without a passkey"
    Private torrents never get extra trackers. The one exception is a magnet link from a tracker that knows you by your IP address, because KnightLoader cannot tell that it is private. Leave the extra trackers empty if you use one.

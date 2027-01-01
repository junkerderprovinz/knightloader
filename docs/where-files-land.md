# Where files land

You choose one download folder. Templates and categories sort what arrives into folders of its own.

## Choose the download folder {#folder}

1. Open **Settings > Downloads**.
2. Enter a full path under **Download folder**, such as `/downloads`, or browse to it. In a container, use only folders you [mapped with `-v`](installing.md#as-a-container), and enter the path after the colon. The same goes for the folders of categories.
3. Switch on **Put each package in its own subfolder** if you want one folder per package.

![The card Location with the download folder, the switch for package folders and the working folder.](assets/screenshots/where-files-land-folder.png)

If several places name a folder, the first one in this list wins:

1. The folder you set for a link or a batch
2. A [Packagizer rule](rules.md#packagizer)
3. The [category](#categories)
4. The download folder

Set a **Working folder** if another program watches the download folder, such as a media library or the Unraid mover. A download then stays in the working folder until it is complete. After that KnightLoader moves it to its final folder.

KnightLoader refuses folders inside its own data folder, `/data` in the container. The one exception is `/data/downloads`, which it uses while no download folder is set.

## Name folders with a template {#templates}

Variables are placeholders such as `<packagename>` that KnightLoader replaces with the real name. Write them into the field **Download folder**, or into the folder of a category, a subscription or a single link. These are the results for the package `Holiday 2026` from `files.example`, added on 27 December 2026:

| Template | Result |
|---|---|
| `/downloads/<packagename>` | `/downloads/Holiday 2026` |
| `/downloads/<hoster>/<packagename>` | `/downloads/files.example/Holiday 2026` |
| `/downloads/<date>` | `/downloads/2026-12-27` |
| `/downloads/<year>/<month>` | `/downloads/2026/12` |
| `/downloads/<simpledate:yyyy-MM>/<packagename>` | `/downloads/2026-12/Holiday 2026` |

`<filename>` and `<day>` work too, and `<simpledate:...>` takes the letters `yyyy MM dd HH mm ss`. A variable with a typo stays in the folder name as you typed it.

A template takes the place of **Put each package in its own subfolder**. Add `<packagename>` where you want that folder.

## Sort by category {#categories}

A category has its own folder, and more if you like: a folder for unpacking, a priority and a rule for files that already exist.

1. Open **Settings > Rules & categories** and click **Add category**.
2. Give it a **Name** and a **Folder**, for example `/media/films`.

Links get their category in one of three ways:

- Pick it under **Options** when you add the links.
- Right-click a link or package and choose **Category**.
- Let a [Packagizer rule](rules.md#packagizer) set it. This wins over **Options**.

A download that has already started keeps its folder.

## Unpack archives {#unpack}

KnightLoader unpacks zip, rar, 7z, tar, gz, bz2, xz and zst by itself, and waits until every part of an archive is there. The settings are under **Settings > Archives**:

| Setting | What it does |
|---|---|
| **Unpack to** | The folder for unpacked files. Empty means beside the archive. |
| **A folder per package** | Adds a folder for each package below **Unpack to** |
| **Move the unpacked files to** | Moves the files on once they are complete, for example into your media library |
| **If a file is already there** | **Overwrite** unless you change it |
| **The archive itself** | Keep it, move it to a trash folder or delete it |

![The Archives page with the folder to unpack to, the choice for existing files and the list of passwords.](assets/screenshots/where-files-land-archives.png)

To send one archive or a whole package, which is a group of files that belong together, somewhere else, right-click it in the list and choose **Set extraction folder**. The unpacked files then go straight into that folder, without a subfolder for each archive. What is already unpacked stays where it is. Leave the **Extraction folder** field in that window empty to use the folder from the settings again.

Put passwords you need often under **Archive passwords**, one per line. For a single batch, enter one under **Options** when you add the links. If an archive says **Needs a password**, right-click it and choose **Archive password**. Then choose **Archive > Unpack now**.

To save space, **The archive itself** can delete an archive after unpacking. All its parts are deleted then, but only if it unpacked without an error. An archive that failed stays, so you do not have to download it again.

An archive that failed because the disk was full unpacks by itself once there is room. Besides the space that the settings keep free, as much has to be free as the archive is large. It also has to be at least 1 GB more than at the last try.

Some link lists cut long titles, and every part of a set arrives as `Title.rar`. If the file name in the link still has the number, KnightLoader adds it: `Title.part1.rar`, `Title.part2.rar`.

## Check files for damage {#checksums}

A checksum is a short string of characters that tells KnightLoader whether a file arrived undamaged. It is in an `.sfv`, `.md5` or `.sha` file that came with the download, or in the file name, as in `film [1A2B3C4D].mkv`. The finished download then says **Checksum verified** or **Checksum does not match**. Without a checksum it says nothing.

This is on from the start. The switch is **Checksum verification** under **Settings > Downloads**.

## When a file already exists {#exists}

Choose under **Settings > Downloads**, in **If the file is already there**:

| Choice | What happens |
|---|---|
| **Keep both** | The new file becomes `name (2).ext`. This is the choice out of the box. |
| **Skip** | The file on the disk stays and nothing downloads. |
| **Overwrite** | The new file replaces the old one. |
| **Ask** | The download waits. Double-click it and choose which file to keep, or both. |

!!! warning
    **Overwrite** deletes the old file for good.

Videos from YouTube and many other sites are fetched by the program yt-dlp. For them, **Keep both** and **Overwrite** work only if you use a [working folder](#folder). Without one, the file on the disk stays and the video is not downloaded again.

## Rename a file or package {#rename}

Right-click it and choose **Rename**, or press **F2**. If the folder is named after the package, it takes the new name with everything in it, and running downloads carry on there. A folder you set by hand or by a rule stays as it is.

| It does not work for | Because |
|---|---|
| A single torrent, or one part of an archive | Their files have to keep their names. |
| A package that is being unpacked or moved | Wait until it is done. |
| A folder with a file open in another program | Close the file first. |

You can rename a package with a torrent that is [seeding](torrents.md#seeding), which means uploading finished files to others. The torrent goes on seeding, and what it has already uploaded still counts.

## Refresh your media library {#media-library}

KnightLoader can call your media server once a package is complete and in its folder.

1. Open **Settings > Automation**. In the card **Media library call**, click **Add an address**.
2. Enter a name without spaces and the details of your server:

    | | Jellyfin | Plex |
    |---|---|---|
    | **Address** | `http://192.168.1.20:8096/Library/Refresh` | `http://192.168.1.20:32400/library/sections/all/refresh` |
    | **Method** | POST | GET |
    | **Header name** | `X-Emby-Token` | `X-Plex-Token` |
    | **Header value** | An API key from the Jellyfin dashboard, under **API Keys** | Your X-Plex-Token. The [Plex help](https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/) shows where to find it. |

3. Click **Save address**, then **Send a test call**.
4. Open **Settings > Rules & categories** and pick the address under **Media library call** in each category that should use it.

Packages without a category call nothing.

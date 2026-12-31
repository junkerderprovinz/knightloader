# Link collector

Every link you add waits here first. KnightLoader looks up its name, size and whether it is still online, and nothing downloads until you start it.

## Check your links {#check}

1. Open **Link collector**, paste your links into the box, one per line, and click **Add links**. The other ways are in [Getting links in](getting-links-in.md).
2. Watch the **Status** column fill in. A link that KnightLoader cannot download stays in the list with the reason.
3. To see only some states, open the filter arrow in the **Status** header and pick **Online**, **Offline** or **Could not be checked**.
4. To remove all links from one site, click the small arrow beside the column title **Host**. A window shows every site in your list. In it, click the small icon at the right end of that site's row. Point at it and it says **Select the links from …**. Then right-click one of the selected links in the list and choose **Remove**.
5. To see only the links from one site, click its name in the same window. **Clear** shows all of them again.

![The link collector with the box for new links, two packages of links and the button Start all.](assets/screenshots/link-collector-list.png)

Right-click a link and choose **Recheck** to ask again. For all links, right-click the empty space under the list and choose **Check all**. **Clean up > Remove offline** in the same menu throws the dead ones out.

## Change the folder or the package {#change}

For new links, click **Options** before **Add links**. There you set the package, destination, category, priority and passwords for the whole batch.

For links already in the list, right-click them or their package:

| You want to | Choose |
|---|---|
| Save them somewhere else | **Set download folder** |
| Unpack them somewhere else | **Set extraction folder** |
| Put them in a category | **Category** |
| Collect them in one package | **Move to a package** |
| Give the package or file another name | **Rename** |
| Leave one out | **Disable** |

[Rules](rules.md) do the same for you each time.

## Start the downloads {#start}

Click **Start all**. To start only some, select them, right-click and choose **Start**.

If some links are offline or already in your list, a window asks what to do with them. The others start either way.

![The window Which links should start?, with a choice for offline links and one for links that are already there.](assets/screenshots/link-collector-start-question.png)

Tick **Do not ask again** to keep your answer. You change it later under **Settings > Link collector**, with **Offline links when starting** and **Duplicate links when starting**.

## Start links by themselves {#auto-start}

1. Open **Settings > Link collector** and switch on **Start added links immediately**.
2. Set **Wait before confirming automatically**. This is your time to look a batch over. At 0 it starts at once.

Each batch counts down at the top right. **Stop the countdown** keeps its links in the link collector. Offline and duplicate links stay behind too, unless you chose another answer for them.

## Pick the quality of a video {#quality}

A video link becomes up to five rows: video, audio, thumbnail, subtitles and description. Disable or remove the rows you do not need.

1. Wait until the **Variant** column has read the qualities.
2. Pick a format and a quality on the video row, for example **MP4 (H.264)** and **1080p**.
3. On the audio row, pick a format and a bitrate. The video site does not have the formats under **Convert to**. KnightLoader then downloads the audio and converts it.

![A video in the link collector with its rows, and the format and quality menus in the Variant column.](assets/screenshots/link-collector-quality.png)

To avoid repeating this for every link, click the gear on the package. Under **Variant defaults** you set the rows, format and quality for that site. Format and quality apply to new links, the choice of rows also to those already in the list.

## Duplicates and mirrors {#duplicates}

While a link is waiting or downloading, KnightLoader does not take it a second time, and a note says so. Once it has finished or failed, you can add it again. A different link to the same file is a mirror. The card **Copies of the same file** under **Settings > Link collector** decides about mirrors:

| Setting | What it does |
|---|---|
| **When two links count as the same file** | **Same name and same size** unless you change it. **Never** switches the check off. |
| **Keep the copy instead of dropping it** | Mirrors stay in the list, disabled, as spare copies. |
| **Switch to the copy when the download dies** | A spare copy takes over when the first link has failed for good. |
| **Reject links already downloaded** | Also compares new links with your download history. Downloads you removed from the list do not count. |

Spare copies can also [speed up a download](downloads.md#sources).

## Get a rejected link back {#rejected}

A link is rejected when the [link filter](rules.md#filter) sorts it out, or when you already downloaded it and **Reject links already downloaded** is on. Torrents have one more reason: their tracker, the server that brings the participants together, is on your [list of banned trackers](torrents.md#trackers). The link is not lost: a notice above the list shows each one with its reason.

![The notice about rejected links, each with its reason and a button to restore it.](assets/screenshots/link-collector-rejected.png)

- **Restore** puts a link into the list after all. For one you already downloaded, the button says **Download anyway**.
- **Restore all** brings every one back.
- **Clear** deletes them from the notice.

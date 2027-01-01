# Downloads

Everything you started is here. You decide what goes first, how fast it goes and when it stops.

![The download list with running, waiting and finished packages, and Play, Pause and Stop in the bar at the top.](assets/screenshots/downloads-list.png)

## Arrange the list {#list}

| You want to | Do this |
|---|---|
| Sort | Click a column header. |
| Show or hide columns | Right-click a column header. |
| Find something | Click into the list and type. |
| See only some states | Open the filter arrow in the **Status** header, for example **Failed**. |
| Keep a search and its filters | Click **Save this view**. |
| See everything about a download | Double-click it. |

The search takes several words and leaves out a word with a minus in front:

```text
holiday -sample >500mb older:7d
```

This finds everything with "holiday" and without "sample" that is larger than 500 MB and has been in the list for more than seven days.

Finished packages and torrents move to cards of their own below the list. They leave the list after 30 days, and their files stay. You change both under **Settings > Downloads**.

## Change the order {#order}

Priority comes first, and within one priority the place in the queue counts. Packages wait in the order you started them, and the links of a package go by name. The list starts out sorted by name, and any sorting changes only what you see. To see what runs next, right-click the empty space under the list and choose **Sort > Queue order**. If the page also shows the cards **Finished** or **Torrents**, the way is **Sort > Download list > Queue order**.

- **Drag** a link or a package up or down in this view. Dropped among links with another priority, it takes that priority.
- Right-click and choose **Priority**, from **Highest** to **Lowest**.
- Right-click and choose **Move > Move to top**.
- Right-click and choose **Start now** to skip the queue and its limits. Up to three downloads run this way, on top of those your limit allows.

## Pause and stop {#pause}

| Where | Choose | What happens |
|---|---|---|
| Top bar | **Pause** | Running downloads finish, nothing new starts. |
| Top bar | **Stop** | Every download stops at once. A window first says how much would have to be fetched again. |
| Top bar | **Play** | The queue goes on. |
| Right-click a download or package | **Pause**, **Resume** | Only this one waits or goes on. |
| Right-click a download | **Stop after this one** | The queue stops once this download is finished. |
| Right-click the empty space | **Pause all**, **Resume all** | Every download waits or goes on. |

When KnightLoader restarts, the queue waits until you press **Play**. **After a restart** under **Settings > Downloads** can start it by itself. Either way, a download carries on where it was. If the server does not allow that, it begins from zero.

To pause by the clock, use the [timetable](automation.md#timetable).

## Set limits {#limits}

The limits are under **Settings > Downloads**. The **Quick settings** button in the top bar has the common ones too.

| Setting | Out of the box | What it limits |
|---|---|---|
| **Simultaneous downloads** | 4 | All downloads together |
| **Simultaneous downloads per hoster** | 2 | Downloads from one hoster |
| **Connections per download** | 0, automatic | Connections for one file |
| **Speed limit** | 0, no limit | The speed of everything together |
| **Volume cap** | 0, no cap | How much you download in a month. **When the cap is reached** decides whether downloads stop, slow down or go on. |
| **Headroom per download** | 0.5 GB | The space on the disk. This much has to be free after a download, or it does not start. What running downloads still have to fetch counts as taken. |

For a hoster that needs other numbers, add a row under **Settings > Network**, in the card **Per-host exceptions**.

## Play a file while it downloads {#play}

1. Right-click a video or song that is downloading and choose **Play**. The phone app has the same button.
2. It opens in a browser tab, or in a player app on the phone.

KnightLoader fetches the part you are watching first. If you jump ahead, playback waits until that part is there.

| Good to know | |
|---|---|
| No **Play** in the menu | The file is no video or song, the download is not running, or the list shows another instance, which is another KnightLoader you are [connected](connecting.md) to. |
| Torrent with several files | The largest video or song plays. |
| Phone away from home | The file comes through a go-between server, the [relay](connecting.md#relay), instead of straight from your instance. |

## Load one file from several sources {#sources}

This helps when a service caps the speed of a single link. It does nothing when one source already fills your line.

1. Open **Settings > Downloads** and switch on **Use several sources for one file**.
2. Add a second debrid account under **Accounts**, or keep [spare copies](link-collector.md#duplicates) from other hosters.

A file then comes from up to four places at once. Files under 64 MB, torrents and videos from streaming sites always use one source.

!!! warning
    Every extra source uses the traffic of its account, and some services count the whole file right away. Some services forbid downloading with two accounts at once. Read their terms first.

## Retry a failed download {#retry}

KnightLoader tries a failed download up to three more times. It waits 15 seconds first, then longer each time, up to ten minutes. **Automatic retries** under **Settings > Downloads** changes the number.

| Right-click | Choose | What happens |
|---|---|---|
| A download that waits for its next try | **Retry now** | It tries again right away. |
| Any download | **Reset** | It starts over from zero. |
| The empty space | **Reset failed** | Every failed download starts over. |
| The empty space | **Reset by cause** | Only those with the same reason start over. |

The reason stands below the name of the download. [Troubleshooting](troubleshooting.md) says what helps.

A download stuck at 0 B/s can be marked in the list and gets new connections. Switch on **Mark downloads that stop moving** under **Settings > Downloads**.

## Remove a download {#remove}

1. Select what should go and press **Del**, or right-click and choose **Remove**.
2. If files are still on the disk, choose what gets deleted:

    | Choice | Deleted | Stays |
    |---|---|---|
    | **Only the link** | The row in the list | All files |
    | **Link and unpacked archives** | Archive files such as `.rar` and `.zip` with all their parts, if they were unpacked without an error | Everything that was unpacked from them, and downloads that were never unpacked |
    | **Link and all files** | The downloaded files and what was unpacked from them | Files that were in the folder before |

3. Click **Remove**. Your choice is offered again next time.

![The window Remove 3 downloads?, with the choice of what gets deleted and the size of the files.](assets/screenshots/downloads-remove.png)

**Shift+Del** opens the window with **Link and all files** already chosen. Without files on the disk, the row goes at once. **Undo** in the message brings rows back.

!!! warning
    Deleted files cannot be brought back. **Undo** only restores the rows in the list.

| Good to know | |
|---|---|
| You added something to the unpacked folder, such as subtitles | The folder stays. |
| The list shows another instance | **Remove** keeps every file. |

**Clean up**, in the menu of the empty space, removes a whole group at once: finished, offline or disabled links, duplicates and incomplete archives.

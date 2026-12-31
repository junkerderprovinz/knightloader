# Automation

KnightLoader can pause by the clock, slow down while you watch a film, start your own programs and send you messages. Unless a section says otherwise, it is all under **Settings > Automation**.

## Pause or slow down by the clock {#timetable}

1. In the card **Schedules**, click **Create schedule**.
2. Pick the **Days** and set **Start** and **End**. For a night, enter an end before the start, such as 22:00 to 06:00, and tick the day it starts on.
3. Choose the **Action**.

![The timetable with two schedules, a pause in the evening and a speed limit during the day.](assets/screenshots/automation-timetable.png)

| Action | What happens |
|---|---|
| **Pause** | Nothing new starts. Running downloads finish. |
| **Resume** | Downloads run although another schedule is pausing them. This one has to be below the other in the list. **Move down** in its row takes it there. |
| **Limit speed** | Everything together stays below the limit you set. |
| **Quiet mode** | The limits of [quiet mode](#quiet-mode) apply. |
| **Start the link collector** | At the start time, everything in the link collector starts. |

The switch in a row turns that schedule off without deleting it. Where two schedules overlap, the lower one wins. The times follow the clock of the machine KnightLoader runs on. **Suspend schedules** sets all of them aside, for example for three hours or until midnight.

## Slow down while you watch a film {#quiet-mode}

Quiet mode is a second set of limits. It can switch itself on while Plex, Jellyfin or Emby plays something. The [timetable](#timetable) can switch it on too.

1. In the card **Quiet mode**, set the **Speed limit**, **Simultaneous downloads** and **Torrent upload limit** for that time. At 0, the usual limit stays.
2. Switch on **Quiet mode during playback**.
3. Click **Add a media server**, pick yours and fill in the address and the token:

    | Server | Address, for example | Token |
    |---|---|---|
    | Plex | `http://192.168.1.20:32400` | The X-Plex-Token of the owner's account. The [Plex help](https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/) shows where to find it. |
    | Jellyfin or Emby | `http://192.168.1.20:8096` | An API key from its dashboard, under **API Keys** |

4. Click **Save server**, then **Ask what is playing** to test it.

![The card Quiet mode with its three limits and a media server that answers.](assets/screenshots/automation-quiet-mode.png)

| Good to know | |
|---|---|
| Start and end | It starts within about ten seconds and ends about half a minute after the last stream. |
| Which streams count | All of them. A film you pause goes on counting for 30 minutes. With **Leave out streams at home**, only those from outside count. |
| Unpacking | Archives wait until the stream ends, unless you switch off **Unpack only when nothing is playing**. |
| **Off for this stream** | Brings the usual limits back until the next stream starts. |

**Quiet mode** in the quick settings is something else. It hides notifications.

## Start a program of your own {#programs}

This example keeps a list of every finished download. It is for Linux, macOS and the container. On Windows, write a `.bat` file instead of the script.

1. Save this script as `finished.sh` and replace `/downloads` in it with your download folder, in a container usually `/data/downloads`. Make it executable by running `chmod +x finished.sh` in a terminal. In a container, map its folder in, for example to `/scripts`.

    ```sh
    #!/bin/sh
    echo "$(date '+%F %T') $KL_PACKAGE: $KL_FILE" >> /downloads/finished.log
    ```

2. In the card **Event programs**, click **Add program**.
3. Enter the full path under **Program**:

    ```text
    /scripts/finished.sh
    ```

4. Under **Events**, tick **A download finishes**.
5. Switch on **Run this program**.

The card shows the last run and what it printed.

![The window of an event program with its path, its arguments and the event A download finishes.](assets/screenshots/automation-program.png)

Other events include a finished package, an unpacked archive, a failed download and an empty queue. Your program gets these variables. The placeholders put the same values into **Arguments**, one argument per line.

| Variable | Placeholder | Holds |
|---|---|---|
| `KL_EVENT` | `%%event%%` | The event, such as `task.done`, `task.failed`, `package.done` or `extract.done` |
| `KL_TASK_ID` | `%%task.id%%` | The id of the download |
| `KL_NAME` | `%%name%%` | The name of the download, package or archive |
| `KL_FILE` | `%%file%%` | The file, with its full path |
| `KL_FOLDER` | `%%folder%%` | The folder of the file or package, or the folder an archive was unpacked into |
| `KL_PACKAGE` | `%%package%%` | The package |
| `KL_CATEGORY` | `%%category%%` | The category |
| `KL_EXTRACT_OK` | `%%extract.ok%%` | `true` or `false` after unpacking, otherwise empty |
| `KL_EXTRACT_EVENT` | `%%extract.event%%` | The step of an unpacking, as in the [list for scripts](#scripts) |

| Good to know | |
|---|---|
| Pipes and `>` | They work in a script, not under **Arguments**. |
| Variables in a script | Put them in double quotes, such as `"$KL_FILE"`. |
| Windows | In a `.bat` or `.cmd` file, read the first argument as `"%~1"`. |
| Unpacking that failed | It starts the program too. Check `KL_EXTRACT_OK`. |
| [Working folder](where-files-land.md#folder) set | The program waits until the files are at their destination, for up to 15 minutes. |

## Run a script of your own {#scripts}

A script is a few lines of JavaScript that KnightLoader runs when something happens. This one stops the downloads while an archive is unpacked and starts them again afterwards.

1. In the card **Event scripts**, click **Add script** and give it a name.
2. Under **Runs on**, choose **Any unpacking event**.
3. Replace what is under **Code** with this:

    ```js
    if (queue.unpacking > 0) {
      queue.stop();
    } else {
      queue.resume();
    }
    ```

The script saves itself and is on from then on.

These verbs act on the whole queue:

| Verb | What it does |
|---|---|
| `queue.pause()` | Starts nothing new. Running downloads finish. |
| `queue.stop()` | Stops the running downloads too. If the hoster cannot resume a download, it starts over later. |
| `queue.resume()` | Lifts a `pause()` or `stop()` from a script. If you paused the queue yourself, it stays paused. |

`queue.unpacking` is the number of archives being unpacked or waiting for it. A script that runs on **Any unpacking event** can also read these:

| Variable | Holds |
|---|---|
| `extraction.event` | `queued`, `started`, `done`, `failed` or `cancelled` |
| `extraction.name` | The archive |
| `extraction.package` | The package |
| `extraction.dir` | The folder of the archive. Once it is unpacked, the folder the files went to. |
| `extraction.password` | `true` if it failed because the password is missing or wrong |
| `extraction.error` | What went wrong |

To get a notification when a password is missing, add a second script. Choose **Any unpacking event** under **Runs on** again and paste this under **Code**:

```js
if (extraction.event === "failed" && extraction.password) {
  notify(extraction.name + " needs a password");
}
```

## Get a message {#messages}

1. In the card **Event targets**, click **Add target** and pick the service.
2. Fill in what it needs:

    | Service | What it needs |
    |---|---|
    | Discord | The webhook address from the channel's settings, under Integrations |
    | Slack | An incoming webhook address |
    | Gotify | The server address and the token of an application |
    | ntfy | The address of the topic, such as `https://ntfy.sh/my-downloads`, and a token if it is protected |
    | Matrix | The homeserver, the room and an access token |
    | E-mail | The mail server, user name, password, sender and recipients |
    | Apprise | Your Apprise server. It reaches Telegram, Pushover and many more. |
    | **Any other address** | A webhook you write yourself |

3. Under **Send**, choose **When something goes wrong** or **Always**, and tick the events you want. With nothing ticked, every event counts except **Any unpacking event**, which would tell you about each archive several times.
4. Click **Send a test**, then switch on **Send to this target**.

![The window of a Discord target with its webhook address, the choice when to send and the events.](assets/screenshots/automation-target.png)

!!! warning
    Anyone who knows a topic on a public ntfy server can read your messages. Pick a name nobody would guess.

This webhook hands a finished download to an automation in Home Assistant that waits for the webhook `knightloader`. Pick **Any other address** as the service and fill in the window like this:

| Field | Value |
|---|---|
| **Address** | `http://homeassistant.local:8123/api/webhook/knightloader` |
| **Method** | POST |
| **Headers** | `Content-Type: application/json` |

This line goes into the field **Body template**:

```json
{"title": "Download finished", "message": "%%task.name%% from %%task.host%%"}
```

What is between `%%` is a placeholder that KnightLoader fills in when it sends. The window lists all placeholders.

## Get a new IP address {#reconnect}

Some hosters make free users wait and recognise them by their address. KnightLoader can ask your router for a new one and go on.

1. Open **Settings > Network** and switch on **Reconnect**.
2. Pick the **Method**:

    | Method | What it does | What it needs |
    |---|---|---|
    | **UPnP** | Asks the router over the network | Nothing else. Try it first. |
    | **Requests** | Calls the addresses your browser calls when you reconnect on your router's web page | Those addresses, each entered with **Add a request**. If you already have a LiveHeader or curl script for your router, paste it under **Import a script**. |
    | **Command** | Starts a program | Its full path |
    | **Script** | Runs a script you paste | An interpreter, such as `/bin/sh` |

3. Under **IP check URL**, enter a page that shows your public address, or pick one under **Well-known services**.
4. Click **Reconnect now**. It worked if your address is a different one afterwards.

A program or script finds what it needs in environment variables: `KL_RECONNECT_ROUTER`, `KL_RECONNECT_USERNAME` and `KL_RECONNECT_PASSWORD` hold what you entered for the router, and `KL_RECONNECT_IP` your public address before the reconnect. Read the password from there. You can also write `%%password%%` into the arguments, but other accounts on the computer can see the arguments of a running program.

From then on KnightLoader reconnects by itself when a hoster asks it to wait. It does not do so while the queue is paused or stopped, or for downloads that go through a proxy or the VPN.

!!! warning
    A reconnect cuts the internet connection for everybody at home, and running downloads break off.

## Use proxies {#proxies}

1. Open **Settings > Network**. In the card **Outbound connections**, click **Add connection**, or **Import list** for several.
2. Enter the type, host, port and login. An imported list has one per line:

    ```text
    socks5://user:pass@proxy.example.org:1080
    ```

3. Click **Test**.

Downloads take turns on your connections, two at a time on each unless you change **Downloads at once**. With **Host filter**, a connection serves only the hosters you name. A connection of the type **Direct** with a filter keeps those hosts off every proxy.

## Do something when the queue is empty {#queue-empty}

In the card **Idle**, choose an **End-of-queue action**:

| Action | Good to know |
|---|---|
| **Pause the queue** | New links wait until you press **Play**. |
| **Run a command** | **Check the command** says whether it can run. |
| **Quit KnightLoader** | Only in a container. Its restart policy decides whether it comes back. |
| **Send this machine to sleep** | Only in the desktop app |

A countdown of 60 seconds gives you time to click **Cancel**. Paused links count as work left to do, disabled ones do not.

## Keep the computer awake {#stay-awake}

The desktop app keeps your computer from going to sleep while it downloads, checks, unpacks or moves files. The screen can still turn off. **Keep the computer awake while downloading** under **Settings > Appearance** switches this off.

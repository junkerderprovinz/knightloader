# Troubleshooting

Start with **Settings > Health & diagnostics**. It checks the folders, the programs, the network and the accounts, and says what is wrong.

## Find your problem {#find}

| Problem | What helps |
|---|---|
| The page does not open | [The page does not open](#page) |
| Files belong to the wrong user, or nothing can be written | [Folder permissions](#permissions) |
| A download fails or waits | [A download does not start](#waiting) |
| A hoster login is refused | [When a login does not work](accounts.md#login-not-accepted) |
| A captcha comes every time | [Captchas](captchas.md) |
| A video has only one quality, or fails | [Videos](#videos) |
| A torrent does not start | [Torrents](#torrents) |
| Click'n'Load does nothing | [Click'n'Load: it does not work](clicknload.md#problems) |
| Phone or extension does not connect | [Connecting](connecting.md#relay) |
| Sonarr or Radarr reports an error | [Sonarr and Radarr](sonarr-radarr.md#help) |
| I forgot the password | [I forgot the password](security.md#forgotten) |

## The page does not open {#page}

- Run `docker ps` on the server. The line for KnightLoader has to show `0.0.0.0:8749->8749/tcp`. If only that part is missing, [create the container again](installing.md#updating-the-container) with `-p 8749:8749`.
- If the whole line is missing, start the container with `docker start knightloader`.
- If it stops again right away or the line says `Restarting`, run `docker logs knightloader`. The last lines give the reason.
- If you use a reverse proxy, open KnightLoader once without it: enter the IP address of your server with port 8749 in the browser, for example `http://192.168.1.20:8749`. If that works, the proxy is the reason, see [Behind a reverse proxy](installing.md#behind-a-reverse-proxy).

## Folder permissions {#permissions}

The container runs as user and group 1000, or with the values from [`PUID` and `PGID`](configuration.md). On Unraid the usual values are `PUID=99`, `PGID=100` and `UMASK=000`. **Settings > Health & diagnostics** shows what is in use.

If it cannot write to a folder, a command that starts with `chown` helps:

1. For download folders, **Check the folders now** under **Settings > Downloads** shows it. For the data folder `/data`, it is in the container log.
2. Replace the folder in it with the real folder on your server, because the command names it as the container sees it.
3. Run the command on the server, not in the container.

## A download does not start {#waiting}

While a download waits, the **Status** column on the computer gives the reason. If it failed, the reason is below its name, in the phone app too. If the text is cut off, hover over it with the mouse. The common reasons:

| Reason | What to do |
|---|---|
| The queue is stopped or paused | Click **Play** in the top bar. |
| The volume of an account is used up | Wait, or add a second account. KnightLoader carries on by itself. |
| No account can load it and free downloads are off | [Allow free downloads](accounts.md#free-downloads) or add an account. |
| The hoster makes you wait | KnightLoader counts down and starts by itself. |
| The disk is full | Free some space. |

For a failed download, see [Retry a failed download](downloads.md#retry).

## Videos {#videos}

- First update yt-dlp, the program that downloads the videos. Open **Settings > Info** and click **Update components**.
- For YouTube, yt-dlp needs a second program, Deno. Without it there are fewer qualities. **Components** on the same page shows whether it is there. If it is missing, restart the desktop app and it fetches Deno by itself. The container comes with it.
- A video for members or adults needs your sign-in, see [Sign in with your browser](accounts.md#browser-sign-in).
- A video blocked in your country can go through a proxy, see [When a video is blocked where you are](subscriptions.md#blocked).

## Torrents {#torrents}

KnightLoader runs its own qBittorrent. **Settings > Info** shows under **Components** whether it is running. If it is missing, KnightLoader could not download it at the first start. Check that the machine reaches GitHub and restart KnightLoader.

## Send a bug report {#bug-report}

1. Open **Settings > Info** and click **Bug report**. You get a ZIP file.
2. Open an [issue](https://github.com/junkerderprovinz/knightloader/issues/new/choose) and attach it.

The file holds details of your system, the settings without passwords, and the log. Look through it first, since the log can name files you downloaded.

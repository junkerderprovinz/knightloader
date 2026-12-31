# Configuration

You set almost everything in the web interface. The environment variables below are for what has to be known before it starts. None of them is required.

| Var | Default | Meaning |
|---|---|---|
| `KL_ADDR` | `:8749` | address and port KnightLoader listens on |
| `KL_BASE_PATH` | | folder it is served under behind a reverse proxy, e.g. `/kl`. See [In a folder of another site](installing.md#subfolder) |
| `KL_DATA` | see [data folder](#data-folder) | data folder with the settings, the accounts, the database and the key |
| `KL_CNL` | `9666` | port for [Click'n'Load](clicknload.md) on the same device (`127.0.0.1`), `0` switches it off. In a container it is off until you set this |
| `TZ` | UTC in a container | time zone for the timetable and the log, for example `Europe/Berlin` |
| `PUID` | `1000` | user the container runs as and its files belong to. Not read when you start it with `--user` |
| `PGID` | `1000` | the group, as for `PUID` |
| `UMASK` | the container's own, usually `022` | who may change new files and folders. With `022` only the user from `PUID`, with `000` everybody. `000` suits Unraid |
| `KL_YTDLP` | found by itself | path to yt-dlp. A copy KnightLoader fetched itself goes first |
| `KL_DENO` | found by itself | path to Deno, which yt-dlp needs for YouTube |
| `KL_UNRAR` | found by itself | path to RARLAB's UnRAR. Without it, the built-in reader unpacks RAR archives |
| `KL_SYSTEM_PROGRAMS` | | `1` takes yt-dlp, FFmpeg, Deno and UnRAR from the system and fetches none of them. The switch in the Linux app wins once it was used |
| `KL_QBITTORRENT` | `1` | `0` stops KnightLoader from fetching and starting qBittorrent. Torrents then fail |
| `KL_QBITTORRENT_RELEASES` | `junkerderprovinz/knightloader` | GitHub repository with the Windows and macOS builds of qBittorrent, for a fork that builds its own |
| `KL_PACKAGED` | | `1` for a Linux package, so that the app leaves updates to the package manager |
| `KL_TORBOX` | | TorBox API key |
| `KL_ALLDEBRID` | | AllDebrid API key |
| `KL_REALDEBRID` | | Real-Debrid API token |
| `KL_DEBRIDLINK` | | Debrid-Link API key |
| `KL_PREMIUMIZE` | | Premiumize.me API key |
| `KL_OFFCLOUD` | | Offcloud API key |

For a container, put them into the [`docker run` command](installing.md#as-a-container), each after `-e`, for example `-e PUID=1000`. In a Compose file it looks like this:

```yaml
    environment:
      TZ: Europe/Berlin
      PUID: 1000
      PGID: 1000
```

On Unraid, click the KnightLoader icon in the **Docker** tab, then **Edit**. If a variable is missing there, add it at the bottom with **Add another Path, Port, Variable, Label or Device**. **Apply** puts everything in place.

Otherwise, create the container again after a change. A restart is not enough. What is in `/data` stays:

- **Compose**: Run `docker compose up -d`.
- **`docker run`**: Remove the old container with `docker stop knightloader` and `docker rm knightloader`. Then run the `docker run` command with the new values.

The keys of the debrid services are better kept on the [Accounts](accounts.md) page. It stores them encrypted and needs no restart.

There is no variable for the password. KnightLoader takes over the value of `KL_APP_KEY` from old versions at the first start, and you can remove the variable afterwards. Keep the value if you still have [backups](backups.md#good-to-know) that end in `.zip.sealed`.

## Where the data folder is {#data-folder}

| Installation | Data folder |
|---|---|
| Container | the folder on your server that you mapped to `/data`, on Unraid usually `/mnt/user/appdata/knightloader` |
| Windows | `%APPDATA%\KnightLoader` |
| macOS | `~/Library/Application Support/KnightLoader` |
| Linux | `~/.config/KnightLoader` |
| Flatpak | `~/.var/app/io.github.junkerderprovinz.knightloader/config/KnightLoader` |

You can type the Windows path into Explorer as it is. `~` stands for your home folder.

## Every setting by name {#advanced}

**Settings > Advanced** lists all settings under their internal names. You can search them, change them and see which ones differ from the default. A few settings have no other place.

## A forgotten password {#a-forgotten-password}

Click **Forgot password?** on the sign-in page and read the code in the container log, or for the desktop app in a file in the data folder. A code is valid for 10 minutes. The steps are under [I forgot the password](security.md#forgotten).

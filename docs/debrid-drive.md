# Debrid drive

The debrid drive shows what is on your debrid accounts as a read-only network drive. Plex or Jellyfin can stream from it without downloading anything first. It works with TorBox, Real-Debrid, AllDebrid, Premiumize.me and Debrid-Link.

## Switch it on {#on}

1. Open **Settings > Integrations** and switch on **Debrid drive**.
2. Under **Settings > Security**, create an API token with **Read only**.
3. Copy the **rclone configuration** from the card and replace `your-read-token` in it with your token.

![The Debrid drive card with its address and the rclone configuration.](assets/screenshots/debrid-drive-card.png)

Each account is a folder with one folder per download:

```text
dav/
  TorBox/
    Some Movie (2024)/
      Some.Movie.2024.1080p.mkv
  Real-Debrid/
    ...
```

## Mount it with rclone {#rclone}

[rclone](https://rclone.org/install/) is a separate program that mounts the drive, which means it shows it as a folder. Install it on the computer that runs Plex or Jellyfin. [Unraid](#on-unraid) and [Docker](#with-docker) have their own steps further down. The ones here are for Linux. On Windows and macOS only the first two are the same. What you need there to mount the drive is [on the rclone site](https://rclone.org/commands/rclone_mount/).

1. Add the configuration to `rclone.conf`. `rclone config file` prints where that file is.

    ```ini
    [knightloader]
    type = webdav
    url = http://192.168.1.10:8749/dav/
    vendor = other
    bearer_token = your-read-token
    ```

2. Check that rclone sees your accounts:

    ```sh
    rclone lsd knightloader:
    ```

3. Create an empty folder `/mnt/debrid` and mount the drive there:

    ```sh
    rclone mount knightloader: /mnt/debrid --read-only --allow-other \
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G
    ```

The command prints nothing and runs as long as the window is open. Close it and the drive is gone. With `--daemon` at the end it keeps running in the background. After a restart of the computer you enter it again either way.

`--allow-other` lets Plex or Jellyfin read the mount. The cache keeps up to 20 GB on disk, so jumping back does not fetch the same part again.

Other WebDAV clients take the token as the password, with any user name. The login password does not work here.

### On Unraid {#on-unraid}

1. Install the plugins **rclone** and **User Scripts** from Community Applications.
2. In Unraid, open **Settings > rclone**, paste the configuration under **Edit config** and click **Apply**.
3. Open **Settings > User Scripts**, click **Add New Script** and paste these lines into the script. They mount the drive at `/mnt/remotes/debrid`:

    ```sh
    mkdir -p /mnt/remotes/debrid
    rclone mount knightloader: /mnt/remotes/debrid --read-only --allow-other \
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G --daemon
    ```

4. Set the script's schedule to **At Startup of Array** and start it once with **Run Script**.
5. In the Plex or Jellyfin template, add a path for `/mnt/remotes/debrid` and set its access mode to **Read Only - Slave**. Without it the container only sees an empty folder.
6. Add a library that points at that path.

### With Docker {#with-docker}

```yaml
services:
  rclone:
    image: rclone/rclone
    command: >
      mount knightloader: /data --read-only --allow-other
      --dir-cache-time 5m --vfs-cache-mode full --vfs-cache-max-size 20G
    volumes:
      - ./rclone:/config/rclone
      - /mnt/debrid:/data:rshared
    devices:
      - /dev/fuse
    cap_add:
      - SYS_ADMIN
    security_opt:
      - apparmor:unconfined
    restart: unless-stopped
```

Save the configuration as `rclone.conf` in the folder `rclone` beside the compose file. For Plex or Jellyfin, add this line under `volumes:`:

```yaml
      - /mnt/debrid:/debrid:rslave
```

You then find the drive there under `/debrid`.

## Good to know {#limits}

| | |
|---|---|
| New downloads | Show up after ten minutes at most. Change five of them on the **Debrid drive** card with **Refresh listings every**, and the other five in the rclone command with `--dir-cache-time 5m`. |
| Previews and intro detection | Read whole files from the service. Switch them off for this library if your service counts traffic. |
| Deleting and renaming | Not possible. Delete on the service's website. |
| Real-Debrid | Shows the newest 100 torrents and leaves out those it packed into archives. Played files appear in its Downloads list. |
| TorBox | Shows up to 1000 of each kind of download. |

## When it does not work {#help}

| What you see | What to check |
|---|---|
| 404 | **Debrid drive** is switched off. |
| 401 or 403 | The token is wrong, or it cannot read. |
| 502 | The service could not deliver the file. The reason is in the log. |
| Wrong paths behind a reverse proxy | A proxy that strips the path has to send it in `X-Forwarded-Prefix`. |

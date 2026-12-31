# Backups

A backup is one file with everything KnightLoader holds: settings, accounts, the download list, the history, rules, scripts and the pairing. Your downloaded files are not in it.

## Back up by hand {#download}

1. Open **Settings > General** and find the **Automatic backups** card.
2. Click **Download backup**.

With a password set, the file is locked with it. Without one, stored passwords, keys and the pairing stay out. The download list goes in either way, and its links can contain personal keys, so set a password before you download a backup.

## Back up by schedule {#automatic}

1. On the same card, switch on **Back up automatically**.
2. Set the **Interval** in days, the time and how many backups to **Keep**.
3. Pick a **Folder**, best on another disk. Left empty, it is `backups` in the [data folder](configuration.md#data-folder). In a container, the folder has to be [mapped](installing.md#as-a-container), or the backups are gone with the next update.

![The Automatic backups card with the interval, the time, the number to keep and the folder.](assets/screenshots/backups-card.png)

KnightLoader deletes only the oldest backups it made itself, never other files in the folder. With a password set, every backup also holds the stored passwords and keys, whether it is made by schedule or by hand. If you don't want that, switch off **Sign-ins**. A backup that failed shows under **Settings > Health & diagnostics** and is tried again an hour later.

## Restore a backup {#restore}

1. Open **Settings > General** and click **Upload backup**.
2. Pick the file. For a locked one, enter the password that was set when it was made.
3. Read what the restore replaces and confirm.
4. Restart KnightLoader.

!!! warning
    A restore replaces everything this instance holds and cannot be undone.

## Good to know {#good-to-know}

- A backup keeps its password, even when you change yours later.
- If the stored passwords are missing from the backup, KnightLoader keeps the ones it already has here. The window lists what you have to enter again.
- Passkeys are never part of a backup.
- If the backup comes from a paired instance, the restored one takes its place in the group. Stop the old one then and do not start it again. But do not remove the old one from the group. The group sees both as the same device, so you would remove the new one too.
- A file ending in `.zip.sealed` comes from an old version. If another instance made it, enter its `KL_APP_KEY` under **Encryption key of the backup**. That is 64 characters in the settings of the old container, for example in its Compose file.
- To move to a new machine, you can also [copy the data folder](security.md#move).

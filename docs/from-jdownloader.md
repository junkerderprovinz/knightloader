# Moving over from JDownloader

KnightLoader reads the settings of JDownloader 2 and takes over your accounts, rules, archive passwords and the open download list. JDownloader's folder is only read, so it keeps working as before.

## Take everything over {#import}

1. Close JDownloader and find the `cfg` folder in its install folder.
2. In KnightLoader, go to **Settings > General** and find **Move over from JDownloader**.
3. Hand the folder over in one of two ways:
    - Zip the `cfg` folder and pick it with **Choose zip**. This works from any computer.
    - Or click **Choose folder** and find it on the machine KnightLoader runs on. If that is a Docker container, take the zip, because KnightLoader only sees the folders you named when you created it.
4. Look through the list of what was found and switch off what you don't want.
5. Click **Take over …** at the bottom. The button says how many entries there are. Nothing starts to download by itself.

![The preview with accounts, rules and links from JDownloader, each with a switch.](assets/screenshots/from-jdownloader-preview.png)

The card then lists what came over and what stayed behind, with the reason.

!!! warning
    The zip holds your passwords. Delete it when you are done.

The preview is valid for half an hour or until KnightLoader restarts. After that, read the folder again.

## What comes over {#what}

| From JDownloader | In KnightLoader |
|---|---|
| Hoster accounts | one login per hoster on the [Accounts](accounts.md) page |
| Debrid services | a second account beside the one you may already have |
| Packagizer rules | [Packagizer rules](rules.md#packagizer), after your own |
| Link filter rules | [filter rules](rules.md#filter), exceptions first |
| Archive passwords | the password list |
| Download folder | only if you switch it on, since the path is from the other machine |
| Download list | packages in the [link collector](link-collector.md), waiting for you to start them |

What is switched off in JDownloader arrives switched off.

## What you have to add yourself {#not}

- **Real-Debrid and Debrid-Link.** JDownloader stores no key for them. Add it under **Accounts**.
- **Services and hosters KnightLoader does not know.** See the [list](hosters.md).
- **Captcha services and proxies.**
- **Links that are still in JDownloader's link grabber.** Only those in its download list come over.
- **Reconnect scripts.** Paste a LiveHeader script under [Get a new IP address](automation.md#reconnect).
- **Links from a protected container file, such as a `.dlc`.** Add the file again.
- **Finished and switched-off links.**

## Rules that stay behind {#rules}

A rule comes over only when KnightLoader can test everything in it. The preview shows whether one of yours stays behind, with the reason. These conditions keep it out:

- where a link came from, whether it is online, its comment, or whether it is a duplicate
- "does not contain" or "does not equal" with a wildcard or a regular expression, which is a search pattern
- a size outside a range, or "is not" a file type
- a regular expression only Java understands, for example with a lookbehind

Some actions have no counterpart here, such as starting a link right away or renaming a file after the download. The preview names what a rule loses.

## Variables have other names {#variables}

Placeholders in rules are translated for you. If you write your own:

| JDownloader | KnightLoader |
|---|---|
| `<jd:packagename>` | `<packagename>` |
| `<jd:source:1>` | `<match:source:1>` |
| `<jd:orgfilename:1>` | `<match:filename:1>` |

All variables are under [Use variables](rules.md#variables).

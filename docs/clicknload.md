# Click'n'Load

Some websites have a Click'n'Load button that hands all their links to your download manager with one click. The button always calls port 9666 on the computer your browser runs on, so what you need depends on where KnightLoader runs.

| KnightLoader runs | You need |
|---|---|
| as the desktop app on the same computer | [nothing else](#same-computer) |
| on a server, a NAS or in a container | [the browser extension](#other-machine), or the bridge |
| anywhere, and you browse on an Android phone | [the switch in the Android app](#phone) |

## On the same computer {#same-computer}

1. Open **Settings > Link collector** and check that **Click'n'Load** is on in the **Link intake** card.
2. Click the button on the website. The links appear in the [link collector](link-collector.md).

![The Link intake card with the Click'n'Load switch on, listening on 127.0.0.1:9666.](assets/screenshots/clicknload-switch.png)

KnightLoader remembers the switch across a restart. If the environment variable [`KL_CNL`](configuration.md) is set, it decides at every start instead: `0` keeps Click'n'Load off, any other number is the port to open.

## On another machine {#other-machine}

Publishing port 9666 of the server does not help, because the button never calls your server. Use the browser extension:

1. [Install and connect it](browser-tools.md#extension).
2. On its settings page, switch on **Catch Click'n'Load buttons** and allow access to all websites. A button can be on any page.
3. Click the button on the website and choose the instance.

Without the extension, use the bridge. It is a KnightLoader on the computer with the browser that only passes links on to your instance. The desktop app cannot do this. You need the server program `knightloader`, which you [build yourself](development.md#checkout). Then type this command in a terminal, with the address of your instance:

```sh
knightloader -bridge http://nas:8749
```

If the address you open KnightLoader with has something after the name, such as `/kl`, give all of it:

```sh
knightloader -bridge https://example.com/kl
```

It downloads nothing itself and runs until you close it. If your instance has a password, put it in the environment variable `KL_BRIDGE_PASSWORD` before you start the bridge. If the instance also asks for a code when you sign in, use the extension.

If the container runs on the same computer as your browser, you need neither. Start it with `--network host`, which means without a Docker network of its own, and set `KL_CNL=9666`. This does not help with a NAS.

## On an Android phone {#phone}

1. In the KnightLoader app, open **Settings > Downloads** and switch on **Take links from web pages** in the **Click'n'Load** card.
2. Tap the button on the website. If the browser asks whether the site may talk to other apps on the device, allow it.
3. Tap the notification and pick the instance.

After you restart the phone, open the app once so it listens again.

The app and the browser extension leave out links into your home network, such as `http://192.168.1.5/file.zip`, unless the page with the button is in your home network too.

## Check it by hand {#check}

Run this on the computer with the browser, while KnightLoader or the bridge is running. In Windows PowerShell, type `curl.exe` instead of `curl`.

```sh
curl http://127.0.0.1:9666/jdcheck.js
```

The answer is `jdownloader=true;`. This one adds a test link and answers `success`:

```sh
curl -X POST http://127.0.0.1:9666/flash/add --data-urlencode "urls=https://example.com/file.bin" --data-urlencode "package=Test"
```

## It does not work {#problems}

| What you see | Cause | Fix |
|---|---|---|
| The switch is greyed out | KnightLoader runs in a container, whose port 9666 your browser cannot reach | Use [the extension](#other-machine) |
| The switch says another program holds the port | Another download manager is running | Close it, or switch Click'n'Load off there |
| The website shows no button, and the first check fails | Nothing listens on this computer | Start KnightLoader or the bridge, or use the extension |
| The check works, but the button does nothing | The browser does not let the website reach your computer (Private Network Access) | Allow it if the browser asks. If it does not ask, use the extension |
| Only an https page fails | The page calls a name instead of `127.0.0.1`. Browsers allow an https page only the address itself | Use the extension |
| The browser reports a cross-origin error | Another program answers on port 9666. KnightLoader allows every website there | Close that program |
| The extension says the button uses an old encrypted format | The extension cannot open this format, but the [ready-made desktop app](installing.md#desktop) can | Switch Click'n'Load off in the extension and click the button with the desktop app running |

The port is open to your own computer only. Click'n'Load has no password, so KnightLoader never opens it to the network.

## Two KnightLoaders on one computer {#two}

Only one program can hold port 9666, and the first one started gets it. In the KnightLoader that should get the links, open **Settings > Link collector** and click **Take over**.

This works when both are [paired](connecting.md#twelve-words). Otherwise switch Click'n'Load off where it is running, then on here.

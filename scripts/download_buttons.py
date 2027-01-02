"""The download buttons the README shows, read by gen_download_buttons.py.

Each entry names a button the generator knows and where it leads. The rows,
their order, the colours and the words are the generator's, the same in every
repository.
"""

import json
from urllib.parse import quote

REPO = "knightloader"
RELEASE = "https://github.com/junkerderprovinz/knightloader/releases/latest/download/"
CHROME_WEB_STORE = "https://chromewebstore.google.com/detail/knightloader/elofnnhhimbaeknbmncmlhhfkbncdpdf"

BUTTONS = {
    "windows": RELEASE + "knightloader-windows-amd64-installer.exe",
    "windows-arm": RELEASE + "knightloader-windows-arm64-installer.exe",
    "windows-portable": RELEASE + "knightloader-windows-amd64-portable.exe",
    "windows-portable-arm": RELEASE + "knightloader-windows-arm64-portable.exe",
    "macos": RELEASE + "knightloader-macos-universal.zip",
    "linux": RELEASE + "knightloader-linux-amd64-installer",
    "linux-arm": RELEASE + "knightloader-linux-arm64-installer",
    "flatpak": RELEASE + "knightloader-linux-amd64.flatpak",
    "flatpak-arm": RELEASE + "knightloader-linux-arm64.flatpak",
    "appimage": RELEASE + "knightloader-linux-amd64.AppImage",
    "appimage-arm": RELEASE + "knightloader-linux-arm64.AppImage",
    "unraid": "https://unraid.net/community/apps?q=knightloader",
    "mos": "https://mos-official.net/apps.html?search=KnightLoader",
    "zimaos": "https://github.com/junkerderprovinz/zimaos-apps#install",
    "umbrel": "https://github.com/junkerderprovinz/umbrel-apps#install",
    "truenas": "https://apps.truenas.com/catalog/knightloader_community/",
    "compose": "https://raw.githubusercontent.com/junkerderprovinz/knightloader/main/compose.yaml",
    "proxmox": "#proxmox-ve",
    "synology": "#synology",
    "qnap": "#qnap",
    "ugreen": "#ugreen",
    # A release's "Source code (zip)" is the whole repository at that tag, and
    # GitHub gives the newest one no fixed address, so this leads to the release
    # that lists it.
    "source": "https://github.com/junkerderprovinz/knightloader/releases/latest",
    "docs": "https://junkerderprovinz.github.io/knightloader/",
    # No listing yet, so the button is drawn without a link. The listing's
    # address goes here once it exists.
    "google-play": None,
    "f-droid": "https://f-droid.org/packages/knightloader.halleluja.design/",
    # Every release carries the APK twice, with and without its version, so
    # Obtainium is pointed at the one the APK button links as well.
    "obtainium": "https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/" + quote(json.dumps({
        "id": "knightloader.halleluja.design",
        "url": "https://github.com/junkerderprovinz/knightloader",
        "author": "junkerderprovinz",
        "name": "KnightLoader",
        "additionalSettings": json.dumps({"apkFilterRegEx": r"^knightloader-android\.apk$"}, separators=(",", ":")),
    }, separators=(",", ":")), safe=""),
    "apk": RELEASE + "knightloader-android.apk",
    # Brave, Opera and Vivaldi install from the Chrome Web Store, so their
    # buttons lead to Chrome's listing. Edge has a listing of its own.
    "chrome": CHROME_WEB_STORE,
    "edge": "https://microsoftedge.microsoft.com/addons/detail/knightloader/fjmmdihlohkllidleeofpmhbekibfkfl",
    "brave": CHROME_WEB_STORE,
    "opera": CHROME_WEB_STORE,
    "vivaldi": CHROME_WEB_STORE,
    # Firefox takes only an add-on Mozilla has signed, and the signed builds
    # come from the Firefox Add-ons listing.
    "firefox": "https://addons.mozilla.org/addon/knightloader/",
}

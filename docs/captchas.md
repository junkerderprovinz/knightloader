# Captchas

Some hosters ask for a captcha before a free download or a sign-in. You can answer it yourself or let a paid service do it.

## Answer a captcha {#answer}

A window opens in the web interface, and the phone app shows the same captcha. Type the text, click the points or solve the check. Once you answer on one device, the captcha is done on the others too. The app also [notifies you](connecting.md) of a new captcha while it is closed.

![The captcha window with a picture and the field for the answer.](assets/screenshots/captchas-window.png)

A Turnstile, the captcha from Cloudflare, can only be solved in the phone app. A window still opens on the computer, but it sends you to the app. Without the app, you need a captcha account for it.

If a check does not load, an ad blocker or network filter may be in the way. **Refresh** tries again and **Cancel** skips the captcha.

## Which service solves what {#services}

| Service | Picture | Click on points | reCAPTCHA v2 | reCAPTCHA v3 | reCAPTCHA Enterprise | hCaptcha | Turnstile |
|---|---|---|---|---|---|---|---|
| 2Captcha | Yes | Yes | Yes | Yes | Yes | No | Yes |
| Anti-Captcha | Yes | Yes | Yes | Yes | Yes | No | Yes |
| CapMonster Cloud | Yes | No | Yes | Yes | Yes | Yes | Yes |
| CapSolver | Yes | No | Yes | Yes | Yes | No | Yes |
| 9kw.eu | Yes | Yes | Yes, except invisible | No | No | Yes | No |
| DeathByCaptcha | Yes | No | Yes | Yes | No | No | Yes |
| Solvecha | Yes | No | No | No | No | No | No |

What a hoster asks for is in the [hoster notes](hoster-notes.md). Where they say "reCAPTCHA", look at the v2 column here, or at v3 for Mixdrop. Where they only say "captcha", it can be any kind.

## Add captcha accounts and set their order {#order}

1. Open **Accounts** and click **Captcha account**.
2. Pick the service and enter its API key. DeathByCaptcha takes your username and password.
3. Click **Save**. KnightLoader checks the account first.
4. With several accounts, drag them into order under **Captcha priority order**.

The first account that can solve the captcha gets it. If it declines, the next one is asked. If an account accepts the captcha and then sends no answer, KnightLoader asks no other, so you do not pay twice. You can still answer yourself.

## Pay only when nobody is watching {#nobody-watching}

Normally the captcha accounts start at once. To answer yourself while you are there:

1. Open **Accounts**.
2. Under **Captcha priority order**, switch on **Only when nobody is watching**.
3. Set **Wait for an answer**, from 10 to 600 seconds.

![The Captcha priority order card with two services and the switch Only when nobody is watching.](assets/screenshots/captchas-order.png)

The accounts then wait while KnightLoader is open in front of you, in a browser tab, the desktop app or the phone app. They take over when you switch away or the time runs out. They do not wait for a captcha you cannot answer there, such as a Turnstile without the phone app open.

## Send a test captcha {#test}

1. Open **Settings > Health & diagnostics**.
2. Under **Test captcha**, choose the **Kind**.
3. Click **Send a test captcha**, or **Send one to the captcha accounts too**.

You see whether the answer was right. No download waits for it. The services charge for a test like for any other captcha.

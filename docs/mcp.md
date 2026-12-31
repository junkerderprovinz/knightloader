# MCP server

With the MCP server, an AI assistant such as Claude Code, Claude Desktop, Cursor or VS Code can read your downloads. With the rights you give it, it also adds links and controls the queue. It is off until you set up a client.

## Set up a client {#setup}

1. Open **Settings > Integrations** and click **Add client** on the **MCP server** card.
2. Pick your assistant. If it is not listed, pick **Other client**.
3. Name the token and choose its rights: **Read only**, **Add and read** or **Read, add and control**.
4. Click **Connect**. The window shows the token and the configuration for this assistant, and where it belongs. Copy the token now, it is shown only once.
5. Start the assistant and ask it something, such as "What is KnightLoader downloading?". The window turns green on the first call.

![The MCP server card on the Integrations page with two connected clients.](assets/screenshots/mcp-card.png)

Each client has its own token, and only such a token opens the MCP server. A token from **Settings > Security** does not. **Remove** locks a client out at once. All clients are removed when you set a password for the first time or reset a forgotten one. Add them again afterwards.

!!! warning
    What an assistant reads goes to the AI provider behind it. That includes the names of your downloads, but never the passwords and credentials a link can hold.

## What an assistant can do {#tools}

| Tool | What it does | Right |
|---|---|---|
| `get_status` | Shows the queue, the speed and its limits, what is left and the rights of this token | read |
| `list_downloads` | Lists downloads, by state, package or text | read |
| `list_collector` | Lists the links in the link collector | read |
| `list_history` | Lists finished downloads, newest first | read |
| `list_instances` | Lists your other KnightLoader instances | read |
| `add_links` | Puts links, magnets or text with links into the collector | add |
| `add_container` | Opens a DLC, RSDF, CCF or text list and puts its links into the collector | add |
| `start_collector` | Starts links, packages or the whole collector | control |
| `pause_downloads` | Pauses downloads | control |
| `resume_downloads` | Resumes paused downloads | control |
| `remove_downloads` | Removes entries from the list, the files stay on disk | control |
| `set_queue` | Runs or halts the queue and switches [quiet mode](automation.md#quiet-mode), which downloads more slowly, on or off | control |
| `stop_all` | Stops every transfer now and halts the queue | control |

An assistant cannot change settings, accounts, passwords, tokens or speed limits. It cannot delete downloaded files or add `.nzb` files either.

## The fortress {#fortress}

A fortress joins the apps of your household, such as KnightLoader and BombVault. A client set up here then sees the other apps too:

| Tool | What it does | Right |
|---|---|---|
| `fortress_members` | Lists the other apps with their version, device and whether they are connected, never an address | any |
| `fortress_status` | Shows how each app is doing and what needs you | any |
| `fortress_log` | Shows the latest log entries of the other apps | any |

Tools of the other apps appear with the app's name in front, such as `bombvault_start_backup`. Only a client with the rights **Read, add and control** can call them, and the other app checks each call against its own limits. When several devices run that app, tell the assistant which one you mean.

The other way round, the other apps may use `add_links`, `start_collector`, `pause_downloads`, `resume_downloads` and `set_queue` here. To forbid it for an app, open **Settings > Pairing** and find **Use the tools for AI assistants** on the **Permissions** card. Switch off the row that says, for example, "Lets BombVault do this in KnightLoader".

## Clients in the cloud {#cloud}

Grok and Le Chat call KnightLoader from the internet. For them, KnightLoader needs an https address with a trusted certificate, for example behind a reverse proxy. If the proxy asks for a login, exempt the address `/mcp` from it. KnightLoader checks the token there itself.

ChatGPT and Claude on claude.ai do not work, because they need a sign-in through OAuth, which KnightLoader does not offer.

## Other clients {#other-clients}

Any client that speaks Streamable HTTP works. Enter:

| Field | Value |
|---|---|
| URL | your address plus `/mcp`, such as `http://192.168.1.10:8749/mcp` or `https://example.com/kl/mcp` |
| Header | `Authorization: Bearer YOUR_TOKEN` or `X-API-Key: YOUR_TOKEN` |

If you write a client yourself, send each message as a `POST` with `Content-Type: application/json` and `Accept: application/json, text/event-stream`. Batches are refused.

## Troubleshooting {#troubleshooting}

| What you see | What it means |
|---|---|
| `404` | No client is set up, or the address does not end in `/mcp`. |
| `401` | The token is missing, mistyped or removed, or it was not made on the **MCP server** card. If a proxy drops the `Authorization` header, use `X-API-Key`. |
| `403` | The call came from a browser page on another site. |
| `not_permitted` | The token lacks the right for this tool. Remove the client and add it again with that right. |

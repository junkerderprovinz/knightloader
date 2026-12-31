# Usenet

KnightLoader downloads `.nzb` files from your own Usenet servers, or through a TorBox, Premiumize.me or Deepbrid account. Upload the file in the link collector, drop it into the [watched folder](getting-links-in.md#watch), or let [Sonarr and Radarr](sonarr-radarr.md) send it. An `.nzb` may be up to 64 MB.

If you have servers of your own and an account at one of these services, your servers go first. Drag the rows in **Download priority order** on the **Accounts** page to change that.

## Add your Usenet server {#servers}

1. Open **Accounts** and click **Usenet server**.
2. Pick your provider, or **Other server** for one that is not listed.
3. Enter your Usenet username and password. They can differ from the login for the provider's website.
4. Set **Connections** to the number your plan allows.
5. Click **Test**, then save.

![The window for a Usenet server with its address, port, encryption, login and number of connections.](assets/screenshots/usenet-server.png)

With more than one server, these fields decide who is asked:

| Field | What it does |
|---|---|
| **Level** | Level 0 is asked first. Higher levels only supply the articles, the pieces of a file, that are missing below. So give a block account, where you bought a fixed amount of data, level 1 or higher. |
| **Retention** | Days the server keeps articles. It is not asked for older ones. 0 means no limit. |
| **Optional** | The server is skipped while it cannot be reached. For any other server, the download waits. |

A paused or interrupted download carries on where it stopped, also after a restart.

## Damaged and incomplete releases {#repair}

Repair is automatic. Once every file is here, KnightLoader checks the release against its par2 files, gives files with random names their real names back and rebuilds damaged parts. Nothing is unpacked before that is done.

| What you see | What it means |
|---|---|
| **Verifying** or **Repairing** | The check or the repair is running. |
| par2 files that are switched off | Recovery files. As many as a repair needs are downloaded by themselves. |
| The release moves to a debrid account | Your servers could not complete or repair it. |
| The download fails and names missing articles or blocks | Too much is missing, and no account can take over. |

## Use a debrid service {#debrid}

Add your TorBox, Premiumize.me or Deepbrid account under **Accounts**. There is nothing else to set. The service downloads and unpacks the release, and the files then come to you like any other link.

| Service | Good to know |
|---|---|
| TorBox | Takes 60 `.nzb` files an hour. |
| Premiumize.me | Takes a new one once your allowance there (the fair-use points) is enough and not too many downloads run at the same time. |
| Deepbrid | Needs a premium account. Leaves out files from archives that are compressed, incomplete or locked with a password it does not have, and the log names them. |

While a service is busy, the next account in the order takes the `.nzb`. Without another one it waits, and the status strip counts it under **Usenet**. An account whose plan has no Usenet is passed over.

An `.nzb` that a service gives up on is listed with the links that were not added, together with the reason. If Deepbrid's reason says "proxy or VPN", it takes the computer KnightLoader runs on for one. Ask Deepbrid's support to allow your account.

## Search your indexers {#indexers}

With a Newznab indexer such as NZBgeek, you can search for releases from KnightLoader.

1. Open **Accounts** and click **Usenet indexer**.
2. Enter a name, the **API address** and your **API key**:

    | Indexer | API address |
    |---|---|
    | NZBgeek | `https://api.nzbgeek.info` |
    | One from Prowlarr | `http://prowlarr:9696/1/api` |

    Prowlarr is a separate program that manages your indexers. Click the indexer's name there and copy the **Newznab Url**. The API key is in Prowlarr under **Settings > General**.

3. Click **Test indexer**, then save.
4. In the link collector, click **Search indexers**, type the release name and pick a type such as **TV** or **Movies**.
5. Click **Add** beside the result you want.

![The window Search Usenet indexers with a list of results, their size, date and indexer.](assets/screenshots/usenet-search.png)

The Add links screen of the phone app has the same search. An indexer that does not answer is named above the results with its reason. Results stay valid for an hour, after that search again.

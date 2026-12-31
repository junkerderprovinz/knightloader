# Rules

Rules sort new links for you. The **Packagizer** sets the folder, package, category or priority of a link, and the **link filter** refuses links you do not want.

Both are under **Settings > Rules & categories** and work on links as they are added.

![The Packagizer with three rules in the order they run.](assets/screenshots/rules-list.png)

## Sort links with the Packagizer {#packagizer}

1. Under **Rule set**, choose **Packagizer** and check that its switch is on.
2. Click **Add rule** and give it a name.
3. Under **If all of these are true**, click **Add condition**. Pick what to look at, how to compare it and the value.
4. Under **Then**, fill in what should change. An empty box leaves that part alone.
5. [Test the rule](#test) before you add real links.

![The window of a rule with one condition on the file name and a download folder.](assets/screenshots/rules-edit.png)

| Good to know | |
|---|---|
| Several conditions | All of them have to be true. For an either/or, make two rules. |
| No condition | The rule fits every link. |
| Several rules fit | All of them apply. If two set the same thing, the lower one wins. |
| **Stop at the first matching rule** | Only the first rule that fits applies. The switch is at the top in the **Rule set** card and covers every rule in the list below. |
| Upper and lower case | Ignored, except by **matches pattern**. Put `(?i)` in front of a pattern to ignore it there too. |
| Name or size not known yet | Some hosters tell them only later. The Packagizer then goes over the link again, and what you changed yourself stays. |
| **File type** with **matches pattern** | Offers ready lists such as **Video**, **Archives** or **Subtitles**. |

### Use variables {#variables}

Click **Insert a variable** beside a box to put a part of the link into a folder or a name.

| Variable | Becomes |
|---|---|
| `<packagename>` | The package the link arrived in |
| `<hoster>` | The hoster, without `www.` |
| `<orgfilename>` | The file name |
| `<orgfilenamewithoutext>` | The file name without its extension |
| `<year>`, `<month>`, `<day>` | The day the link was added |
| `<source:1>`, `<source:2>` | The first and second part of the path of the page the link was found on |
| `<match:filename:1>` | What the first pair of brackets in your file name pattern caught |

## Refuse links with the filter {#filter}

1. Under **Rule set**, choose **Link filter**.
2. Click **Add rule** and add your conditions.
3. Set the **Verdict** to **Reject the link** and write a **Reason** if you like.

Refused links are not deleted. You find them in the link collector and can [bring them back](link-collector.md#rejected).

To let something through that a later rule would refuse, put a rule with **Accept the link** above it. Then switch on **Stop at the first matching rule** at the top, in the **Rule set** card.

## Test a rule {#test}

1. Scroll to **Try it on a link**.
2. Enter a link and a file name. Without a name, the one at the end of the link counts. Add the size, package or source page if your rule looks at them.
3. Read the result: the rules that fit, and the package, folder and file name the link would get. For the filter it says **Taken** or **Rejected**.

Nothing is downloaded or saved. **Add a sample** tries several links at once.

![The card Try it on a link with a sample file name and the folder the rule gives it.](assets/screenshots/rules-test.png)

## Examples {#examples}

| You want | Condition | Action |
|---|---|---|
| Each series in its own folder | **File name** matches pattern `(?i)^(.+?)[. ]S(\d+)E\d+` | **Download folder** `/media/tv/<match:filename:1>/Season <match:filename:2>` |
| Music in the category Music | **File type** matches pattern, list **Audio** | **Category** Music |
| Small files first | **File size** is between, **At least** empty, **At most** `100 MB` | **Priority** **High** |
| Everything from one hoster in its own folder | **Hoster** is `files.example` | **Download folder** `/downloads/<hoster>/<packagename>` |
| Repair files only once you enable them yourself | **File name** contains `.par2` | **Link enabled** Off |
| No samples | **File name** contains `sample`, and **File size** is between, **At least** empty, **At most** `100 MB` | Filter: **Reject the link** |
| No programs | **File type** matches pattern, list **Programs and packages** | Filter: **Reject the link** |

A pattern describes how a name is built. The first one recognizes episodes of a series and keeps the name of the series and the number of the season in its round brackets. That puts `Example.Show.S01E02.mkv` into `/media/tv/Example.Show/Season 01`.

Replace `/media/tv` and `/downloads` with folders your KnightLoader can reach, in a container for example `/data/downloads/tv`.

**Import** and **Export** under the list save your rules as a file and load them again. An import replaces the whole list.

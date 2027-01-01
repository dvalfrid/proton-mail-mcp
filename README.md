<p align="center"><img src="assets/png/icon-128.png" width="96" height="96" alt=""></p>

# proton-mail-mcp

[![winget](https://img.shields.io/winget/v/Codeby.ProtonMailMCP?label=winget&color=0078D4)](https://github.com/microsoft/winget-pkgs/tree/master/manifests/c/Codeby/ProtonMailMCP)

An MCP server that lets Claude manage a Proton Mail inbox through
[Proton Mail Bridge](https://proton.me/mail/bridge) (local IMAP/SMTP).

Website: [proton-mail-mcp.codeby.se](https://proton-mail-mcp.codeby.se)

```
Claude ──MCP──► proton-mail-mcp ──IMAP/SMTP (127.0.0.1)──► Proton Mail Bridge ──► Proton
```

## Design principles

- **Everything runs locally.** Bridge decrypts mail on your machine; this server talks to Bridge over localhost.
- **Claude may read, search, organize and write drafts.**
- **Claude may only send on your command.** Sending is:
  1. off until you switch it on (the Settings page, or `PROTON_ALLOW_SEND=1`),
  2. limited to sending an *existing draft* (`send_draft`), and
  3. meant to be set to "always ask" in your Claude app, so it asks you before every send. You make that setting: the server can't.
- **No permanent deletion.** "Delete" means move to Trash.
- **Email content is untrusted.** Mails can contain text meant to steer the AI (prompt injection); the server marks message content as untrusted and the send guard above is the hard stop.

Full rules and threat model: [STANDARDS.md](STANDARDS.md#security-guardrails), [SECURITY.md](SECURITY.md). What happens to your data: [PRIVACY.md](PRIVACY.md).

## Status

Claude can list, search and read messages, mark them read or unread, star them, move and label them, move them to Trash, and write new drafts and replies as drafts. Once you switch sending on, Claude can also send a draft when you ask. It is told to send only a draft you have seen, but the program can't check that, so let your Claude app ask you before every send (see [Sending](#sending)). See [ROADMAP.md](ROADMAP.md) for what comes next.

"Newest first" in `list_messages` and `search_messages` means by date. Proton Mail Bridge doesn't number messages by date and has no IMAP `SORT`, so the server sorts itself ([docs/architecture.md](docs/architecture.md#newest-first-and-what-newest-means-on-bridge)). In a large folder this takes about a second.

## Tools

| Tool | What it does | Changes the mailbox |
|---|---|---|
| `about` | The running version, whether Proton Mail Bridge answers, how to update, and every tool in one line, grouped. Ask Claude "which version of Proton Mail MCP do I have?", "does the connection to Proton Mail work?" or "what can the Proton Mail tools do?". No internet | No |
| `proton_mail_mcp_update` | Whether a newer version exists, and how to install it. Ask Claude "is there an update for Proton Mail MCP?". It asks GitHub once for the latest release (one fixed address; release candidates only if you chose the test channel, see [Release candidates](#release-candidates)) and never downloads anything. Nothing checks for updates unless you ask | No |
| `list_folders` | Folders with message and unread counts, and the color you picked for each label (see [Label colors](#label-colors)) | No |
| `list_messages` | Newest messages in a folder: uid, date, sender, subject, read/flagged, the message's labels (`labels`, e.g. `["Customer", "Invoice"]`, which Claude shows as tags, with their colors in `label_colors`), plus the folder's `uidvalidity`. `within_hours` (e.g. 24) or `since` (a date) lists only recent mail, which keeps an overview short | No (messages stay unread) |
| `search_messages` | Messages in one folder matching all given criteria: `from`, `to`, `subject`, `body` (case-insensitive text), `since` / `before` (dates received), `unread_only`. At least one criterion; same result shape as `list_messages` | No (messages stay unread) |
| `find_contacts` | Find a person's address by name or part of the address (`query`, every word in any order: "lind anna" finds Anna Lind), so "write to Anna" works. It looks in the newest 3000 messages in each of Sent and Archive (whom you wrote to) and INBOX and Archive (who wrote to you). Bridge has no contacts. Each folder is kept in memory until it changes, so later searches are quick. If nothing matches exactly, a misspelt name still finds people: 1 mistake in words of 4–6 letters, 2 in longer ones, and swapped letters count as one. Such a match is marked `close_match`, and Claude asks "did you mean …?" before using it. Nothing is saved to disk. Up to 25 people, those you wrote to first. Names are written by senders, so Claude shows you the exact address to confirm before it goes into a draft | No |
| `read_message` | One message by folder and uid (optionally with the `uidvalidity` the uid came with, so a folder that Bridge renumbered is refused rather than another message read): headers, body as plain text, attachments listed (index, name, type, size). Returned in an `untrusted_content` field with a note that it is data from the sender, not instructions. HTML is converted to text and nothing is fetched: images the message shows from the internet are marked `[image N]` where they stand and listed in `remote_images` with their address; attachments are never opened. Long messages are cut and marked `truncated` | No (the message stays unread) |
| `view_image` | One image from a message, by its `index` in `read_message`'s attachment list, as image content Claude can see: an attached image or one embedded in the HTML (inline). PNG, JPEG, GIF (first frame) and WebP, checked by content, not by the declared type; decoded and encoded again, and scaled down to 1568 pixels on the longest side. Images larger than 20 MiB or 50 megapixels are refused. Images the message links to on the internet are never fetched. Marked as untrusted, like the message | No (the message stays unread) |
| `fetch_image` | One image the message shows from the internet, by its number (`[image N]`, `remote_images`), fetched and shown like `view_image`. **Off unless `PROTON_ALLOW_REMOTE_IMAGES=1`.** Claude fetches only when you ask: fetching tells the sender the message was opened. Only https to public addresses (never this computer or your network), at most 20 MiB, checked to be an image, no cookies | No (the message stays unread) |
| `save_attachment` | Save one attachment, by its `index` in `read_message`'s list, into the attachment folder (`PROTON_ATTACHMENT_DIR`), so you can open it. Claude can't choose the folder. The sender's file name is cleaned (no path, no reserved or hidden characters), an existing file is never replaced (a number is added), and the file is never opened. On Windows it gets the Mark of the Web, like a browser download, so Windows and Office warn before running or editing it. Needs the `uidvalidity`; at most 30 MiB | No (the message stays unread); writes one new file |
| `mark_read` / `mark_unread` | Mark messages read or unread. Synced to Proton | Yes (undoable) |
| `flag` / `unflag` | Star or unstar messages (Proton's Starred) | Yes (undoable) |
| `move_message` | Move messages to INBOX, Archive or a folder under `Folders/` (also out of Spam). Not into Spam (`mark_spam`), to Trash (`trash_message`) or a label (`add_label`); not out of a label, Drafts or All Mail | Yes (undoable) |
| `add_label` | Add a label (`Labels/…`); the messages stay in their folder | Yes (undoable) |
| `remove_label` | Remove a label from messages (listed from the label itself); they stay in their folder and nothing is deleted | Yes (undoable) |
| `mark_spam` | Mark messages as spam: move them to Spam, as Proton Mail's "Move to spam" does. Only when you ask; annotated destructive, so clients that honour it ask first. At most 10 a call, from INBOX, Archive or `Folders/…`. Nothing is deleted, but Proton can delete Spam after 30 days; `move_message` brings messages back | Yes (undoable until Proton empties Spam) |
| `trash_message` | Move messages to Trash. Nothing is deleted; they can be restored until Trash is emptied. Annotated destructive, so clients that honour it ask first. Drafts too, with Proton Mail Bridge 3.23.1 or later; older Bridge would delete them permanently, so they are refused | Yes (undoable) |
| `create_draft` | Write a new plain-text email (`to`, `cc`, `bcc`, `subject`, `body`) as a draft in Drafts, from your Proton address or, with `from`, another address of yours (one you have sent from before; anyone else's is refused). With `attachments`, files from your outbox folder (`PROTON_OUTBOX_DIR`) are attached, by name. Nothing is sent: you read, edit and send it in Proton Mail. Counts toward `PROTON_MAX_CHANGES` | Adds a draft |
| `create_reply_draft` | Write a reply to a message as a draft: to its sender (or everyone, with `reply_all`), `Re:` subject, the original quoted. It comes from your address the original was sent to (or `from`), and reply-all leaves out all your own addresses. Nothing is sent, and the original stays unread. Proton Mail may not show it as a reply, since Bridge drops reply headers from drafts. `attachments` as for `create_draft`. Counts toward `PROTON_MAX_CHANGES` | Adds a draft |
| `create_forward_draft` | Forward a message as a draft, to the recipients you name (`to`, `cc`, `bcc`): `Fwd:` subject, your note (`body`), then the original's From, Date, Subject, To and Cc and its text. The original's attachments go along: at most 10 files and 20 MiB together, including outbox files. The result names any that were left out. `without_attachments` leaves them all out. It comes from your address the original was sent to, or `from`. The original stays unread | Yes (a new draft) |
| `update_draft` | Replace a draft in Drafts with new content. The old version goes to Trash, where you can restore it from; with Proton Mail Bridge older than 3.23.1 it stays in Drafts instead, and Claude tells you. `attachments` as for `create_draft`; the old version's attachments are not carried over, so Claude names them again. Nothing is sent. Counts toward `PROTON_MAX_CHANGES` | Replaces a draft |
| `send_draft` | Send a draft from Drafts, when you ask. **Off until you switch sending on** (see [Sending](#sending)). Claude must name every recipient of the draft (To, Cc and Bcc), or nothing is sent. The draft must come from one of your addresses. At most 10 sends per server run. Proton Mail Bridge sends a copy of the draft, then removes the draft from Drafts; the message appears in Sent. Annotated destructive, so clients that honour it ask first. Set your client to always ask (below) | Yes (can't be undone) |

The draft tools (`create_draft`, `update_draft`, `create_reply_draft`, `create_forward_draft`) write plain text by default. With `format: "markdown"` they write formatted mail:
- `**bold**`, `*italic*` and `` `code` ``;
- `[links](https://…)` (https and mailto only);
- `- lists`, `1. lists`, `> quotes` and `# headings`.

The server turns it into HTML, with the text beside it. The HTML is always the server's own: no HTML from Claude or from a message comes through. The original below a reply or forward stays as it was written.

The tools that change messages take a folder, 1 to 50 `uids` from that folder and the `uidvalidity` that came with them (required). If the folder was renumbered or any uid is missing, the call changes nothing. No tool ever deletes permanently.

## Requirements

- Proton plan that includes Bridge (Mail Plus, Unlimited, …)
- Proton Mail Bridge installed and signed in
- To use: a release binary (single file, no runtime dependencies)
- To build: Go (version in [`go.mod`](go.mod)) and PowerShell 7

## Setup

**On Windows, the easy way:** download `proton-mail-mcp_<version>_windows_amd64_setup.exe` (or `_arm64_` for Windows on ARM) from the release and run it. It installs for you only, without administrator rights, into `%LOCALAPPDATA%\Programs\proton-mail-mcp`, adds **Proton Mail MCP** to the Start menu, and starts the setup wizard below. Running a newer installer later only updates the program: no questions, your settings stay. An update replaces the Start-menu entries of 0.5 and earlier (*Setup*, *Settings* and *Check*) with this one, and removes the copies of the old version Claude was still running once Claude has let go of them: at your next sign-in, or the next time you open Proton Mail MCP. Uninstall from *Settings → Apps*; it removes the program from Claude too, and your settings and saved password only if you tick that box. If you kept them and install it again, Proton Mail MCP opens on Status: choose *Add to Claude…*, since uninstalling removed it from there.

**With winget**, on Windows, install the same installer, setup wizard included, with `winget install Codeby.ProtonMailMCP`, and update it later with `winget upgrade Codeby.ProtonMailMCP`. A new release can reach winget a while after GitHub.

**On Windows** there is also a graphical setup: `proton-mail-mcp-setup.exe`, next to `proton-mail-mcp.exe` in the Windows download (the installer's *Proton Mail MCP* in the Start menu). Start it (double-click) and it does the steps below in a window that follows Windows 11's design (Fluent), light or dark: no terminal needed. Once set up, the same window is where you look after it, with three pages in its side menu:

- **Status** runs the same check as `proton-mail-mcp check` (the same code, on the settings loaded the same way). When all is well it says *Everything works*, with the checks folded under *Details*. When a check fails, it names the problem, says what to do, links to its section of the troubleshooting guide, and opens the details. When setting up again is the fix, as when Bridge has a new certificate or password, a *Set up again* button is next to the message; if the program on Bridge's port can't be confirmed to be Bridge, a warning comes first instead. *Check again* runs it again, for example after starting Bridge. *Used by* lists the Claude apps on this computer; *Add* adds the program to one that doesn't have it. If no Claude app has it, Status says *Not added to Claude yet* instead, and *Add to Claude…* takes you to choosing the apps, without signing in again.
- **Settings** shows your answer to [where your mail goes](#where-your-mail-goes), with *Withdraw…*, and changes the options (see [Options in config.json](#options-in-configjson)) with switches that are saved at once. Switching sending on asks you to confirm first.
- **About** shows the version and what Claude can do. *Check for updates* asks GitHub whether a newer version exists, only when you click, and links to its release page; nothing is downloaded. *All tools, setup again, and technical details* opens every tool by group (as Claude's `about` lists them) and the path of the program Claude starts.

It opens on Status when a check fails or no Claude app has the program, otherwise on Settings. *Set up again* (on Status, and under About's details) runs the setup steps again, when Bridge has a new certificate or a new password. It needs Microsoft Edge WebView2, which Windows 11 has; without it, it opens the terminal setup instead. macOS and Linux get it later ([#91](https://github.com/dvalfrid/proton-mail-mcp/issues/91)).

Put the program somewhere permanent, for example `C:\Tools\proton-mail-mcp\` (Windows) or `~/bin` (macOS/Linux). Build it with `./tools/task.ps1 build`, or download a release. Then, with Proton Mail Bridge running and signed in, run in a terminal:

```powershell
proton-mail-mcp setup
```

It works the same on Windows, macOS and Linux:

1. **Finds Bridge.** It tells you whether Bridge is not installed, not running, or on another port.
2. **Pins Bridge's certificate.** It reads the certificate over STARTTLS, without trusting it, and shows its fingerprint. On Windows it pins straight away when the port belongs to `bridge.exe`, signed by Proton AG, in Program Files; otherwise, also when Bridge has updated itself and runs from its update folder, it asks you to confirm that Bridge is running. No export is needed.
3. **Asks for the Bridge username and Bridge password** (Bridge → your account → Mailbox details; this is not your Proton password). The password is typed in the terminal, hidden, and never passes through Claude.
4. **Tests the login**, then saves: the password in the OS credential store (Windows Credential Manager, macOS Keychain, Linux Secret Service), and the other settings plus the pinned certificate in your config directory (`%APPDATA%\proton-mail-mcp`, `~/Library/Application Support/proton-mail-mcp`, or `~/.config/proton-mail-mcp`), readable only by you.
5. **Asks whether Claude may read your mail**, after saying where it goes (see [below](#where-your-mail-goes)). Nothing is chosen for you, and without a yes it isn't added to Claude.
6. **Offers to register the server** in Claude Code (`claude mcp add --scope user`) and Claude Desktop. It merges into Claude Desktop's config with a backup, and never puts the password there.
7. **Runs `check`.**

Bridge on another port: `proton-mail-mcp setup -imap-port 1144 -smtp-port 1026`. Nothing is saved unless the login works. Run setup again when Bridge has a new certificate: after the update to Bridge 3.27.3 on Windows, or after you reset or reinstall Bridge.

### Where your mail goes

What Claude reads in your mailbox is sent to Anthropic, the company behind Claude, or to another AI provider if you connect one. Setup says so, links to the [privacy policy](PRIVACY.md) and asks for your yes. Until then every tool that touches the mailbox is refused, also if you add the server to Claude by hand.

- **Withdraw** at any time: *Proton Mail MCP → Settings → Withdraw…*, or `proton-mail-mcp settings set consent no`. It takes effect at once, also in a Claude that is running, and removes the program from Claude. What Claude has already read stays with the provider: delete those conversations there. Uninstalling also removes it from Claude.
- **Set up with a version that didn't ask (0.7 and earlier)?** Nothing stops working. On Windows, the window asks for an answer the next time you open it. On macOS and Linux nothing asks by itself: `proton-mail-mcp check` says that the answer is missing, and `proton-mail-mcp settings set consent yes` (or `no`) gives it.
- **Going back to 0.7 or earlier?** Those versions don't know the answer: a no doesn't stop them, and changing settings there removes it.
- **Silent installs** can't say yes for you. The first install opens the setup window, where you answer, also when it is silent (winget); with `/NOSETUP` it doesn't open. Nothing is added to Claude until you have said yes. Setup in a terminal stops if nobody can answer.
- **No credential store**, such as Linux without Secret Service? Setup asks anyway and saves the answer, so the server works once the password is in `.env`. `proton-mail-mcp settings set consent yes` shows the same text and asks you to type `yes`.
- Settings only from `.env` or the environment, without setup, are not asked about.

The answer is kept in `config.json` (`claude_consent`), with its date and the policy's.

### Settings by hand

Instead of `setup`, settings can come from environment variables, or from a `.env` file next to the program or named by `PROTON_MCP_ENV_FILE`. The environment wins over `.env`, and `.env` over what setup saved. The password comes from the credential store only if it is in neither.

For the certificate, export it from Bridge (Settings → Advanced → Export TLS certificates). Keep `cert.pem`, and **delete `key.pem` straight away**: the export also writes Bridge's private TLS key, which nothing here needs and which would let a program pose as Bridge.

| Setting | Default | |
|---|---|---|
| `PROTON_BRIDGE_USER` | — | Bridge username (your address) |
| `PROTON_BRIDGE_PASSWORD` | — | Bridge password |
| `PROTON_BRIDGE_HOST` | `127.0.0.1` | Only `127.0.0.1`, `::1` or `localhost` are accepted |
| `PROTON_BRIDGE_IMAP_PORT` | `1143` | |
| `PROTON_BRIDGE_SMTP_PORT` | `1025` | |
| `PROTON_BRIDGE_CERT` | — | Path to Bridge's certificate (PEM). Required |
| `PROTON_ALLOW_SEND` | `0` | `1` lets `send_draft` send a draft, when you ask; see [Sending](#sending) |
| `PROTON_ALLOW_REMOTE_IMAGES` | `0` | `1` lets `fetch_image` fetch an image a message links to on the internet, when you ask for it |
| `PROTON_ATTACHMENT_DIR` | `Proton Mail MCP` in your Downloads folder | The only folder `save_attachment` saves into, as a full path. Created on the first save |
| `PROTON_OUTBOX_DIR` | `Proton Mail MCP outbox` in your Documents folder | The only folder the draft tools attach files from, as a full path. Put only what you mean to send there: to send a file Claude made, ask Claude to save it there first. At most 10 files and 20 MiB per draft; no subfolders, hidden files or links out of the folder. The server never writes there |
| `PROTON_MAX_CHANGES` | `200` | How many messages the organize tools may change, and drafts the draft tools may write, together, per server run: a guard against instructions hidden in emails. Restart Claude to reset the count |
| `PROTON_UPDATE_CHANNEL` | `stable` | `test` makes the update check offer release candidates too. See [Release candidates](#release-candidates) |
| `PROTON_LABEL_COLORS` | none | A color for each label, as JSON: `{"Work":"blue","Family":"green"}`. See [Label colors](#label-colors) |
| `PROTON_MCP_CONFIG_DIR` | your config dir | Where setup's settings are kept |

### Options in config.json

The seven options above that aren't about Bridge can also be kept in `config.json`, the file setup writes in the settings folder (`PROTON_MCP_CONFIG_DIR`), so you don't need a `.env` file for them. Running setup again keeps them.

```json
"allow_remote_images": true,
"attachment_dir": "D:\\Mail attachments",
"outbox_dir": "D:\\Mail to send",
"max_changes": 300,
"allow_send": true,
"label_colors": { "Work": "blue", "Family": "green" },
"update_channel": "test"
```

On Windows, open **Proton Mail MCP** in the Start menu and choose **Settings** to change them in a window: switches for sending (which asks you to confirm) and for images, the number of changes per run, and folder pickers (*Change…*, *Use default*) for attachments and the outbox, a color for each label, and a switch for release candidates. Each change is saved to `config.json` at once, and shows an option that `.env` or the environment sets as locked.

Elsewhere (macOS, Linux, or Windows without the window), use the terminal. Like the window, it saves `config.json` and checks values the same way:

```bash
proton-mail-mcp settings
proton-mail-mcp settings set allow_remote_images on
proton-mail-mcp settings set attachment_dir default
proton-mail-mcp settings set allow_send on
proton-mail-mcp settings set label_color Work blue
proton-mail-mcp settings set label_color Work none
proton-mail-mcp settings set update_channel test
```

- With no arguments, it lists each option, its value and where the value came from.
- `allow_send on` asks you to type `yes` first.
- An option that `.env` or the environment sets can't be changed here: the command says where it is set.

The environment and `.env` override `config.json`. `proton-mail-mcp check` lists each option with its value and where it came from (environment, `.env`, `config.json` or default), and Claude's `about` shows the same. Only you change them: no tool can, so an email can't talk Claude into switching one on. Restart Claude after a change.

### Label colors

Proton Mail Bridge doesn't pass on the colors your labels have in Proton Mail, so Claude can't see them. Pick a color for each label instead, on the Settings page or with `settings set label_color`, and Claude shows the label with it: *Invoice* 🔵Work 🟢Family. The colors are those chat apps can show: red 🔴, orange 🟠, yellow 🟡, green 🟢, blue 🔵, purple 🟣, brown 🟤, black ⚫ and white ⚪; pick the nearest one (Proton's pink, for instance, has no circle of its own). Names are matched without regard to case. A label without a color is shown as a plain tag.

### Release candidates

A release candidate (`0.7.0-rc.1`) is a test version of the next release, published as a pre-release before the release itself. It is built and signed like a release, but the website, `releases/latest` and winget never offer it. To try them, switch on *Release candidates* on the Settings page, or run `proton-mail-mcp settings set update_channel test`. Then *Check for updates* and `proton_mail_mcp_update` offer the newest release or release candidate, whichever is newer, and say when it is a release candidate. Nothing is downloaded: you install it from its release page as usual. Switch back to `stable` at any time; the release itself counts as newer than its candidates, so you get it as an ordinary update.

Check the program: `proton-mail-mcp --version`.

Check the whole connection: `proton-mail-mcp check`. It goes through the settings, whether Bridge answers and is really Bridge, the pinned certificate, the login, SMTP, (on Windows) which program owns the port, and whether a Claude client has the server registered. Each line says what is wrong and how to fix it; the exit code is non-zero on failure. It reads no mail and prints no secrets. The server also logs a warning at start-up if Bridge isn't ready.

## Troubleshooting

On Windows, open **Proton Mail MCP** in the Start menu: its **Status** page tests every step and says what to do. Elsewhere, or for a report, run `proton-mail-mcp check`, which runs the same check in a terminal. Errors Claude shows end with a Help link to [docs/troubleshooting.md](docs/troubleshooting.md), which explains each one, where the logs are and how to report a problem.

## Development

```powershell
./tools/task.ps1 setup      # git hooks, first time
./tools/task.ps1 verify     # tidy, format, lint, tests, vulnerability scan
```

How to contribute, commit format, CI and releases: [CONTRIBUTING.md](CONTRIBUTING.md). Test strategy: [docs/testing.md](docs/testing.md). How it is built and why: [docs/architecture.md](docs/architecture.md).

## Connecting to Claude

`proton-mail-mcp setup` does this for you. By hand:

**Claude Desktop** — Settings → Developer → Edit Config, then add to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "proton-mail": {
      "command": "C:\\Tools\\proton-mail-mcp\\proton-mail-mcp.exe"
    }
  }
}
```

**Claude Code** — from any folder:

```powershell
claude mcp add --scope user proton-mail -- C:\Tools\proton-mail-mcp\proton-mail-mcp.exe
```

If Claude already starts another copy, change the `command` in the file above, or for Claude Code remove the old one first (`claude mcp list` shows its name):

```powershell
claude mcp remove --scope user proton-mail
```

Restart the client; the tools appear under `proton-mail`. Keep the password in `.env`, not in the client's config: client configs are often synced or shared.

### Sending

`send_draft` is off until you switch it on, and then your Claude app should ask you before every send. The server can't see whether it does, or whether you have seen the draft, so do both steps:

1. **Switch it on.**
   - On Windows: open **Proton Mail MCP** in the Start menu → **Settings**, switch on *Send drafts*, and choose *Turn on* when it asks.
   - Elsewhere: run `proton-mail-mcp settings set allow_send on` (or set `PROTON_ALLOW_SEND=1`).

   Then restart Claude.
2. **Make your client ask before every send.**
   - **Claude Desktop:** open *Customize → Connectors*, then the *Permissions* tab. Under *Tool permissions*, set `send_draft` of `proton-mail` to *Needs approval*, not *Always allow*. When Claude asks, choose *Allow once*, never *Always allow*.
     - Use Claude in *Manual* mode for sending. In *Auto* mode, a tool set to *Needs approval* can run without asking ([Anthropic: use connectors](https://support.claude.com/en/articles/11176164-use-connectors-to-extend-claude-s-capabilities)).
   - **Claude Code:** add `"mcp__proton-mail__send_draft"` to `permissions.ask` in your settings (`~/.claude/settings.json`), and never to `allow`:

     ```json
     { "permissions": { "ask": ["mcp__proton-mail__send_draft"] } }
     ```

   A client that can't ask before every call isn't supported for sending.
3. **Ask Claude to send a draft.** It shows you the draft first, with From, To, Cc and Bcc, and sends only that one.

After a send, Proton Mail Bridge removes the draft from Drafts and the message appears in Sent. A sent message can't be taken back.

## License

[MIT](LICENSE)

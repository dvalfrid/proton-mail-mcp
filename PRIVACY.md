# Privacy policy for Proton Mail MCP

**Last updated:** 2026-12-31 · **Describes:** version 0.7.0 and later

Proton Mail MCP is a free, open-source program from Code By AB (Sweden). It runs on your computer and lets Claude work with your Proton Mail through Proton Mail Bridge. It is an independent product, not made or endorsed by Proton AG or Anthropic. This policy covers the program only: Proton's and Anthropic's own policies cover their services.

## In short

- **Code By AB receives nothing from the program.** No account with us, no telemetry, no crash reports, no server of ours. We can't see your mail, your password or that you use the program.
- **What Claude reads leaves your computer.** When Claude lists, searches or reads your mail, the result goes to Claude, and so to Anthropic.
- **Your Bridge password is never given to Claude.** It is kept in your operating system's credential store.
- **Sending mail and fetching images from the internet are off** until you switch them on.
- **Uninstalling keeps your settings and saved password** unless you tick the box that removes them.

## What the program can access

- **Your mailbox**, through Proton Mail Bridge on the same computer: messages, senders and recipients, subjects, dates, folders, labels and attachments. The program can't reach your Proton contacts. To find an address it looks through the names and addresses in your newest mail in the inbox, Sent and Archive (up to 3,000 messages in each).
- **Files in one folder, the outbox folder**, and only those Claude names to attach to a draft. The default is *Proton Mail MCP outbox* in your Documents folder.
- **Claude's configuration on your computer**, to add or remove itself and to check that it is there.

The program can also change your mailbox when Claude calls its tools: mark, star, move and label messages, move them to Trash or Spam, and write drafts. Bridge syncs these changes to Proton. No tool permanently deletes a message, with one exception: when a draft is sent, Bridge deletes the draft, and the sent message is in Sent. Proton can later empty Trash and Spam, depending on your Proton settings.

## What is sent to Claude and Anthropic

Versions after 0.7.0 ask for your yes to this during setup. Without it, the program isn't added to Claude and gives Claude nothing from your mailbox. If you set it up with an earlier version, it keeps working until you answer. On Windows, the program's window asks you the next time you open it. On macOS and Linux nothing asks you by itself: run `proton-mail-mcp settings set consent yes` or `no` in a terminal. If you put the settings in a `.env` file or the environment instead of running setup, it doesn't ask.

The program gives Claude the result of each tool Claude uses, and nothing in between. Depending on what you ask, that is:

- lists of folders and messages: senders, subjects, dates and labels;
- the text of a message, its recipients, the names and sizes of its attachments, and the addresses of images it links to;
- images in a message, when Claude looks at one;
- names and addresses that match when you ask for a person;
- the text and recipients of drafts;
- your settings and error messages when Claude asks for them. These can include your Bridge username (usually your email address) and folder paths, which often contain your Windows or Mac user name.

Other attachments are not given to Claude: saving one gives Claude only its name, size and where it was saved.

Mail contains other people's personal data too. Think about that before asking Claude to read it.

Your Claude app passes this on to Anthropic, which handles it under the terms and privacy settings of your own Claude account or your organization's agreement. That includes how long it is kept and whether it is used for training. We have no control over it and make no promises about it. See [Anthropic's privacy policy](https://www.anthropic.com/legal/privacy) and [Anthropic's privacy center](https://privacy.claude.com/). If you connect the program to another AI app or model provider, that provider receives the data instead, under its own terms.

## What is sent to others

| Who | When | What they get |
|---|---|---|
| **Proton**, through Bridge | When Bridge syncs, and when you change, draft or send something | Your changes, drafts and sent mail, under [Proton's privacy policy](https://proton.me/legal/privacy) |
| **The recipients of a message** | Only when a draft is sent. Sending is off until you switch it on | The message and its attachments |
| **The server an image is on**, usually the sender's or a mailing company's | Only when Claude fetches an image a message links to. Off until you switch it on | See [Images from the internet](#images-from-the-internet) |
| **GitHub** | Only when you ask Claude for an update check or click *Check for updates*. Never in the background | Your IP address, and that the request comes from `proton-mail-mcp`. Nothing about you or your mail. Handled under [GitHub's privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement) |

The update check asks `api.github.com` for the program's newest releases. It downloads and installs nothing. Downloading the program from GitHub, directly or through winget, is also a request to GitHub. GitHub shows us totals, such as the number of downloads, but not who made them.

On Windows, the program's own window is shown with Microsoft Edge WebView2, a component from Microsoft. The page in it loads nothing from the internet. WebView2 itself is covered by Microsoft's terms and your Windows privacy settings.

### Images from the internet

Many emails link to images instead of including them. Fetching one tells the server it is on:

- **your IP address**, which shows roughly where you are;
- **that the message was opened, and when.** The image's address is often unique to you, so the sender can tell it was you;
- **that you use this program**, since the request names itself `proton-mail-mcp`.

The program therefore fetches no images unless you switch it on. When it is on, Claude is told to fetch an image only when you ask, but the program can't check that you did. Keep it off if you don't want to risk it. No cookies are sent, and the image is not saved to disk.

## What is stored on your computer

| What | Where | Until |
|---|---|---|
| Your Bridge password | Windows Credential Manager, the macOS Keychain, or the Secret Service on Linux. Other programs running as you may be able to read it there | You remove it, see below |
| Settings: Bridge username, ports, folders, label names and colors, and your choices, including your answer about sending mail to Claude, its date and the version of this policy | `config.json` in `%APPDATA%\proton-mail-mcp` (Windows), `~/Library/Application Support/proton-mail-mcp` (macOS) or `~/.config/proton-mail-mcp` (Linux) | You remove it |
| Bridge's certificate | `bridge-cert.pem` in the same folder | You remove it |
| WebView2's own data for the program's window (Windows) | `%LOCALAPPDATA%\proton-mail-mcp\WebView2` | You remove it |
| A copy of Claude Desktop's configuration as it was before the program changed it, including any other servers you have in it | `claude_desktop_config.json.bak`, next to the original | You delete it |
| Attachments you asked Claude to save | *Proton Mail MCP* in your Downloads folder, or the folder you chose | You delete them |

The program does not save your mail to disk, apart from attachments you ask for. Names and addresses from your mail are held in memory to make later searches quick, and are gone when the program stops, which happens when your Claude app closes it. If you keep the password in a `.env` file or an environment variable instead, you manage that yourself.

If a cloud service such as OneDrive syncs your Documents or Downloads folder, it also syncs the outbox and saved attachments there.

**Logs.** The program writes no log file. It passes technical messages to your Claude app, which may save them: version, connection status, errors (which can include file paths), folder names, message numbers and how many recipients a sent draft had. The program is written not to log message text, subjects, recipients' addresses or the password. Your Claude app may also keep its own record of conversations and tool use.

## Your choices

- **Sending** and **images from the internet**: switch them on or off in *Proton Mail MCP → Settings* on Windows, or with `proton-mail-mcp settings` in a terminal. Claude has no tool that changes the settings. Restart Claude after a change.
- **Asking first**: choose in your Claude app which tools must ask you before they run. Keep sending set to always ask. The program itself doesn't ask you.
- **Limits**: one run of the program can change at most 200 messages (you can change this) and send at most 10.
- **Folders**: choose where attachments are saved and which folder files may be attached from.
- **Withdraw your yes** (versions after 0.7.0): *Proton Mail MCP → Settings → Withdraw…* on Windows, or `proton-mail-mcp settings set consent no` in a terminal. Claude loses access at once, and the program is removed from Claude. What Claude has already read stays with Anthropic or your other provider, and your settings and password stay on your computer.
- **Stop access in other ways**: remove `proton-mail` from your Claude app, sign out of Bridge, or uninstall the program.

## Removing your data

There is no account with us to close, and we hold no data from the program to show, correct or delete.

**On Windows**, uninstall *Proton Mail MCP* from *Settings → Apps*. This removes the program and its entry in Claude. **Tick *Settings and saved Bridge password*** to also remove the settings, the certificate, the saved password and the WebView2 data. The box is not ticked from the start. A silent uninstall, which package managers such as winget normally run, never removes them.

**To remove them afterwards, or on macOS and Linux:**

1. Remove `proton-mail` from Claude, and delete the program file (macOS and Linux).
2. Delete the settings folder in the table above and, on Windows, `%LOCALAPPDATA%\proton-mail-mcp`.
3. Delete the saved password, named `proton-mail-mcp`: on Windows in *Credential Manager → Windows Credentials*, on macOS in *Keychain Access*, on Linux in your keyring app.

**These are never removed for you:** saved attachments, files in the outbox folder, the `.bak` copy of Claude's configuration, a `.env` file you made, and logs your Claude app has saved. Mail and drafts stay in your Proton account. Conversations with Claude stay with Anthropic: delete them in Claude.

## Contact

Questions about privacy: see the contact details for Code By AB at [codeby.se](https://codeby.se/). You can also [open an issue](https://github.com/dvalfrid/proton-mail-mcp/issues), but issues are public, so leave out anything private. Report security problems [privately](https://github.com/dvalfrid/proton-mail-mcp/security/advisories/new). If you contact us, we get what you choose to send, and use it to answer you.

## Changes to this policy

This page always holds the current policy, and the date and version at the top say what it describes. If the program starts to handle data differently, we update this page with that release. Every earlier version is in the [page's history](https://github.com/dvalfrid/proton-mail-mcp/commits/main/PRIVACY.md).

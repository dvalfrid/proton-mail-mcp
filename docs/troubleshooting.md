# Troubleshooting

When proton-mail-mcp can't do something, the error Claude shows ends with a **Help** link to one of the sections below. Each says what the message means and how to fix it.

**First step, always:** check the connection.

- **On Windows:** open **Proton Mail MCP** from the Start menu. It opens on its **Status** page when something is wrong. Each step has a green or red mark; a red one says what to do and has a *Help with this* link to its section below. After fixing it, choose **Check again**.
- **In a terminal** (any system, or for a report): run

  ```
  proton-mail-mcp check
  ```

  If you installed by hand rather than on the PATH, use the full path, e.g. `C:\Tools\proton-mail-mcp\proton-mail-mcp.exe check`.

Both run the same check, so they always agree. It tests every link in the chain (settings, Bridge, certificate, login, SMTP, registration in Claude), says which one is broken and what to do, and never shows the password.

*Run setup again*, below, means: on Windows open Proton Mail MCP from the Start menu and choose **Set up again** (on its Status or About page; next to the message when that is the fix); in a terminal, run `proton-mail-mcp setup`.

## Not set up

**Message:** "proton-mail-mcp isn't set up on this computer …"

The server found no settings: no username, Bridge password or pinned certificate. The tools stay available so Claude can tell you this, but they can't reach your mailbox.

**Fix:** on Windows, open **Proton Mail MCP** from the Start menu, which starts setup; elsewhere, run `proton-mail-mcp setup` in a terminal. It finds Bridge, pins its certificate, asks for the Bridge username and password (typed hidden, in the terminal only, never in a chat) and saves them. Then restart Claude Desktop, or start a new Claude Code session.

## Claude has no access

**Message:** "the owner hasn't agreed to let Claude read this mailbox, or has withdrawn it …"

What Claude reads in your mailbox is sent to Anthropic, or to another AI provider you connect. Setup asks whether you agree to that, and until you say yes no tool can read or change your mail. You see the same message after you have withdrawn your answer.

**Fix, if you want Claude to have access:** on Windows, open **Proton Mail MCP** from the Start menu, choose **Settings**, read *Where your mail goes* and choose **I agree**. If it is no longer in Claude, then choose **Add to Claude…** on the Status page. In a terminal, run `proton-mail-mcp settings set consent yes`, read what it says and type `yes`; if the program is no longer in Claude, then run `proton-mail-mcp setup`. Claude can't change the answer for you.

**Not answered yet:** `proton-mail-mcp check` shows this note if you set up with a version that didn't ask. Claude keeps its access until you answer, in the same place or with `settings set consent yes` or `no`.

**To withdraw:** choose **Withdraw…** in the same place, or run `proton-mail-mcp settings set consent no`. It takes effect at once, also in a Claude that is already running, and removes the program from Claude.

## Bridge not running

**Message:** "no answer from Proton Mail Bridge on 127.0.0.1:1143 …"

Nothing answers on Bridge's port. Bridge isn't started, isn't signed in, or uses another port.

**Fix:**
1. Start Proton Mail Bridge and make sure your account is signed in and synced.
2. If Bridge shows another IMAP port (Bridge → your account → Mailbox details), run `proton-mail-mcp setup -imap-port <port>` in a terminal.
3. Check again: **Check again** on the Status page, or `proton-mail-mcp check`.

## Login failed

**Message:** "login refused by Proton Mail Bridge …"

Bridge is running but didn't accept the username or the Bridge password. The Bridge password is not your Proton account password, and it changes when Bridge is reset or the account is removed and added again.

**Fix:** run setup again and paste the Bridge password from Bridge → your account → Mailbox details.

## Certificate does not match

**Message:** "… does not present the pinned Bridge certificate …"

The program on Bridge's port presents a different TLS certificate than the one pinned at setup. Usually Bridge was updated, reset or reinstalled and has a new certificate: on Windows, the update to Bridge 3.27.3 gives everyone a new one, once. It could also be another program on that port, which is why the server refuses to send it the password.

**Fix:** on Windows, open **Proton Mail MCP** from the Start menu. Its Status page checks which program owns the port:

- **"Bridge has a new certificate"**: the program is Bridge, signed by Proton AG, in Program Files or in the folder Bridge updates itself into. Choose **Set up again** next to the message to approve the new certificate.
- **"This may not be Proton Mail Bridge"**: it couldn't be confirmed. Don't type your Bridge password yet. *Details* shows which program is on the port. Set up again only if you have just updated, reset or reinstalled Bridge yourself, and the path is where you installed it. The test versions 0.8.0-rc.1 and rc.2 show this warning ("Another program may be posing …") also for the new certificate of Bridge 3.27.3. Bridge puts its own updates in `%APPDATA%\protonmail\bridge-v3\updates\<version>\bridge.exe`; if you get this message with that path, the file's signature or the certificate isn't what Bridge's should be.

*Set up again* only starts setup. It never approves a certificate by itself: setup checks the program again, and asks you unless it is Proton's Bridge in Program Files. It also asks about the update folder, because other programs running as you can change files there. In a terminal, run `proton-mail-mcp check`, then `proton-mail-mcp setup`. macOS and Linux can't tell which program owns the port, so there you always get the second message.

## Not Proton Mail Bridge

**Check says:** "Another program is on Bridge's port", "does not identify itself as Proton Mail Bridge", or a note on *the program on Bridge's port*.

Something answers on Bridge's port, but it doesn't greet like Proton Mail Bridge, or (on Windows) the program that owns the port isn't `bridge.exe`, signed by Proton AG, under Program Files or in Bridge's own update folder. The server won't send the Bridge password to a program it can't tell is Bridge.

**Fix:**
1. Look at the path the check shows, and who signed the program. The note about the program is not a failure in itself.
2. If it isn't Bridge as you installed it, find out what it is before going on. If Bridge uses another port, run `proton-mail-mcp setup -imap-port <port>` in a terminal, with the IMAP port Bridge shows.

## SMTP not reachable

**Check says:** "SMTP on 127.0.0.1:1025: …"

Bridge's IMAP port works but its SMTP port doesn't answer, or answers with another certificate. Reading, organising and drafts don't use SMTP, so they keep working.

**Fix:** if Bridge shows another SMTP port (Bridge → your account → Mailbox details), run `proton-mail-mcp setup -smtp-port <port>` in a terminal. If the certificate differs, find out what program is on that port.

## Timeout

**Message:** "… no answer from Bridge in time …" or "search in … took too long"

Bridge didn't answer within 30 seconds (55 for a search). Bridge has no search index: a search on sender, recipient, subject or text reads every message in the folder, which takes seconds in large folders such as All Mail, longer while Bridge is still syncing or has to fetch messages from Proton.

**Fix:** ask Claude to narrow the search by date (`since` / `before`) or to search a smaller folder. If plain listing also times out, check that Bridge isn't busy syncing, then run `proton-mail-mcp check`.

## Folder renumbered

**Message:** "… was renumbered by Bridge since the uids were listed; list it again"

Bridge renumbers every message in a folder after a resync (a repair, or a change of address mode). Message numbers Claude got earlier then point at other messages, so the server refuses to use them. Nothing was changed.

**Fix:** none needed: Claude lists the folder again and continues. If it keeps happening, Bridge is resyncing; wait until it is done.

## Change failed

**Message:** "the change may be partly done: list the folder again …", sometimes after "no connection from Proton Mail Bridge to Proton's servers …"

Marking, starring, moving, labelling and trashing are done by Bridge on Proton's servers before it answers. If Bridge can't reach Proton (no internet, Proton down, Bridge signed out) it refuses the change. With several messages in one call, some may already have changed when it stopped.

**Fix:** check the internet connection and that Bridge shows your account signed in and synced. Then let Claude list the folder again to see what changed, and retry only the rest. Nothing is ever deleted by these tools: a message that was moved is in its new folder or still in the old one.

## Change limit reached

**Message:** "this server run has reached its limit of changed messages …"

The tools that change messages (mark read or unread, star, move, label, trash) together change at most 200 messages each time the server runs. An email can contain instructions aimed at Claude; the limit stops an assistant fooled by one from reorganising the whole mailbox before you notice. Calls that were refused before anything was sent to Bridge don't count.

**Fix:** if you did ask for the changes, restart Claude Desktop (or start a new Claude Code session): that restarts the server and the count. For a bigger clean-up, set `PROTON_MAX_CHANGES` to a higher number in the server's environment, or in a `.env` next to the program, and restart. Check what was changed so far before you raise it.

## Search finds nothing

Bridge compares search terms with the raw, still-encoded message, so words with letters such as å, ä, ö or é usually find nothing, even when the mail exists.

**Fix:** search for an ASCII part of the word, or by sender or date, and let Claude read the candidates. Claude is told this, but you can ask for it.

## Internal error

**Message:** "internal error in proton-mail-mcp; the server is still running …"

A bug: the call hit an unexpected state. The server caught it, so other calls still work, and the call can be retried.

**Fix:** retry. If it repeats, please [report it](#reporting-a-problem) with the log lines around the error.

## Claude does not show the tools

The `proton-mail` tools are missing in Claude, or the server shows as disconnected.

**Fix:**
1. Check the connection (above); the last step, *Added to Claude*, shows which Claude configs have the server, and *Used by* on the Status page lists the Claude apps. If one is missing, choose **Add to Claude…** or **Add** on the Status page, or run `proton-mail-mcp setup` in a terminal. Uninstalling removes the program from Claude, so after installing it again it has to be added again, also when your settings were kept. If it says that Claude starts another copy and there is no button to change it, the command `claude` wasn't found: change it by hand, see [Connecting to Claude](../README.md#connecting-to-claude).
2. Quit Claude Desktop completely (also from the system tray) and start it again; it starts the server only at launch. In Claude Code, start a new session.
3. Look in the [log](#where-the-logs-are).

## Where the logs are

The server writes its log to stderr, and the Claude client saves it. The log has folder names, uids, counts and errors, never message bodies, subjects or the password.

| Client | Log |
|---|---|
| Claude Desktop, Windows | `%LOCALAPPDATA%\Claude\logs\mcp-server-proton-mail.log` (seen on Windows 11 with the Microsoft Store build) |
| Claude Desktop, macOS | `~/Library/Logs/Claude/mcp-server-proton-mail.log` (documented by Anthropic; not tried here) |
| Claude Code | run `claude --debug`, or `/mcp` in a session to see the server's status |

## Reporting a problem

Open an issue at <https://github.com/dvalfrid/proton-mail-mcp/issues> with:

- what you asked Claude to do, and the error it showed;
- the output of `proton-mail-mcp check` and `proton-mail-mcp -version` (the terminal output is easier to paste than the Status page);
- the log lines around the error.

The repository is public. Remove email addresses and anything from your mailbox before posting; describe a message rather than pasting it.

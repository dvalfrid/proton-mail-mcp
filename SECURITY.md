# Security Policy

## Supported Versions

Only the latest release receives security fixes.

| Version | Supported |
|---|---|
| Latest release | ✅ |
| Older versions | ❌ |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues.**

Use [GitHub private vulnerability reporting](https://github.com/dvalfrid/proton-mail-mcp/security/advisories/new).

Include as much of the following as possible:

- Type of issue (e.g. send-guard bypass, credential exposure, prompt injection leading to an action)
- Steps to reproduce
- Affected version
- Potential impact

## Response Timeline

| | Target |
|---|---|
| Acknowledgement | Within 7 days |
| Patch release | Within 14 days of confirmed vulnerability |

## Threat model

proton-mail-mcp runs as a local process started by an MCP client (Claude). It holds the Proton Mail Bridge password and can read, organize and draft the owner's email. What it protects, and against what:

| Asset | Threat | Protection |
|---|---|---|
| Owner's outgoing mail | An AI assistant, possibly steered by a malicious email, sends mail the owner didn't approve | Only existing drafts can be sent (`send_draft`), and only after the owner switched sending on outside Claude (the Settings page, with a confirmation, or `PROTON_ALLOW_SEND=1`). The MCP client asks the owner before every send. The call must name every recipient of the draft, or nothing is sent. The draft must come from one of the owner's addresses. At most 10 sends per server run. Only `internal/send` talks SMTP, to Bridge on localhost, with TLS verified before the password is sent |
| Owner's mailbox | Mail permanently deleted | No expunge, except `remove_label`'s `UID EXPUNGE` in a user label, where Bridge only removes the label; "delete" moves to Trash. Enforced by lint (`forbidigo`) and tests |
| Owner's mailbox | An AI assistant, steered by instructions in an email, reorganises the mailbox (marks, moves, labels, trashes many messages) | Content is returned as untrusted data; every change needs the uidvalidity its uids came with; at most 50 messages a call; `trash_message` is annotated destructive so clients ask first; and the organize tools together change at most `PROTON_MAX_CHANGES` messages (200 by default) per server run. All of it is undoable: `remove_label` takes off what `add_label` added, and the other way round |
| Bridge password | Leaked through logs, tool output, errors or the repo | Kept in the OS credential store (from `setup`), or in `.env`/the environment; typed by the owner in a terminal or in the setup wizard's own window (a hidden field; the page can load nothing from outside and gets nothing back but the result), never passed through the AI client; held as a type that never prints; never logged or returned; `.env` git-ignored and denied to Claude Code. **macOS caveat:** the credential-store library creates Keychain items through `/usr/bin/security`, so other programs running as the same user can read the item without a prompt, no worse than a file only the owner can read |
| Bridge password | A local program listens on Bridge's port (Bridge not running) and impersonates it to capture the login | TLS always verified against Bridge's pinned certificate (pinned by `setup`, which reads it without trusting it and asks the owner to confirm it, unless on Windows the port belongs to a `bridge.exe` signed by Proton AG under Program Files, which only administrators can write: a signature alone isn't enough, since a signed program can be copied, and other files planted next to it; so Bridge in its own update folder is recognised, but the owner still confirms); the handshake fails before the password is sent |
| Mail content | Sent off the machine | Bridge only on `127.0.0.1`/`localhost`; non-local hosts refused at start-up. Content goes to the AI only when a tool returns it |
| The AI's instructions | Prompt injection inside an email | Mail content is returned marked as untrusted data; HTML reduced to text; no remote content fetched, except `fetch_image` on request (off unless `PROTON_ALLOW_REMOTE_IMAGES=1`, only images the message shows); attachments never opened |
| Owner's network | A link in an email steers a fetch at this computer or the local network (Bridge, the router) | `fetch_image` fetches only https on port 443 to public addresses, checked on every connection including redirects and fresh DNS answers; no proxy; only `internal/fetch` makes requests |
| Owner's privacy and computer | The update check leaks data, or is used to download and run something | Only on request (`proton_mail_mcp_update`, or *Check for updates* on the window's About page), never in the background. Fixed addresses at GitHub (a second one only in the test channel the owner switches on), with no input from Claude or mail. No cookies or tokens. Only the release tag is read, and release candidates count only in the test channel. Nothing is downloaded or run: the owner installs the signed installer from the release page |
| Owner's computer | A saved attachment is written outside the attachment folder, replaces a file, or runs | `save_attachment` writes only into `PROTON_ATTACHMENT_DIR`, through an `os.Root` (no `..`, absolute path or link leads out); the sender's name is cleaned; nothing is replaced or opened; on Windows the file carries the Mark of the Web, so SmartScreen and Office warn before it runs or can be edited |

| Owner's files | Instructions in an email make the assistant attach a private file to a draft | Files are attached only from the outbox folder (`PROTON_OUTBOX_DIR`), which holds only what the owner means to send; by plain name through `os.OpenInRoot` (no `..`, path or link leads out), no hidden files, at most 10 files and 20 MiB; only `internal/outbox` reads files; the result lists what was attached, and nothing is sent without the owner |

In scope: anything that gets around one of the protections above. Out of scope: Proton Mail Bridge itself (report to Proton), and the MCP client's own approval UI.

Full rules: [STANDARDS.md — Security guardrails](STANDARDS.md#security-guardrails).

What the program does with your data, in plain words: [PRIVACY.md](PRIVACY.md).

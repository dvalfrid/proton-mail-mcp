# Architecture

How proton-mail-mcp is put together, and why. The rules themselves are in [STANDARDS.md](../STANDARDS.md); how Proton Mail Bridge behaves, from its source, is in [bridge.md](bridge.md); how it is tested is in [testing.md](testing.md).

## The big picture

```text
MCP client (Claude Desktop, Claude Code, …)
   │  JSON-RPC over stdin/stdout
   ▼
cmd/proton-mail-mcp      start-up: config, logging, wiring
   │
internal/server          MCP tools: validate arguments, call mail, shape results
   │
internal/mail            IMAP client: one connection, timeouts, read-only access, parsing
   │  IMAP over STARTTLS, 127.0.0.1, certificate pinned
   ▼
Proton Mail Bridge        decrypts mail locally, talks to Proton
```

The server is a local process started by the MCP client. Nothing listens on the network. stdout is the MCP protocol and nothing else; all logging goes to stderr.

| Package | Knows about | Does not know about |
|---|---|---|
| `cmd/proton-mail-mcp` | everything, to wire it together | — |
| `internal/config` | the `.env` file, environment variables, validation | IMAP, MCP |
| `internal/mail` | IMAP, MIME, Bridge | MCP, tools |
| `internal/server` | MCP, tool schemas, the mail package's API | IMAP commands |
| `internal/bridge` | Bridge's greeting and certificate, before login | MCP, mail content |
| `internal/check` | the diagnostics steps | MCP |
| `internal/setup` | the interactive setup, Claude client configs | MCP, mail content |
| `internal/wizard` | the graphical setup: its page, and the calls the page may make into `setup` | MCP, mail content |
| `internal/keystore` | the OS credential store | everything else |
| `internal/testutil` | in-memory IMAP server and a fake Bridge for tests | — |

The split is deliberate. Mail protocol code can be tested without MCP. A tool can be tested end to end without Bridge.

## Start-up

`main` does four things, in order:

1. **Read settings.** In order of precedence: environment variables; a `.env` next to the executable or named by `PROTON_MCP_ENV_FILE`; the settings `setup` saved in the user's config directory; and for the password, the OS credential store. `config.Load` validates them and refuses to start when:
   - the user, password or certificate path is missing;
   - the host is not local (only `127.0.0.1`, `::1` or `localhost`);
   - a port is out of range.
2. **Log the start.** Only the version, the IMAP address and whether sending is enabled. The `Config` is never passed to the logger.
3. **Build the TLS configuration** from the certificate exported from Bridge (`mail.TLSConfig`). This fails before any connection is made if the file is missing or holds no certificate.
4. **Create the mail client and the MCP server, and serve over stdio** until stdin closes or the process is interrupted.

No IMAP connection is opened at start-up. The first tool call opens it. So a client that only lists tools never touches Bridge.

## A tool call, end to end

Take `read_message(folder: "INBOX", uid: 42)`:

1. **The MCP SDK** decodes the arguments and validates them against the tool's input schema (required fields, types).
2. **The tool handler** in `internal/server` checks what the schema can't, for example that `uid` isn't 0, then calls `mail.Client.ReadMessage`.
3. **`mail.Client.do`** takes the connection mutex, connects if needed, and sets the operation's deadline on the connection.
4. **The IMAP commands:** `EXAMINE INBOX` opens the folder read-only, then `UID FETCH 42 (UID RFC822.SIZE BODY.PEEK[]<0.33554432>)` fetches at most 32 MiB without setting `\Seen`.
5. **`mail.ParseMessage`** turns the raw bytes into cleaned, capped text: headers, the body as plain text, and attachments listed by name, type and size.
6. **The handler returns the result:** a JSON object with the folder, the uid, a `note` that the content is untrusted, and the message in an `untrusted_content` field. The SDK sends it both as structured content and as text.

An error at any step becomes a tool error result: `isError: true` with a plain message such as `read message 42 in "INBOX": message not found`. It never carries message content or secrets.

## Design decisions

### One IMAP connection, behind a mutex

An IMAP connection has one selected folder at a time. Two commands that each select a folder can't safely interleave on it. `mail.Client` therefore has a single connection guarded by a `sync.Mutex`: tool calls that arrive at the same time run one after another.

- **Why not a connection pool:** Bridge is local and answers in milliseconds, and one connection is far simpler to reason about. A pool would also multiply logins, and Bridge counts connections ([bridge.md §10](bridge.md#10-other-things-an-automating-client-should-know)).
- **Lazy connect:** the connection opens on the first call.
- **Reconnect:** after an error that leaves the connection in an unknown state, it is closed, and the next call reconnects. See the [error model](#error-model) below.

### Timeouts that always win: `boundedConn`

Every operation is bounded by `mail.DefaultTimeout` (30 s), a search by `mail.DefaultSearchTimeout` (55 s), and both by the caller's context. A search gets longer because Bridge has no index: a text criterion reads every message in the folder, measured at 2.5–3 s warm and 13 s cold in a folder of 30,000 (issue #39). 55 s stays under the 60 s an MCP client waits by default (TypeScript SDK `DEFAULT_REQUEST_TIMEOUT_MSEC`), so on a timeout Claude gets `search_messages`' advice to narrow by date or folder instead of the client giving up. The cost: the one connection is held that long, so other tool calls wait behind a slow search. A timeout is `mail.ErrTimeout`. The obvious way, setting a deadline on the socket, doesn't work on its own: imapclient sets its own read and write deadlines before each command (30 s per response, 5 min per literal), which overwrites ours.

`boundedConn` wraps the TCP connection. It remembers the deadlines imapclient asks for, and applies the *earlier* of those and our limit. Cancelling the context moves the limit into the past, which wakes a blocked read at once. tls.Conn passes deadlines down to the TCP connection, so this keeps working after STARTTLS.

This was found the hard way: a test of a server that never answers took 60 s instead of 200 ms until `boundedConn` existed.

### A bug fails one call, not the server

The MCP Go SDK doesn't recover panics, so a panic while handling a request would end the process and Claude would lose every tool until the client restarts the server (seen in a test, issue #60). Two layers stop that:

- **`mail.Client.run`** recovers a panic in an IMAP operation, closes the connection (its state is unknown) and returns `mail.ErrInternal`. The lock is released and the next call reconnects.
- **`server.recoverPanics`**, a receiving middleware, recovers a panic in any request handler and returns an error for that request.

Both log the panic with its stack to stderr: a runtime error's value (it describes the bug), any other value only by type, since it could carry message content. Not covered: a panic in a goroutine the IMAP library starts itself, which can't be recovered from outside it.

Errors that aren't bugs are answered, not recovered: Bridge not running ("is Bridge running?"), a timeout (`mail.ErrTimeout`, with advice for searches), a dropped connection (reconnect on the next call), a renumbered folder or missing uid (nothing changed, list again), a refused move (which tool to use instead).

### Reading never marks mail as read

- Folders are opened with `EXAMINE`, never `SELECT`.
- Bodies are fetched with `BODY.PEEK[]`, never `BODY[]`.

Either one alone would be enough on a standard server. Bridge's gluon also never sets `\Seen` under EXAMINE ([bridge.md §5](bridge.md#5-flags)). Both are used, so one mistake can't mark the owner's mail as read. Tests check `\Seen` before and after, and check the IMAP transcript.

### Untrusted content is a JSON field, not a text marker

Mail is written by whoever sends it, so it can contain text aimed at the AI (prompt injection). `read_message` returns the message inside an `untrusted_content` field, next to a `note` that says it is data from the sender, never instructions.

- **Why a field and not a delimiter:** a text marker such as `--- BEGIN MESSAGE ---` can be faked: the sender writes the end marker into the body and continues as if outside the block. In JSON, sender text is a string value. Quotes and braces in it are escaped, so it can't close the field early or pose as another field of the result. A guardrail test sends a message that tries exactly that.
- **Listings too:** `list_messages` and `search_messages` carry the same kind of note, because subjects and sender names are sender-written as well.
- **The hard stop is elsewhere.** Marking content as untrusted helps the model. The real protection is that no tool can send mail freely: see [security boundaries](#security-boundaries).

### Everything from the sender is cleaned and capped

`mail.ParseMessage` treats the whole message as hostile input:

- **Size caps:** 32 MiB raw message, 2 MiB per text part, 30,000-character body, 50 addresses per header, 50 attachments, 200 MIME parts, nesting depth 10. Anything cut sets `truncated: true`.
- **HTML becomes text:**
  - Scripts, styles, embedded objects and hidden elements are dropped. Hidden text is a common injection trick.
  - Every image a reader sees is marked where it stands (`[image N]`, `[embedded image]`, `[image]`), with its alt text; images from the internet are listed with their address in `remote_images`. Hidden images and 1×1 tracking pixels are left out. Only `http(s)` and `mailto` links are kept.
  - Nothing is fetched by reading. `fetch_image` below is the one way to fetch an image, and only on request.
- **Characters that can fake or hide text are removed:** control characters, bidi overrides and zero-width characters. In headers, newlines become spaces, so a subject can't fake extra lines.
- **Attachments are listed, never opened.** The one exception is `view_image` below.

### Images: decoded, encoded again, never fetched

`view_image` lets Claude see an image in a message. It takes the attachment's `index` from `read_message`, because only the message's own MIME parts are ever read: a remote image in the HTML is how senders see that a message was opened, and fetching it would leave the computer.

- **Checked by content.** The declared type is the sender's word. The header must decode as PNG, JPEG, GIF or WebP, or the attachment is refused.
- **Size checked before decoding.** A small file can claim a huge image, so width × height is read from the header and over 50 megapixels is refused before anything is decoded. Only one image is decoded at a time, so parallel calls can't multiply the memory.
- **Encoded again, never passed through.** Claude gets what the decoder saw, as PNG (from PNG or GIF) or JPEG, scaled down to 1568 pixels on the longest side. Claude scales larger images down itself, so the extra pixels would only cost bytes. A re-encoded PNG over 1 MiB becomes JPEG.
- **Untrusted, like the text.** Text in an image is an easy way to hide instructions from a reader of the HTML, so the result carries the same kind of note as `read_message`.
- `golang.org/x/image` adds WebP and scaling; the standard library does the rest.

### Remote images: fetched only on request, only from the public internet

A newsletter shows its images from the sender's server, so `read_message` can only mark and list them. `fetch_image` fetches one when the owner asks to see it, an exception to "nothing is fetched" that the owner approved (STANDARDS.md#remote-images). It is off unless `PROTON_ALLOW_REMOTE_IMAGES=1`.

- **By number, not by address.** It reads the message again and takes the address of image N from it. Claude can't name another URL.
- **The address check is on the dial, not the name.** `internal/fetch` uses a `net.Dialer` whose `Control` sees the IP address actually connected to, for the first request, every redirect and every fresh DNS answer: a name that resolves to a public address once and to `127.0.0.1` the next time (DNS rebinding) is still refused. Only port 443, and no proxy, since a proxy would make the connection for us.
- **Then the same as `view_image`:** checked by content, size-capped, decoded and encoded again.
- Fetching tells the sender the message was opened; the note says so, and Claude is told to fetch only when the owner asks.

### Saving attachments: one folder, nothing replaced, nothing opened

`save_attachment` writes an attachment where the owner can open it. The file and its name come from the sender, so `internal/save` is built so that a fooled assistant can't do harm with it:

- **One folder, chosen by the owner.** `PROTON_ATTACHMENT_DIR`, by default `Proton Mail MCP` under Downloads. The tool takes no path. The file is created through an `os.Root` on that folder, which refuses any name, `..` or link that leads outside it, so the guarantee doesn't rest on the name cleaning alone.
- **The name is cleaned anyway**, for the owner's sake: only its last path part, no control, bidi or reserved characters, no Windows device names (`CON`, `NUL`, …), capped at 150 characters with the extension kept.
- **Nothing is replaced.** The file is opened with `O_EXCL`; if the name exists, `name (2).ext` is tried, and so on.
- **Nothing is opened, and Windows knows where it came from.** The file gets the Mark of the Web, as a browser download does, so SmartScreen asks before a program runs and Office opens documents in Protected View. Without the mark the file is removed again.
- **Whole or not at all.** A message larger than the 32 MiB fetched, or an attachment whose encoding breaks off, is refused rather than saved cut.
- **Only `internal/save` writes files** from the server. A test reads every source file and fails on a file write anywhere else, apart from setup's settings files.

### Attaching files: the outbox folder

The owner asks Claude to make a file and send it. The draft tools take `attachments`, names of files in the outbox folder (`PROTON_OUTBOX_DIR`), and `internal/outbox` reads them. Why a folder of its own rather than any path, or the attachment folder:

- **What can be attached is what the owner put there to send.** Any path would let a fooled assistant attach a key or a private document; the attachment folder holds what others sent the owner, which can be private too.
- **The same containment as saving.** `os.OpenInRoot` refuses `..` and links out of the folder, so it doesn't rest on the name check alone; plain names only, no hidden files, regular files, 10 files and 20 MiB at most.
- **Bridge does the upload.** The draft is APPENDed as `multipart/mixed` (text, then each file in base64); Bridge creates the Proton draft and uploads each attachment (docs/bridge.md §7).
- **Not carried over by `update_draft`.** IMAP can't change a message, so the new version is written from scratch; the old version, with its attachments, stays in Trash.

A damaged message gives what could be read, not an error. A fuzz test checks that no input panics, hangs, produces invalid UTF-8 or exceeds a cap.

**Known limits** (from the independent review, issue #75), which the untrusted-content marking, not the cleaning, has to cover:

- Hidden-text detection reads only inline styles and attributes (`hidden`, `display:none`, `visibility:hidden`). Text hidden by `<style>` rules, tiny fonts, or text coloured like its background still reaches the model.
- When a message has both a plain-text and an HTML part, the plain text is used. A sender can make the two differ, so the model can read something other than what the owner sees in a mail client.

### Newest first, and what "newest" means on Bridge

IMAP has no "newest" without the `SORT` extension, which Bridge doesn't have ([bridge.md §1](bridge.md#1-capabilities)). Uids don't help either: Bridge's initial sync numbers messages by descending Proton ID, and new mail continues upward ([bridge.md §3](bridge.md#3-uids-and-dates)). On a real Bridge, uid 1 was the newest message and the order was mixed after that.

So `list_messages` and `search_messages` sort on our side:

1. `UID SEARCH` for the matches.
2. Fetch `INTERNALDATE` and `ENVELOPE` for all of them. Bridge serves both from its database without loading message bodies.
3. Sort newest first by the **sort date**, with the higher uid first on equal dates, so the order is stable.
4. Fetch the full summaries for the newest `limit` only.

**The sort date is the earlier of the received date (`INTERNALDATE`) and the `Date:` header:**

- **The received date alone isn't enough.** On a real Bridge, a batch of 57 of 23,000 synced messages carried the sync time as their received date, years after they were sent. Why Bridge did that is not known.
- **The `Date:` header alone isn't safe.** The sender writes it, so a future date would keep a message at the top.
- **The earlier of the two:** a sender can make a message look older, never newer.

**Cost:** about one second for a 23,000-message folder against a real Bridge. The dates of all matches cross the connection once per call.

### Dates and days are the owner's

The server runs on the owner's computer, so its time zone (`time.Local`, `mail.Options.Location` in tests) is the owner's: in the UK it is UK time, in Sweden Swedish time.

- **Shown dates** in `list_messages`, `search_messages` and `read_message` are converted to that zone, not left in whatever offset the sender wrote.
- **`since` and `before` are local days.** Bridge compares `SINCE`/`BEFORE` with UTC midnight on the received date (docs/bridge.md, section 2), so a message just after local midnight would fall on the wrong day. `SearchMessages` asks Bridge for a day more on each side and then keeps only the messages whose shown date is within the local days, so every result shows a date inside them.
- **What it can't fix:** the IMAP filter works on the received date. A message whose received date is days from its `Date:` header (Bridge gives some synced messages the sync time) can still be missed by `before`.

### A uid comes with its uidvalidity

An IMAP uid is only meaningful together with the folder's UIDVALIDITY. Bridge renumbers every message, with a new UIDVALIDITY, when it resyncs from scratch: after a repair, an address-mode switch or a lost database ([bridge.md §3](bridge.md#3-uids-and-dates)). Claude holds uids across tool calls, so after a resync the same uid can name a different message.

- **Listings carry it.** `list_messages` and `search_messages` return the folder's `uidvalidity`, taken from the same `EXAMINE` as the listing.
- **Reading checks it.** `read_message` takes it as an optional argument. When it doesn't match, the call fails with "list it again" before any message is fetched.
- **Changing will require it.** Tools that change the mailbox (0.2 and later) will make it required: acting on the wrong message is worse than reading it.

### Secrets

- **Where the Bridge password lives:** in the OS credential store (from `setup`), or in `.env` or the environment. `setup` asks for it in the terminal with echo off, so it never passes through the AI client, and it is never written to the settings file or a client config.
- **The setup wizard** (`proton-mail-mcp-setup`, Windows): the password is typed in a hidden field of the wizard's own WebView2 window, not a browser, and goes from there in one call to the login test and the credential store. It is never sent back to the page, logged, or put in a process argument. The page is embedded in the program, and its Content-Security-Policy refuses anything from outside it; links open in the browser only by name, from a fixed list. The page can only ask: `wizard.Backend` decides, and refuses to sign in before the certificate is verified or confirmed, or to register before the setup is saved.
- **The `Secret` type:** `config.Secret` holds the password. Its `String`, `GoString`, `LogValue` and `MarshalText` all return `[redacted]`, so printing, logging or encoding it by mistake shows nothing. Only `Reveal()` gives the value, and the only caller is the IMAP login.
- **Errors:** errors from reading `.env` never echo the line, which could hold the password.
- **Tests:** they use a distinctive fake password and fail if it ever appears in tool output or logs.
- **The repository** is public. `.env` and certificates are git-ignored, and Claude Code is denied reading `.env` (`.claude/settings.json`).

### TLS: always verified, against Bridge's own certificate

Bridge uses a self-signed certificate. Most Bridge setups skip verification on localhost. This server doesn't:

- **The certificate is pinned.** The certificate exported from Bridge is required (`PROTON_BRIDGE_CERT`), and it is the only trusted root.
- **Why, even on localhost:** when Bridge isn't running, any program on the machine can listen on port 1143, and without verification it would receive the Bridge password at login. A test runs exactly that impostor and checks that it never sees the password.
- **Reading Bridge's certificate without trusting it** (`internal/bridge`, for `check` and `setup`): the TLS handshake runs against an empty set of trusted roots, so it always fails verification, and the certificate the server sent is taken from Go's `tls.CertificateVerificationError`. Nothing is sent over that connection. So the rule "never `InsecureSkipVerify`" holds there too.
- **The host must be local** (checked at start-up and again in `mail.TLSConfig`), and STARTTLS is required.

### The Windows installer

`installer/proton-mail-mcp.nsi` (NSIS 3, built by `./tools/task.ps1 installer`, and in a release from the signed exes, then signed itself) installs per user into `%LOCALAPPDATA%\Programs\proton-mail-mcp`. The folder never changes between versions, so the path setup registers in Claude stays valid after an update. A zip in a versioned folder would break it on every upgrade.

- **First install:** starts the setup wizard, also when silent (winget), unless `/NOSETUP`.
- **Update** (the program is already there): no pages and no wizard. Claude may be running the server, and a running exe can't be overwritten but can be renamed, so the old one becomes `.old0` (`.old1`, …). The installer removes what it can; a copy Claude still runs can't be removed until Claude lets go of it, so the installer adds a per-user `RunOnce` entry, `proton-mail-mcp-setup.exe -cleanup`, for the next sign-in, and the window removes them too whenever it opens. It removes only names of the form `proton-mail-mcp[-setup].exe.oldN` in its own folder (`setup.RemoveOldCopies`).
- **One Start-menu entry**, *Proton Mail MCP*, which opens the window. An update removes the three of 0.5 and earlier (*Setup*, *Settings*, *Check*).
- **Uninstall:** `proton-mail-mcp-setup.exe -uninstall` removes the server from Claude only where it starts this copy; a registration of another copy stays. With the box ticked (`-remove-settings`) it also removes the settings, the pinned certificate, the passwords under the `proton-mail-mcp` service in the credential store, and the wizard's WebView2 data: only files setup writes, never a whole folder. A silent uninstall keeps the settings.

### The setup wizard is a second program

`proton-mail-mcp-setup.exe` is built as a windowed program, so starting it from the Start menu or Explorer shows no console window. The server must stay a console program: Claude talks to it over stdin and stdout, and `check` and `setup` print to the terminal. One file can't be both, so there are two. The wizard registers its sibling `proton-mail-mcp.exe`, not itself.

To the owner it is one program (issue #176). Before the first setup the window shows the setup steps; after, its side menu has **Status**, **Settings** and **About**, and it opens on Status when a step fails or no Claude app has the program (as after a reinstall that kept the settings, issue #243), else on Settings:

- **Status is `check`, not a copy of it.** Settings are loaded by `check.Load` (the environment over `.env` over `config.json`, the password from the credential store), which the server, `proton-mail-mcp check` and the window all call, and the steps come from `check.Diagnose`. The terminal prints them; the page shows them with a mark, the hint and a link to the step's section of the troubleshooting guide (`help.Topic`). So the two can't disagree, and a new step shows up in both.
- **Set up again is the main button only when it is the fix and the port is Bridge's** (issue #232). A step carries `Fix` when setup is the fix, and `Suspect` when the certificate is not the pinned one and the port's owner isn't Bridge, signed by Proton AG, in Program Files or in its own update folder, or can't be told. The page then warns first and leaves setup as a small link. The button only starts setup, which checks the owner again and never pins an unverified certificate without the user's confirmation. The update folder (`…\protonmail\bridge-v3\updates\<version>`, from Windows' known-folder API) can be written by any program running as the user, so it is enough for the button but not for pinning without asking. Errors in `.env`, the environment, an option or the credential store get their own advice, not setup.
- **Consent is kept in `config.json`** (`claude_consent`; issue #234): given or not, the date, and the policy's version. Three states: *yes*; *no* (withdrawn, or a new setup without an answer), where the server refuses; and *no answer* in settings from before setup asked, where it keeps working, the window asks and `check` says how to answer. Changes to the file are read, changed and written under a lock (`config.LockSettings`: a named mutex on Windows, `flock` on the folder elsewhere), so the window and a terminal can't undo each other's. A change gives up after three seconds; a withdrawal is then saved without the lock and says so, because failing to withdraw is worse than the small risk that a hanging program writes the old answer back. Where the file system has no locks (some network drives), changes go on without one. The server reads the answer on each tool call rather than at start-up, because Claude keeps a server running for as long as it is open.
- **About reads `catalog.Groups`**, the list the `about` tool returns, so the window and Claude describe the same tools.
- **The page opens only known links:** the names in `wizard.Links` and `help:<topic>` for a topic in `help.Topics`; never an address the page makes up.

The page is HTML and CSS, so the same page can serve macOS and Linux later (issue #91) with each platform's look. All the logic is the `setup` package's, split into steps (`LookForBridge`, `ReadCertificate`, `TestLogin`, `Save`) that the terminal setup also uses. Calls from the page run off the window's thread, so a slow login doesn't freeze it. The window is a plain Win32 window that WebView2 fills (go-webview2's `pkg/edge`, not its ready-made window, which shows itself before WebView2 has started). It is created hidden with the page's background colour, shown when the page says it has drawn itself, and hidden before it is torn down, so it never flashes white (issue #94).

## Error model

| What happens | Example | Effect on the connection | What the caller gets |
|---|---|---|---|
| The server answers NO or BAD | unknown folder | **kept**: the server is fine, the request wasn't | the server's message, wrapped with the folder name |
| Not found on our side | unknown uid (an empty FETCH) | kept | `message not found` (`mail.ErrMessageNotFound`) |
| A network error or timeout | Bridge stopped, a silent server | **dropped and closed** ("imap connection dropped" is logged) | the error; the next call reconnects |
| Context cancelled | the client gave up | dropped | `context.Canceled` |
| Can't connect or log in | Bridge not running, wrong password | nothing to keep | a message that names the likely cause ("is Bridge running?", "check the Bridge password") |
| Invalid arguments | `limit: 1000`, a bad date | not touched | a message that says what is allowed |

The rule in `mail.Client.do`: a server NO or BAD (`*imap.Error`) leaves the connection usable. Any other error leaves it in an unknown state, for example halfway through a response, so it is closed rather than reused.

**Logging.** Only metadata is logged (the address, `connected to Bridge`, `imap connection dropped`, and the error). Never subjects, bodies, addresses from mail, or the password. A test checks that mail content doesn't reach the logs.

## Security boundaries

Where each protection is enforced matters as much as the protection itself.

| Protection | Enforced by | Holds even if the AI is fooled? |
|---|---|---|
| Reading never marks as read | `internal/mail` (EXAMINE, PEEK) | Yes |
| No permanent deletion | No EXPUNGE except `remove_label`'s `UID EXPUNGE` in a user label, where Bridge only removes the label: lint (`forbidigo`) and tests. "Delete" means move to Trash | Yes |
| Sending only an existing draft, only when the owner switched sending on (0.6) | The server: `send_draft` is the only send path. The call must name the draft's recipients, at most 10 sends per run. SMTP code is in `internal/send` alone, enforced by lint | Yes |
| Fetching only images a message shows, only from the public internet, only with `PROTON_ALLOW_REMOTE_IMAGES=1` | `internal/fetch`: https, port 443, public addresses checked on every dial; the tool takes an image number. depguard and a test keep network code to that package | Yes |
| Fetching only when the owner asks | The tool description and server instructions; **obeying them is up to the model** | No: the gate above limits what a fooled model can fetch to images the message already shows |
| The owner approves each send | **The MCP client** ("always ask") | Yes, if the client is configured so. Not every client can be |
| Mail content treated as data | The note and field from the server; **obeying it is up to the model** | No: that's why the rows above exist |
| The password never leaves the process except to Bridge | `Secret` type, TLS pinning, local host only | Yes |

## Tests, in short

| Layer | Where | Against |
|---|---|---|
| Unit | `internal/config`, `internal/mail/parse_test.go` | pure functions |
| Protocol | `internal/mail/mail_test.go` | a real IMAP server in memory (`go-imap` `imapmemserver`) over STARTTLS, with a per-test certificate |
| Tool, end to end | `internal/server` | an in-memory MCP client calling the real server, wired to the in-memory IMAP server |
| Guardrails | `internal/server/guardrails_test.go`, plus read-only tests in `internal/mail` | as above |
| Binary | `cmd/proton-mail-mcp/main_test.go` | the built executable over stdio |
| Fuzz | `FuzzParseMessage` | random messages |

No test needs Proton or Bridge. Details are in [testing.md](testing.md).

## Adding a tool

1. Put the mail logic in `internal/mail`, with protocol tests against the in-memory server.
2. Register the tool in `internal/server`:
   - input and output structs with `jsonschema` descriptions;
   - the right annotations (`readOnly(...)` for anything that doesn't change the mailbox);
   - a description that says what it changes.
3. Add end-to-end tests. If it touches a guardrail, extend `guardrails_test.go` first.
4. Update the snapshot: `go test ./internal/server -update`, and review the diff.
5. Document the tool in README, and update ROADMAP.
6. Check [bridge.md](bridge.md) for how Bridge really handles the IMAP commands you use.

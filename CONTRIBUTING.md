# Contributing

This is a small personal project, but it is run like a real one: issues, branches, pull requests, CI and releases. This guide is the short version; the rules are in [STANDARDS.md](STANDARDS.md), and how the code is built and why is in [docs/architecture.md](docs/architecture.md).

## Setting up a development machine

Do this once per machine — also when you move between your own computers. Git carries the code, not the machine setup.

### 1. Install the tools

| Tool | Why | Windows |
|---|---|---|
| **Git** | | `winget install Git.Git` |
| **Go** — the `toolchain` version in [`go.mod`](go.mod) | Build and test. Go downloads that exact toolchain itself if yours is older | `winget install GoLang.Go` |
| **PowerShell 7** (`pwsh`) | The task runner `tools/task.ps1` | `winget install Microsoft.PowerShell` |
| **GitHub CLI** (`gh`) | Issues and pull requests from the terminal | `winget install GitHub.cli`, then `gh auth login` |

Nothing else: `golangci-lint`, `govulncheck` and `lefthook` are pinned in [`tools/go.mod`](tools/go.mod) and run through `go tool`, so every machine and CI use the same versions.

macOS and Linux work too (Go, Git, `pwsh` and `gh` from your package manager); the commands below are the same.

### 2. Clone, install the git hooks, verify

```powershell
git clone git@github.com:dvalfrid/proton-mail-mcp.git   # contributors: clone your fork
cd proton-mail-mcp
./tools/task.ps1 setup     # git hooks: signing, fmt + lint before commit, commit-message check
./tools/task.ps1 verify    # everything should pass
```

The git hooks live in `.git/hooks`, which is not part of the repository: run `setup` on every new clone.

### 3. Sign your commits

Commits on `main` must be signed, and the ruleset checks every commit in a pull request: one unsigned commit in your branch blocks the merge, even though pull requests are squash-merged. The pre-commit hook and `setup` refuse until signing is configured, so set it up before your first commit on a new machine, with a separate SSH key per machine:

```powershell
ssh-keygen -t ed25519 -C "git signing" -f "$HOME\.ssh\id_ed25519_signing"
gh auth refresh -h github.com -s admin:ssh_signing_key
gh ssh-key add "$HOME\.ssh\id_ed25519_signing.pub" --type signing --title "Git signing (<machine name>)"
git config --global gpg.format ssh
git config --global user.signingkey "$HOME/.ssh/id_ed25519_signing.pub"
git config --global commit.gpgsign true
git config --global tag.gpgsign true
```

If the key has a passphrase, the SSH agent must hold it, or commits (also those an AI assistant makes for you) fail. On Windows, in an elevated PowerShell: `Set-Service ssh-agent -StartupType Automatic; Start-Service ssh-agent`; then `ssh-add "$HOME\.ssh\id_ed25519_signing"` and `git config --global gpg.ssh.program "C:/Windows/System32/OpenSSH/ssh-keygen.exe"`.

Check with `git log --show-signature -1` after your next commit. Recommended: GitHub → Settings → SSH and GPG keys → **Flag unsigned commits as unverified** (vigilant mode).

### 4. Optional: a real mailbox

Tests never need Proton or Bridge. To try the server against your own mailbox, install [Proton Mail Bridge](https://proton.me/mail/bridge) on that machine and follow [README — Setup](README.md#setup): a `.env` with the Bridge username and password, and the certificate exported from Bridge. Both stay on the machine — `.env` and certificates are git-ignored and must never be committed (the repository is public, see [STANDARDS.md](STANDARDS.md#public-repository)).

### Moving between machines

Before you leave one machine, make sure nothing is only there:

```powershell
git status          # nothing uncommitted
git stash list      # nothing stashed
git status -sb      # first line shows no [ahead N]: everything is pushed
```

On the other machine:

```powershell
git fetch --prune
git switch main; git pull                   # if your pull request has been merged meanwhile
git switch <your-branch>; git pull          # to continue on a branch that is still open
```

Merged branches are deleted on GitHub automatically; delete your local copy with `git branch -d <branch>`.

## Workflow

1. **Open an issue** describing the bug or the feature (small fixes can skip this), on the milestone of the release it will ship in.
2. **Branch from `main`:** `git switch -c <type>/<short-name>`, e.g. `feat/list-messages`.
3. **Implement**, with tests (see [docs/testing.md](docs/testing.md)).
4. **Run `./tools/task.ps1 verify`.** Zero lint issues is the bar.
5. **Commit** with a Conventional Commit message that references the issue (`Closes #N`).
6. **Open a pull request.** The **Verify** check must be green.

Never commit to `main` directly. PRs are squash-merged; don't stack a branch on another unmerged one.

## Commit convention

Commit subjects **must** follow [Conventional Commits](https://www.conventionalcommits.org/). [Release Please](https://github.com/googleapis/release-please) reads them to write `CHANGELOG.md` and pick the next version; a commit that doesn't follow the format is silently left out of the changelog.

```
<type>(<scope>): <subject>

<optional body>

Closes #N
```

- **type** — `feat`, `fix`, `perf`, `docs`, `refactor`, `test`, `build`, `ci`, `chore`, `style`. Only `feat`, `fix` and `perf` appear in the changelog.
- **scope** — the area, lower-case: `imap`, `smtp`, `tools`, `config`, `guard`, `ci`, `readme`.
- **subject** — imperative, lower-case start, no trailing period.
- **breaking change** — `feat!:` or a `BREAKING CHANGE:` footer.

## Versions and releases

- [Semantic Versioning](https://semver.org/). Before 1.0, a breaking change bumps the minor version (0.1 → 0.2) and a feature bumps the minor too.
- Each release has a GitHub milestone (0.1, 0.2, …) holding its issues; it is closed when the release is out.
- Release Please keeps a release PR open. Merging it tags `vX.Y.Z`, creates the GitHub release and builds binaries for Windows, macOS and Linux with `SHA256SUMS.txt`.
- The release PR is opened with Actions' own token, which starts no workflows, so its required checks never run by themselves. Running `verify.yml` on its branch by hand is not enough: the checks pass, but the `main` ruleset still blocks the merge (seen with 0.4.0). Push a signed empty commit to its branch instead, which starts the checks as a pull request: `git commit --allow-empty -m "chore: run the required checks on the release PR"` on `release-please--branches--main--components--proton-mail-mcp`, then push. Auto-merge then takes it once they pass.
- The version is embedded in the binary from the tag (`-X main.version`).
- A release waits for the owner to approve the `release-signing` environment (Actions → the release run → Review deployments) before the Windows binaries are signed and anything is published.
- **Release candidates** (`vX.Y.Z-rc.N`) test the installer before a real release: a GitHub pre-release built and signed like a release, but never Latest (the website's download buttons follow `releases/latest`) and never sent to winget. Create it with `gh release create … --prerelease --latest=false`, then `gh workflow run release.yml -f tag=<tag>`; the `/pre-release` skill has the steps.

### Winget

The Windows package is [`Codeby.ProtonMailMCP`](https://github.com/microsoft/winget-pkgs/tree/master/manifests/c/Codeby/ProtonMailMCP). When a release is published, `release.yml` starts `winget-submit.yml`, which opens the pull request for the new version in `microsoft/winget-pkgs`. Microsoft's checks and moderators take it from there. `wingetcreate update` starts from the manifest winget already has and changes the version, the two installers (x64 and arm64), the release date and the release notes link. To change anything else, such as the description, edit the manifest in `winget-pkgs` by hand.

- **Automatic** is the default: every stable release is sent once it is published.
- **Off for one release:** put the label `winget: hold` on the release PR **before** merging it. The release is published as usual, only not sent to winget.
- **Off when you start the build by hand** (Actions → Release → Run workflow): untick *Submit to winget once published*, or `gh workflow run release.yml -f tag=<tag> -f winget_submit=false`. Do this when you build an old tag again, so that winget isn't offered an older version.
- **By hand,** to send a held release or try again: Actions → Submit to Winget → Run workflow → the tag, e.g. `v0.9.0`.
- **Never sent:** release candidates. Nor is a version sent while another pull request for the package is open: the run then ends with a warning, and you start it again when that one is merged or closed.

**The token.** `winget-submit.yml` needs the repository secret `WINGET_TOKEN`, and uses it only to open the pull request in `microsoft/winget-pkgs`. It is a **classic** personal access token of the account the pull request comes from (the one with the `winget-pkgs` fork), with the scope `public_repo` only. `wingetcreate` [doesn't support fine-grained tokens](https://github.com/microsoft/winget-create/blob/main/doc/token.md).

1. **Create:** GitHub → Settings → Developer settings → Personal access tokens → Tokens (classic) → Generate new token (classic). Tick `public_repo`, set 90 days, and put the end date in your calendar.
2. **Store:** `gh secret set WINGET_TOKEN --repo <owner>/<repo>` asks for the value, so it stays out of the shell history.
3. **Renew:** open the token on the same page → **Regenerate token**, then store it again as in step 2. The old value stops working at once, everywhere it is used.

Without a working token only the winget run fails; the release is not affected. Store a new one, then run Submit to Winget with the tag.

> **Owner:** `dvalfrid/rigstats` uses the same token. When you renew it, store the new value in `dvalfrid/proton-mail-mcp` and `dvalfrid/rigstats` at the same time.

**In your own fork** the winget step is set up for this project's package:

- Publishing to winget takes your own token, your own fork of `microsoft/winget-pkgs` and your own package id: set `PACKAGE_ID` in `winget-submit.yml`, which is `Codeby.ProtonMailMCP`. The workflow only updates a package (`wingetcreate update`), so the first version of a new id has to be submitted to `winget-pkgs` by hand. The download links follow the repository the workflow runs in.
- The step only runs after a published release, and `release.yml` publishes nothing until the Windows binaries are signed. Its `sign-windows` job uses this project's Azure Artifact Signing account and `AZURE_*` secrets, so change that to your own first.
- The program's update check (`internal/fetch/release.go`) and the installer (`installer/proton-mail-mcp.nsi`) point at `dvalfrid/proton-mail-mcp`. Change them before you publish a package of your own.
- If you don't want winget, leave `WINGET_TOKEN` unset: the Submit to Winget run then fails with "WINGET_TOKEN is missing" and the release stays as it is. To skip the run, remove the `winget` job from `release.yml`.

## Continuous integration

| Workflow | When | What |
|---|---|---|
| `verify.yml` | Every push to `main` and every PR | Full `verify` on Linux with `-race` (**required**), tests and build on Windows |
| `codeql.yml` | Push, PR, weekly | CodeQL for Go and Actions (when the repo is public) |
| `audit.yml` | Weekly | `govulncheck` against the current `go.sum` |
| `fuzz.yml` | Weekly, or by hand | Fuzzes the mail parser for real (10 min per target); a crasher is kept as an artifact |
| `release-please.yml` | Push to `main` | Release PR, tag, then dispatches `release.yml` |
| `release.yml` | Dispatched per tag | Cross-platform build; Windows exes signed with Azure Artifact Signing in the `release-signing` environment (waits for the owner's approval, OIDC login, no client secret); checksums, attestation, upload to the release; then dispatches `winget-submit.yml` |
| `winget-submit.yml` | Dispatched per stable release, or by hand | Opens the [winget](#winget) pull request with a pinned `wingetcreate` |
| Dependabot | Weekly | Grouped updates for actions, Go modules and pinned tools; no majors |

All actions are pinned to a commit SHA, with the version in a comment.

## AI tools

AI tools are welcome, and this project is largely written with Claude. If one wrote a substantial part of a change, say so with a `Co-Authored-By:` line. `CLAUDE.md` is configuration for AI coding tools: a compact map of the code and its rules. AI-written code meets the same standards and review as any other.

# One install, one-click updates, a plugin store — design

Date: 2026-12-03. Status: approved approaches, design for review (builder check done).

## Why

The owner wants tend-desktop to be something a customer installs and keeps
current without knowing what a terminal is: "sem frescura e sem estresse".
Today it is not:

- The window's `.deb` depends on tend's `.deb` of the same version, and
  WhatsApp is a third `.deb`: three downloads and an `apt install` line with
  two or three files in it.
- Nothing updates the window. `tend update` replaces the `tend` binary only,
  and refuses one a `.deb` installed (`internal/update/managed.go`).
- WhatsApp is not something one clicks to get: it is a separate program
  (`tend-whatsapp`) that `tend whatsapp` looks for beside tend or on PATH
  (`cmd/tend/whatsapp.go`), and an agent only sees it after someone runs
  `claude mcp add whatsapp -- tend whatsapp serve` by hand.

Success: a customer on Ubuntu downloads one `.deb`, or on any Linux one
AppImage, opens the window, and from then on presses "Update" when the window
says there is a new version, and "Install" on WhatsApp in a Plugins screen,
and the agents can use it.

## Goals

1. **One download.** The window's `.deb` and the AppImage each carry `tend`.
   WhatsApp is no longer a package: it comes from the store.
2. **The window updates itself, completely:** window, tend, and installed
   plugins, from inside the window, in one click, keeping running agents.
3. **A plugin store in the window:** a list, Install / Remove / Update, no
   password, the plugin wired to the agents on install.

## Non-goals

- An apt repository (rejected: hosting and signing it, and a customer still
  has to add it first).
- Third-party plugins. The catalog lists tend's own plugins, published with
  tend's releases. A third-party store (trust, review, signing) is later, if
  ever.
- macOS or Windows windows (there are none yet). The store's CLI works on
  macOS for the terminal; nothing else here is for macOS.
- Changing the herdr-style plugin host (`tend-plugin.toml`, `tend plugin
  link`). Store plugins are a different thing: downloaded programs.

## Anti-goals (a failure even if it works)

- An update that kills the agents running in the panes.
- A plugin install that asks for a password, or that needs a terminal.
- An update or plugin run without checking its SHA-256 against the release.
- Overwriting a `tend` the person put somewhere themselves (`~/.local/bin`
  from `make install`, a Homebrew one).
- Updating without being asked: the window tells, the person presses.

## Approaches considered

**One install.**
- *Chosen:* the `tend-desktop` `.deb` contains `/usr/bin/tend` too
  (`Provides: tend`, `Conflicts: tend`, `Replaces: tend`); the `tend` `.deb`
  remains for terminal-only machines; the AppImage contains `tend` and copies
  it out to the user's directory on start (below).
- *Rejected:* an apt repository with a meta-package — real `apt upgrade`, but
  hosting, signing, and a setup step for the customer.

**Updates.**
- *Chosen:* the window reads the same `latest.json` `tend update` reads,
  extended with the window's assets; one click downloads, verifies, installs
  (AppImage: replaces its own file, no password; `.deb`: `pkexec apt-get
  install`, the system's password dialog), then restarts the window and hands
  the server over.
- *Rejected:* updates through the distribution's updater (needs the apt
  repository above).

**Store.**
- *Chosen:* a catalog published in each release's `latest.json`, plugins
  installed per user under tend's data directory.
- *Rejected for now:* an open catalog in its own repository for third
  parties.

All three chosen by the owner (2026-12-03), as recommended.

## Design

### 1. Packages

**`.deb` (`tools/deb`).** `tend-desktop_<v>_<arch>.deb` gains `/usr/bin/tend`
(the same static binary) and the fields `Provides: tend (= <v>)`,
`Conflicts: tend`, `Replaces: tend`; its `Depends: tend (= <v>)` goes. apt
then removes a `tend` `.deb` already installed when the window's is installed,
and the reverse. The `tend` `.deb` is unchanged. `tend-whatsapp_<v>.deb` is no
longer built or published.

*Builder's call:* a `tend-whatsapp` `.deb` already installed depends on
`tend (= 0.22.0)`, which the new package breaks, so apt would remove it. The
new `tend-desktop` declares `Conflicts: tend-whatsapp` and `Replaces:
tend-whatsapp`. *(Revised in the final review:)* the Update (§3) was to
install the store's WhatsApp *before* the apt step when that package is
installed, but no window that has the Update can have it — its own package
replaced tend-whatsapp when it went in — so that step was dead and is
gone. The one upgrade that removes tend-whatsapp is the manual one from
v0.22.0: CHANGELOG says to install WhatsApp from the store after it (its
link and chats, in the state directory, are kept), `tend whatsapp` says
where to install it, and the window says once that WhatsApp is set up but
not installed.

**AppImage (`tools/appimage`).** The AppDir gains `usr/bin/tend`. On start,
when `$APPIMAGE` is set, the window copies it to `<data>/bin/tend` (data =
`$XDG_DATA_HOME/tend`, `~/.local/share/tend`) when that file is missing or its
`tend version` differs, writing beside and renaming, and uses that path as its
tend (`core/connect.go`'s resolution gains this as its first case). The server
then runs from a file that outlives the mount — the reason `docs/DESKTOP.md`
gives for leaving tend out, answered. Agents call `tend` by name (`tend mcp
serve`, though MCP entries use an absolute path, §4), so the window also links `~/.local/bin/tend` → `<data>/bin/tend` when
`~/.local/bin/tend` does not exist; one that exists and is not that link is
left alone, and the window says once that the agents will use that one.

The AppImage is built in CI (appimagetool downloaded there) and published
with each release: `tend-desktop-<v>-x86_64.AppImage`.

**Where each runs** (the owner's choice, 2026-12-03, option B of three):
- The `.deb` stays built in CI's Ubuntu 26.04 container against apt's Qt
  6.10: it is for Ubuntu 26.04 and newer.
- The AppImage is for any Linux from about 2022 on. It is built in a CI job
  of its own on **Ubuntu 22.04** (glibc 2.35, the oldest it must run on),
  with Qt 6.10 from Qt's own binaries (aqtinstall, as the owner's machine
  already does: `~/Qt/6.8.3`), and it **bundles QtWebEngine** and what it
  needs (QtWebChannel, QtPositioning, `QtWebEngineProcess`, its resources and
  locales), so the browser tab and the agents' `browser_*` tools work
  everywhere. This reverses `docs/DESKTOP.md`'s "does not contain
  QtWebEngine". Expected size: about 250–300 MB; accepted.
- Rejected: (A) building the AppImage on 26.04 without the browser — runs
  only on 2026 systems, leaving Ubuntu 24.04 out; (C) also a `.deb` for 24.04
  with Qt inside — as big as the AppImage, for a format nobody asked for.
- The AppImage is only built and checked in CI (no local container: Docker
  on the owner's machine is not used). Its smoke test there: the AppImage
  starts offscreen, opens a session, and a browser tab loads a local page.

### 1b. The browser's sandbox on Ubuntu 24.04 and newer

Ubuntu 24.04+ restricts unprivileged user namespaces through AppArmor
(`/proc/sys/kernel/apparmor_restrict_unprivileged_userns` = 1), which
Chromium's sandbox — QtWebEngine's — needs; no profile covers a program in an
AppImage's mount, so the browser tab would not open there. The owner's choice
(2026-12-03), of three: **ask for the password once**. When the AppImage's
window opens a browser tab on such a system and the sandbox is not allowed
yet, it says why and offers "Allow the browser" (and Cancel); the button runs
`pkexec` to write one AppArmor profile, `/etc/apparmor.d/tend-desktop-webengine`,
granting `userns` to the AppImage's `QtWebEngineProcess` only, and loads it
(`apparmor_parser -r`). The sandbox stays on. Rejected: turning the sandbox
off silently (a page exploiting a Chromium bug would reach the user's account,
in tabs signed in as them), and asking the customer to choose between the two.
Cancelling leaves the tab closed, with the offer available again from the
palette. The `.deb` uses Ubuntu's own QtWebEngine and is checked separately.
Not testable on the owner's machine (Pop!_OS 22.04 has no such restriction):
unit-tested, and verified on a 24.04+ system when one is available.

**Revised after the security review (owner's choice, 2026-12-04: "install
in /opt").** A profile attached to the AppImage's mount is attached to a path
under world-writable /tmp: any local program could create a matching path
and get `userns`, undoing 24.04's restriction for everyone; and, since in
QtWebEngine the browser process that creates the sandbox's namespace is the
window itself, the window's profile is inherited by what the window starts —
the server, and every shell and agent in the panes. So:
- "Allow the browser" (one password) also copies the AppImage's contents to
  **`/opt/tend-desktop/`** (root-owned; `<version>` recorded in
  `/opt/tend-desktop/VERSION`), and the profile attaches to
  `/opt/tend-desktop/usr/bin/tend-desktop` and
  `/opt/tend-desktop/usr/libexec/QtWebEngineProcess` only — root-owned paths
  nobody else can create.
- When the AppImage starts on a blocked system and `/opt/tend-desktop` holds
  the same version with the profile installed and current, the window
  re-executes itself from `/opt/tend-desktop` (same arguments), so the
  browser runs there. A different version (the AppImage was updated) is
  offered again ("Update the browser's copy", the same password); until
  then the browser tab shows the offer, the rest of the window works.
- So that nothing the window starts inherits its profile, the window run
  from `/opt` starts a session's server through the user's systemd
  (`systemd-run --user --collect --quiet -- <tend> serve …`), whose child it
  is not; where `systemd-run --user` is unavailable, the server is started
  as today and the window says once that agents may create namespaces.
- Cost, accepted: about 470 MB in /opt, and a password at each AppImage
  update on 24.04+ systems. Unverifiable here (no 24.04): the AppArmor
  behaviour and label inheritance are checked on a 24.04+ machine before
  release.

### 2. The manifest

`latest.json` gains, beside `assets`/`sha256` (unchanged, so older tends keep
working):

```json
"desktop": {
  "deb":      { "linux-x86_64": {"url": "...tend-desktop_0.23.0_amd64.deb", "sha256": "..."} },
  "appimage": { "linux-x86_64": {"url": "...tend-desktop-0.23.0-x86_64.AppImage", "sha256": "..."} }
},
"plugins": [
  { "id": "whatsapp", "name": "WhatsApp",
    "description": "Your WhatsApp chats for the agents; replies sent only on your approval.",
    "binary": "tend-whatsapp",
    "assets": { "linux-x86_64": {"url": "...tend-whatsapp-linux-amd64", "sha256": "..."}, "...": {} },
    "mcp": { "name": "whatsapp", "args": ["whatsapp", "serve"] },
    "warning": "Links your number as WhatsApp Web does, which is against WhatsApp's terms." }
]
```

`make manifest` writes both from the release's files. `make dist` also builds
`tend-whatsapp-<os>-<arch>` (static, pure Go) for the four platforms.

*Builder's call (review, 2026-12-03):* the release stays a hand-run process,
extended: after `make dist`, the tag's CI artifacts (the `.deb`s and the
AppImage, built in CI's container) are downloaded into `dist/` and added to
`SHA256SUMS` before `make manifest`, which reads them from there. No release
workflow: that would move every step into CI at once, and the manual process
is what has been checked.

### 3. Updating the window

**Which install this is** (`core`, a function with a test per case):
- `$APPIMAGE` set → AppImage.
- the window's binary is a file dpkg lists for `tend-desktop` → `.deb`.
- anything else (built from a checkout, `make desktop-install`) → none: the
  window says how it was installed and offers no button.

**When.** At start and every 6 hours, on the update channel tend already has
(`tend channel`), the window fetches the manifest. A newer version shows a
line in the status bar and an entry in the palette: "tend 0.23.0 is out —
Update", and the notes (the manifest's `notes`, the panel tend already has).

**Update** (one click):
1. Download the asset for this install and platform into a temporary file
   beside the target, verify SHA-256 (`internal/update.Download` already does).
2. AppImage: rename over `$APPIMAGE` (same filesystem, so atomic; keep mode
   0755). `.deb`: `pkexec apt-get install -y <file>`; a refused password is
   "Update cancelled", nothing changed.
3. Installed store plugins are updated to the new release's catalog entries
   (§4), before the restart, so the new server finds them.
4. Hand the server over to the new tend (`tend handoff`, which keeps the
   programs in the panes), then restart the window with the new binary
   (exec itself with the same arguments; the AppImage re-executes
   `$APPIMAGE`).

*Builder's calls:* for the AppImage, the updater itself writes the new
`<data>/bin/tend` before the handoff, from the manifest's `tend-linux-*`
asset (verified as `tend update` verifies it), so the handoff has the new
binary. The sessions handed over are the local ones the window has open;
another local session is handed over when the window next opens it and finds
its server older. The copy at start never downgrades `<data>/bin/tend` (an
older AppImage uses the newer tend, which talks to older clients), and when it
finds a newer tend than the running server it does not hand over by itself:
it offers "Restart the server to finish updating" (keeps the programs).
Remote sessions stay on their own version.

A failure at any step leaves the previous version running and says which step
failed. `tend update` keeps refusing a `.deb` tend, its message now naming
the window's Update as the way.

### 4. The store

**Where plugins live:** `<data>/plugins/<id>/<binary>`, plus
`<data>/plugins/installed.json` (`id`, version, sha256, the MCP entries
added). No root, no PATH change.

**Finding them:** `tend whatsapp` (`findWhatsApp`) looks in
`<data>/plugins/whatsapp/` first, then beside tend, then PATH — so a
`tend-whatsapp` `.deb` already installed keeps working.

**Install:** download, verify SHA-256, `chmod 0755`, record, then register the
MCP server `{name: "whatsapp", command: "tend", args: ["whatsapp","serve"]}`
in every agent the MCP manager knows (`internal/mcp`: Claude, Codex, Gemini,
DeepSeek Harness, …) whose config exists, with each agent's `Add`; an agent
already having a server of that name is left as it is. The plugin's
`warning`, when it has one, is shown and must be accepted before install.

**Remove:** delete the directory, remove the MCP entries recorded in
`installed.json` (only those it added).

**Update:** with tend's update (§3), and from the store when an installed
plugin's sha256 differs from the catalog's.

**Where it is reached:**
- The window: a "Plugins" screen (palette "Plugins", and a button in
  settings), a card per plugin: name, description, Installed / Install /
  Remove / Update, and the warning.
- The terminal (same code, `internal/addons`, my call on the name):
  `tend plugin store`, `tend plugin store install <id>`, `tend plugin store
  remove <id>`. *Builder's call:* not `tend plugin install <id>`, which is
  herdr's install from GitHub (`installFromGithub`) and stays as it is.

**Which catalog** (*builder's call*): the running tend's own release's
manifest (`releases/download/v<running>/latest.json`), whatever the channel,
so a plugin is always the one built with this tend; a newer one comes with
updating tend. A build with no release (from a checkout) has no store and
says so.

**How agents start it** (*builder's call*): the MCP entry names tend by
absolute path — the tend the window uses (`/usr/bin/tend` for the `.deb`,
`<data>/bin/tend` for the AppImage) — not by name, since `~/.local/bin` is on
PATH only from the next login on Ubuntu and an older `make install` tend
there would be used instead. `installed.json` records the entries as added,
and Remove removes exactly those.

### 5. Docs and release

- `docs/PORTING.md`: "Different from herdr on purpose" — the store and the
  window's updater (herdr has neither); the release steps (§14) gain the
  AppImage and the plugin binaries, and lose the WhatsApp `.deb`.
- `docs/DESKTOP.md`: the AppImage now carries tend, and why it is safe.
- The site's download section: two buttons — Ubuntu (`.deb`) and any Linux
  (AppImage) — and WhatsApp as "install it from the window's Plugins".
- CHANGELOG entries.

## Verification

- Unit tests: `tools/deb` control fields; manifest round-trip with the new
  keys and an older tend reading it; install-kind detection; plugin install /
  remove / update against an `httptest` server, including a bad checksum;
  MCP registration against fake agent configs.
- The window: on a virtual display, an AppImage updating itself from a local
  manifest served over HTTP, with an agent-stand-in running in a pane that
  must survive; the Plugins screen installing WhatsApp from a local catalog.
- The `.deb` path needs root and Ubuntu 26.04: in CI's container, install the
  old split packages, then the new `tend-desktop`, and check `tend` is
  replaced; the `pkexec` step is checked by hand on the owner's machine with
  their consent.

## Left to the builder

- Names of the new Go package and QML screen.
- The 6-hour interval and where the status-bar line sits.
- Building order: packages (§1, §2) first, then the updater (§3), then the
  store (§4), each landing with its tests and docs.

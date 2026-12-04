# One install, one-click updates, a plugin store — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A customer installs tend-desktop from one `.deb` (Ubuntu 26.04+) or one AppImage (any Linux from ~2022), updates window + tend + plugins from one button, and installs WhatsApp from a Plugins screen.

**Architecture:** The release manifest (`latest.json`) grows a `desktop` section (the `.deb` and AppImage) and a `plugins` catalog. A new package `internal/addons` installs catalog plugins per user and registers their MCP servers through `internal/mcp`; `cmd/tend` and the window both use it. The window gains an updater (`desktop/internal/core/updater.go`) and a Plugins screen. Packaging folds tend into the window's `.deb` and AppImage; the AppImage is built in CI on Ubuntu 22.04 with Qt 6.10 and QtWebEngine bundled.

**Tech Stack:** Go (tend, `desktop/` module with Qt/QML via cgo), dpkg-deb, appimagetool, aqtinstall, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-03-one-install-updates-store-design.md` — read it first; this plan argues from it.

## Global Constraints

- Read `AGENTS.md` before anything. `make check` must pass, and its result be read, before every commit; `make desktop-check` too for `desktop/` (Qt env: `PKG_CONFIG_PATH=$HOME/Qt/6.8.3/gcc_64/lib/pkgconfig CGO_LDFLAGS="-Wl,-rpath,$HOME/Qt/6.8.3/gcc_64/lib" LD_LIBRARY_PATH=$HOME/Qt/6.8.3/gcc_64/lib`).
- Commit only when the owner has said to commit as you go; otherwise stop at "ready to commit" and report.
- No Docker on the owner's machine. The AppImage and `.deb` installs are built and checked in CI only.
- No new Go dependencies.
- Code, comments, commit messages in English; test names are sentences with a doc comment saying what breaks for the user.
- Every download is checked against the manifest's SHA-256 before it is used (`update.Download` does this).
- Never overwrite a `tend` the person placed themselves; never downgrade `<data>/bin/tend`.
- Paths: data dir = `$TEND_DATA_DIR`, else `$XDG_DATA_HOME/tend`, else `~/.local/share/tend`. Plugins in `<data>/plugins/<id>/`, record `<data>/plugins/installed.json`; AppImage's tend in `<data>/bin/tend`.
- The store's catalog is the running version's release manifest: `https://github.com/auth-com-br/tend/releases/download/<v>/latest.json` (base overridable by `TEND_RELEASE_BASE`, for tests).
- The window checks for updates at start and every 6 hours.
- MCP entries for plugins use the absolute path of the tend the window/CLI runs: `{command: <abs tend>, args: ["whatsapp","serve"]}`, name `whatsapp`.
- WhatsApp's warning text, verbatim: "Links your number as WhatsApp Web does, which is against WhatsApp's terms."
- Server changes need a handoff to be seen (AGENTS.md "the server outlives the client"); none of these tasks change `internal/server`.

## Review Focus

1. **No network** (GitHub unreachable, at start or in the store): the update check stays quiet (no alert), the store says "The plugin list could not be reached" and keeps installed plugins usable. → Task 7, Task 8 tests.
2. **An interrupted or wrong download** (bad checksum, connection dropped): the installed version and plugins are untouched, nothing half-written is left. → Task 1 (`Download` reuse), Task 5, Task 7 tests.
3. **An AppImage the user cannot write** (kept in a root-owned `/opt`): Update says it cannot replace the file and where it is; nothing changes. → Task 7 test.
4. **Two windows updating, or installing the same plugin, at once:** a lock in the data dir makes the second say "an update is already running". → Task 5 and Task 7 tests.
5. **One agent's config file broken** (bad JSON in Codex's or Gemini's): the plugin installs and registers with the other agents, and the result names the one that failed. → Task 5 test.

---

### Task 1: The manifest carries the window and the plugin catalog

**Files:**
- Modify: `internal/update/update.go` (Manifest type), `internal/update/version.go:72-102` (`NewManifest`)
- Create: `internal/update/plugins.go` (catalog metadata)
- Modify: `Makefile` `dist` target (also build `tend-whatsapp-<os>-<arch>` from `whatsapp/`, static, four platforms)
- Test: `internal/update/version_test.go`

**Interfaces — Produces:**
```go
type Asset struct { URL string `json:"url"`; SHA256 string `json:"sha256"` }
type Desktop struct { Deb map[string]Asset `json:"deb,omitempty"`; AppImage map[string]Asset `json:"appimage,omitempty"` }
type PluginMCP struct { Name string `json:"name"`; Args []string `json:"args"` }
type Plugin struct {
    ID, Name, Description, Binary string   // json: id, name, description, binary
    Warning string `json:"warning,omitempty"`
    Assets map[string]Asset `json:"assets"`
    MCP PluginMCP `json:"mcp"`
}
// Manifest gains: Desktop *Desktop `json:"desktop,omitempty"`; Plugins []Plugin `json:"plugins,omitempty"`
var KnownPlugins = map[string]Plugin{ "whatsapp": {ID: "whatsapp", Name: "WhatsApp", Binary: "tend-whatsapp", Description: "Your WhatsApp chats for the agents; replies sent only on your approval.", Warning: <verbatim>, MCP: PluginMCP{Name: "whatsapp", Args: []string{"whatsapp", "serve"}}} }
```
Platform keys stay `linux-x86_64`, `linux-aarch64`, `darwin-x86_64`, `darwin-aarch64`.

- [ ] **Step 1: Write the failing tests**
  - `TestTheManifestPutsEachFileOfTheReleaseInItsPlace`: sums with `tend-linux-amd64`, `tend-whatsapp-linux-amd64`, `tend-whatsapp-darwin-arm64`, `tend-desktop_0.23.0_amd64.deb`, `tend-desktop-0.23.0-x86_64.AppImage`, `tend_0.23.0_amd64.deb` → `Assets` has only `linux-x86_64` (tend's binary); `Desktop.Deb["linux-x86_64"].URL` ends `tend-desktop_0.23.0_amd64.deb`; `Desktop.AppImage["linux-x86_64"]` set; `Plugins` has one entry `whatsapp` with assets for `linux-x86_64` and `darwin-aarch64`, its Name/Warning/MCP from `KnownPlugins`. `tend_0.23.0_amd64.deb` appears nowhere.
  - `TestAFileOfAnUnknownPluginIsNotListed`: `tend-foo-linux-amd64` → no plugin, no asset.
  - `TestAnOlderTendStillReadsTheManifest`: unmarshal the new JSON into a struct with only `Version, Notes, Assets, SHA256` → same tend asset as before.
- [ ] **Step 2: Run** `go test ./internal/update -run 'Manifest|Plugin'` — expect FAIL (fields missing; today `tend-whatsapp-linux-amd64` lands in `Assets` as `whatsapp-linux-amd64`).
- [ ] **Step 3: Implement.** Match names strictly with regexps: `^tend-(linux|darwin)-(amd64|arm64)$`, `^tend-([a-z]+)-(linux|darwin)-(amd64|arm64)$` (plugin id must be in `KnownPlugins`), `^tend-desktop_[^_]+_(amd64|arm64)\.deb$`, `^tend-desktop-[^-]+-(x86_64|aarch64)\.AppImage$`. Plugins sorted by id.
- [ ] **Step 4: Run** the tests — PASS. Run `make dist` and check `dist/` has `tend-whatsapp-{linux,darwin}-{amd64,arm64}` and that `SHA256SUMS` lists them.
- [ ] **Step 5: Commit** `feat(update): the manifest lists the window's packages and the plugins`.

### Task 2: The window's `.deb` carries tend; WhatsApp has no package

**Files:**
- Modify: `tools/deb/main.go` (`pkg` gains `provides, conflicts, replaces []string`; control writer; tend-desktop package; drop the `-whatsapp` flag and package)
- Modify: `Makefile:240-250` (`deb` target: no whatsapp), `.github/workflows/ci.yml` (nothing else changes in the `desktop` job)
- Test: `tools/deb/main_test.go`

- [ ] **Step 1: Write the failing test** `TestTheWindowsPackageIsTheWholeOfTend`: control of `tend-desktop` contains `Provides: tend (= 0.23.0)`, `Conflicts: tend, tend-whatsapp`, `Replaces: tend, tend-whatsapp`, no `Depends: tend (`; contents include `./usr/bin/tend` and `./usr/bin/tend-desktop`. Update the existing test's expected Depends line (`tools/deb/main_test.go:81`) accordingly.
- [ ] **Step 2: Run** `go test ./tools/deb` — FAIL.
- [ ] **Step 3: Implement.** `run(describe, tend, desktop string)`; the desktop package needs `-tend` too (error "the window's package carries tend: -tend is required" when missing). Update the file's top comment (it says the window depends on tend).
- [ ] **Step 4: Run** tests — PASS; `make check`.
- [ ] **Step 5: Commit** `feat(deb): the window's package is tend's too, and WhatsApp comes from the store`.

### Task 3: The AppImage — Ubuntu 22.04, Qt 6.10, QtWebEngine, tend inside

**Files:**
- Modify: `tools/appimage/main.go` (flag `-tend <path>` → `usr/bin/tend`; bundle QtWebEngine: `QtWebEngineProcess` from `QT_INSTALL_LIBEXECS` to `libexec/`, `QT_INSTALL_DATA/resources/*` to `resources/`, `QT_INSTALL_TRANSLATIONS/qtwebengine_locales` to `translations/qtwebengine_locales`, QML modules `QtWebEngine`, `QtWebChannel`, `QtPositioning`, and their libraries through the existing library walk; a `qt.conf` beside the binary pointing at them)
- Modify: `Makefile` `appimage` target (pass `-tend bin/tend`, build it first)
- Modify: `.github/workflows/ci.yml` — new job `appimage`, `container: ubuntu:22.04`, installs build tools, `pip install aqtinstall`, `aqt install-qt linux desktop 6.10.0 linux_gcc_64 -m qtwebengine qtwebchannel qtpositioning -O /opt/qt`, puts `/opt/qt/6.10.0/gcc_64/bin` on PATH and its `lib/pkgconfig` on `PKG_CONFIG_PATH`, downloads appimagetool (continuous release, `x86_64`), runs `make appimage`, uploads artifact `appimage`.
- Modify: `docs/DESKTOP.md:124-135` (the AppImage now carries tend and QtWebEngine, and why tend is safe: Task 4)
- Test: `tools/appimage/main_test.go`

- [ ] **Step 1: Write the failing test** `TestTheAppImageCarriesTendAndTheBrowser`: with a fake Qt tree (temp dirs standing in for `QT_INSTALL_*`, the query function injected as the existing tests do), the AppDir has `usr/bin/tend`, `libexec/QtWebEngineProcess`, `resources/qtwebengine_resources.pak`, `qml/QtWebEngine/qmldir`, and a `qt.conf`.
- [ ] **Step 2: Run** `go test ./tools/appimage` — FAIL.
- [ ] **Step 3: Implement**; update the file's top comment (it says no QtWebEngine and no tend).
- [ ] **Step 4: Run** tests — PASS.
- [ ] **Step 5: CI smoke test** in the `appimage` job after the build: `QT_QPA_PLATFORM=offscreen ./dist/tend-desktop-*.AppImage --appimage-extract-and-run -shot /tmp/shot.png` must exit 0 and write the picture (the window's existing `-shot` mode); then `ldd` on the extracted `tend-desktop` reports no "not found". Push and read the job's result.
- [ ] **Step 6: Commit** `feat(appimage): built on Ubuntu 22.04 with Qt 6.10, the browser and tend inside`.

### Task 4: The AppImage's tend lives outside the mount

**Files:**
- Create: `desktop/internal/core/install.go`
- Modify: `desktop/internal/core/connect.go:28-45` (tend resolution gains a first case)
- Create: `internal/addons/dirs.go` (`DataDir`, used here and by Task 5)
- Test: `desktop/internal/core/install_test.go`

**Interfaces — Produces:**
```go
// internal/addons
func DataDir() (string, error)
// desktop/internal/core
type InstallKind int  // KindNone, KindDeb, KindAppImage
func DetectInstall(self string) InstallKind          // $APPIMAGE set → AppImage; self listed in /var/lib/dpkg/info/tend-desktop.list → Deb
var dpkgInfo = "/var/lib/dpkg/info"                   // test seam
func BundledTend(mount, data string) (path string, newer bool, err error)
func LinkUserTend(target, home string) (linked bool, err error)
```

- [ ] **Step 1: Write the failing tests**
  - `TestTheAppImagesTendIsCopiedOutWhenNewer`: mount has tend reporting `v0.23.0` (a shell script printing `tend v0.23.0` for `version`), data has none → copied, mode 0755, `newer=true`; data has `v0.24.0` → not touched, path is data's (never downgrade).
  - `TestTheUsersOwnTendIsLeftAlone`: `~/.local/bin/tend` exists as a regular file → `linked=false`, file unchanged; absent → symlink to target.
  - `TestTheInstallIsKnownByHowItWasMade`: `APPIMAGE` set → AppImage; a fake dpkg list naming self → Deb; neither → None.
- [ ] **Step 2: Run** `go test ./internal/core -run 'AppImage|UsersOwn|InstallIsKnown'` in `desktop/` — FAIL.
- [ ] **Step 3: Implement.** Copy by writing `<data>/bin/.tend.new` and renaming. `connect.go`: when `$APPIMAGE` is set, `BundledTend(filepath.Join($APPDIR,"usr/bin"), data)` is the tend; when `newer` and a server is running older, set the state's `ServerOlder` so the window offers "Restart the server to finish updating" (a palette entry calling the existing handoff path, `HandoffTo(path)`).
- [ ] **Step 4: Run** tests — PASS; `make desktop-check`.
- [ ] **Step 5: Commit** `feat(desktop): the AppImage's tend is copied where it outlives the window`.

### Task 4b: The browser's sandbox, allowed once (Ubuntu 24.04+)

Spec §1b. Run after Task 4.

**Files:**
- Create: `desktop/internal/core/sandbox.go`, `desktop/internal/core/sandbox_test.go`
- Modify: `desktop/internal/core/state.go` (`Sandbox *SandboxState`), `desktop/cmd/tend-desktop/main.go` (`dispatch "sandbox.allow"`), `desktop/cmd/tend-desktop/qml/Browser.qml` (when the state says the sandbox is blocked: a notice in the tab "Ubuntu blocks the browser's protection for programs it does not know. Allow it once — your password is asked — and the browser keeps it." with "Allow the browser" / "Cancel"), `qml/main.qml` (palette entry "Allow the browser"), `docs/DESKTOP.md`

**Interfaces — Produces:**
```go
type SandboxState struct { Blocked, Busy bool; Error string }
var restrictFile = "/proc/sys/kernel/apparmor_restrict_unprivileged_userns"  // seam
var profilePath = "/etc/apparmor.d/tend-desktop-webengine"                    // seam
func SandboxBlocked(kind InstallKind) bool   // AppImage && restrictFile reads "1" && profilePath missing
func SandboxProfile(helper string) string    // the profile text for the helper's path glob
func (s *Session) AllowSandbox() error        // pkexec sh -c 'write profile && apparmor_parser -r <path>' via runCommand
```
The profile, as written (the mount is `$TMPDIR/.mount_tend-d<random>`, so the attachment is a glob on that):
```
abi <abi/4.0>,
include <tunables/global>
profile tend-desktop-webengine /{,var/}tmp/.mount_tend-d*/usr/libexec/QtWebEngineProcess flags=(unconfined) {
  userns,
  include if exists <local/tend-desktop-webengine>
}
```
Before the window starts QtWebEngine on a blocked system, it must not crash: Browser.qml shows the notice instead of creating the WebEngineView.

- [ ] **Step 1: Write the failing tests**: `TestTheBrowserIsOfferedTheSandboxWhereUbuntuBlocksIt` (restrict "1", no profile, AppImage → blocked; "0" or profile present or `.deb` → not blocked); `TestTheProfileGrantsNamespacesToTheBrowserHelperOnly` (text contains `userns,`, the helper glob, and nothing granting other paths); `TestAllowingTheBrowserAsksForThePasswordOnce` (fake `runCommand` receives `pkexec` with a script writing exactly `profilePath` and running `apparmor_parser -r`); `TestARefusedPasswordKeepsTheTabClosed` (exit 126 → `Error` "Not allowed", still blocked).
- [ ] **Step 2–4:** run in `desktop/` — FAIL; implement; PASS; `make desktop-check`.
- [ ] **Step 5:** check on Xvfb with the seams pointed at temp files that the notice shows in a browser tab and that pressing "Allow the browser" calls the fake runner; report that the real AppArmor path is untested here.
- [ ] **Step 6: Commit** `feat(desktop): the browser's sandbox allowed once where Ubuntu blocks it`.

### Task 5: `internal/addons` — install, remove and update plugins

**Files:**
- Create: `internal/addons/addons.go`, `internal/addons/addons_test.go`
- Modify: `cmd/tend/whatsapp.go:21-35` (`findWhatsApp` looks in `addons.Path("whatsapp","tend-whatsapp")` first)

**Interfaces — Consumes:** `update.Plugin`, `update.Asset`, `update.Platform()`, `update.Download`, `mcp.Def`, `mcp.Snapshot`.
**Produces:**
```go
type MCPEntry struct { Agent, Name string }               // json: agent, name
type Installed struct { ID, Version, SHA256 string; MCP []MCPEntry }
type Agents interface { List() mcp.Snapshot; Add(agent, name string, d mcp.Def) error; Remove(agent, name string) error }  // *mcp.Manager satisfies it
type Result struct { Installed Installed; Failed map[string]string } // agent id → why its registration failed
func Catalog(version string) ([]update.Plugin, error)
func List() ([]Installed, error)
func Path(id, binary string) string
func Install(p update.Plugin, version, tend string, agents Agents) (Result, error)
func Remove(id string, agents Agents) error
var ErrBusy = errors.New("an update or install is already running")
```

- [ ] **Step 1: Write the failing tests** (an `httptest` server serving a binary and a manifest; `TEND_DATA_DIR` and `TEND_RELEASE_BASE` set to temp values; a fake `Agents` with agents `claude`, `codex`, `gemini`)
  - `TestAPluginInstallsAndEveryAgentCanStartIt`: after `Install`, `Path` exists, mode 0755; `claude`, `codex`, `gemini` each got `Add("whatsapp", Def{Transport: Stdio, Command: <tend>, Args: ["whatsapp","serve"]})`; `installed.json` lists the three entries.
  - `TestAnAgentsOwnServerOfThatNameIsKept`: `codex` already lists `whatsapp` → no `Add` for it, not recorded.
  - `TestAWrongChecksumInstallsNothing`: served bytes differ → error wraps `update.ErrChecksum`; no plugin dir, no `installed.json`, no `Add`.
  - `TestOneBrokenAgentDoesNotStopTheInstall`: fake `Add` fails for `gemini` → install succeeds, `Result.Failed["gemini"]` set.
  - `TestRemovingAPluginTakesOutOnlyWhatItAdded`: `Remove` deletes the dir and calls `Remove` for the recorded entries only.
  - `TestASecondInstallAtOnceIsTurnedAway`: with the lock held → `ErrBusy`.
  - `TestTheCatalogIsTheRunningVersions`: `Catalog("v0.23.0")` fetches `<base>/v0.23.0/latest.json`; a dev version (`v0.22.0-3-gabc`) → error "a build from a checkout has no store".
- [ ] **Step 2: Run** `go test ./internal/addons` — FAIL.
- [ ] **Step 3: Implement.** Download into `<data>/plugins/<id>/.<binary>.new`, verify, rename; the lock is `<data>/.lock` held with `flock` (Linux/macOS; filename-gated `lock_unix.go`/`lock_other.go`).
- [ ] **Step 4: Run** tests — PASS; `make check`.
- [ ] **Step 5: Commit** `feat(addons): plugins installed per user, wired to every agent`.

### Task 6: `tend plugin store` in the terminal

**Files:**
- Create: `cmd/tend/storecmd.go`; Modify: `cmd/tend/pluginscmd.go` (dispatch `store`, usage text), `cmd/tend/completion.go`
- Test: `cmd/tend/storecmd_test.go`

- [ ] **Step 1: Write the failing test** `TestThePluginsAreListedInstalledAndRemovedFromTheTerminal`: run the built binary with `TEND_RELEASE_BASE`/`TEND_DATA_DIR` at an `httptest` catalog and a temp `HOME` holding a Claude config: `tend plugin store` prints `whatsapp  WhatsApp  not installed`; `tend plugin store install whatsapp` prints the warning and needs `-yes` (without it: exit 1, "re-run with -yes to accept"); with `-yes`, installed and `~/.claude.json` lists `whatsapp`; `tend plugin store remove whatsapp` undoes it.
- [ ] **Step 2–4:** run — FAIL; implement on `internal/addons` with `mcp.NewManager(stateDir)`; run — PASS.
- [ ] **Step 5: Commit** `feat(cli): tend plugin store installs tend's plugins`.

### Task 7: The window updates itself

**Files:**
- Create: `desktop/internal/core/updater.go`, `desktop/internal/core/updater_test.go`
- Modify: `desktop/internal/core/state.go` (state gains `Update *UpdateState`), `desktop/cmd/tend-desktop/main.go` (`dispatch`: `"update.check"`, `"update.run"`), `desktop/cmd/tend-desktop/qml/main.qml` (status-bar line "tend <v> is out — Update", palette entry "Update tend"), `desktop/cmd/tend-desktop/qml/panels/About.qml` (version, Update button, notes)
- Modify: `internal/update/managed.go` (`ErrManaged` for `.deb`: "update it from tend-desktop's Update, or install the new .deb")

**Interfaces — Consumes:** Task 1 types, Task 4 `DetectInstall`, `BundledTend` paths, Task 5 `Install`/`List`/`ErrBusy`, `client.HandoffTo`.
**Produces:**
```go
type UpdateState struct { Version, Notes, Kind, Step, Error string; Busy bool }  // json lowercase
func (s *Session) CheckUpdate()                 // quiet on network errors
func (s *Session) RunUpdate() error
var runCommand = func(name string, args ...string) error   // pkexec seam
var execSelf = func(path string, args []string) error       // restart seam
```

- [ ] **Step 1: Write the failing tests** (manifest and assets from `httptest`; `APPIMAGE` at a temp file; fake `runCommand`, `execSelf`, and a handoff recorder)
  - `TestAnAppImageUpdatesItselfTendAndPlugins`: newer manifest → `CheckUpdate` sets `Update.Version`; `RunUpdate` replaces `$APPIMAGE` (new bytes, mode 0755), replaces `<data>/bin/tend` from the manifest's tend asset, reinstalls installed plugins from the new catalog, hands off with the new tend's path, then calls `execSelf($APPIMAGE, os.Args)`.
  - `TestADebUpdateAsksTheSystemForThePassword`: `Kind == deb` → `runCommand("pkexec", "apt-get", "install", "-y", <downloaded .deb>)`; when `/var/lib/dpkg/info/tend-whatsapp.list` exists (seam), the store's WhatsApp is installed *before* that call.
  - `TestARefusedPasswordChangesNothing`: `runCommand` returns exit 126 → `Update.Error == "Update cancelled"`, no handoff, no exec.
  - `TestAFailedDownloadLeavesTheVersionRunning`: bad checksum → `Update.Step == "download"`, `$APPIMAGE` unchanged.
  - `TestAnAppImageThatCannotBeWrittenSaysWhere`: `$APPIMAGE` in a read-only dir → error naming the path; nothing changed.
  - `TestNoNetworkIsNotAnAlarm`: manifest server down → `Update == nil`, no status alert.
  - `TestABuildFromACheckoutOffersNoButton`: `KindNone` → `Update.Kind == "none"`, `RunUpdate` returns "built from source: update it with git pull and make".
- [ ] **Step 2: Run** in `desktop/`: `go test ./internal/core -run 'Update|Debupdate|Password|Download|CannotBeWritten|NoNetwork|Checkout'` — FAIL.
- [ ] **Step 3: Implement.** Manifest URL: the stable channel's `update.StableManifest` (or the configured preview one, as `tend update` resolves it). Check at session open and on a 6-hour ticker stopped by `s.done`. Steps in the spec's order (§3); the addons lock covers the whole run. Handoff: every session the window has open, `HandoffTo(newTend)`.
- [ ] **Step 4: Run** tests — PASS; `make desktop-check`.
- [ ] **Step 5: Verify in the real window** on Xvfb `:77` (never the owner's display): serve a local manifest whose AppImage asset is the Task 3 CI artifact (downloaded with `gh run download`), start the old AppImage with `TEND_RELEASE_BASE` pointing at it, a `sleep 3600` running in a pane; press Update; after the restart the window shows the new version and `sleep` is still running in the pane. Report what was and was not verified (the `.deb`/pkexec path: by hand on the owner's machine only with their consent).
- [ ] **Step 6: Commit** `feat(desktop): the window updates itself, tend and its plugins`.

### Task 8: The Plugins screen

**Files:**
- Create: `desktop/internal/core/store.go`, `desktop/internal/core/store_test.go`, `desktop/cmd/tend-desktop/qml/panels/Store.qml`
- Modify: `desktop/internal/core/state.go` (`Store *StoreState`), `desktop/cmd/tend-desktop/main.go` (`dispatch "store"`), `qml/main.qml` (panel `"store"`, palette "Plugins"), `qml/panels/Settings.qml` (a "Plugins…" button)

**Interfaces — Produces:**
```go
type StorePlugin struct { ID, Name, Description, Warning string; Installed, Updatable, Busy bool }
type StoreState struct { Plugins []StorePlugin; Message string; Alert bool }
type StoreAction struct { Do, ID string; Accept bool }   // do: open | install | remove | update
func (s *Session) Store(a StoreAction) error
```

- [ ] **Step 1: Write the failing tests**
  - `TestTheStoreListsTheCatalogAndWhatIsInstalled`: open → one card `whatsapp`, `Installed=false`.
  - `TestInstallingAPluginWithAWarningNeedsItAccepted`: `install` without `Accept` → not installed, `Message` is the warning; with `Accept` → installed, card `Installed=true`, `Message` "WhatsApp is installed; link your phone from the WhatsApp tab".
  - `TestTheStoreWithoutNetworkKeepsWhatIsInstalled`: catalog unreachable → `Message` "The plugin list could not be reached", installed plugins still listed.
- [ ] **Step 2–4:** run — FAIL; implement over `internal/addons`; run — PASS; `make desktop-check`.
- [ ] **Step 5: Verify in the real window** on Xvfb: open Plugins from the palette, install WhatsApp from a local catalog (accept the warning), check `~/.claude.json` in a temp `HOME` lists it and the WhatsApp tab offers linking. Screenshot for the report.
- [ ] **Step 6: Commit** `feat(desktop): a Plugins screen to install tend's plugins`.

### Task 9: Docs, site and the release steps

**Files:**
- Modify: `docs/PORTING.md` ("Different from herdr on purpose": the store and the window's updater; §14 release steps: download CI artifacts `deb` and `appimage` into `dist/`, add to `SHA256SUMS`, then `make manifest`; no WhatsApp `.deb`), `docs/DESKTOP.md` (updating, the Plugins screen), `docs/TOOLS.md` (WhatsApp from the store), `site/build.py` (download section in all five locales: "Ubuntu 26.04 (.deb)" and "Any Linux (AppImage)" buttons; WhatsApp "install it from the window's Plugins"; regenerate), `CHANGELOG.md` (Unreleased).
- [ ] **Step 1:** write them; `python3 site/build.py`; `make check`.
- [ ] **Step 2: Commit** `docs: one install, updates from the window, and the plugin store`.

Releasing is a separate request from the owner.

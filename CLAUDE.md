# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

> **Doc sync rule:** Keep this file, all `docs/` files, and `README.md` in sync with every code change. If a change affects behaviour, APIs, architecture, or known issues — update the relevant docs in the same commit. Save all implementation plans to `/plans/` with filename format `YYYY-MM-DD-title-of-the-plan.md`. Update [CHANGELOG.md](CHANGELOG.md)'s `## [Unreleased]` section in the same commit as any change worth noting to a future reader — new behavior, a fix, a changed API. Skip internal refactors and trivial edits.

> **Writing-style rule:** When writing or editing code comments, use the `caveman` skill. When writing or editing technical documentation (`docs/`, README files, hack-level READMEs, `CHANGELOG.md`), use the `simple-english` skill.

## Push family context

Shared facts for all Push repos (repo map, git identity, `core/` pinning, cross-repo hardware facts):

@~/.claude/push-family.md

## Project

`push-hack` — extensible hack framework for Ableton Push 3 (Intel Linux, runs full Ableton Live). Deploys via SSH. Never modifies system partition. Only three hacks are core — built from this repo, installed directly via `install.sh`: Push Manager (web file browser + display control, port 7701), Push Display (LD_PRELOAD display hook), Push Hack Catalog (on-device installer for community hacks, port 7702). A fourth part, the **PushHack Remote Script** (`remote-script/PushHack/`), is also core: the one script every hack uses to reach Live. Everything else is optional: each hack lives in its own repo and installs through Push Hack Catalog. The full list of community hacks is in [catalog/catalog.json](catalog/catalog.json). Push-catalog assigns each one a port dynamically at install time — see "Ports" below.

`core/` is a shared Go module — extracted per `discovery/push-core-refactor.md` to kill the ALSA/HTTP/SSE triplication that had silently diverged across hacks. push-manager uses it via `require`+`replace ../../../core`. Every hack in its own repo, and `push-tethered-app`, pins a tagged version (`core/vX.Y.Z`, currently `v0.3.0`) with **no** `replace`. A `core/` change reaches them only after you tag a new `core/vX.Y.Z` and bump each consumer's pin. See [core/README.md](core/README.md).

**Core constraint:** Push is a live performance tool. Hacks must not crash it, hog CPU, or consume significant memory.

**⛔ Hard safety rules — never violate, no exceptions:**
- **Never modify `/boot/`** — bricks Push.
- **Never modify `/opt/`** — read-only system partition. Contains Push3 app, firmware, assets.
- **Never modify kernel parameters** — no `sysctl -w`, no `/proc/sys/` writes affecting stability.
- **Never write to `/etc/`** except: `/etc/udev/rules.d/99-push-hack-*.rules`, `/etc/init.d/push-hack-*`, and the LD_PRELOAD line in `/etc/init.d/push3` (all managed by install/uninstall scripts).

## Commands

### Build
```bash
cd hacks/push-manager && PATH=$PATH:/usr/local/go/bin make
cd hacks/push-display && make          # cross-compiles push_hook.so via Docker
```

**Release version:** the `VERSION` file at the repo root (for example `0.1.15-alpha`) is the one source of the repo's release number. The push-manager and push-catalog Makefiles stamp it into the binary (`-X main.buildVersion`). Change `VERSION` in the release commit, rebuild both binaries, and tag `v` + that string.

**Committed pre-built binaries:** `hacks/push-manager/push-manager` and
`hacks/push-catalog/push-catalog` are git-tracked (unlike `hacks/*/build/`,
which stays gitignored) so `./scripts/install.sh` works with no Go/Docker
toolchain on a fresh clone — see `.gitignore`. `push-display/push_hook.so`
is committed the same way. **Whenever you change source under
`hacks/push-manager/src/` or `hacks/push-catalog/src/` (or `core/`, which
both depend on), rebuild and commit the updated binary in the same commit:**

```bash
cd hacks/push-manager && PATH=$PATH:/usr/local/go/bin make && git add push-manager
cd hacks/push-catalog && PATH=$PATH:/usr/local/go/bin make && git add push-catalog
```

A stale committed binary silently undoes the source change for anyone who
installs without `--build`.

### Test (core/ shared library)
```bash
make test    # go test ./core/...
make vet     # GOOS=linux GOARCH=amd64 go vet ./core/... — off-device, no ALSA/shm coverage
make test-manager   # push-manager's off-device packages: semver and update (checker, install, rollback)
```

The rest of push-manager builds for Linux only. Check it with
`cd hacks/push-manager/src && GOOS=linux GOARCH=amd64 go vet ./...`.

### Deploy
```bash
./scripts/install.sh                              # deploy all enabled hacks (pre-built)
./scripts/install.sh --hack push-manager --build  # build from source then deploy
./scripts/uninstall.sh                            # remove all hacks + services
./scripts/uninstall.sh --purge                    # also delete /data/push-hack/ data
hacks/push-display/deploy.sh                      # standalone push-display re-deploy
```

### Discovery
```bash
./scripts/discover.sh                    # probe Push OS, print filesystem map
```

## Architecture

Full write-up (framework layer, hack structure convention, `core/` shared
library package table, and each core hack's file-by-file layout) lives in
[docs/architecture.md](docs/architecture.md). HTTP routes and wire protocols
live in [docs/api-reference.md](docs/api-reference.md). This file keeps only
the rules that must not be violated.

**Push Display OS-update freeze:** an Ableton OS update flashes co-processor
firmware over the same USB/libusb path the push-display hook interposes.
With the hook installed, this hangs the device mid-update (blank screen,
dead buttons). An in-process kill-switch does not work — an LD_PRELOAD
interposition cannot be removed from a running process, and by the time any
update signal appears, Push3 is already the hooked process flashing
firmware. **Uninstall the hack (`./scripts/uninstall.sh`) before an OS
update, then reinstall after.** See `hacks/push-display/README.md`.

## Push Hack self-update

push-manager can install a newer Push Hack release (`hacks/push-manager/src/update/`, flow in the push-manager README, "Push Hack update"). Rules that must not break:

- It writes only `push-manager`, `push-catalog` and `push_hook.so` under `/data/push-hack/hacks/<id>/`, the one folder `Remote Scripts/PushHack` in Live's User Library (the PushHack Remote Script, swapped as a whole, old copy kept in `/data/push-hack/update/remote-script.prev`), and its own files under `/data/push-hack/update/`. Never `/etc`, never a catalog hack, never `hack.json`, never another folder in the User Library (an old `PushHackBrowser` is only reported, never removed, unless the user presses Remove). A change that needs `/etc` sets `needs_reinstall` in `releasemeta.json`.
- It never restarts Push3 (that ends the Live session). A new `push_hook.so` loads at the next Push3 restart.
- The helper runs from the old binary (`push-manager.prev`). The new binary is only trusted after it answers with the target `hack_version`.
- A release must keep `-version` printing the release number, and `/api/status` returning `hack_version`. An update checks both.

## User Mode can get stuck

Push 3's firmware User mode (`0x0A` MODE_SWITCH sysex, or the physical User
Mode button — both do the same thing) reroutes every pad/button/encoder/wheel
event from the Live Port to the User Port, confirmed useful for a hack that
wants raw control-surface input (`docs/push3-internals.md`, "User Mode").
The physical button itself is detectable too: it sends `CC 59` plus the
firmware echoing the `0x0A` sysex on both ports, instantly and reliably in
every later retest (an initial test the same day saw neither — unresolved,
trust the repeated result).

**Rule: the MIDI intercept is never on in User mode.** Turning it on there
wedged the firmware (found 2026-12-23). Hardware has already rerouted input
away from Live, so the intercept has no use there. All code switches the
intercept through `intercept.set` (push-manager `intercept.go`). Never write
`midiflt` byte 4 directly. The gate keeps the intercept off in User mode, and
switches it on again when Push is back in Live mode if the owner still holds
the buttons. Use `intercept.wanted()` to ask whether someone holds the
buttons. A clear of all LEDs leaves CC 59 alone in User mode and for 1 s after
a switch (`skipLED`). Full story: `docs/push3-internals.md`, "User Mode".

**If it ever wedges again anyway:** `ssh root@push.local`,
`/etc/init.d/push3 stop` then `start` restarts Live (**loses unsaved
changes**) but is confirmed **not** to fix this specific wedge — go
straight to a full power cycle.

## USB-A port safety

**Fix (in `midi.go`):** `waitForBootSettle()` defers all `/dev/snd` access until uptime ≥ 30s. Opening ALSA seq during the cold-boot USB-A enumeration window (~3–15s) wedges the port permanently until power-cycle. HTTP server starts immediately; MIDI/LED/Shadow-UI come online ~30s after cold boot.

**Recovery if wedged:** full power-cycle (hold until off, wait 15s, power on with device attached).

**Testing gotcha:** wedge reproduces only on cold power-on, never on warm `reboot`. Always test with `poweroff` + manual power-on.

## On Push (deployed layout) and Push 3 key facts

See [docs/architecture.md](docs/architecture.md) for the deployed directory
layout (`/data/push-hack/...`) and Push 3 hardware/OS facts (SSH access,
writable paths, MIDI routing, button map, LED colors).

## Drawing text — ASCII only

`core/gfx/text` renders with `basicfont.Face7x13`, which has **no glyph beyond
ASCII**: an em-dash, an ellipsis, an accent or a smart quote all draw as a
missing-glyph box on the panel. Comments and docs are free to use whatever;
**strings that reach the screen are not**.

This is easy to get wrong because it is invisible everywhere except the hardware
— nothing errors, nothing logs, the frame rate stays healthy.

- `text.Truncate` is the enforcement point and marks a cut with `"..."`. It
  appended `U+2026` until **2026-08-17**, which meant every truncated filename
  and breadcrumb in push-manager's browser (`ui_shadow.go:926/939/1619`, cut at
  100–110 runes) drew a box on the panel. `core/gfx/text/text_test.go` now
  asserts every output byte is printable ASCII.
- The same fix removed a latent panic: `maxRunes <= 0` evaluated
  `runes[:maxRunes-1]`.
- Truncated strings are now 2 characters shorter than before, since the marker is
  3 runes rather than 1. Accepted deliberately.
- `text.Width` counts **bytes** while `Truncate` counts **runes**. They agree on
  ASCII, which is the only thing that renders — but a multibyte string measures
  wider than it draws. Known inconsistency, not yet resolved.

## Display-owning hacks

Any hack that wants to draw on Push 3's screen (not just push-manager itself)
**must** go through push-manager's `/api/display/*` HTTP API — never mmap the
shared-memory framebuffer directly. push-manager is the sole shm writer and
push-display (the LD_PRELOAD hook) is the sole reader; that single-writer
discipline is what keeps the shm protocol from racing. Moving that ownership
into push-display itself was considered and rejected — push-display is
injected directly into the `Push3` process, and running an HTTP listener (or
any new surface) inside a component whose failure mode is a frozen screen is
a much bigger blast-radius change than it sounds, versus push-manager's HTTP
server which is a normal, separate, restartable process. The interface is
plain HTTP, called like any other client: `POST /api/display/mode` to
enter/exit takeover, `POST /api/display/image` to push frames.

**A hack that takes the whole surface (screen, buttons and pads) is an app
of Push Hack Home** (push-manager's switcher, `src/surface.go`): it declares
`"surface": {"label", "color"}` in `hack.json`, holds a session through
`pmclient.RunSurface`, and draws only between focus and blur. It must not
open itself with a button combination: every hack hears every press, and
Riffs' Shift + Set collided with push-manager's own `browser_open` chord
(two programs drawing on one screen, seen on device 2026-10-17). Shift +
Help belongs to push-manager, and so does Help alone while Home or an
app owns the surface (back to Live), and Help held 0.5 s anywhere (Home). While Home or an app owns the surface,
push-manager refuses (409) `/api/display/mode`, `/api/midi/filter` and
frames from anyone but the owning app (`X-Push-Hack-App` header). Design:
`plans/2026-10-17-push-hack-switcher.md`; behaviour: push-manager's README,
"Push Hack Home".

**The device view:** an app with Live devices (`hack.json`
`surface.device_view` + `live_devices`) stands in for Push's device view while
one of its devices is selected and Push shows that view (push-manager
`devview.go`, README "The device view"). Push's view is read from Push3's
own lights on its output port, never from presses alone: the press reaches
Push3 and push-manager at once, and an app taking the buttons before Push3
read it left Push in its old view (seen on device). A light value of 0 is a
repaint, not a view. It never takes the surface from Home, a user-opened
app, the Shadow UI or an old hack.

**Watching the screen:** `GET /api/display/mirror` (a canvas page; frames from
`/api/display/mirror/frame`) shows what the panel really shows, Live's own UI
included. Its source is the hook's `mirror` file: the hook is the only writer,
push-manager maps it read-only. `/api/display/screenshot` reads `framebuf` and is
stale in passthrough. Needs a Push3 restart to load a new `push_hook.so`.

This means **display-owning hacks have a hard runtime dependency on
push-manager + push-display also being installed and running** — declare it
explicitly:
- State it in the hack's `hack.json` description and README.
- Add a dependency-watcher that polls `GET /api/display/status`
  (`{"connected": bool}`) at startup and periodically, logging a clear,
  state-transition-only warning distinguishing "push-manager unreachable"
  from "push-manager up but push-display's framebuffer not connected".
  Without this, a hack that silently no-ops every display call because a
  dependency isn't installed is very hard to diagnose from the logs.

## Harmony between hacks

A hack that plays chords or a key can tell other hacks about it with Push
Hack Harmony (`core/harmony`, spec in
[docs/harmony-sync.md](docs/harmony-sync.md)). Keep to its rules:

- A sender opens a readable port named `<App> Harmony` and sends only the
  SysEx messages there, never on its note port.
- A follower opens its own writable port, connects it to every
  `* Harmony` port except its own, and tries again every few seconds (the
  kernel gives a restarted app the same client number, so subscribe again
  and treat EBUSY as "still connected").
- Announce a change `delta` clock pulses before it happens; both sides
  count Live's clock from the same Start.
- A hack that must keep playing while another app has the surface needs an
  explicit, off-by-default setting for it (Stacks: "plays when
  closed"). Parked stays the default.

## Audio from hacks

A hack that makes sound sends it through `core/audiobus` to the push-audio-loopback service. It never opens `hw:PHVAudio,1,0` itself unless no service runs.
The service sends the audio to Live over Ableton Link Audio (the default) or through the loopback card. Live keeps the sound card of the Push as its output. The hack code is the same for both.
A hack that renders audio keeps rendering while the bus is not connected, or it drifts after a service restart. A hack can declare inputs (`OpenWithInputs`, `Client.Read`) and the user connects a Link channel to them in a matrix on the Audio page.
Details: [docs/audio-bus.md](docs/audio-bus.md). Link Audio facts for the Push (stamps, glibc 2.35, no `/lib64`): [docs/push3-internals.md](docs/push3-internals.md).

## PushHack Remote Script

One Live Remote Script serves every hack (`remote-script/PushHack/`; reference:
[docs/pushhack-remote-script.md](docs/pushhack-remote-script.md); design:
`plans/2026-10-27-pushhack-shared-remote-script.md`). Rules:

- A hack that needs Live (tempo, clips, devices, selection, loading presets)
  talks to PushHack. **Never ship a Remote Script of your own.** Use topics, not a
  polling loop: every call runs on Live's engine thread.
- Pure Python outside `PushHack.py`: no `import Live` at module top level, so
  `make test-remote-script` runs on any computer (Python 3.11 is what Live uses).
  Import Live inside the function that needs it.
- A test must never open `/tmp/push-hack.sock`, port 7704 or the old arrangement
  socket on a computer where Live runs: the script deletes an existing socket file
  before it binds. Give tests their own path or port.
- Bump `SCRIPT_VERSION` in `protocol.py` when the script changes. Check a new
  namespace on a Push with real Live (`debug.dir` lists what this Live has) before
  you call it done: Live needs a restart to load a changed script.
- A release carries the script in its manifest (`releasemeta.json`
  `include_remote_script`, default true). A device on 0.1.15-alpha cannot update to a
  release that carries it; it needs `install.sh` once.
- There is one protocol: JSON lines. The old text commands and the old arrangement
  socket were removed in script 0.4.0 (a text client gets `old_protocol`). Do not add
  them back.
- Tracks are never deleted by the script. Hardware settings (brightness, pad curves)
  are out of scope.

## Live devices from hacks

A hack that wants its engines in Live as devices uses `core/livedevice`
(guide: [docs/live-devices.md](docs/live-devices.md); design:
`plans/2026-11-14-live-devices.md`). Rules:

- The engine stays in the hack's process. Live loads only the `livedevice`
  plugin (`core/livedevice/vst3/livedevice.so`, one binary for every hack,
  installed as `/data/.vst3/<Name>.vst3` by `InstallBundle`). Never ship a
  plugin of your own for this. A change under `core/livedevice/vst3/source/`
  means: run `core/livedevice/vst3/build.sh` and commit the new
  `livedevice.so` in the same commit, as for `push_hook.so`.
- `Device.Process` runs on a realtime thread at Live's audio priority: no
  blocking, no logging, no file access, little allocation. The plugin waits
  half a block, then plays silence.
- A class UID never changes: Live saves it in every Set. A `Param.Default` is
  the engine's real starting value: Live sends it into the device on load.
- Push pages a plugin's parameters 8 at a time ("Bank N"). Lay banks out with
  `PadBanks`, and list a parameter only once (Live keeps a value per entry).
- Live on Push has no slot for a MIDI-effect plugin (13.0b25 scans one as an
  audio effect). Use the `MIDI` kind and Live's *MIDI From*.
- Live scans plugins only when it starts. On a device, restart it with
  `core/livedevice/tools/restart-live.sh`, never `killall Live` alone. Do not
  remove a plugin that the open Set has used: Live crashes when it recovers
  the Set. For the same reason the class file lives inside the bundle, and
  `push-catalog remove` removes only a hack's browser folders (`hack.json`'s
  `live_devices`), never its bundle.

## Adding a New Hack

New optional hacks live in their **own repo** (`push-hack-<id>`), not in
`hacks/`. `hacks/` holds only the three core hacks.

1. New repo with `hack.json`, `Makefile` (`GOOS=linux GOARCH=amd64`), `src/`. A hack that needs Live uses the PushHack Remote Script (see above); it does not bring its own.
2. `src/go.mod` pins `core` to the newest `core/vX.Y.Z` tag — no `replace`
3. Test on device: `make build`, `scp` binary + `hack.json` to `/data/push-hack/hacks/<id>/`, run it over SSH
4. Publish: `v*` tag release workflow + entry in `catalog/catalog.json` (see `catalog/PUBLISHING.md`)

See [docs/adding-a-hack.md](docs/adding-a-hack.md) for the full walkthrough
with `hack.json`/`Makefile` examples and the `core/` shared library.

Local testing does not assign a port for you — put any free port `>= 7711`
in `hack.json`. That value only matters for
local testing: once you publish the hack to the catalog, `push-catalog
install` overwrites it with a dynamically assigned one on every install
(see `catalog/schema.md`).

### Ports

- 7701 = push-manager, 7702 = push-catalog. Fixed, never reassigned.
- 7701–7710 is reserved for the framework as a block (also covers
  PushHack's fixed `127.0.0.1:7704` Remote Script socket). Do not assign a
  hack a port in this range.
- 7711+ is for catalog hacks. `push-catalog install` assigns these
  automatically — do not hardcode a port in a hack's own `hack.json`.

## Releases

This project uses Semantic Versioning for the repo as a whole (not
`hack.json`'s per-hack `version` field, which is separate and unrelated).
It is pre-1.0, so expect breaking changes between minor versions:
`vMAJOR.MINOR.PATCH[-alpha|-beta|-rc.N]`. Current stage: `-alpha`.

Update [CHANGELOG.md](CHANGELOG.md) in the same commit as the tagged code,
retitling `## [Unreleased]` to the new version and dating it. Cutting a
release:

```bash
git tag v0.1.1-alpha
git push origin v0.1.1-alpha
```

Pushing the tag starts `.github/workflows/release.yml`. It checks the tag
against `VERSION`, runs `scripts/package-release.sh` (builds push-manager and
push-catalog, takes the committed `push_hook.so`, writes `manifest.json`), and
publishes a GitHub Release with the tarball and the manifest. A tag with `-`
in it is a pre-release. Nothing is signed: trust is HTTPS and this repo, the
same as for the catalog. Set `releasemeta.json`
`needs_reinstall` to `true` when a release changes anything under `/etc`
(init.d scripts, udev rules, the `push3` patch): the on-device update then
refuses and asks for `install.sh`.

## Reference Docs

`docs/` holds architecture, API, and Push hardware/OS references; each hack also documents itself in its own folder README.

Framework and API (`docs/`):
- `docs/architecture.md` — framework layer, hack structure convention, `core/` shared library, per-hack file layout, deployed directory layout, Push 3 hardware/OS facts
- `docs/api-reference.md` — HTTP routes for push-manager and push-catalog, the RemotePanel contract, the push-display shared-memory protocol
- `docs/vst3-on-push3.md` — load Linux VST3 plugins in Live on Push 3 (scan flag, preset generator `scripts/VST/make-vst3-preset.py`)
- `docs/live-devices.md` — `core/livedevice`: a hack's engines as Live devices (the plugin, the block protocol, banks, MIDI devices, tests, measured Live facts)
- `docs/pushhack-remote-script.md` — PushHack Remote Script: how a hack connects to Live (JSON over `127.0.0.1:7704` or `/tmp/push-hack.sock`), references, every namespace and topic, error codes
- `docs/harmony-sync.md` — Push Hack Harmony: how one hack tells others what it plays over MIDI (ports, the SysEx message, timing), and how a follower uses it
- `docs/scripts.md` — every flag for `discover.sh`, `install.sh`, `uninstall.sh`, `package-release.sh`, and `hacks/push-display/deploy.sh`
- `plans/2026-10-20-push-hack-self-update.md` — design, decisions, and device results for the Push Hack self-update
- `docs/adding-a-hack.md` — full walkthrough for a new hack: folder layout, `hack.json`/`Makefile` examples, port rules, `core/` shared library

Push hardware / OS (`docs/`):
- `docs/push3-internals.md` — OS, filesystem, XMOS USB protocol, display, MIDI routing
- `docs/push3-button-map.md` — Push 3 button/encoder MIDI map
- `docs/push3-led-colors.md` — full 128-entry LED color palette
- `docs/push3-assets.md` — Push UI image assets (`/api/assets/<path>`)

Per-hack (in each hack folder):
- `hacks/push-manager/README.md` — full API reference, features, display control, MIDI monitor
- `hacks/push-display/README.md` — LD_PRELOAD display/MIDI hook, shared-memory layout, build/deploy
- `hacks/push-catalog/README.md` — on-device installer API, how the catalog install flow works
- `catalog/ARCHITECTURE.md`, `catalog/schema.md`, `catalog/PUBLISHING.md` — the store's catalog model and how to publish a hack into it

Local-only research notes live in `discovery/` (gitignored, not shipped)

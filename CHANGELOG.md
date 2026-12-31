# Changelog

All notable changes to this project are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versioning follows
[Semantic Versioning](https://semver.org/) (pre-1.0: expect breaking changes
between minor versions).

## [Unreleased]

### Added

- `scripts/VST/diva-h2p-to-vstpreset.py` turns u-he Diva `.h2p` patches into `.vstpreset` files for the Push User Library. Docs: Diva (Linux build) runs on Push as a VST3. Its license is the file `com.u-he.Diva.user.txt` in `/data/.u-he/Diva/Support/`.
- `core/alsaseq`: `Client.ConnectTo` — the reverse of `Subscribe` (our port as sender, not receiver). Needed once before a direct write to a destination port that rejects an unconnected sender with `ENODEV`, confirmed for Push 3's User Port (the Live Port has no such requirement). Docs: `docs/push3-internals.md`, "User Mode".
- PushHack Remote Script (0.5.1): `session.duplicate_clip_to` and `session.move_clip`, both `{from: {track, scene}, to: {track, scene}}` — copies a clip to an empty slot, or copies then deletes the source. Live's `ClipSlot` has no move of its own. Built for push-hack-slate's Song Mode edit mode; that ended up doing duplicate/delete/move entirely as local edits to its own authored Timeline instead, so these two are currently unused by it, but stay as general-purpose session commands.
- PushHack Remote Script (0.5.2): `session.get`'s clip cell gains a 5th element, `position` — the clip's own `Clip.playing_position` in beats, 0 unless it's actually playing or recording. Built for an accurate per-clip playhead in push-hack-slate's Song Mode; that design was dropped (a global position computed from `transport.get`'s single shared clock, and later a sequencer-driven position, replaced it — different tracks' clips aren't phase-locked to any one shared clock), so `position` is currently unread, but still a generally useful addition to the cell shape.
- PushHack Remote Script (0.5.3): `session.fire_clip`/`stop_clip` take an optional `quantized: false` to force `clip_trigger_quantization` to 0 (None) for that call instead of waiting for the next launch-quantization boundary (commonly 1 bar). Needed by push-hack-slate's Song Mode sequencer: it drives its own playhead and fires/stops clips to match it directly, so a delayed stop meant audio kept playing after Slate had already decided it should stop.
- PushHack Remote Script (0.5.4): `transport.get` gains `name`, the Live Set's own `Song.name`. Needed by push-hack-slate's multi-song support, to default a newly-saved song's name to the Set it came from instead of a plain counter.

### Fixed

- push-manager: Push 3 could lock up in User mode when an app took the surface right after a press of the User button. Only a power cycle helped. The cause was the MIDI intercept, which went on while Push was in User mode. The intercept now stays off in User mode, for apps, `/api/midi/filter`, the chords and the MIDI tab. When Push goes back to Live mode, the intercept goes on again if an app still holds the buttons, so its presses do not reach Live. Docs: `docs/push3-internals.md`, "User Mode".
- push-manager: a clear of all LEDs does not write the LED of the User button (CC 59) in User mode, or for 1 second after a mode switch. At other times it clears this LED like the others.
- `Surface.Open`: taking the surface straight from outside (Live's own view) into a specific, already-running app flashed push-manager's own Home screen for a fraction of a second first, even though nothing asked to see Home — `Open` detoured through it unconditionally whenever the surface was "outside", before `open`'s own direct outside-to-app path (no Home involved) ever got a chance to run. Now skips the detour when it isn't needed. Seen via push-hack-slate's User mode screen.

## [0.2.1-alpha] - 2026-12-10

Push Manager gets an Advanced mode to browse `/data`, and Push Hack Home and the catalog get fixes.

### Added

- Push Manager web UI: "Advanced mode" checkbox on the home page. It adds `/data` as a root and shows hidden files, so you can browse and download from all of `/data`. It is read-only: writes and folder ZIPs stay limited to the allowed roots.

### Fixed

- Push Hack Home: every LED could stay dark after an app gave the surface back. push-manager switches the LEDs off on the way out and asks Push to repaint them, but the repaint was triggered by a 100 ms poll of the button intercept, which missed an app that held the surface for less than that. It happens when a device is loaded from Push's browser while an app stands in for the device view: the app opens on the old selection and closes again at once. The pads then stayed dark until each was played. The repaint is now asked for on every hand-back.
- `core/livedevice`: `WritePresets` removed every rack in a hack's browser folder that was not one of the hack's classes. Push's Save puts a device preset beside the rack it came from, so the user's saved presets of a hack's device were deleted the next time the hack started. Each folder now has a `.livedevice-presets` manifest (`livedevice.PresetManifest`) of the racks written there, and only those are replaced or removed. A folder from an older core loses only racks with no plugin state in them. Hacks get it with the next `core` tag.
- Push Hack Catalog: `push-catalog remove` deleted a hack's browser folders with everything in them, the user's saved presets too. It now removes only what the folders' manifests list (or, without one, racks with no plugin state), then the folders left empty.

## [0.2.0-alpha] - 2026-11-15

This release lets a hack show its sound engines as devices in Live, and adds clip selection to the PushHack Remote Script. Run `./scripts/install.sh` once on the computer: the new `push_hook.so` loads at the next Push3 restart, and the Remote Script needs a Live restart. **Pung** (a separate hack) is the first to use the new device layer.

### Added

- PushHack Remote Script: `arrangement.select_clip {track, start}` selects the arrangement clip on a track that starts at `start` (beats). The track becomes the selected track and the clip shows in Live's Detail view. Errors: `bad_track`, `bad_arg`, `no_clip`. For the Arrangement hack (clip selection, a first step toward editing). After the update, restart Live.
- `core/livedevice`: a hack can show its engines in Live as normal devices. Push's browser lists them, Push's device view edits them (each of the hack's banks is one of Push's "Bank" pages), the pads play them, and Live saves them with the Set. The engine runs in the hack's own process, so a crash in a hack does not take Live down. It includes the `livedevice` VST3 plugin (one binary for every hack), an example hack (`cmd/ldexample`) and a tool that restarts Live with no one at the Push (`tools/restart-live.sh`). Guide: `docs/live-devices.md`. Pung (Schwung modules on Push) is the first hack that uses it. Hacks get it with `core/v0.6.0`.
- Push Hack Home: an app with Live devices can stand in for Push's device view (`hack.json` `surface.device_view`). While one of its devices is selected and Push shows its device view, the app opens by itself and closes when you select something else. Device View in it shows Push's own device view; Mixer, Clip, Session, Add, Swap, Settings, Set, User and New close it and go on to Push; another track (the app's lower row and arrows, as on Push) keeps it open on a device of the app and closes it on any other. An app learns it stands in from `pmclient.SurfaceHandler.OnFocusInfo` (new). Switch it per app with Home's new `DEVICE` button or on the Display → Tabs page. On for an app that offers it.
- Push Hack Catalog: `push-catalog remove` also removes the Push browser entries of a hack that has Live devices (`hack.json`'s `live_devices`). It keeps the hack's plugin bundle, so Sets that use its devices still open.
- Catalog: **Net MIDI** (`rgeissen/push-hack-netmidi`, release `v0.1.1`, core `core/v0.5.6`). It puts the Push's MIDI on the network as Apple MIDI (RTP-MIDI), for an iPad, iPhone or Mac.

### Changed

- `docs/vst3-on-push3.md`: the guide now starts from Push Manager. It covers the VST3 scanning switch, where to copy `.vstpreset` files (the User Library), and how to load a plugin or a preset from the PLUGINS tab, the web Browser or `browser.load_plugin`. It also lists Shrub as a plugin that cannot load (needs glibc 2.38; Push has 2.35 on AbletonOS v4.2 with Live 13.0b25) and adds a check of the glibc version before you copy a plugin. The old `load_plugin:` text command in that guide is replaced by the JSON command.

## [0.1.24-alpha] - 2026-11-12

This release adds a VST3 scanning switch to the System tab and to the Shadow UI. It needs no reinstall. The switch restarts Live, so save your set first.

### Removed

- push-manager System tab: the **USB INPUT** checkbox. The routes `/api/input/usbhid` and `/api/input/usbhid/status` stay.

### Added

- push-manager: the **System** tab has a **VST3 PLUGINS** card with a button that turns VST3 scanning on or off (`GET` and `POST /api/vst3`). It changes `AreSystemPathsEnabled` in Live's `Preferences.cfg` and restarts the Push stack, because Live reads the flag only at start (tested on device 2026-11-09). A backup goes to `/data/push-hack/backup/Preferences.cfg.bak`. The page asks first, since the Live set is lost. Before Live stops, MIDI intercept goes off and the Shadow UI closes. See `plans/2026-11-09-vst3-scan-toggle.md`.
- push-manager Shadow UI: button 8 of the PLUGINS tab turns VST3 scanning on or off, with a two-press confirm that says Live restarts. It uses the same code as the web card.
- push-manager System tab: the PushHack Remote Script, VST3 Plugins and Push Hack update cards sit in three columns (one column on a narrow screen).

## [0.1.23-alpha] - 2026-11-12

This release shows the battery in Push Manager and fixes the power button. It needs no reinstall. The power-state SysEx and other device facts in the docs come from the notes of [Cardamien/push3-max-lab](https://github.com/Cardamien/push3-max-lab), checked on a Push 3.

### Fixed

- The power button did not give the surface back to Live on battery or below 100 %. push-manager matched only the exact message `3A 2A 64` (short press, supply plugged in, battery at 100 %). It now reads the press flags in the power-state SysEx, so a short or a long press works at any level, plugged in or not. One press fires once, although the flag repeats each second.

### Added

- Catalog: **Arrangement** (`federico-pepe/push-hack-arrangement`, first release `v0.0.11-alpha`). It shows the open Live Set's arrangement on the Push 3 screen. It needs the PushHack Remote Script.
- push-manager shows the battery in the Stats panel and in `/api/stats` (`battery.percent`, `battery.status`: `Charging`, `Plugged in` or `Discharging`). It listens to the power-state SysEx that Push3 already polls on the Live Port, so it sends nothing. The bar is blue, red at 10 % or less, and green at 100 %.
- `docs/push3-internals.md`: the power-state SysEx, the Push 3 command table, port 80 (Push web service), the USB interface classes, CPU and board, and the launcher log. They replace the old text that said battery was not readable. The source is the notes in [Cardamien/push3-max-lab](https://github.com/Cardamien/push3-max-lab) (`docs/push-hack-notes.md`). We checked each point on a Push 3 on 2026-11-09. See `plans/2026-11-09-power-state-sysex.md`.
- `core/audiobus`: `LinkProbe` (`NewLinkProbe`, `Link`). A hack can ask whether push-audio-loopback runs in Link mode, for example to hide its "Create tracks" button.

## [0.1.22-alpha] - 2026-11-07

This release changes the look of the Push Hack Catalog page and adds audio inputs to `core/audiobus`. It needs no reinstall. **Audio Loopback 0.3.0-alpha** is a separate release in its own repository: it sends the audio of hacks to Live over Ableton Link Audio, so Live keeps the sound card of the Push as its output.

### Changed

- Push Hack Catalog: the page has the look of Push Manager (dark, one blue accent). A "Back" link at the top goes to Push Manager. The tab title is now "Catalog".

### Added

- push-audio-loopback (own repository): Link Audio output mode, the default. Each audio hack is its own Link channel and Live keeps the sound card of the Push as its output. The Audio page switches between Link and the Virtual Audio Interface, shows the number of Link peers, and has a matrix that connects Link channels to the inputs of hacks. See `docs/audio-bus.md`.
- `core/audiobus`: a hack can declare audio inputs (`OpenWithInputs`) and read them (`Client.Read`). The service writes audio into an input ring (`Server.Inputs`, `Input.Write`). Old clients and old servers still work. `abusrec` records an input to a WAV file. Tagged `core/v0.5.5`.
- `core/audiobus`: many hacks can play through the one loopback card. The mixer in push-audio-loopback adds the audio of all clients; Braids and MachineModule are the first clients. Tested on a Push 3. See [docs/audio-bus.md](docs/audio-bus.md). Tagged `core/v0.5.3`.
- `core/alsapcm`: `ReadHWParams` reads the format that Live negotiated on the loopback card. Tagged `core/v0.5.3`.
- `core/alsaseq`: `Push3` finds Push 3's Live Port by name and follows it when its client number moves (16 only while Push 3 is ALSA card 0; 20 when the loopback card is card 0). A hack that pinned `Push3ClientDefault` got no pad, button or encoder input in that case. `Refresh`, `Addr`, `Is` and `IsLivePort`; a hack calls `Refresh` before each subscribe attempt. Tagged `core/v0.5.4`.

## [0.1.21-alpha] - 2026-11-01

This release adds plugin folders to the PLUGINS tab and the web Browser, and a display mirror page. After the update, **restart Push3 once** to load the new `push_hook.so` (the mirror needs it). Folders need no restart: they read `/data/push-hack/plugin-folders.json` when the list refreshes.

### Fixed

- The startup starfield now shows after a boot or a Push3 restart. It used to run while the hook still ignored the display (its first 8 seconds), so you only saw the last frame, frozen. Push Manager now waits until Push3 is past that time. It needs no change to the hook. The starfield now runs 5 seconds, not 3.

### Added

- Plugin folders. The PLUGINS tab (Shadow UI) and the web Browser's Plugins view now group plugins in nested folders, so a long list is easy to browse. The folders are in `/data/push-hack/plugin-folders.json`. A plugin in no folder goes into a folder with the name of its vendor. In the web Browser you can put a plugin in a folder (**Folder...**) or take it out (**Remove**). New routes: `GET /api/live/plugin-tree`, `GET` and `PUT /api/live/plugin-folders`, `POST /api/live/plugin-folders/add` and `/remove`. `scripts/VST/make-plugin-folders.py` writes the file for the Airwindows effects from `Airwindopedia.txt`. The PushHack Remote Script does not change.
- `core/gfx/widgets`: the touch overlay that Push's own UI shows. `DrawTouchHeader` dims the whole screen and draws up to 8 columns (`HeaderCol`): the button function above the column (with an On/Off box when it is a switch), the knob name and its value. `DimImage` (the dim alone) and `DrawOnOffBox` (a rounded box, white with black text when on, white border when off) can be used alone. Only the drawing is in core. Each hack decides when the overlay shows.
- `GET /api/display/mirror`: a web page that shows what the Push screen shows now, with Live's own UI too. It draws single PNGs from `GET /api/display/mirror/frame` into a canvas. push-manager does no work for it while nobody watches, and it sends at most 15 pictures a second. The picture is scaled to 2x on the Push (1920x320) and shown at 960 CSS pixels wide, so it is sharp on a Retina display. It needs the new `push_hook.so`, which copies each outgoing frame into a new `mirror` shared-memory file. **Restart Push3 once** to load it; until then the routes return 503. The `framebuf` layout and `SHM_VERSION` are unchanged.

## [0.1.20-alpha] - 2026-10-28

This release updates the PushHack Remote Script to 0.5.0: a hack can now read and set a track's input and output routing, and create a named track with its routing in one call (`track.ensure`). After the update, **restart Live** to load it.

### Added

- PushHack Remote Script 0.5.0: `track.routing` reads a track's input and output routing (current and available, by name), and `track.set_routing` sets them (`input_type`, `input_channel`, `output_type`, `output_channel`). A hack can now assign a track's audio or MIDI input and output itself. A name Live does not offer returns `bad_routing` with the valid names. `track.ensure` finds or creates a named audio or MIDI track and sets its routing and monitoring in one call, so a hack (Braids, for example) can prepare its own track. A channel can be a list of names; the first one Live offers is used. Error replies can now carry a `data` detail.

### Changed

- The Shadow UI tab "Stats" is now "System". It shows two columns: CPU, memory, storage, battery and uptime on the left; Push Hack version, PushHack Remote Script state, network addresses and hotspot password on the right. The values refresh in the background, so the screen no longer stalls while it reads them.

### Changed

- The startup splash now shows a starfield flying past "Push Hack loaded...", with the Push Hack version in small text at the bottom. The text stays the same as before.
- Opening and closing the Shadow UI (the MIDI intercept chord and Shift + Set) no longer shows the "PUSH HACK" on-screen message first. The Shadow UI opens and closes at once.

## [0.1.19-alpha] - 2026-10-28

This release updates the PushHack Remote Script to 0.4.0, which removes the old text protocol and the old arrangement socket. After the update, **restart Live** to load it. It needs Push Manager 0.1.18-alpha or later (this release has it) and.

### Changed

- PushHack Remote Script 0.4.0 removes the old protocols: the Browser Bridge text commands on port 7704 and the old arrangement socket (`/tmp/push-hack-arrangement.sock`, TCP 7720). A client whose first byte is not `{` now gets `{"ok":false,"error":"old_protocol"}` and is closed. Push Manager, automation and the other Push hacks already use the JSON protocol. An older arrangement hack (before 0.0.9-alpha) or an older Push Manager (before 0.1.18-alpha) needs updating first.

### Fixed

- `./scripts/install.sh --dry-run` no longer stops services on the Push. The stop commands ran for real, even in a dry run (it stopped push-manager); they now print as `[dry-run]` like the other commands.

## [0.1.18-alpha] - 2026-10-28

This release updates the PushHack Remote Script to 0.3.0. After the update, **restart Live** to load it. Push Manager's System page says when a restart is needed.

### Added

- PushHack Remote Script 0.3.0: the controls of Ableton's Push 2 script that make sense for a hack. New namespaces `track` (mixer, routing, mute/solo/arm, create), `session` (the clip grid, launch, scenes, capture), `device` (parameters, selected device, rack chains, select, delete, move), `clip` (properties, loop, notes add/remove/read, quantize, crop, audio-to-MIDI conversion), `modes` (selection and views), `meters` (levels), and `debug` (read Live's API names). `notes` gains drum pads (with a `filled` filter), `pad_to_track`, Simpler slices, `set_simpler`, `slices_to_drum_rack` and `set_scale`. `transport` gains metronome, record, undo/redo, tap tempo and more. New topics `tracks`, `session`, `device`, `selection` and `meters`, with a minimum interval and a time budget so a big Set costs Live little. Reference: `docs/pushhack-remote-script.md`.

### Changed

- Push Manager talks to the PushHack Remote Script in JSON (`bridgeCall`), not the old text commands. A preset, sample or plugin load now waits for Live and reports why it failed (`no matching item in Live's browser`, `that browser item cannot be loaded`), instead of an enqueue ack. A plugin or preset name may now contain a colon.

## [0.1.17-alpha] - 2026-10-27

This release carries the PushHack Remote Script. The update installs it into Live's User Library (the whole `Remote Scripts/PushHack` folder, with a rollback). Update to 0.1.16-alpha first if you are on 0.1.15-alpha: the 0.1.15 update cannot install a folder it does not know. Then select **PushHack** in a control-surface slot in Live and restart Live. See the notes of 0.1.16-alpha for what PushHack does.

## [0.1.16-alpha] - 2026-10-27

This release teaches the update to install the PushHack Remote Script, but does not carry the script itself. The 0.1.15 update refuses a release that lists a folder it does not know. So 0.1.15 can update to this release, and the next release (0.1.17-alpha) brings the script. To get the script now, run `./scripts/install.sh`.

### Changed

- Browser Bridge is retired. Push Manager's Browser and Plugins tabs now need the PushHack Remote Script instead of the `browser-bridge` hack, and the web Browser button shows when PushHack is in the User Library. Browser Bridge is removed from the catalog, and Random Preset no longer lists it under `requires`. The old text commands still work on port 7704, so a hack that used them keeps working.

### Added

- `core/alsaseq`: `Client.Unsubscribe` drops a subscription `Subscribe` made, so a hack can stop reading a port without closing its client. (`core/v0.5.1`.)
- `PushHack` Remote Script (`remote-script/PushHack/`): one script for all hacks that need Live, to replace `PushHackBrowser` and `PushHackArrangement`. It listens on `127.0.0.1:7704`, on `/tmp/push-hack.sock`, and on the old arrangement socket (`/tmp/push-hack-arrangement.sock`, or TCP 7720 on Windows). It speaks JSON lines, with `hello`, `subscribe` and change-only events. Namespaces so far: `transport`, `browser` (load preset, sample, URI or plugin; list plugins; dump), `notes` (scale), `listen` (the Stacks listen track) and `arrangement`. The old Browser Bridge text commands and the old arrangement messages still work, so existing hacks keep running. `install.sh` copies it to Live's User Library, `uninstall.sh` removes it, and the Push Hack update replaces the whole folder (with a rollback) and tells you to restart Live. Select `PushHack` in a control-surface slot once. The System page has a PushHack card: installed and running version, a restart hint, and a Remove button for an old `PushHackBrowser` or `PushHackArrangement` (`GET /api/live/script`, `POST /api/live/script/remove-old`). Nothing removes an old script by itself. `make test-remote-script` runs its tests. See `plans/2026-10-27-pushhack-shared-remote-script.md`.

## [0.1.15-alpha] - 2026-10-20

### Added

- Push Hack can update itself. Push Manager checks GitHub once a day for a newer release, alpha and beta included, and never calls ableton.com. When one exists, a yellow bar shows on the web page and on the Shadow UI. On the Push, the 8th button under the screen is UPDATE, then OK or CANCEL. On the web, the System page has **Update now**, the two switches (automatic check, alpha and beta) and the last result. The install checks every file against the manifest, replaces push-manager, push-catalog and the display hook, and restarts the services. If the new push-manager does not answer with the new version, the old files come back. It does not change `/etc`, `hack.json`, hacks from the catalog, or Push3. See `hacks/push-manager/README.md`, "Push Hack update".
- Push Manager and Push Catalog know which Push Hack release they are from. The `VERSION` file at the repo root is the source, and the Makefiles stamp it into the binary. `push-manager -version` and `push-catalog -version` print it, and `GET /api/status` returns it as `hack_version`.
- A `v*` tag builds and publishes a Push Hack release on GitHub: a tarball with push-manager, push-catalog and `push_hook.so`, and a `manifest.json` with the SHA-256 of each file. Nothing is signed. `scripts/package-release.sh` makes the files, and `releasemeta.json` sets `needs_reinstall` for a release that changes `/etc`.
- `make test-manager` runs the tests of the off-device packages of push-manager.
- Help on its own goes back to Live from Push Hack Home or from any app. It acts when you let go of Help. This works in Stacks' listening mode too: Live sees that press as well and opens its help screen, so push-manager closes it with one more Help tap. In Live, Help is still Live's own Help. Apps must not use Help themselves.
- Holding Help for half a second opens Push Hack Home, as Shift + Help does, from Live, a tool or an app. It acts while you still hold Help. In Live you may see Live's help screen for that half second; push-manager closes it before Home opens.

### Fixed

- Push Hack Home or an app hid Push3's "shut down?" question after a press of the power button. The press shows as a SysEx on the Push's Live Port, and push-manager now gives the surface to Live when it sees it. After Cancel, Shift + Help opens Home again.

- Leaving an app for Live from its listening mode (the app has only the screen) left all of Live's LEDs dark until the next press. push-manager now repaints them on that path too.
- After push-manager restarted while Push Hack Home, an app or the Shadow UI held the buttons, the LEDs stayed as that screen left them. push-manager now repaints Live's LEDs once MIDI is up at start. Seen on device 2026-10-20.
- Opening Push Hack Home from Live showed Live's screen for a moment, then a black frame, before Home. Home's frame now goes up first.
- When an app gave the pads and buttons to Live but kept the screen (Stacks' listening mode), the app's pad colours stayed on pads that Live keeps dark, for example the out-of-key pads of a chromatic layout. push-manager now switches every LED off first, as it does when it gives the surface back to Live, and Live then repaints its own.

## [0.1.14-alpha] - 2026-10-19

### Added

- `core/pmclient`: `Client.Push` sends a frame the fastest way push-manager allows. It uses `PushFrame` for a 960x160 NRGBA image and `PushImage` for any other image. If push-manager answers 404 on `/api/display/frame` (an older release), it uses `PushImage` from then on. `PushFrame` now returns `ErrNoFrameRoute` in that case. A hack that redraws often calls `Push` and needs no version check.
- **Push Hack Harmony**, `core/harmony`: one app tells others what it plays (the key, the scale, the chord of the moment) over MIDI, so another app can follow it. A sender opens a port named `<App> Harmony`; a follower connects to every such port by itself. A chord change can be sent before it happens, counted in MIDI clock pulses, so the follower switches on the same clock. The package also names chords from plain notes and guesses the key. The format is open: [docs/harmony-sync.md](docs/harmony-sync.md). Stacks sends it. Released in `core/v0.4.0`.

### Changed

- Push Hack Home lights only the top pad row: one pad per entry, in its colour (white for the chosen one). Only those pads open an entry; the other pads stay dark. Before, every pad was lit, which read as something to play.

### Fixed

- push-manager no longer crashes when you install or remove a hack from the CATALOG tab while the Shadow UI is open. The Shadow UI drew the tab strip from a list that the catalog reload was still filling, found an empty entry and panicked. The crash left the MIDI intercept on and the screen taken, so Push froze until push-manager was restarted. The tab list is now built in full before it replaces the old one, and the drawing code works on a copy.
- Leaving Push Hack Home (or an app) for Live often left LEDs lit: the buttons and pads Home had lit, that Live holds off. push-manager now switches every LED off before it gives the surface back, as the Shadow UI does, and then Push3 repaints its own.

### Removed

- Catalog: Riffs, for now. Its repository is private, so the entry could not be installed.

## [0.1.13-alpha] - 2026-10-19

### Added

- push-manager can drive the Push screen over USB while Push3 is stopped. `POST /api/display/direct {"enabled": true}` claims the screen. From then on every frame push-manager writes (`/api/display/image`, Shadow UI, OSD) goes straight to the screen. `{"enabled": false}` releases it. Turn it off before you start Push3 again. It fails with 409 while Push3 is running. `GET /api/display/status` now also returns `direct`. This is the first part of a Mixxx mode (see `plans/2026-10-12-mixxx-mode.md`). Tested on device.
- After an install, update or remove from push-manager's CATALOG tab, the Shadow UI tabs update right away. A new hack's tab shows up, and a removed hack's tab goes away, without closing and opening the Shadow UI.
- push-manager's CATALOG tab shows a download bar with MB done and total while it installs a hack. push-catalog serves the numbers at `GET /api/progress`.
- Catalog: Mixxx Mode (`itsrave/push-mixxx-mode`). DJ with Mixxx on the Push, with the screen driven through push-manager's direct mode above.
- `core/display`: `USB` (`OpenUSB`/`Set`/`Close`) sends frames to the screen's USB interface, and `ToWire` applies the screen's XOR pattern. Released in `core/v0.3.0`.
- **Push Hack Home**, one switcher for every hack that uses Push's screen, buttons and pads, and for the Shadow UI's tools. **Shift + Help** opens it from anywhere; **Shift + Help, Help** (hold Shift, tap Help twice) opens the superstar entry directly, and goes back to Live from inside it. Home shows eight entries a page under the top buttons, the starred ones first; the pad columns open them too. STAR stars an entry, Shift + STAR makes it the superstar; both are also on the web UI's Display → Tabs page. push-manager now owns the surface and lends it to one app at a time: while Home or an app owns it, `/api/display/mode`, `/api/midi/filter` and frames from anyone but the owning app get 409, and push-manager's own chords do nothing. An app that stops while it owns the surface gives it back to Home, which says so; pressing a stopped app starts it through push-catalog, and it opens when it connects. A hack becomes an app by declaring `"surface": {"label", "color"}` in `hack.json` and holding a session (`GET /api/surface/session`, server-sent events). `core/pmclient`: `Client.App`, `RunSurface`, `SurfaceStatus`, `SurfaceInput`, `SurfaceLeave`, `SurfaceOpen`, `HasSwitcher`. Released in `core/v0.3.0`. Design: `plans/2026-10-17-push-hack-switcher.md`.
- `push-catalog`: a hack that declares only `surface` gets a port, like one with `web_ui` or `shadow_ui`. push-manager lists only hacks with a port.
- `push-manager`: `/api/live/listen` turns a listen track on and off: a silent MIDI track whose input follows the selected track and whose output is a hack's port, so a hack gets the notes played on Push's pads, which no MIDI input carries. `core/pmclient`: `LiveListen`. Needs Browser Bridge 0.4 or later.
- `push-manager`: `GET /api/live/scale`, the Set's scale (the one Push's Scale button edits): root, name, intervals and Scale Mode. `core/pmclient`: `LiveScale`. Needs Browser Bridge 0.3 or later (`get_scale`).
- Support for hacks that own the whole Push surface:
  - `push-display`: buttons listed in the new `pass_cc` bitmap still reach Live while MIDI intercept is on (Play 85 and Record 86, for example). Push3's own LED writes are held back while intercept is on, so a hack keeps its pad colours.
  - `push-manager`: `/api/midi/filter` takes `pass_cc`. Enabling intercept through the API makes push-manager repaint Live's LEDs when it goes off. New `/api/display/frame` takes one raw frame: about 1 ms a frame on device, against about 11 ms for a PNG.
  - `core/display`: `EncodeFrame` (no allocation, 13 times faster than the general path) and `Shm.WriteFrame`. `ToBGR565` uses the fast path for 960x160 NRGBA images.
  - `core/pmclient`: `PushFrame`, `SetMidiFilterPass`, and `Status.Mode`. `MidiFilterStatus` tells whether push-manager has these features, so a hack can ask the user to update Push Hack instead of failing silently.
  - `core/push3`: `LEDButtons`, every button with an LED (push-manager's list plus the 8 scene buttons), and `IsRGBButton`, so a hack can set all of them.
  - `docs/push3-internals.md`: how Push3 writes LEDs, taking the surface on a button release, and restarting Push3 safely.
- `core/alsaseq`: raw MIDI support for ported tools. `EncodeMIDI` and `DecodeMIDI` turn raw MIDI bytes (notes, CC, program change, pressure, pitch bend, clock, start, continue, stop, song position) into sequencer events and back. `SendMIDI` sends raw bytes. `Subscribers` is the address for every port connected to yours. `SetName` names the client. New tests check the event layouts, the ioctl numbers, and the parser against a real capture from a Push 3 (`testdata/seq_clients_device_v323.txt`).
- `docs/push3-internals.md`: how a hack sends MIDI into Live and gets clock out of Live, tested on a Push 3. Live picks up a new port by itself, and a Sync switch in Push's MIDI settings sends clock to a hack's port.
- Catalog: Riffs, a riff generator and performance sequencer: six engines with 32 flavors write riffs over chord loops into six lanes, played from a block grid on Push's screen, pads and buttons. It opens from Push Hack Home (Shift + Help), so it needs push-manager and push-display with Push Hack Home.
- Catalog: Stacks, a chord-progression tool ported from Ableton Move. It uses Push's screen, pads and buttons, and plays into Live. It needs push-manager and push-display with pass-through buttons and raw frames.
- `catalog/PUBLISHING.md`: how to build a hack that has C code (cgo) as a static binary.
- `docs/push3-led-colors.md`: addendum on pad versus screen colors. It covers the incomplete named palette, the measured screen RGB for the 26 primary colors and the dim pad shades.
- `scripts/VST/je8086-syx-to-vstpreset.py` and `scripts/VST/dexed-syx-to-vstpreset.py` turn JE8086 performance dumps and Dexed cartridges into `.vstpreset` files, one per performance or voice. Both rebuild a preset the plugin saved byte for byte. The JE8086 converter also writes the 128 single patches with `--patch-template`. Tested on device: three JE8086 performances, three JE8086 patches and four Dexed voices sound like the originals.
- `scripts/VST/surge-fxp-to-vstpreset.py` converts Surge XT `.fxp` patches into `.vstpreset` files for the Push User Library, so the factory patches load from the PLUGINS tab. Tested on device with four factory patches; all 637 convert.
- `docs/vst3-on-push3.md` now covers plugins that need data files, with JE8086 (JP-8000 emulation) as the tested example: where the firmware goes on Push, and that the folder name is case-sensitive.

### Fixed

- `push-catalog`: an install or update could leave a hack stopped. The service's `stop` sent the signal and returned at once, so a hack that takes more than a second to exit still held its port when the new one started, and the new one quit with "address already in use". `stop` now waits for the hack to exit (up to 5 seconds, then `SIGKILL`). Found on a Push 3 with Stacks, which saves its state on exit. `--self-test` checks it. Hacks installed before this keep the old service script until they are reinstalled or updated.
- A hack's Shadow UI tab works again after the hack is removed and installed again through the catalog. The catalog gives it a new port, and the Shadow UI kept asking the old one until push-manager restarted.
- An install from push-manager's CATALOG tab no longer fails after 3 minutes. Large hacks (Mixxx Mode is about 170 MB) take longer over Wi-Fi. The limit is now 30 minutes.
- push-manager no longer interferes with another app that owns the screen in direct mode. While direct mode is on, the Shift+Set and Shift+Settings chords do nothing, and the Shadow UI does not open. Before, a chord in Mixxx mode cleared every LED, drew an OSD over Mixxx and opened the Shadow UI. Turning direct mode on also closes an open Shadow UI and turns MIDI intercept off, so Push3 gets its MIDI again after you switch back. This lets a hack's Shadow UI tab start an app that takes over the screen.
- Two hacks could react to one button combination: Riffs opened with Shift + Set, which is also push-manager's `browser_open` chord, so one press started the Shadow UI and Riffs at once, both drawing on the screen (device log, 2026-10-17). Push Hack Home (below) gives every app one way in, and push-manager's chords no longer fire while an app owns the surface.
- A hack's MIDI intercept or screen takeover could survive a power loss. `midiflt` is a file, and the hook read it as soon as Push3 started, so Live's "recover your work?" could not be answered. push-manager now clears both at its start. An earlier change also watched the power button; it did not work on device and is removed.
- MIDI intercept could do nothing at all. push-manager runs as root, and when it created `midiflt` before Push3 did, the file was `root`, mode 0644, and the hook (running as `ableton`) could not open it. push-manager now keeps the file at mode 0666, owned like its folder, and the hook retries the open every 2 seconds.
- `push-manager`: the comment on `/api/display/image` said it sets takeover mode; it does not.
- `core/alsaseq`: `EvStop` and `EvContinue` were swapped. The kernel uses 31 for Continue and 32 for Stop, so a hack that follows Live's MIDI clock read Stop as Continue. Checked against the kernel header and on a Push 3, where Live's Stop arrives as type 32. A new test keeps all event type numbers equal to the kernel's. Released in `core/v0.3.0`.
- `push-display`: the hook log (`/data/push-hack/logs/push-hook.log`) no longer grows without bound. Only Push3 logs that the hook loaded (each `amidi` or `sh` child used to add a line), only the first 3 display frames are logged, and the log moves to `push-hook.log.1` once it passes 1 MiB. Needs a rebuilt `push_hook.so`.
- `core/push3`: `ColorForIndex` returns the exact hardware color for all 128 indices. It used to return the nearest named entry below an unnamed index, which was wrong for 38 values (for example 67 gave the color of 66). A new test keeps the table equal to `docs/push3-led-colors.md`. Released in `core/v0.2.1`.
- push-manager: `POST /api/display/frame` also reaches the screen in direct mode (it only wrote shm and answered 503 before). Shift+Help and Home's pad columns do nothing while direct mode is on, so Push Hack Home cannot open over Mixxx mode.

### Changed

- `core/v0.3.0` is tagged. It holds the raw MIDI helpers in `alsaseq` (with the corrected Stop, Continue, Sensing and Song Position numbers), `display.USB`, `ToWire` and `EncodeFrame`, the `pmclient` surface and frame calls, and `push3.LEDButtons`. The consumer repos (automation, keyboard-visualizer, audio-loopback, braids, push-tethered-app) pin it.
- The VST scripts moved into `scripts/VST/`: `make-vst3-preset.py`, `vst3_params.py` and the preset template. Update any saved command to `./scripts/VST/make-vst3-preset.py`.

## [0.1.12-alpha] - 2026-10-04

### Added

- `docs/vst3-on-push3.md` now has a "Build a plugin from source (Docker)" section: a build script for plugins that have no Linux `.vst3`, or one built on a newer glibc than Push has. Tested with Dexed.

### Fixed

- After the Shadow UI closed, Push's button LEDs and pad grid stayed dark until you pressed a button. This happened after a chord exit and after a preset or plugin load. push-manager now repaints them when MIDI intercept turns off: it presses Shift, then the other pad mode and your current one, straight into Push3's MIDI input. You end up in the pad mode you were in.

## [0.1.11-alpha] - 2026-10-04

### Added

- PLUGINS tab in the Shadow UI and a Plugins view in the web Browser tab (next to All, Presets and Samples). They list the VST3 plugins Live has scanned, with their `.vstpreset` presets, and load the pick onto the selected track through Browser Bridge. After a load the Shadow UI closes, like it does for presets. New routes: `GET /api/live/plugins` and `POST /api/live/load` with `"type":"plugin"`. Needs a Browser Bridge version with `list_plugins` and `load_plugin`.
- `docs/vst3-on-push3.md` and `scripts/make-vst3-preset.py` — Live on Push 3 can load Linux VST3 instruments itself. The guide shows how to turn on VST3 scanning and make a preset file without a Mac. Tested with Surge XT; the generated preset is not yet confirmed on the device. The script can list a plugin's parameters (`--list-params`, using `scripts/vst3_params.py` run on Push) and write an encoder map (`--params`, by ID or by title). A map saved on a Mac works on Push. A `.vstpreset` in the User Library loads through Browser Bridge.
- `docs/scripts.md` — full flag reference for `discover.sh`, `install.sh`, `uninstall.sh`, and `hacks/push-display/deploy.sh`, moved out of README.md.
- `docs/adding-a-hack.md` — full walkthrough for a new hack, moved out of README.md.

### Changed

- The docs now describe the split-repo layout. Optional hacks live in their own repos and pin `core` to a tagged version (`core/vX.Y.Z`, currently `v0.2.0`) with no `replace`. Only push-manager keeps `replace ../../../core`. `docs/adding-a-hack.md`, `core/README.md`, `docs/architecture.md`, and `CLAUDE.md` changed. `CLAUDE.md` now links to `catalog/catalog.json` for the list of catalog hacks, and no longer names each hack.
- MANUAL.md now points to the [Push Hack Installer](https://github.com/federico-pepe/push-hack-installer) as the easiest way to install Push Hack.
- MANUAL.md's Browser Bridge and Automation setup steps (with screenshots) moved to their own repos: [push-hack-browser-bridge](https://github.com/federico-pepe/push-hack-browser-bridge) and [push-hack-automation](https://github.com/federico-pepe/push-hack-automation).

### Fixed

- `install.sh` no longer dies with "Permission denied" creating
  `<data-dir>/push-hack/hacks` on a freshly factory-reset device. It now
  retries the top-level `mkdir` as root and hands ownership to `ableton`
  instead of failing outright.
- `install.sh` per-hack directory ownership normalization was chowning to
  `${PUSH_USER}` instead of the fixed on-device runtime user. Running
  `install.sh --user root` (e.g. to work around the mkdir failure above)
  left hack directories `root`-owned, which broke push-display's hook:
  it runs as `ableton` and could no longer create `framebuf`/`midiflt`
  inside its own hack dir ("open failed" in `push-hook.log`). Now
  hardcoded to `ableton`, independent of which user the deploy script
  connects over SSH as.

## [0.1.10-alpha] - 2026-09-08

### Changed

- Catalog hacks no longer declare a `port` in their own `hack.json`.
  `push-catalog install` now assigns one automatically — the lowest free
  integer `>= 7711` — before the hack's service ever starts, keeping a
  reinstalled/updated hack's existing port stable. Only a hack that
  declares `web_ui` or `shadow_ui` gets one; a binary alone isn't enough
  (a background service with no HTTP surface, e.g. one that just loads a
  kernel module, is left with no `port` field). 7701-7710 is reserved
  for the framework (push-manager 7701, push-catalog 7702, Browser
  Bridge's fixed Remote Script socket 7704). This makes port collisions
  between catalog hacks structurally impossible, so Push Manager's
  port-conflict banner/log warning (`portConflicts()`/`warnPortConflicts()`
  in `ui_tabs.go`) has been removed as dead weight. See
  `catalog/schema.md`.

### Fixed

- `install.sh`'s default (deploy pre-built binaries, no `--build`) failed on
  a fresh clone: push-manager and push-catalog binaries were gitignored and
  never shipped, so the installer died with
  `Binary '<name>' not found ... Run make first.` Both binaries are now
  committed to git alongside push-display's already-tracked `push_hook.so`,
  so `./scripts/install.sh` works out of the box with no Go or Docker
  toolchain installed. `--build` still rebuilds from source for developers.
  Rebuild and recommit these binaries on release.

## [0.1.9-alpha] - 2026-09-07

### Added

- Push Manager's menu bar now lists other installed hacks. Any hack that
  declares `web_ui` (`{"label", "path"}`) next to its `port` in its own
  `hack.json` gets a header link to its UI — no push-manager code per hack.
  This is the same field Push Hack Catalog already reads for its "Open"
  links, so a hack that works there needs no change.
- A hack can now own a **Shadow UI tab** the same way, by declaring
  `shadow_ui` (`{"label", "path"}`). push-manager polls
  `http://127.0.0.1:<port><path>` for a small JSON view (title, rows,
  cursor, soft-button labels) and POSTs every press back as `{cc, value}`.
  The hack owns all the state; push-manager only draws. Not a pixel
  protocol — a PNG per frame would cost an encode plus a decode 30 times a
  second on a device whose job is not stealing CPU from Live. Contract:
  push-manager's README, "Shadow UI tabs from other hacks".
- **Display → Tabs** settings page in Push Manager's web UI. One ordered
  list drives both navigations, with two switches per entry: **Shadow**
  (a tab on Push's screen) and **Web** (a link in the menu bar). Reorder
  with ↑/↓ — not drag-and-drop, since this page gets used on a phone next
  to the hardware. Saving applies to a running Shadow UI immediately, and a
  tab that survives the change keeps its state. Persisted to
  `<hackdir>/ui_tabs.json`. New routes `GET`/`POST /api/ui/tabs`.
- Push Hack Catalog always has a menu-bar entry in Push Manager. The built-in
  **Catalog** entry carries the link itself (core hack, fixed port 7702), so
  it no longer depends on the installed copy declaring `web_ui` — an older
  build, or one installed under a different id, still gets a link. It stays
  an ordinary entry: switchable and movable like any other.
- Port-conflict reporting. Two installed hacks declaring the same `port`
  means only one of them can be running, and anything pointing at that port
  reaches the wrong hack or nothing. push-manager now flags it: a banner on
  Display → Tabs naming the port and every hack claiming it, a note on each
  affected row, and one line in `push-manager.log` at startup. The menu bar
  renders one link per port, earliest in the user's order winning. Nothing is
  probed over the network — the `hack.json` files say enough, and a liveness
  poller would be a running cost for a problem you fix once.
- Push Hack Catalog shows who maintains each hack and which repo it installs
  from: `github_repo` on the web cards (linked to `homepage`), and on the
  Shadow UI's CATALOG tab as the selected hack's breadcrumb. The author is
  dropped when it is just the repo owner again, so the common case reads as
  one thing rather than the same name twice.

### Changed

- Shadow UI tab positions are no longer hardcoded. A tab's top-strip button
  is its position in the user's resolved list, so tabs can be reordered or
  switched off — including the built-in ones. `browsePanelIdx` is gone; the
  Shift+Set chord looks the Browse tab up by id and does nothing if the user
  switched it off.
- `GET /api/hacks/installed` returns `[{id, name, port, web_ui?, shadow_ui?, enabled}]`
  instead of a bare array of ids. Breaking for anything that consumed the old
  shape; in-repo the only caller was Push Manager's own `app.js`.
- Push Manager's hardcoded `Catalog` header link is gone. The link is now
  built from push-catalog's own `hack.json`, like every other hack's.

### Fixed

- A hack disabled through Push Hack Catalog (service stopped, boot-autostart
  removed, files kept) no longer leaves a dead `web_ui` link in Push
  Manager's menu bar or a `shadow_ui` tab that never answers. Push Manager
  now checks the same boot-autostart signal Push Hack Catalog itself uses to
  report a hack as enabled/disabled, and drops a disabled hack's nav entry
  entirely; re-enabling it restores the entry with its saved order/switches.
  It also stops counting a disabled hack as a port claimant in the
  port-conflict scan.

## [0.1.8-alpha] - 2026-09-06

### Added

- Shadow UI's CATALOG tab gains an Enable/Disable soft-button (Bot3), matching
  the web UI's per-hack toggle — posts `/api/enable`/`/api/disable` for the
  selected hack. An installed-but-disabled hack now also shows a `[disabled]`
  tag in the on-device list.

### Fixed

- Shadow UI's CATALOG tab no longer shows every hack as not-installed. The
  0.1.7-alpha change to `/api/installed` (bare id list to `{id, enabled}`
  objects) broke `catalog_panel.go`'s decoder, which still expected a
  `[]string` and failed silently, leaving the installed set empty — so no
  hack ever rendered green or offered Remove/Update on-device, even though
  the web UI (already reading the object shape) was unaffected.

## [0.1.7-alpha] - 2026-09-06

### Added

- Push Hack Catalog gains Enable/Disable per installed hack: `POST
  /api/disable`/`/api/enable` stop+remove (or re-add+restart) boot-autostart
  while keeping the installed files and config, for saving CPU/RAM on a
  hack you're not using right now without a full remove+reinstall.
  `/api/installed` now reports `{id, enabled}` instead of a bare id list,
  determined by the hack's `/etc/rc*.d` boot-autostart link (number-agnostic
  glob — real hardware uses Debian-style `update-rc.d`, which picked `S20`,
  not the `S99` this script's own manual-symlink fallback assumes) rather
  than a running-process check: `push-display`'s own "service" patches
  `push3`'s init.d and exits, so it never has a pidfile to check, by
  design — found live, it reported "disabled" unconditionally under an
  earlier version of this check. Disabling any of the three base hacks
  (`push-manager`/`push-display`/`push-catalog`) is refused outright —
  also found live: disabling `push-catalog` from its own web UI kills the
  server the request came in on before it can respond, and recovery
  needed SSH, not something a phone-only user has.
- `catalog/catalog.json` gains entries for `push-audio-loopback` and
  `push-braids`, both now installable via Push Hack Catalog from their
  own repos:
  [federico-pepe/push-hack-audio-loopback](https://github.com/federico-pepe/push-hack-audio-loopback),
  [federico-pepe/push-hack-braids](https://github.com/federico-pepe/push-hack-braids)
  (renamed from `push-braids-host` when split out). `push-braids`
  declares `push-audio-loopback` as a `requires`, and both are listed as
  "(alpha)" — newer, less battle-tested than the rest of the catalog.
  `hacks/push-audio-loopback/` and `hacks/push-braids-host/` are removed
  from this monorepo — same as keyboard-visualizer/automation/browser-bridge
  before them; development now happens in the split repos directly, whose
  own history covers persistence, the on-screen I/O picker, and the DSP
  host itself.
- `core/alsapcm`: enumerates ALSA sound cards (`/proc/asound/cards`) and
  their playback-capable PCM devices, for hacks that let a user pick an
  audio output device.

### Fixed

- `push-catalog`'s `install_one` reported `"ok": false` on the HTTP API for
  a completely successful install whenever the hack had no `post_install`
  message — a `[ -n "$post_install" ] && info ...` test as the function's
  last statement, with no `post_install` set, made that test's own exit
  status (1) become the function's return value. Found live via a real
  install.

## [0.1.6-alpha] - 2026-08-30

### Added

- `push-catalog` supports non-service hacks via two new optional `hack.json`
  fields: `install_path` (copies the tarball's `remote-script/` payload
  there instead of `hacks/<id>/`, for hacks that don't fit the
  binary+service model, e.g. an Ableton Live Remote Script) and
  `post_install` (a one-time-setup hint surfaced in the install log — the
  daemon never drives Live's own UI). `push-catalog remove` now cleans up
  `install_path` too. See `catalog/schema.md`'s "Non-service hacks" section.
- `hack.json` gains an optional `web_ui` field (`{"label", "path"}`). Push
  Hack Catalog's own web UI reads it off an installed hack's `hack.json`
  (`push-catalog.sh`'s `catalog` op, alongside `installed_version`/`port`)
  and shows an "Open" link straight to that hack's UI — e.g. Automation and
  Keyboard Visualizer are now reachable with one tap from the same place
  you installed them, no need to know or type their port.
- Push Manager's web UI hides the preset Browser button when its
  dependency (`browser-bridge`) isn't installed (`GET
  /api/hacks/installed`), and the on-device Shadow UI does the same for its
  own Browse tab. Both are driven by one data-driven table
  (`ui_shadow.go`'s `panelDefs`, pairing each built-in Shadow UI tab with
  the hack id it depends on) rather than a hardcoded special case, so a
  future optional built-in tab gets the same install-gating for free — and
  both take effect live, without a push-manager restart, when the hack is
  installed/removed via the catalog.
- Push Manager's header carries a static Catalog link (port 7702 is
  hardcoded — push-catalog is a core hack, always installed alongside
  push-manager).
- Push Hack Catalog's web UI: catalog cards render in a 3-column
  responsive grid instead of a single stacked column, and Install/Update/
  Remove's shell output opens in a popup modal instead of a persistent log
  pane at the bottom of the page.

### Changed

- `browser-bridge` moved out of this monorepo into its own repo,
  [federico-pepe/push-hack-browser-bridge](https://github.com/federico-pepe/push-hack-browser-bridge),
  installable via Push Hack Catalog like Automation and Keyboard
  Visualizer — the framework's core install is now exactly three hacks
  (Push Manager, Push Display, Push Hack Catalog); everything else is
  optional.
- `stats.go`'s CPU breakdown (`watchedProcs`) now includes every currently
  installed hack with a binary, read live off each `hack.json`, instead of
  a hardcoded four-entry list (Ableton Index, Live, Push3, push-manager)
  that silently missed every hack split out of the monorepo (automation,
  keyboard-visualizer, push-catalog).

### Fixed

- Push Hack Catalog's output modal was visible on page load and couldn't
  be dismissed — `.modal-backdrop { display:flex }` (an author rule) beat
  the browser's built-in `[hidden] { display:none }` (a same-specificity
  user-agent rule always loses to an author rule). Added an explicit
  `.modal-backdrop[hidden] { display:none }` override.

## [0.1.5-alpha] - 2026-08-29

### Added

- `push-catalog install` now resolves a hack's `requires` before installing
  it: any required id that's itself a catalog entry and isn't installed yet
  is installed first (recursively); anything else named (the framework's
  own `push-manager`/`push-display`/`push-catalog`, or a hack not yet in
  the catalog) just gets a logged warning, since the daemon has nothing it
  could fetch for those.

### Changed

- `automation` moved out of this monorepo into its own repo,
  [`federico-pepe/push-hack-automation`](https://github.com/federico-pepe/push-hack-automation),
  now installed via Push Hack Catalog like Keyboard Visualizer. History
  preserved via `git subtree split`. Depends on `core` as a real tagged Go
  module (`core/v0.1.0`) instead of a relative `replace`. Port unchanged
  (7703).
- `catalog/catalog.json`: dropped `push-manager`/`push-display` from
  every entry's `requires` — they're the framework's own base install,
  assumed present, not something the catalog can install anyway. Added an
  `automation` entry (no `requires`). `random-preset` keeps `requires:
  ["browser-bridge"]` (a genuine catalog-to-catalog dependency).
- CLAUDE.md/README.md no longer describe hacks that live in their own
  repos (Automation, Keyboard Visualizer) — `catalog/catalog.json` is now
  the source of truth for what's installable and where its docs live.
- Push-manager OSD (intercept ON/OFF, browser-open chord) shown for 750ms
  instead of 2s — faster to dismiss.

## [0.1.4-alpha] - 2026-08-29

### Added

- `push-catalog` (renamed from `push-catalogue`, see below) can now detect
  when an installed hack is out of date: `/api/catalog` gains
  `installed_version` (read from the hack's locally installed `hack.json`)
  and `update_available` (true when it differs from the catalog's live
  `version`). The web UI shows an "update available" tag and swaps the
  Install button for Update; push-manager's on-device `CATALOG` tab shows an
  `[update: vX]` row and relabels its INSTALL soft-button to Update. Update
  reuses the existing install path (re-extract + restart the service) —
  no new command.

### Changed

- Renamed `push-catalogue` → `push-catalog` throughout (hack id, binary,
  service name `push-hack-catalog`, directory `hacks/push-catalog/`, the
  top-level `catalogue/` folder → `catalog/`, env vars
  `PUSH_CATALOGUE_REGISTRY`/`PUSH_CATALOGUE_LIB` →
  `PUSH_CATALOG_REGISTRY`/`PUSH_CATALOG_LIB`, web UI title "Push Hack
  Catalog"). Fixes the spelling; breaks any unit that already has
  `push-catalogue` installed — reinstall via `install.sh` or the old
  binary's own catalog UI pointed at the new registry URL.

## [0.1.3-alpha] - 2026-08-28

### Fixed

- `push-catalogue install` left the installed hack's directory owned by
  whatever uid/gid was baked into its release tarball (e.g. a CI runner's
  own uid) instead of `ableton:users` — `tar` run as root restores original
  ownership from the archive rather than defaulting to the current user.
  `uninstall.sh --purge` runs as the non-root `ableton` account (the Push
  has no sudo) and couldn't delete those directories. Now chowns the
  extracted hack dir to match `hacks/`'s own owner right after extraction,
  same convention push-manager's own runtime file writes already follow.
- push-manager's Shadow UI `CATALOG` tab (`catalogue_panel.go`) drew boxes
  in place of several characters — em dashes, an ellipsis, arrows/bullets in
  the bottom-strip hint — since `core/gfx/text` only has ASCII glyphs.
  Replaced with plain ASCII.

## [0.1.2-alpha] - 2026-08-28

### Added

- `push-catalogue` (`hacks/push-catalogue/`, formerly `push-store`):
  on-device homebrew-style installer (port 7702) for community hacks,
  browsable and installable from a phone or from push-manager's own Shadow
  UI (new `CATALOG` tab, `src/catalogue_panel.go`). Catalog lives at
  `catalogue/catalog.json`; each hack is an independent GitHub repo that
  publishes its own `release.json` + release tarball — the daemon always
  resolves the latest release live, no central hash-pinning. `GET
  /api/catalog` and the web UI also show each hack's author, live version,
  and last-updated date (from that hack's own `release.json`). See
  `catalogue/ARCHITECTURE.md` and `catalogue/PUBLISHING.md`.

### Changed

- `keyboard-visualizer` moved out of this repo to its own
  `federico-pepe/push-hack-keyboard-visualizer`, as the first hack
  published through the new push-catalogue model. History preserved via
  `git subtree split`. Depends on `core` as a real tagged Go module
  (`core/v0.1.0`) instead of a relative `replace`. Port moved 7702 → 7705
  to make room for push-catalogue at 7702 (next after push-manager).
- Ports: 7701 = push-manager, 7702 = push-catalogue, 7703 = automation,
  7704 = browser-bridge, 7705 = keyboard-visualizer (external repo).
- Renamed `push-store` → `push-catalogue` throughout (hack id, binary,
  directory, script, `PUSH_STORE_REGISTRY` → `PUSH_CATALOGUE_REGISTRY`,
  web UI title "Push Hack Catalogue").

### Fixed

- `push-catalogue`'s `--self-test` fixture path was one directory too
  shallow and always failed; also extended to exercise the release-fetch +
  tarball-extract path and the new catalog-enrichment op, not just catalog
  parsing.
- `push-catalogue`'s web UI: a hack's `requires` list rendered unescaped,
  a stored-XSS gap if a malicious catalog entry were ever merged.
- `push-catalogue`'s generated init.d service used `start-stop-daemon -b`,
  which silently drops the invoking shell's log redirection once it
  detaches on this device's busybox — a store-installed hack ran correctly
  but wrote nothing to its log file. Switched to the same `nice`-backgrounded
  pattern the framework's own `install.sh` template already uses. Found via
  an on-device install, not by reading the code.
- keyboard-visualizer's first GitHub Actions release (v0.1.0) built cgo-enabled
  and dynamically linked against the CI runner's glibc — Go only disables cgo
  automatically when cross-compiling to a *different* OS/arch than the build
  host, so a linux/amd64 runner building for linux/amd64 doesn't get that for
  free. Binary built cleanly but couldn't even exec on Push 3. Fixed with
  explicit `CGO_ENABLED=0`; documented in `catalogue/PUBLISHING.md` so future
  hack authors don't hit the same trap.

## [0.1.0-alpha] - 2026-08-26

Retroactive baseline: this is the first tagged release, covering everything
from the initial commit (2026-07-29) through the point semantic versioning
was introduced. Dates below are per-change, not per-release — there was no
prior tag to diff against.

### Added

- `keyboard-visualizer`: a Live-sourced piano keyboard hack rendered on
  Push's screen, plus a mobile web view with chord detection. Documents
  and detects its `push-manager`/`push-display` dependency.
- `core/`: extracted as a shared Go module so both this repo and
  `push-tethered-app` reuse it via a `go.mod` `replace` instead of a fork —
  `push3` (button map, LED palette, geometry, encoder math), `gfx`/`gfx/text`
  (drawing + font rendering), `display` codec, `httpx`, `hackcfg`, `sse`
  (generic broker for automation and keyboard-visualizer), `pmclient`
  (push-manager's display/tempo HTTP API), and `alsaseq` (read loop, output
  path, port enumeration, boot-settle wait).
- `core/gfx/widgets`: a shared, Shadow-UI-style component framework —
  `KVRow`, `ListView`/`RenderList`, `SoftButton` (with `.Group` and a visual
  grouping cue), `DrawPadGrid`, `DrawKnob`/`DrawKnobFull`/`DrawKnobArc`
  (plus `Knob.Color`, `Knob.Bipolar`, `Knob.ValueScale`), `DrawFader`,
  `DrawEnvelope`, `DrawMeterV`, `DrawListCols`/`DrawScrollbarH`, and
  `DrawStatusBar`. All four existing panels (Stats, Midi, File, Browser)
  were migrated onto it, replacing ad hoc per-panel drawing and
  string-matching. `core/gfx/layout` adds the 8-column grid and
  top/bottom bar content rect the design system lays out against.
  Decisions recorded as they were made in `DESIGN.md`.
- Typography: opt-in outline fonts (`text.NewFace`/`DrawWith`/`WidthWith`)
  and integer nearest-neighbor upscaling (`text.DrawScaled`/`WidthScaled`)
  alongside the original bitmap face; the basic/styled fonts were replaced
  with Tamzen (bitmap-style default) and Helvetica Neue (opt-in styled
  weights), and a Push LED palette RGBA lookup was added alongside.
- `push-manager`: a USB Input checkbox to load/unload the `usbhid` kernel
  module on demand.
- `push3-internals`: research notes from GPL source review and live SSH
  sessions on Push 3's USB architecture, including IPC socket findings.

### Fixed

- `push3.NamedColors` — every entry in the table was wrong; corrected
  against the real device.
- Push 3's touch-sensor map corrected; the jog wheel is now recognized by
  `IsEncoderCC`.
- `gfx/text` truncation now marks a cut with `"..."` instead of U+2026 —
  the bitmap face has no glyph for it and was drawing a missing-glyph box.
- `gfx/text` Face access is now serialized (`faceMu`) — concurrent renders
  from more than one caller could corrupt the shared rasterizer's internal
  buffers and crash.
- `core/display/shm.go` restricted to a `linux` build tag; display geometry
  moved to `core/display` and stale CW/CCW comments fixed.
- `install.sh` no longer depends on `jq`/`python` (pure-bash JSON handling);
  `python3` detection fixed on Windows.
- `ensureMidiFilt` no longer caches a permanent-failure result forever;
  remaining tracked `build/` binaries untracked.

### Changed

- Shadow UI and keyboard-visualizer render loops bumped to ~30fps.
- The under-screen soft-button strip widened to all 8 buttons.
- Design system visual polish: `DrawArc`/`drawLine` anti-aliased by
  default, knob stroke thickened, and widget colors resolved through
  `push3.Palette`/`ColorForIndex` (`Theme`/`groupColors`) instead of raw
  RGB literals — the same palette-invariant `push-tethered-app` later
  adopted for its own design system.

[Unreleased]: https://github.com/federico-pepe/ableton-push-hack/compare/v0.1.0-alpha...HEAD
[0.1.0-alpha]: https://github.com/federico-pepe/ableton-push-hack/releases/tag/v0.1.0-alpha

# Run Linux VST3 plugins on Push 3

Live on Push 3 can load Linux VST3 plugins itself. You do not need a hack,
a virtual sound card, or MIDI routing. Tested on 2026-10-03 with Surge XT on
AbletonOS v3.23 (Live 12.4.15b5). The plugin loaded, and the pads played it
through the normal Push audio path.

Push's own browser does not show VST3 plugins. Push Manager does. After you
turn on VST3 scanning, the **PLUGINS** tab of the Shadow UI and the **Plugins**
list of the web Browser show each scanned plugin and its presets. You load them
from there, with no SSH. You can also load a plugin from a saved preset file
(`.adg`) in Push's own browser. This page explains both ways.

> **Warning:** Scanning changes Live's `Preferences.cfg` and restarts Live. The
> Live set is lost, so save it first. Push Manager makes a backup of the file
> before it changes it. The steps below never write to `/opt`, `/boot`, or `/etc`.

A hack can also bring its own sound engines into Live as VST3 devices,
without a third-party plugin: see [Live devices from hacks](live-devices.md).

The fast path:

1. Copy the plugin to `/data/.vst3` ([step 2](#2-copy-the-plugin)).
2. Turn on VST3 scanning in Push Manager ([step 3](#3-turn-on-vst3-scanning)).
3. Copy `.vstpreset` files to the User Library, if you have them
   ([Plugin presets](#plugin-presets-vstpreset)).
4. Select a track, then load the plugin or a preset from Push Manager
   ([step 6](#6-load-it-on-push)).

## What works and what is not tested

| Item | Status |
|------|--------|
| Linux VST3 instrument scanned and loaded | Works (Surge XT) |
| Plugin plays from the pads | Works |
| Preset made on a Mac, copied to Push | Works |
| `.vstpreset` in the User Library, loaded through PushHack | Works (Surge XT) |
| Preset made by `make-vst3-preset.py` (no Mac) | Written, **not yet confirmed on the device** |
| Parameters on the encoders, from a preset with a saved map (`.adg` made on a Mac) | Works |
| Parameters on the encoders without a saved map | Does not work. Same on a Mac. `-_PluginAutoPopulateThreshold=16` did not help. |
| Parameter list read from the plugin (`--list-params`) | Works on Push (Surge XT, 2855 parameters; IDs match the Mac file) |
| Parameter map written by `make-vst3-preset.py --params` | Same XML as the Mac file, **not yet confirmed on the device** |
| CPU load while playing | Not measured. Idle Push uses about 13% (Live) and 6% (Push3). |
| VST3 effects | Airwindows effects load and run on an audio track. Dragonfly Reverb scans. `make-vst3-preset.py` makes instruments only. |
| VST2 (`.so` files) | Does not work with the system-paths flag. See below. |

## Tested plugins

| Plugin | Result on Push |
|--------|----------------|
| Surge XT 1.4 (instrument) | Scans, loads, plays, presets and encoder map work |
| Dragonfly Reverb 3.2.10 (Early Reflections, Hall, Plate, Room; effects) | All four scan and are listed. Load them on an **audio** track. |
| Dexed 1.0.1 (instrument) | The official Linux download does **not** load: it needs glibc 2.38 and Push has 2.35. Built from source on Ubuntu 22.04 it scans and is listed. |
| JE8086 2.2.25 by The Usual Suspects (JP-8000 emulation, instrument) | Scans, loads and plays once its firmware is in the right folder. See [Plugins that need data files](#plugins-that-need-data-files). Factory performances load as presets. |
| Airwindows effects (all 532; effects, audio) | All scan and are listed. OrbitKick, TapeDelay2 and VerbSevens load, run and sound right. See [Airwindows effects as VST3](#airwindows-effects-as-vst3). |
| Diva 1.4.8 by u-he (instrument) | Scans, loads and plays once its license file is in place. See [Diva (u-he)](#diva-u-he). |
| Shrub (Linux x86_64 download) | Does **not** load. It needs glibc 2.38. The scanner log says `version 'GLIBC_2.38' not found`. No older build and no source were available, so it cannot be fixed. |

Rule of thumb: use a plugin built on Ubuntu 22.04 (glibc 2.35) or older. The
error in `PluginScanner.txt` for a build that is too new is
`version 'GLIBC_2.38' not found`. If a plugin has no Linux x86_64 `.vst3`, or
its build is too new, build it yourself. See
[Build a plugin from source](#build-a-plugin-from-source-docker).

An update of Live or of AbletonOS does not change this. Push has glibc 2.35 on
AbletonOS v4.2 with Live 13.0b25 (checked 2026-11-14). To read the version on
your Push, run `ssh root@push.local '/lib/libc.so.6 | head -1'`.

Before you copy a plugin, look at the highest glibc version that it needs. On a
Linux computer or in a container, run:

```bash
objdump -T Plugin.vst3/Contents/x86_64-linux/Plugin.so \
  | grep -o 'GLIBC_[0-9.]*' | sort -uV | tail -1
```

The result must be 2.35 or lower. Push has no `ldd` and no `objdump`.

## How it works

1. Live scans these folders for `.vst3` bundles: `~/.vst3`, `/usr/lib/vst3`,
   and `/usr/local/lib/vst3`. On Push, `~` for the `ableton` user is `/data`,
   so use `/data/.vst3`.
2. Scanning is **off** in Push's stock `Preferences.cfg`. The `Vst3Preferences`
   block has a flag, `AreSystemPathsEnabled`, set to 0. Live then runs
   `PluginManager: Scan start` and `Scan end` with nothing between them.
3. After you set the flag to 1, the scanner process loads each plugin and
   records it in `/data/.local/share/Ableton/Live Database/Live-plugins-1.db`.
   The scanner log is `PluginScanner.txt` in the Live config folder.
4. Push's own browser does not list plugins. A saved `.adg` that names the plugin
   still loads, because Live finds the plugin by its class ID.
5. Push Manager asks the PushHack Remote Script for the list of scanned plugins
   and their `.vstpreset` files. It shows them in the PLUGINS tab and in the web
   Browser, and it loads the one you choose on the selected track. The PushHack
   Remote Script must run. The System tab shows if it does.

## Steps

You need SSH access as `root@push.local`, and Push must be idle.

### 1. Check that the plugin fits

The plugin must be a Linux x86_64 `.vst3`. The system on Push has glibc 2.35
and these libraries: libstdc++, libfreetype, libfontconfig, libX11 and
related X11 libraries. A plugin that needs a newer glibc or a library that is
not on Push will fail to scan. There is no package manager on Push.

### 2. Copy the plugin

```bash
ssh root@push.local 'mkdir -p /data/.vst3 && chown ableton:users /data/.vst3'
scp -r "Surge XT.vst3" root@push.local:/data/.vst3/
ssh root@push.local 'chown -R ableton:users /data/.vst3'
```

### 3. Turn on VST3 scanning

The easy way: open the **System** tab of Push Manager and press **Turn on** in the **VST3 PLUGINS** card, or press button 8 (the last button under the screen) in the PLUGINS tab of the Shadow UI and press it again to confirm. Both do the steps below and restart the stack. The Live set is lost. To do it by hand, use the commands that follow.

Live reads the flag only at start, and a change to the file while Live runs has no effect (tested 2026-11-09). So stop the Push stack first, change the file, and start the stack again. In two tests Live did not write its own value back to the file when the stack stopped.

```bash
ssh root@push.local 'mkdir -p /data/push-hack/backup'
ssh root@push.local 'python3 - <<EOF
import glob, os, shutil
p = max(glob.glob("/data/.config/Ableton/Live */Preferences.cfg"), key=os.path.getmtime)
shutil.copy2(p, "/data/push-hack/backup/Preferences.cfg.bak")
os.system("/etc/init.d/push3 stop"); 
d = bytearray(open(p, "rb").read())
k = b"\x0fVst3Preferences"
o = d.rfind(k) + len(k)
assert d[o:o+4] == bytes([4,0,0,0]) and d[o+4] == 0, "unexpected layout"
d[o+4] = 1
open(p, "wb").write(d)
print("patched", p)
EOF'
ssh root@push.local '/etc/init.d/push3 start'
```

The byte after `Vst3Preferences` plus a 4-byte count is
`AreSystemPathsEnabled`. The script stops if the bytes are not what it
expects.

To undo this, stop the stack, copy the backup over `Preferences.cfg`, remove
`/data/.vst3`, and start the stack.

### 4. Check the scan

After about 30 seconds, look for the plugin in the PLUGINS tab of the Shadow UI
or in the **Plugins** list of the web Browser. To read the scanner log, use the
file of the newest Live version:

```bash
ssh root@push.local 'grep -A8 "VST3: found" "$(ls -d /data/.config/Ableton/Live*/ | tail -1)PluginScanner.txt"'
```

The `ls` sort is by name, so it can pick the wrong folder when a beta and a
release exist side by side. If the log has no match, list the folders with
`ls /data/.config/Ableton/` and give the folder name by hand.

You should see a line such as `VST3: found: Surge XT` with a `device-class-id`.
The `device-class-id` is the plugin's class ID. A scan failure appears as
`VST3: not a plugin` or `Failed to load`.

### 5. Make a preset

Skip this step if you load plugins from Push Manager. You need an `.adg` only to
load a plugin from Push's own browser. Push's browser cannot list the plugin, so
you make a preset file for it. Use either way.

**Without a Mac (script):**

```bash
./scripts/VST/make-vst3-preset.py --from-device push.local --install
```

The script reads each scanned VST3 instrument from Live's plugin database,
writes one `.adg` for each, and copies them to
`/data/Music/Ableton/User Library/Presets/Instruments/VST3/`. If you know the
class ID, you can skip the device:

```bash
./scripts/VST/make-vst3-preset.py --name "Surge XT" \
    --uid abcdef01-9182-faeb-566d-624153675854
```

The preset has no saved patch. The plugin starts with its own default sound.

**With a Mac:** Install the same plugin on the Mac. Put it on an empty MIDI
track and click the save icon in the device title bar. Copy the `.adg` to the
User Library on Push. This saves the plugin's current patch too.

### 6. Load it on Push

Select the track first. A load always goes to the selected track. Use an audio
track for an effect and a MIDI track for an instrument.

**From Push Manager (no SSH):** see [Plugin presets](#plugin-presets-vstpreset)
for the PLUGINS tab and the web Browser.

**From Push's own browser:** open the Browser on Push, go to User Library, then
Presets, then Instruments, and load the `.adg` preset on a MIDI track.

### Optional: map parameters to the encoders

A plugin loaded without a saved map shows no parameters on Push's encoders.
`-_PluginAutoPopulateThreshold=16` in `/data/settings/Options.txt` did not
change this. Live accepts the line, but it had no effect in our test.

A preset that holds a parameter map works. The map is a list of VST3
parameter IDs in the preset's `ParameterSettings` element. Push shows them in
this order, 8 per page.

1. On a Mac, load the plugin and open Configure in the device title bar.
   Click the parameters you want. Save the device as an `.adg`.
2. Copy the `.adg` to Push, as in step 5.

To make the map without a Mac, list the plugin's parameters and pick some.
The script loads the plugin on Push, reads its parameter list, and prints it.
It never opens audio and never shows a window.

```bash
./scripts/VST/make-vst3-preset.py --from-device push.local --name "Surge XT" \
    --list-params --filter cutoff
```

Then write the preset. Give each parameter as an ID or as its exact title
(case does not matter). Push shows them in this order, 8 per page:

```bash
./scripts/VST/make-vst3-preset.py --from-device push.local --name "Surge XT" --install \
    --params "A Filter 1 Cutoff,A Filter 1 Resonance,A Osc 1 Pitch"
```

Parameters that are a list of choices (`list` in the output) are written as
`PluginEnumParameter`. All others are `PluginFloatParameter`. Add `:enum` to
an ID to force the list type. Without Push, give IDs and `--uid` by hand and
no titles.

## The preset file

An `.adg` is gzip-compressed XML. The plugin is a `Vst3Preset` element
inside an instrument rack:

- `Uid` has `Fields.0` to `Fields.3`. These are the class ID's 16 bytes, read
  as four big-endian signed 32-bit integers. For
  `abcdef01-9182-faeb-566d-624153675854`, `Fields.0` is `0xABCDEF01`, which is
  `-1412567295`.
- `DeviceType` is `1` for an instrument.
- `Name` is the display name.
- `ProcessorState` is the saved patch. The generated preset leaves it empty.
- `ParameterSettings` is the encoder map. It has one `PluginParameterSettings`
  per parameter, with `Index`, `VisualIndex` and `ParameterId`.
- The file reference has a Mac path when saved on a Mac. Push ignores it.

The template is `scripts/VST/templates/vst3-instrument.adg.xml`. The schema is
in `/opt/push3/products/live/Live/AppLive/Resources/Schema/` on Push
(`Vst3PluginInfo`, `Vst3Preset`, `PluginDevice`).

## Airwindows effects as VST3

Airwindows publishes its Linux plugins only as VST2 (`.so`), which Push does not
load. Its only official VST3 is "Airwindows Consolidated", one plugin with a screen
that Push cannot show. So we build one VST3 for each effect.

Tested on 2026-11-01 (AbletonOS v3.23, Live 12.4.15b7). The build project is
outside this repository: `~/Developer/airwindows-vst3` (README.md and CLAUDE.md
there). How it works:

- A small stand-in for Steinberg's VST2 `audioeffectx.h` lets the Airwindows code
  compile unchanged. One generic VST3 wrapper (VST3 SDK 3.8.0, MIT licence) runs
  each effect. Parameters are the Airwindows parameters, 0 to 1.
- The build runs in an Ubuntu 22.04 container. The result needs glibc 2.34 or lower
  (Push has 2.35). The fast build is a cross build on an arm64 container: all 532
  effects build in about 2.5 minutes. An emulated x86 build gives the same result but is much
  slower.
- **Check before you install.** Steinberg's `validator` passes 532 of 532 effects
  (47 tests each). It found one bug in our wrapper (the processor did not name its
  controller class). An AddressSanitizer run found one upstream bug that matters:
  `X2Buss` writes past its arrays above 352.8 kHz. Four Console effects
  (`ConsoleHChannel`, `ConsoleHPre`, `ConsoleX2Channel`, `ConsoleX2Pre`) read
  index -1 of an array, `PunchyGuitar` can use more poles than its arrays hold, and
  `Ditherbox` reads a flag that is never set. We patched all six in our build
  (the Airwindows source is not changed), and they pass the same check and the
  validator.

Install:

```bash
cd out-all && tar -cf - Reverb.vst3 Tape.vst3 | ssh root@push.local \
    'cd /data/.vst3 && tar -xf - && chown -R ableton:users /data/.vst3'
```

One `tar` stream is more reliable than many `scp` calls (one `scp` of a 22 MB plugin
dropped the connection once). Then stop and start the Push stack. On our Push a
plain `/etc/init.d/push3 restart` did not restart Live; use `stop`, a pause, then
`start`. Live scans at start.

What we installed: first 161 effects from the Airwindopedia categories Ambience,
Amp Sims, Distortion, Effects, Lo-Fi, Reverb and Tape, then the other 371 (all 532).
They appear in `PluginScanner.txt` as `device:vst3:audiofx` with no error, and Live
ran without a crash. Live scans 50 plugins and restarts the scanner, so the full
scan took 8 passes, about 15 seconds. Load an effect on an **audio** track. Push shows no
parameters on the encoders without a saved parameter map (see above).

Checked by ear on a Push: a sample of effects from many categories, with normal Live CPU.
Not tested: `.adg` presets with a parameter map for Airwindows effects.

## Build a plugin from source (Docker)

Many plugins ship no Linux `.vst3`, or ship one built on a new distribution.
You can build it in an Ubuntu 22.04 container. Its glibc is 2.35, the same as
Push, so the result loads. You need Docker. On an Apple Silicon Mac the
container runs as x86_64 under emulation (`--platform linux/amd64`). This is
slow: the Dexed build below took more than 20 minutes.

We tested this recipe with **Dexed 1.0.1**. Other plugins need other
packages and a different target name, so treat it as a starting point.

1. Save this as `build.sh`. Change `REPO`, `TAG` and `TARGET` for your plugin.
   JUCE plugins use the CMake target `<Name>_VST3`.

   ```bash
   set -eo pipefail
   export DEBIAN_FRONTEND=noninteractive
   REPO=https://github.com/asb2m10/dexed.git
   TAG=v1.0.1
   TARGET=Dexed_VST3
   BUNDLE=Dexed.vst3

   apt-get update -qq
   apt-get install -y -qq git cmake build-essential pkg-config \
     libasound2-dev libfreetype-dev libfontconfig1-dev libx11-dev \
     libxcursor-dev libxext-dev libxinerama-dev libxrandr-dev \
     libgl1-mesa-dev libjack-jackd2-dev libcurl4-openssl-dev ca-certificates
   git clone --depth 1 --branch "$TAG" --recurse-submodules \
     --shallow-submodules "$REPO" /src
   cd /src
   cmake -S . -B build -DCMAKE_BUILD_TYPE=Release
   # The link step can fail under a parallel build ("write jobserver: Bad
   # file descriptor"). The second, serial run only redoes the link.
   cmake --build build --target "$TARGET" -j4 || true
   cmake --build build --target "$TARGET" -j1
   cp -r "$(find build -type d -name "$BUNDLE" | head -1)" /out/
   ```

2. Run it:

   ```bash
   mkdir -p out
   docker run --rm --platform linux/amd64 \
     -v "$PWD/build.sh:/build.sh:ro" -v "$PWD/out:/out" \
     ubuntu:22.04 bash /build.sh
   ```

3. Check the result before you copy it. The highest `GLIBC_` version must be
   2.35 or lower:

   ```bash
   objdump -T out/Dexed.vst3/Contents/x86_64-linux/Dexed.so \
     | grep -o 'GLIBC_[0-9.]*' | sort -uV | tail -1
   ```

4. Copy the whole `.vst3` folder to Push and restart Live, as in
   [Steps](#steps), step 2.

Notes:

- The `.vst3` is a folder. The file inside it,
  `Contents/x86_64-linux/<Name>.so`, is the plugin. Copy the folder, not the
  `.so`.
- The packages in step 1 are the ones JUCE needs. The JACK header
  (`libjack-jackd2-dev`) is only for compiling. The Dexed binary does not link
  against JACK.
- A plugin whose code has no Linux build at all (a Windows-only or Mac-only
  plugin) cannot be built this way.
- Check the plugin's licence before you copy a build you made to other people.

## Plugins that need data files

Some plugins need files that are not in the `.vst3`, such as a ROM or samples.
Live runs as the `ableton` user, whose home is `/data`. So a path that a
plugin's guide gives as `~/.local/share/...` is `/data/.local/share/...` on
Push. Push also has a case-sensitive file system, so the folder name must match
exactly what the plugin uses.

Tested with **JE8086**, a JP-8000 emulation. It makes no sound without the
firmware that you get from Roland (the JP-8000 update files,
`_00001.mid` to `_00008.mid`). The firmware is not part of this project and
must not be committed to the repository. Steps:

1. Copy `JE8086.vst3` to `/data/.vst3/` and restart Live, as in [Steps](#steps).
2. Load JE8086 once. The plugin creates
   `/data/.local/share/The Usual Suspects/JE8086/` with a `roms` folder.
3. Copy the 8 firmware files into that `roms` folder.
4. Load JE8086 again on a fresh track. The plugin reads the ROM only when it
   starts, so an instance that was loaded before you copied the files stays silent.

The plugin's guide names the folder `je8086` in lower case. On Linux the plugin
really uses `JE8086`. Files in the lower-case folder were ignored and the plugin
was silent. If a plugin is silent, look at the folders it created under
`/data/.local/share/` and `/data/.config/` to see the exact names it uses.

## Plugin presets (`.vstpreset`)

A `.vstpreset` file holds one patch for one plugin. The file starts with the
text `VST3`, a version number, and the plugin's class ID as 32 hex digits. This
ID says which plugin the file belongs to. Live reads it and lists the preset
under that plugin.

### Where to put the files

Copy the files into the **User Library** on Push:
`/data/Music/Ableton/User Library/`. Live indexes them in about 40 seconds with
no restart. Use a folder of your own, for example
`/data/Music/Ableton/User Library/Surge XT Factory/`. A folder keeps the files
apart from Live's own presets. Live finds the files in sub-folders too.

```bash
scp -r "My Presets" root@push.local:"/data/Music/Ableton/User Library/"
ssh root@push.local 'chown -R ableton:users "/data/Music/Ableton/User Library/My Presets"'
```

- Live must scan the plugin that the preset belongs to. Turn on VST3 scanning
  first. A preset for a plugin that Live does not scan does not load.
- The name of the file is the name of the preset in Push Manager. Two presets
  of one plugin must have different names, because Push Manager finds a preset
  by name. A script that makes many files can use `<Category> - <Patch>`.
- A file in `~/.vst3/presets/<Vendor>/<Plugin>/` was **not** indexed in our test.
  Use the User Library.
- You can make a `.vstpreset` in Live on a Mac (save the plugin's preset from
  the device). Some plugins can also export one. For a plugin that cannot, see
  [Presets for another plugin](#presets-for-another-plugin).

### Load a preset from Push Manager

Push's own browser does not list plugins, so it does not show the preset
either. Push Manager does. Select a track first. The plugin and its preset load
on the selected track.

**Shadow UI (on the Push):** open the **PLUGINS** tab. A plugin that has presets
shows `(N presets)` after its name.

1. Move to the plugin. Press the jog wheel or D-pad right to open it. The first
   row is `(default patch)`. The presets follow it.
2. Move to a preset. Press the jog wheel or **Load** (button 1). The preset
   loads on the selected track.
3. Press **Back** (D-pad left or button 2) to return to the plugin list.

**Load** on a plugin in the list loads the default patch at once. A plugin with
no presets also loads when you press the jog wheel. Press **Refresh** (button 3)
about 40 seconds after you copy new files.

**Web (`http://push.local:7701`):** open the **Browser** tool. The **Plugins**
list is above the preset rows. Each plugin has **Load**, which loads the default
patch. A plugin that has presets also has a menu with **Load preset**. Type in
the search box to find a plugin by name.

**HTTP:** `POST /api/live/load` is for Live's own presets. For a plugin, call
`GET /api/live/plugins` for the list. The PushHack Remote Script loads one with
`browser.load_plugin`:

```
-> {"id":1,"ns":"browser","cmd":"list_plugins"}
-> {"id":2,"ns":"browser","cmd":"load_plugin","plugin":"Surge XT","preset":"Surge-Bass1"}
```

An empty or missing `preset` loads the default patch. The command returns when
Live has loaded the item, or with an error such as `not_found`. See
[pushhack-remote-script.md](pushhack-remote-script.md).

Tested on 2026-11-14 (AbletonOS v3.23, Live 12.4b17). Live listed all 1877
`.vstpreset` files in the User Library, in nested folders: Dexed 1052, Surge XT
633 and JE8086 192. `load_plugin` with the plugin `Surge XT` and the preset
`Basses - Attacky` loaded the preset on an empty MIDI track. We did not test the
PLUGINS tab and the web Browser steps on this unit.

### If a preset does not show

- The plugin must be in the list. If it is not, read the scanner log
  ([step 4](#4-check-the-scan)).
- The file must have the extension `.vstpreset`, and its class ID must match the
  plugin. A preset made for another plugin or another version can be listed
  under the wrong plugin or not at all.
- The PushHack Remote Script must run. The PLUGINS tab and the web list are
  empty without it.

## Plugin folders

With 100 plugins or more, the plugin list is long. Push Manager can group plugins in
folders, in the PLUGINS tab of the Shadow UI and in the web Browser. The folders are in
the file `/data/push-hack/plugin-folders.json`. The file format and the rules are in
`hacks/push-manager/README.md`, section "Plugin folders". A plugin that is in no
folder is grouped by its vendor, so the list works with no file.

To make a file for the Airwindows effects, use the generator. It reads the category
lines of `Airwindopedia.txt` and writes one folder for each category. It keeps the
order of the file, which lists the best effects first.

```bash
./scripts/VST/make-plugin-folders.py \
    --airwindopedia ~/Developer/airwindows/Airwindopedia.txt \
    --plugins-dir ~/Developer/airwindows/plugins/LinuxVST/src \
    --out resources/VST/Airwindows/plugin-folders.json
scp resources/VST/Airwindows/plugin-folders.json root@push.local:/data/push-hack/plugin-folders.json
ssh root@push.local 'chown ableton:users /data/push-hack/plugin-folders.json'
```

The file lists all 510 effect names in 22 categories. A folder with no installed
plugin is hidden, so you can install more effects later and the folders fill. Check
the destination first: `scp` replaces a file you already made. To add folders by hand,
use **Folder...** in the web Browser, or edit the file over SSH.

## Diva (u-he)

Diva 1.4.8 for Linux loads and plays on Push (glibc 2.28 at most). Tested on
2026-12-03.

- Run the plugin's `install.sh` on a computer, or copy by hand: the whole `Diva`
  folder to `/data/.u-he/Diva`, and a `.vst3` folder with the `.so` at
  `Contents/x86_64-linux/Diva.so` in `/data/.vst3`. Copy the `.so`, do not link it.
- The license is a plain text file with two lines: your name, then your serial.
  There is no newline at the end. Put it at
  `/data/.u-he/Diva/Support/com.u-he.Diva.user.txt`, owned by `ableton:users`.
  Without it, Diva plays as a demo (crackling). Load Diva on a new track after
  you copy the file: an open instance does not read it again.
- Where to get the file: the Linux plugin writes it when you enter the serial.
  Authorize Diva on a Linux computer and copy `~/.u-he/Diva/Support/com.u-he.Diva.user.txt`.
  These did **not** work on Push: the Mac file `com.u-he.Diva.plist` (in
  `/data/.u-he/` or in `Support/`), and the same two values as `KEY=value` lines
  (plain or base64). Push VST Installer writes this file too, but it did not
  run on our Mac.
- `scripts/VST/diva-h2p-to-vstpreset.py` converts `.h2p` patches. Diva keeps its
  state as the patch text with a `#pgm=<file>.h2p` first line, so the state is
  that line plus the unchanged `.h2p`. The script rebuilds a `.vstpreset` that
  Live saved, byte for byte, from its state. Class ID:
  `D39D5B69D6AF42FA1234567844695661`.

```bash
./scripts/VST/diva-h2p-to-vstpreset.py /Library/Audio/Presets/u-he/Diva \
    --out out-diva --install push.local
```

## Convert Surge XT patches (`.fxp`) to presets

Surge XT ships its factory patches as `.fxp` files. Push can load a
`.vstpreset`, so `scripts/VST/surge-fxp-to-vstpreset.py` converts them. It needs
no Live and no Surge. We read the layout from a `.vstpreset` that Live saved for
Surge XT:

- A `.fxp` is a 60-byte `CcnK` header followed by the patch data (it starts
  with `sub3`).
- The `.vstpreset` state chunk (`Comp`) is that same patch data, then 16 zero
  bytes and the text `JUCEPrivateData`. Surge loads both with the same code.
- The rest of the `.vstpreset` is `VST3`, a version number, the plugin class
  ID, an empty `Cont` chunk, an `Info` chunk with plugin metadata, and a chunk
  list.

```bash
./scripts/VST/surge-fxp-to-vstpreset.py \
    "/Library/Application Support/Surge XT/patches_factory" \
    --out resources/VST/SurgeXT/presets --subdir "" --folders
```

`--folders` keeps the category folders (Basses, Pads ...). `--install push.local`
copies the result to the User Library on Push instead. File names are
`<Category> - <Patch>` because PushHack finds a preset by name, and two
categories can have a patch with the same name. All 637 factory patches convert.
Four of them (a bass, an FX, a pad and a polysynth) were loaded on Push and
sounded right. The factory files are an older Surge format. Surge upgrades them
when it loads them.

The recipe is specific to Surge. Another plugin has another state format. To do
the same for it, save one patch as `.vstpreset` in Live and compare its `Comp`
chunk with the plugin's own patch file.

## Convert JE8086 performances (`.syx`)

The JE8086 plugin keeps its state as MIDI System Exclusive messages: the
temporary performance, as Roland DT1 messages at address `01 00 xx xx`. A
`.syx` performance dump holds the same messages at `03 pp xx xx`.
`scripts/VST/je8086-syx-to-vstpreset.py` swaps them into a preset that the plugin
saved once:

```bash
./scripts/VST/je8086-syx-to-vstpreset.py Factory_presets.syx \
    --template Chariot.vstpreset --out resources/VST/JP8086/presets/Performances
```

What changes from the dump to the state:

- The address `03 pp xx xx` becomes `01 00 xx xx`.
- Each tone message (251 bytes) gets one extra `0x00` data byte, so it has 240
  data bytes.
- The checksum is recomputed.

Everything else (the system message, the plugin header, the trailing data) is
copied from the template. Converting the first factory performance, "Chariots",
gave a file that is byte for byte the preset the plugin saved. All 64 factory
performances convert, and three of them (Whisper, Wicked, Water Orchestra) were
loaded on Push and sound like the originals.

The factory dump has 192 entries: 64 performances and 128 single patches
(messages at `02 00 xx 00`). The plugin loads a patch into the **Upper** part of
the current performance: the performance data and the Lower tone stay as they
were, and only the tone at `01 00 40 00` changes. So a patch preset is a preset
the plugin saved after you selected a patch, with that one tone replaced. Save
one patch from the plugin as a second template (here `Split.vstpreset`) and add
`--patch-template`:

```bash
./scripts/VST/je8086-syx-to-vstpreset.py Factory_presets.syx \
    --template Chariot.vstpreset --patch-template Split.vstpreset \
    --out resources/VST/JP8086/presets
```

This writes `Performances/` (64 files) and `Patches/` (128 files). A patch tone
is converted like a performance tone (address, extra `0x00` byte, checksum). Two
patches share a name with a performance ("Feedback Lead", "Stargate"). Those two
files get a ` (patch)` suffix, because PushHack loads a preset by name.

The patch manager data at the end of the state holds an MD5 of the loaded
performance or patch: the MD5 of the dump's data bytes (each message cut to its
data, joined). The script refreshes it. The bank and program numbers next to it
are only labels of the patch manager. The script leaves them as in the template,
and they do not change the sound.

Converting "Chariots" (a performance) and "Spit'n Slide Bs" (a patch) gave files
that are byte for byte the presets the plugin saved. Three performances and
three patches were loaded on Push and sound like the originals.

## Convert Dexed cartridges (`.syx`)

A Dexed cartridge is a 32-voice DX7 dump (4,104 bytes). Dexed saves its state as
XML that holds the whole loaded cartridge and the current voice, both as JUCE
base64 text, plus the voice number:

```xml
<dexedState ... currentProgram="N" ...>
  <dexedBlob base64:sysex="4104.<cartridge>" base64:program="161.<voice>"/>
```

`scripts/VST/dexed-syx-to-vstpreset.py` makes one preset per voice: the same
cartridge, `currentProgram` set to N, and voice N unpacked from the DX7's packed
128-byte form to Dexed's 161-byte layout (the last 6 bytes are 0 in a saved
state). JUCE's base64 is the size, a dot, then 6-bit groups taken from the low
bits of each byte, with the alphabet `.A-Za-z0-9+`.

```bash
./scripts/VST/dexed-syx-to-vstpreset.py Cartridges \
    --template "Say Again.vstpreset" --out resources/VST/Dexed/presets
```

Rebuilding the template's own cartridge and voice gives the template back byte
for byte. 33 cartridges (1,056 voices) converted. Four voices (a piano, a
harpsichord, pipes and a pad) were loaded on Push and sounded right. File names
are `<Cartridge> - <slot> <voice>`, so they stay unique for PushHack.

## Presets for another plugin

The same steps work for any plugin whose patches exist as files:

1. Save one patch from the plugin as a `.vstpreset` in Live. This is the template.
2. Read its `Comp` chunk. The three container chunks (`Comp`, `Cont`, `Info`) are
   the same for every plugin, as in `vstpreset()` in the scripts.
3. Find which part of `Comp` changes with the patch, and how it relates to the
   plugin's own patch file. A second saved patch helps.
4. Write the conversion, and check that it rebuilds the template byte for byte.

## VST2

VST2 does not load. `Vst2Preferences` has the same flag as VST3, and also a
custom folder. We tested both on 2026-10-04 with a Dragonfly Reverb VST2 `.so`:

- **System paths flag only:** the scanner log shows no VST2 line at all.
- **Custom folder `/data/.vst2` plus the flag:** the log shows
  `VST2: scanning plugins in "/data/.vst2" (custom)` and then
  `VST2: finished scanning plugins`, with no `check plugin at path` line. The
  scanner listed no file in that folder. We tried the names `Name-vst.so` and
  `Name.vst`.

So Live reads the VST2 folder, but finds nothing in it. The Linux VST2 scan
may be a stub in this build. We did not find a file name that works. Use VST3.

The custom path is a string inside `Preferences.cfg`: a 4-byte length in
characters, then UTF-16LE text. It sits after the two flag bytes of
`Vst2Preferences`.

## Known limits

- Linux plugins only. Windows and macOS plugins do not load.
- A plugin's own window cannot show on the 960x160 screen.
- Plugins run inside Live, so a heavy plugin uses Live's audio CPU time.
- A Push OS update can replace `Preferences.cfg` or reset the flag. Repeat
  step 3 if the plugin is no longer scanned.

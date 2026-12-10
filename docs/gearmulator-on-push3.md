# Gearmulator synths on Push 3 standalone

This page records how we put the synths of "The Usual Suspects" (gearmulator) on a Push 3 standalone. It covers the build, the install, the crash that we found and fixed, the CPU cost, and the Max for Live devices that give each synth a Push screen and Push banks.

For the general VST3 steps, read [vst3-on-push3.md](vst3-on-push3.md) first. This page adds what is specific to gearmulator.

Test setup: Push 3 standalone, Live 13.0b29, Max 9.2.1. The CPU of the Push is an Intel i3-1115G4 (x86_64, 4 cores). The C library is glibc 2.35.

## Result

| Synth | Emulates | Plug-in file | ROM you must supply | Status |
|---|---|---|---|---|
| JE8086 | Roland JP-8000 / JP-8080 | `JE8086.vst3` | JP-8000 firmware, files `_00001.mid` to `_00008.mid` | Works |
| Osirus | Access Virus A, B, C | `Osirus.vst3` | A Virus A, B or C ROM | Works |
| OsTIrus | Access Virus TI | `OsTIrus.vst3` | `Access Virus TI.bin` | Works |
| Nodal Red 2X | Clavia Nord Lead 2x | `NodalRed2x.vst3` | `nord_lead_2x.bin` | Plays |
| Vavra | Waldorf microQ | `Vavra.vst3` | `mq_2_23.mid` | Plays |
| Xenia | Waldorf XT | `Xenia.vst3` | `lower_Am29F010.bin` and `upper_Am29F010.bin` | Plays |

The ROM files are not part of gearmulator. You must get them yourself.

## What we learned

1. **The Push CPU is Intel, not ARM.** Schwung (Ableton Move) has ports of the same synths with a better threading model and an ARM64 recompiler. The ARM64 part does not help on the Push. We built the current upstream release (2.2.29) as a normal x86_64 VST3.
2. **Live 13.0b29 crashed on every gearmulator plug-in at load.** Live exited with code -6 (SIGABRT). The crash report showed that Live calls `IPlugView::attached()` and JUCE aborts in `XWindowSystem::setWindowType` while it makes the embedded X11 window. Surge XT does not crash because it handles the call.
3. **The fix is a plug-in without an editor on Push.** We changed `Processor::hasEditor()` in `source/framework/juce/jucePluginEditorLib/pluginProcessor.cpp`. It returns false when the folder `/opt/push3` exists. On other hosts you can force the same with the environment variable `GEARMULATOR_NO_EDITOR=1`. The change is in the shared framework, so it covers every gearmulator synth.
4. **The plug-in must use the C library of the Push.** A build on a Mac cannot run. We build in an `ubuntu:22.04` container for `linux/amd64` (glibc 2.35). On Apple Silicon the container runs under Rosetta.
5. **Max can crash Live at start.** Max keeps a cache of scanned plug-ins in `/data/.config/Cycling '74/Max 9/Settings/VST3_Scanned_64.xml`. After we installed new plug-ins, Live crashed at start in the XML parser (`libexpat`) of Max. A null pointer error (SIGSEGV) appears in the crash report, with `libMaxPlugLib.so` in the stack. The fix is to rename the file. Max then makes a new cache.
6. **macOS copies add hidden files.** A `tar` or `scp` from a Mac can add `._*` files. The plug-in scanner reports them as "not a plugin". Copy with `COPYFILE_DISABLE=1 tar ...`.

## CPU cost

We measured Live on the Push with `top -H`. Live alone uses about 19.5 % of one core. The values below are the extra load of the plug-in.

| Synth | Idle | Playing a chord |
|---|---|---|
| JE8086 | about 38 % of one core (constant) | about 38 % |
| Osirus (Virus A ROM) | about 15 % | about 32 % |
| OsTIrus | about 61 % | about 78 % |

The machine has 4 cores. Use one OsTIrus per set unless you test your own set first.

## Build

The folder `~/Developer/vst3-for-pushstandalone` holds the gearmulator source (tag 2.2.29, one local change) and the scripts.

1. Clone gearmulator and its submodules. Use `git submodule update --init --recursive`. If a download times out, run it again.
2. Make the `hasEditor()` change that is described above.
3. Run the build script:

```
tools/build-gearmulator.sh gearmulator virus "OSIRUS OSTIRUS" "osirusJucePlugin_VST3 osTIrusJucePlugin_VST3"
tools/build-gearmulator.sh gearmulator patched "JE8086" "jeJucePlugin_VST3"
```

The script arguments are the source folder, a name for the output, the list of synths, and the CMake targets. The result is in `build-out/<name>/bundles/`. The script turns off all synths that you do not name, and it turns off the CLAP build, the installer and the DSP bridge.

The source folder is mounted with write access, because CMake writes files into it.

## Install

1. Copy the `.vst3` folder to `/data/.vst3/`. Use `COPYFILE_DISABLE=1 tar` to avoid `._` files. The folder belongs to root, so log in with `ssh root@push.local` (no password).
2. Set the owner: `chown -R ableton:users /data/.vst3/<Name>.vst3`.
3. Copy the ROM files to `/data/.local/share/The Usual Suspects/<Plugin>/roms/`. The plug-in names are `JE8086`, `Osirus` and `OsTIrus`.
   * JE8086 needs the files `_00001.mid` to `_00008.mid` (lower case letters in the extension).
   * Osirus needs the ROM files of the model that you want, for example `second_A_28.mid` for the Virus A.
   * OsTIrus needs `Access Virus TI.bin`.
4. If Live crashes at start, rename `VST3_Scanned_64.xml` (see point 5 above).
5. Restart Live on the Push. Load the plug-in with Push Manager, as in [vst3-on-push3.md](vst3-on-push3.md).

Each plug-in writes the file `config/romStatus.json` in its data folder. The text `{"valid":true}` means that the plug-in accepted the ROM.

## Max for Live devices

The repository `m4l-push-display-wrappers` holds one device for each synth. A device hosts the plug-in with `vst~`. It gives the encoders of the Push banks of eight parameters, and it draws a screen that copies the look of the plug-in.

| Device | Banks | Dials | Preset method |
|---|---|---|---|
| `osirus-push-display` | 25 | 185 | MIDI Bank Select (CC 32) and Program Change |
| `ostirus-push-display` | 39 | 281 | The same MIDI method |
| `je8086-push-display` | 17 | 107 | `.vstpreset` files (patches and performances) |
| `nodalred2x-push-display` | 14 | 76 | `.vstpreset` files |
| `vavra-push-display` | 53 | 355 | `.vstpreset` files |
| `xenia-push-display` | 40 | 250 | `.vstpreset` files |
| `dexed-push-display` | 22 | 157 | `.vstpreset` files |
| `diva-push-display` | 18 | 137 | `.vstpreset` files |
| `surgext-push-display` | 18 | 130 | `.vstpreset` files |

Put all `.amxd` files and their `.js` and `.vst3info` files in `/data/Music/Ableton/User Library/generated/`. The folder `User Library` belongs to root, and the Push has no sudo. For this reason you cannot make a new folder there without the root password. The folder `generated/` is already writable.

### Frozen devices

All nine devices are frozen, so the Push needs only the `.amxd` and `.vst3info` files in `generated/`. A frozen `.amxd` holds its `.js` files inside. The script `freeze.py` makes the frozen file. After any change to a `.js` file, freeze the device again. The full steps are in `m4l-push-display-wrappers/docs/README.md`.

### How the presets work

* A plug-in cannot change its program through `vst~`. The gearmulator synths report only one program, so an integer sent to `vst~` does nothing.
* The Virus firmware (Osirus and OsTIrus) reads Bank Select on the LSB controller. Send CC 32, not CC 0. Then send a Program Change. The device waits 150 ms after the last dial move before it sends the messages.
* Surge XT and Diva ignore MIDI Program Change in the VST3 version. The Diva parameter named `Program` answers, but it does not load a preset.
* The Nord Lead device drops MIDI program changes. The Waldorf firmware reads Bank Select on CC 32 (values 0x40 to 0x42). Vavra and Xenia have no factory sounds. For these reasons the three new gearmulator devices use files too.
* The `read` message of `vst~` loads a `.vstpreset` file. The device scans a folder, sorts the files by name, and turns one dial into an index. After 250 ms without a change, it sends `read <full path>`. Put the preset files in the folders that [vst3-on-push3.md](vst3-on-push3.md) describes.

### Looks and LED lists

Each device has its own screen style. Nodal Red 2X copies the Nord Lead front panel. Choice parameters show as LED lists when the plug-in gives option names. The notes in `m4l-push-display-wrappers/docs/README.md` describe how the skins work. The arpeggiator of the Nord Lead is LFO 2. In Xenia, the arpeggiator of a Multi is in the `MI0Arp...` parameters.

## Known limits

* The editor of the plug-ins is off on the Push. You cannot open the plug-in window there.
* The devices map part 1 only (JE8086: part A only). The arpeggiator steps of OsTIrus are not mapped.
* A boxed menu on the screen shows only the current text that the plug-in reports.
* The scripts that generate the devices are in `~/Developer/vst3-for-pushstandalone/tools/wrapgen/`. They are not in a repository yet.

## Related files

* `~/Developer/vst3-for-pushstandalone/README.md`: the build project, with the exact commands.
* `~/Developer/m4l-push-display-wrappers/docs/README.md`: the full notes about the devices.

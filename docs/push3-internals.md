# Push 3 Internals

Reference document for Ableton Push 3's OS and filesystem. Discovered via `./scripts/discover.sh` and direct SSH exploration. Update this file when new firmware is installed or new paths are discovered.

**Companion reference docs** (kept separate — this file links, does not duplicate):
- [`push3-button-map.md`](push3-button-map.md) — button / encoder / pad MIDI map (CC + Note numbers)
- [`push3-led-colors.md`](push3-led-colors.md) — 128-entry LED color palette (pads + buttons)
- [`push3-assets.md`](push3-assets.md) — all 663 UI image assets under `/opt/push3/.../Images/`

---

## System

| Field | Value |
|-------|-------|
| OS | AbletonOS `abletonos-x86_64-intel-v3.21` |
| Kernel | `5.15.48-intel-pk-preempt-rt` (real-time kernel, built 2022-06-21) |
| Architecture | `x86_64` (Intel) |
| CPU | `11th Gen Intel Core i3-1115G4 @ 3.00GHz`, 4 logical CPUs |
| Board | Intel `CM11EBI38W` (NUC 11 Compute Element), BIOS `EBTGL357.0068.2022.0531.1726` |
| Hostname | `push` |
| Init system | sysvinit (runlevel 5) |
| Co-processor firmware | package `push3_fw_1.5.4` — XMOS `1.0 Build 91` (`1.0.91`), pmc `1.20`, apc `1.9`, xySensor `0.13`, imagery `0.7` |
| Discovered | 2026-07-25 |

> **Update note (2026-07-25):** device updated to AbletonOS `v3.21` (was `v3.20`). Kernel unchanged. Firmware bundle `push3_fw_1.5.4` (from `/data/logs/Push3.log`). New since v3.20: A/B dual-slot OS updates via **SWUpdate** (`swupdate` daemon + `S70swupdate`), and three Live↔Push3 **Unix-socket IPC channels** under `/data` (see Filesystem layout).

> **Update note (2026-08-25):** Ableton published GPL source for v2.4.2
> (`resources/push-assets/push3-242-gpl-sources.tgz`, gitignored — kernel +
> stock GPL package sources only, not the proprietary rootfs). **Headline
> result: a keyboard plugged into the USB-A port can already control the
> onboard Live, visibly reflected on Push's own screen, with zero new
> code** — Live's own shortcuts (`Ctrl+N`/`Ctrl+T`/`Ctrl+Shift+T`) executed
> live and Push3's app redrew to show it (see "Keyboard shortcuts control
> the onboard Live" below). The kernel config's USB Gadget options looked
> promising but were **checked live on the device and ruled out** — no
> gadget instance, no UDC exists at runtime (see "External-facing USB
> personality — gadget theory tested and killed" below); the external
> interface layout is most likely XMOS's own USB device presenting
> directly, not an SoC-composed gadget. Also confirmed: mouse/keyboard HID
> works end-to-end at the raw `/dev/input/eventN` level too (needs `root`
> or `input`-group membership to read it), and the three Live↔Push3
> `/data` IPC sockets are real and currently
> connected, but standalone-mode only (Push's own onboard Live↔Push3 app,
> not reachable from a tethered external computer). No custom Ableton
> driver code found in the kernel tree itself — the actual protocol logic
> lives in proprietary userspace, not GPL sources.

---

## SSH access

Two accounts:

| User | Usage |
|------|-------|
| `ableton` | Normal operations, file access, log reading |
| `root` | Service installation (`/etc/init.d/`), `update-rc.d`, system paths |

No `sudo` on the device. Scripts that need root use a separate `root@push.local` SSH session.

SSH keys are managed via a D-Bus service (`/opt/push3/SSHKeyDBusService`), which writes authorized keys to `/data/settings/ssh/`. SSH can be enabled/disabled from Push's own UI settings.

Connect: `ssh ableton@push.local` / `ssh root@push.local`

**Host key changes on OS update.** An Ableton OS update regenerates the device's SSH host key, so the next connection fails with `REMOTE HOST IDENTIFICATION HAS CHANGED` (client's cached key no longer matches). Fix manually with `ssh-keygen -R push.local`. The installer does this automatically — `check_connection()` in `lib/common.sh` detects the warning and clears the stale key via `clear_host_key()` before retrying.

---

## Filesystem layout

Single NVMe disk `nvme0n1` (238.5GB), 5 partitions — **A/B dual-slot** layout for atomic OS updates:

```
nvme0n1p1   /boot   vfat   35.7MB          — EFI boot partition
nvme0n1p2   [SWAP]         8GB             — swap
nvme0n1p3   /       ext4   10GB, ~51% used — ACTIVE root slot (READ-ONLY at /opt)
nvme0n1p4           ext4   10GB            — INACTIVE root slot (SWUpdate writes new OS here, then flips)
nvme0n1p5   /data   ext4   210.4GB, 7% used — ALL user/mutable data (writable by ableton)
/run            tmpfs                      — runtime files, PIDs (cleared on reboot)
/var/volatile   tmpfs                      — volatile var data
```

`/dev/root` (mounted at `/`) is the currently-active slot (`nvme0n1p3` on this device). SWUpdate installs the next OS image onto the *other* slot (`nvme0n1p4`) and flips the boot pointer on reboot — so a failed/interrupted update can roll back to the still-good slot. This is why `/data` and `/data/push-hack/` survive OS updates: only a root slot is rewritten.

### Key paths under `/data` (writable, 201GB partition)

```
/data/
├── Music/
│   └── Ableton/                  ← user projects, samples, presets (main content)
├── live-to-push-midi-ipc-channel ← Unix socket: Live → Push3 MIDI (v3.21+)
├── push-to-live-midi-ipc-channel ← Unix socket: Push3 → Live MIDI (v3.21+)
├── push-flip-api-ipc-channel     ← Unix socket: Push "flip" API (v3.21+)
├── logs/
│   ├── Push3.log                 ← Push3 controller app log
│   ├── PushWebServiceCli.log     ← web service log
│   └── launcher.log[.DATE]       ← launcher log (rotated)
├── settings/
│   ├── Options.txt               ← Live options/flags
│   ├── connman/                  ← network configuration
│   ├── secrets/                  ← device secrets
│   ├── ssh/                      ← SSH authorized_keys (managed by SSHKeyDBusService)
│   └── webservice.db             ← web service database
├── Crashes/                      ← crash reports (.zip)
├── AllCrashes/                   ← AllCrashes.zip archive
├── Crashpad/                     ← Crashpad crash database (root-readable)
├── nativeKONTROL/                ← third-party ClyphX Pro data
├── Scratch/                      ← root-owned scratch space
├── .config/
│   ├── Ableton/                  ← Ableton Live config
│   └── Cycling '74/              ← Max for Live config
└── .cache/
    ├── Ableton/                  ← Ableton cache
    ├── fontconfig/
    └── mesa_shader_cache/        ← GPU shader cache
```

**Live↔Push3 IPC channels (new in v3.21):** the three `*-ipc-channel` entries at the `/data` root are Unix domain sockets (`srwxr-xr-x`, owned `ableton:users`) that carry the *internal* Live↔Push3 message bus — MIDI in both directions plus a "flip" API. These are **application-internal** and do **not** replace the hardware ALSA sequencer path: pads/buttons/encoders still arrive on the kernel `Ableton Push 3 Live Port` (client 16:0) that push-manager subscribes to (see [MIDI protocol](#midi-protocol)). The hack does not touch these sockets. Alongside them, `/data` also holds many transient per-session sockets (`wc<hex>`, `<hex>`) — Push web-service working-copy channels, safe to ignore.

### Read-only paths (do not modify)

```
/opt/push3/     ← all Push3 binaries and firmware
/               ← root filesystem (aside from /data, /tmp, /run)
```

---

## Running processes

Relevant processes at boot (from `ps aux`):

| Process | User | Notes |
|---------|------|-------|
| `/opt/push3/Live` | ableton | Full Ableton Live instance (~580MB RSS, ~9% CPU) |
| `/opt/push3/Push3` | ableton | Push3 controller UI (~126MB RSS) |
| `/opt/push3/XPython3Exe push3-launcher.pyc` | ableton | Python launcher |
| `/opt/push3/PushWebServiceCli` | ableton | Internal web service, logs to `/data/logs/` |
| `/opt/push3/Ableton Index` | ableton | Content indexer (`SNl` — low priority) |
| `/opt/push3/SSHKeyDBusService` | root | D-Bus SSH key management |
| `/opt/push3/UpdateDBusService` | root | OTA update service (front-end, `--with-live-service`) |
| `/usr/bin/swupdate` | root | **SWUpdate A/B slot updater** — `swupdate -v -p /opt/push3/reboot.sh -e stable secondary`; writes new OS to inactive slot, reboots via `reboot.sh` |
| `/opt/push3/XCrashpadHandler` | ableton | Crash reporter → Sentry |
| `x-window-manager` | root | Minimal X window manager for display |
| `Xorg :0` | root | X server for Push display |
| `avahi-daemon` | avahi | mDNS → `push.local` hostname |

### Launcher log and Live options

`push3-launcher.pyc` writes `/data/logs/launcher.log`. It logs "Starting Push" at each start. Once a
minute it writes one line (checked 2026-11-09):

```
T0=23.0 T1=22.0 LiveCPU=None PushCPU=None RootFree=4.30 DataFree=140.11
```

`T0` and `T1` are temperatures in degrees Celsius. `RootFree` and `DataFree` are free space in GB.

`/opt/push3/Options.txt` holds the Live options of the Push. It includes `-_LinuxMidiBackend=Alsa`,
`-DontLoadMaxForLiveAtStartup`, `-_LaunchPushAsFaceless` and `-_DisableAutoUpdates`.

**Memory at rest:** ~861MB used of 7.4GB (8GB swap, unused). Plenty of headroom for hacks.  
**CPU at rest:** Live ~13%, Push3 ~5%, `Ableton Index` spikes ~56% while indexing (nice `SNl`, low priority — settles when done).

---

## Network

| Interface | Address | Notes |
|-----------|---------|-------|
| `wlan0` | `192.168.1.67` (DHCP) | Wi-Fi, connects to local network |
| `lo` | `127.0.0.1` | Loopback |

Push can also act as a Wi-Fi hotspot (configurable from Push display settings). When in hotspot mode the IP will be different — use `push.local` for mDNS-based access.

### Listening ports (stock)

| Port | Bind | Service |
|------|------|---------|
| 22 | `0.0.0.0` | SSH |
| 53 | `127.0.0.1` | DNS (avahi/connman local resolver) |
| 80 | all addresses | Push web service (`PushWebServiceCli`), routes under `/api/v1` |

Port 80 is open on a stock Push 3 (checked 2026-11-09, Push3 2.4.25-beta.1). The log
`/data/logs/PushWebServiceCli.log` says "Bind HttpServer on port 80". A request to
`/api/v1/` without credentials gets `401 {"error":"Unset credentials"}`. push-hack adds
port 7701+. Do not use port 80 for a hack.

---

## Init system

sysvinit, **runlevel 5**. Boot scripts in `/etc/rc5.d/` as `S##name` symlinks to `/etc/init.d/`.

Boot order (full, from `/etc/rc5.d/`, v3.21):
```
S01data-partition-connman-setup
S01networking
S02dbus-1
S04add-empty-grubenv.sh
S04set-ownership.sh
S05connman
S09sshd
S09xserver-nodm
S15mountnfs.sh
S20acpid
S20data-partition-resize.sh
S20hwclock.sh
S20sysctl-push3            ← kernel sysctl tuning for Push3 (init.d/sysctl-push3)
S20syslog
S21avahi-daemon
S21push3                   ← launches Push3 app (init.d/push3 — carries the LD_PRELOAD patch)
S70swupdate               ← starts SWUpdate A/B updater daemon
S99ntpd
S99report-aos-version.sh
S99rmnologin.sh
S99stop-bootlogd
```

**`update-rc.d`** available at `/usr/sbin/update-rc.d` — use this to register/deregister init.d services.

push-hack services are registered as `S99push-hack-<id>` (late in boot order, after network is up).

> **⚠️ Firmware updates wipe init.d symlinks.** After any Push firmware update, re-run `./scripts/install.sh` to re-register services. Binary and data under `/data/push-hack/` survive updates unchanged — only the `/etc/rc5.d/` symlinks and the `/etc/init.d/push3` LD_PRELOAD patch are lost.

> **⛔ Uninstall the hack before an Ableton OS update.** Push3 itself drives the update and flashes the co-processor firmware over USB — the same `libusb_bulk_transfer` path the push-display LD_PRELOAD hook interposes. An active hook collides and **freezes the device mid-update** (observed stuck at `SWUpdateStatus::run (6%)`, drowning in `MidiHub: Failed to push MIDI message to outgoing queue`; requires a hard power-off). There is **no in-process mitigation** — an LD_PRELOAD interposition cannot be removed from a running process, and by the time the update signal (`SWUpdateStatus::start`) appears, Push3 is already the hooked process performing the update (a detect-and-neutralize monitor was tried and confirmed insufficient: the hook was neutralized yet the update still froze). Run `./scripts/uninstall.sh` before updating, then reinstall after. Push3's update-state machine, for reference: `SWUpdateStatus::start` → `::run (N%)` → `::done` → `::success`/`::failure`, emitted to `/data/logs/Push3.log`. The underlying updater is the **`swupdate`** daemon (`S70swupdate`): it writes the new OS image to the inactive root slot (`nvme0n1p4`) and flips the boot pointer, while Push3 flashes the co-processor firmware over USB — it's the USB flash step that collides with the display hook.

---

## Available runtimes

| Runtime | Version | Path |
|---------|---------|------|
| Python 3 | 3.10.18 | `/usr/bin/python3` |
| Bash | 5.1.16 | `/bin/bash` |
| sh | → bash | `/bin/sh` |
| Go | not installed | — |
| Node.js | not installed | — |

Python 3 (`/opt/push3/XPython3Exe`) is used by Push's own launcher. The system `python3` is standard Python 3.10.

For push-hack services: cross-compile Go binaries on dev machine (`GOOS=linux GOARCH=amd64`), deploy static binary to Push. No runtime deps needed.

---

## Key binaries under `/opt/push3/`

Discovered from process list (read-only, do not modify):

| Binary | Role |
|--------|------|
| `Live` | Full Ableton Live |
| `Push3` | Push3 hardware controller |
| `XPython3Exe` | Python 3 runtime (custom) |
| `PushWebServiceCli` | Internal HTTP web service |
| `Ableton Index` | User library content indexer |
| `SSHKeyDBusService` | SSH key management via D-Bus |
| `UpdateDBusService` | OTA update handler |
| `XCrashpadHandler` | Crashpad crash reporter |

---

## UI Assets

Push ships **663 PNG images** (v3.21) under `/opt/push3/products/push3/assets/Images/` (read-only).
All icons are **white on transparent background** — designed for Push's own dark UI; use as-is on dark web UIs, invert with CSS on light backgrounds.

**Full grouped index → [`docs/push3-assets.md`](push3-assets.md)** — every file, grouped by prefix (root Images/ + `Browser/` subfolder). Not duplicated here.

### Serving assets from a hack

The push-manager's `/api/assets/<path>` endpoint proxies any file from `/opt/push3/products/push3/assets/Images/` with `Cache-Control: public, max-age=86400`. Other hacks can implement the same pattern.

---

## USB peripherals (USB-A port)

### External storage — works out of the box

Push already has `usb-storage` kernel module registered and udev rules for auto-mounting block devices. Ableton's own `/opt/push3/sense-usb-storage.sh` script fires on storage add events (field diagnostic tool that bundles logs onto USB drives), confirming this is designed-for hardware.

**Auto-mount flow:**
1. Plug in USB drive → udev `add` event fires
2. `/etc/udev/scripts/mount.sh` runs, mounts to `/run/media/<label>-<device>` (e.g. `TEST-sda1`)
3. Lock file written: `/tmp/.automount-<name>` — used as "already mounted" cache
4. On remove event, udev fires `remove`, `mount.sh` unmounts and deletes the lock file

**Supported filesystems:** ext4, vfat/FAT32, NTFS, HFS+ (all built into kernel).

**exFAT not supported — confirmed dead end, not just untested.** Checked on-device
(kernel `5.15.48-intel-pk-preempt-rt`, x86_64, sysvinit):
- No `exfat` kernel module (`modprobe exfat` → `FATAL: Module exfat not found`).
- No FUSE support at all — `modprobe fuse` also fails, no `fusermount`, no
  `/usr/lib/*fuse*`. So the usual `exfat-fuse` userspace fallback is unavailable too.
- No package manager (`opkg`/`apt`/`dpkg`/`rpm`) to install either piece, and no
  compiler (`gcc`/`cc`/`musl-gcc`) on-device to build a kernel module in place.

The mount pipeline (`/etc/udev/scripts/mount.sh`) dispatches by `$ID_FS_TYPE` and
would mount exfat fine if the kernel understood it — the blocker is purely
kernel-side. Adding support would mean cross-building `exfat.ko` against this
exact kernel build and pushing it into `/lib/modules/`, which is outside the scope
of a userspace hack and adjacent to the `/boot/`-modification hard safety rule.
Treat exFAT as unsupported; tell users to reformat as FAT32 or NTFS.

**Unmount via software:**  
`syscall.Unmount(path, 0)` works but bypasses udev — the `remove` event never fires, so the lock file at `/tmp/.automount-<name>` is NOT cleaned up. On the next physical plug-in, `mount.sh` finds the lock file and skips mounting. Fix: explicitly `os.Remove("/tmp/.automount-" + name)` after `syscall.Unmount`.

**Detecting real mounts vs. leftover dirs:**  
After unmount, `/run/media/<name>` directory may persist as an empty dir on the `/run/media` tmpfs. Distinguish with a device ID check:
```go
var parentStat, childStat syscall.Stat_t
syscall.Stat("/run/media", &parentStat)
syscall.Stat(mountPath, &childStat)
if childStat.Dev == parentStat.Dev { /* not mounted, leftover dir */ }
```

**Swap partitions:** udev also mounts swap partitions (names like `swap1-nvme0n1p2`). Filter these in any listing code.

### Mouse/keyboard (HID) — kernel supports it, disabled by default

Confirmed from the kernel config shipped in Ableton's GPL source release for
v2.4.2 (`resources/push-assets/push3-242-gpl-sources.tgz`, gitignored —
see `sources/x86_64-oe-linux/linux-push3-*/kernel.config`):
`CONFIG_USB_HID=m`, `usbmouse`/`usbkbd`/`hid-generic` modules all present
(matches a prior on-device investigation: the `.ko` files exist under
`/lib/modules/5.15.48-intel-pk-preempt-rt/kernel/drivers/hid/usbhid/` but
are **not loaded at boot**). `CONFIG_INPUT_MOUSEDEV=y`,
`CONFIG_INPUT_EVDEV=y`, `CONFIG_INPUT_KEYBOARD=y` are all built in, so once
`usbhid` is loaded (`modprobe usbhid`, or hotplug if udev rules allow it —
unconfirmed) a plugged-in mouse/keyboard should appear under
`/dev/input/eventN` via the normal kernel input subsystem.

**Known limitation, unchanged by this finding:** Push3's own app runs
`--faceless` (see Push3 process architecture below) and reads all its own
hardware input from the XMOS co-processor, never from X11/evdev — so even
with `usbhid` loaded, a keyboard would not work in Push3's own UI. It would
work in a separate X11 client running on `:0` (`Xorg` is confirmed running
at boot — see Init system), since that's a normal X server with normal
input handling.

### Battery — a SysEx on the Live Port, not sysfs

`/sys/class/power_supply/` is **empty** on Push 3. The XMOS co-processor holds the battery
state. Push3 reads it with a MIDI SysEx on the Live Port (`GET_POWER_STATE`, `0x3A`).

Push3 sends the request once a second (`STATUS_ENQUIRY_FREQUENCY = 1` in
`Push2/battery_component.pyc`). The reply goes to every reader of the Live Port. push-manager
only listens and sends nothing. Do not open the Live Port
with `amidi`: Push3 holds the raw port (`Device or resource busy`).

```
F0 00 21 1D 01 01 3A <status> <level> F7
```

| Field | Meaning |
|-------|---------|
| `status` bit `0x20` | The power supply is plugged in |
| `status` bits `0x03` | Charge state: 0 not charging, 1 charging, 2 unavailable |
| `status` bit `0x08` | A short press of the power button waits (see "What a power-button press does") |
| `status` bit `0x10` | A long press of the power button waits |
| `level` | Battery charge, 0 to 100 |

Replies seen on the device (2026-11-09):

| State | Reply |
|-------|-------|
| Plugged in, 99 % | `3A 22 63` |
| Unplugged, 99 % | `3A 02 63` |
| Unplugged, 94 % | `3A 00 5E` |
| Plugged in, 94 %, charging | `3A 21 5E` |
| Plugged in, 100 %, still charging | `3A 21 64` |

Charge state `2` (unavailable) appeared at 99 %, plugged in or not. At 100 % on the supply the state was `1`
(charging). Use bit `0x20` and the level, not the charge state, to decide if the Push runs on battery.
push-manager decodes
this in `power.go` and shows it in `/api/stats`.

The related command `POWER_COMMAND` (`0x39`) takes `01` POWER_OFF, `02` CLEAR_SHORT_PRESS and
`05` CLEAR_LONG_PRESS. **Never send it from a hack.** `39 01` switches the Push off. Push3 itself
clears the press flags.

---

## Push3 process architecture

`/opt/push3/Push3` is a **Qt5/QML application** with key flags:
- `--faceless` — Qt EglFS platform plugin: renders direct to DRM/KMS framebuffer, no X windows
- `--no-parent` — detached from init process tree

Started by `/etc/init.d/push3` → `XPython3Exe push3-launcher.pyc` → spawns `Push3` binary as `ableton` user.

Push3 bundles its own Qt5 (`/opt/push3/lib/libQt5*.so`) and **libusb-1.0** (`/opt/push3/lib/libusb-1.0.so`). It does NOT use system X11 for input — all hardware I/O goes through the XMOS co-processor via USB.

D-Bus system service: `com.ableton.push3` at `/com/ableton/push3`. Exposes methods including `renamePath(iss)` (rename files in Push's browser), `hasLive12License`, `screenRequest`, `sendFileMetadata`. No battery or hardware state exposed.

---

## XMOS co-processor — USB interface map

The XMOS chip (USB device `2982:1969`, internal hub port `1-1.4`) handles all hardware I/O. 7 USB interfaces:

| Interface | Class | Endpoints | Role |
|-----------|-------|-----------|------|
| 0 | `0xFF` vendor-specific | `ep_01` OUT, `ep_81` IN | **Display** — bulk transfer, pixel data |
| 1 | `0x01/0x01/0x20` audio control (UAC2) | — | Audio control for the USB audio function |
| 2 | `0x01/0x02/0x20` audio streaming (UAC2) | — | Audio streaming, one direction |
| 3 | `0x01/0x02/0x20` audio streaming (UAC2) | — | Audio streaming, the other direction |
| 4 | `0x01/0x01/0x00` audio control (UAC1) | — | Audio control that belongs to the MIDI function (4 and 5 form one USB-MIDI function) |
| 5 | `0x01` MIDI streaming | `ep_03` OUT, `ep_83` IN | **MIDI** — pads, buttons, encoders, SysEx |
| 6 | `0xFF` vendor-specific | `ep_04` OUT, `ep_84` IN | Purpose unknown (no kernel driver; `xPort` in push-tethered-app). Battery and LED colour are SysEx on interface 5, not here. |

### Display protocol (confirmed empirically — Push 2 and Push 3 identical)

Based on Ableton's published [Push 2 MIDI and Display Interface](https://github.com/Ableton/push-interface) spec. Push 3 uses same VID (`0x2982`), same endpoint layout, same display geometry.

- **Pixel format:** BGR565 — 16-bit little-endian, bits 15–11 = Blue, 10–5 = Green, 4–0 = Red (confirmed by empirical color tests)
- **Resolution:** **960×160 px** visible pixels, row stride = **1024 pixels** (64px padding per row). Same on Push 2 and Push 3.
- **Frame structure (per display update):**
  1. 16-byte header transfer: `{ 0xFF, 0xCC, 0xAA, 0x88, 0x00, ... }`
  2. Pixel data: **2 × 327,680-byte bulk transfers** (655,360 bytes total) — Push 3 sends each frame twice
  3. Multiple 16-byte sync transfers: `{ 0xF8, 0xF8, 0x13, 0x13, ... }` (5th byte varies)
- **Frame bytes:** `1024 stride × 160 rows × 2 bytes/pixel = 327,680 bytes per half`. Full frame = 655,360 bytes.
- **Signal shaping:** pixel data XOR'd byte-by-byte with repeating `{0xE7, 0xF3, 0xE7, 0xFF}`. This is a 1-byte phase rotation of the `0xFFE7F3E7` value cited in some docs — the pixel bulk transfer starts at phase 1. Empirically confirmed: black pixels (0x0000) → wire bytes `e7 f3 e7 ff ...`. To encode pixel `V` at byte offset `i` within the chunk: `wire[i] = V_byte[i] ^ {0xE7,0xF3,0xE7,0xFF}[i & 3]`.
- **Timing:** 60fps double-buffered; display goes blank if no frame within ~2s
- **Orange #FF5500 in BGR565:** `0x02BF` (LE bytes: `0xBF 0x02`). Wire bytes after XOR: `0x58 0xF1 0x58 0xFD` (at phase-0 offset).

### MIDI protocol

#### How Push3 routes MIDI (important)

**MIDI does NOT flow through libusb at the application level.** Despite the XMOS co-processor using USB endpoint `ep_03`/`ep_83` for MIDI, the Linux ALSA kernel MIDI driver handles that USB traffic internally. Push3's application code talks to ALSA, not raw libusb, for MIDI. The LD_PRELOAD libusb hook does **not** see any MIDI traffic.

#### ALSA devices

| Path | Device | Notes |
|------|--------|-------|
| `/dev/snd/midiC0D0` | ALSA rawmidi | 2 subdevices; subdevice 0 owned by Push3 app |
| `/dev/snd/seq` | ALSA sequencer | Broadcast to all subscribers — correct approach |

**ALSA rawmidi is exclusive per subdevice.** Push3's app (PID ~1188, using RtMidi) holds subdevice 0. An outside opener gets subdevice 1, which only receives hardware-broadcast messages (Active Sensing `0xFE` ~3×/sec) — not pad/button/encoder events.

#### ALSA sequencer topology

Observed on v3.21 (`/proc/asound/seq/clients`), stock, no external MIDI, push-hack not installed:

```
Client   0: System            (kernel)
Client  16: Ableton Push 3     (kernel hw — ALL Push ports live under this ONE client)
  Port 0 : Ableton Push 3 Live Port      (RWeX) — pads/buttons/encoders  ← subscribe here
  Port 1 : Ableton Push 3 User Port      (RWeX) — MIDI I/O routing
  Port 2 : Ableton Push 3 External Port  (RWeX) — external TRS/DIN MIDI   (NEW in v3.21)
Client 128: Ableton Live       (User)   — Live's own seq client; subscribes to 16:0
Client 129: RtMidi Input Client (User)
Client 130: RtMidi Output Client (User)
```

**⚠ Topology changed in v3.21.** Previously Live Port and User Port were separate kernel clients (`16` and `20`); they are now **three ports on a single client 16** (`16:0` Live, `16:1` User, `16:2` External — the External Port is new). Live is now its own named seq client `Ableton Live` (128) rather than the old anonymous "RtMidi Input". Interception is unchanged: subscribe to `16:0` for pads/buttons/encoders. `Midi Through` (old client 14) was not present in this capture.

When push-manager is running it appears as an additional client (`131+`) also subscribed to `16:0`; every subscriber receives client 16's events simultaneously — the sequencer broadcasts. This is the correct interception mechanism.

**Writing to the User Port (`16:1`) needs an explicit connection first — the Live Port doesn't.** `core/alsaseq`'s direct-write methods (`SendNote`, `SendCC`, `WriteEvent`) reach `16:0` unsolicited, which is how push-manager's LED API already works. The same unsolicited write to `16:1` fails with `ENODEV`, confirmed on device — its kernel driver only accepts events from a sender it has an explicit subscription from. Fix: a one-time call to the *reverse* of `Client.Subscribe` (which subscribes our port to receive from a source) — make our own port the sender and `16:1` the destination, using the exported `IoctlSubscribePort`/`SubOff*`/`SubSize` constants directly (`core/alsaseq` has no built-in helper for this direction yet). `push-hack-slate`'s `src/usermode.go` (`connectTo`) has a working implementation. `EBUSY` from a repeat call just means it's already connected — not an error worth surfacing.

**⚠ Client numbering shifts at boot** if external MIDI devices are connected to the USB-A port or MIDI I/O ports before Push3 starts. Each additional device claims the next available client number, so the Push 3 built-in port that is normally at `16:0` may appear at `18:0` or higher. Typical numbering with a USB-A keyboard connected at boot:
- `16:0` — USB MIDI keyboard
- `18:0` or `20:0` — Push 3 Live Port

push-manager auto-detects Push 3 by scanning `/proc/asound/seq/clients` for "Ableton Push 3 Live Port" on each connection attempt (`detectPush3Port()`), so a shifted client is handled transparently — no manual intervention needed. The port selector dropdown (`GET /api/midi/ports`, `POST /api/midi/subscribe`) can still override the target; doing so disables auto-detect for that session. To restore stable numbering: disconnect external devices and reboot Push. Other hacks do the same with `alsaseq.Push3` (`core/alsaseq/push3.go`): call `Refresh` before each subscribe attempt, then use `Addr`, `Is` and `IsLivePort` instead of comparing with `Push3ClientDefault`. The loopback card (PHVAudio) also shifts the number: Push 3 is client 20 when PHVAudio is ALSA card 0.

#### Subscribing via ALSA sequencer (no cgo, pure Go ioctls)

```
1. open("/dev/snd/seq")
2. ioctl CLIENT_ID  (0x80045301) → own client ID
3. ioctl CREATE_PORT (0xC0A85320) — portInfo[168 bytes]:
     portInfo[0] = ownClientID   ← REQUIRED: kernel checks info->addr.client == client->number → EPERM if wrong
     name = "push-hack-monitor"
     capability = capWrite | capSubsWrite
     type = portTypeMidi | portTypeApp
4. ioctl SUBSCRIBE_PORT (0x40505330) — subscribe[80 bytes]:
     sender client = 16, sender port = 0
     dest client = ownClientID, dest port = 0
5. read() loop — blocks until events arrive; decode 28-byte snd_seq_event structs
```

**snd_seq_event layout (28 bytes):**
```
offset  0: uint8  type       (6=NoteOn, 7=NoteOff, 8=PolyPress, 10=CC, 11=PgmChange, 12=ChanPress, 13=PitchBend, 40=ActiveSensing, 130=SysEx)
offset  1: uint8  flags      (bit 2 set = variable-length / SysEx)
offset  2: uint8  tag
offset  3: uint8  queue
offset  4: uint64 time       (8 bytes)
offset 12: uint16 src addr   (client, port)
offset 14: uint16 dst addr   (client, port)
offset 16: [12]uint8 data    (for fixed events: note[0]=ch, [1]=note, [2]=vel; CC: [0]=ch, [1]=param, [2]=value)
```

For SysEx (`flags & 0x04` set): the 28-byte header is followed by a variable-length block whose length is `data[4..7]` as a uint32 LE pointer-sized field; Go reads the extra bytes off the socket in a second `read()`.

#### Sending MIDI into Live, and clock out of Live (2026-10-16)

Tested on AbletonOS v3.23 with Live 12.4.15b7. A hack can be a MIDI device
for Live, with no change to Live:

- **Live picks up a new port by itself.** A hack opens an ALSA sequencer
  port with `CapRead | CapSubsRead`. Within about 20 seconds, Live creates
  its own input port (`Ableton Live:midi_out_N`) and connects it to the
  hack's port. Live does not need to restart. In Push's MIDI settings, the
  port is listed as an input under its **port** name.
- **Notes play on the selected track.** Send to `alsaseq.Subscribers`, the
  address that reaches every port connected to yours. The selected track
  plays the notes, and Push lights its pads for them.
- **Clock needs one setting.** A port with `CapWrite | CapSubsWrite` is
  listed in Push's MIDI settings as an **output**, with Sync off. When the
  user turns Sync on, Live connects to the port. While the transport
  runs, Live sends Start (event type 30), 24 clock pulses per beat (36),
  and Stop (32). Nothing arrives while the transport is stopped.

On v3.23, client numbers moved again. `RtMidi Input Client` (128) holds
Push3's `Ableton Internal Input`, `RtMidi Output Client` (129) holds
`Ableton Internal Output`, and `Ableton Live` is client 130. Live 130 has
one `midi_in_N` or `midi_out_N` port per device. Find ports by name, not by
number. `core/alsaseq/testdata/seq_clients_device_v323.txt` is a real
capture of this layout.

#### Push3's LED writes and the surface takeover (2026-10-17)

Traced with `strace` on Push3 while Live played notes: Push3 writes pad and
button LEDs as note-on and controller events straight to its
`/dev/snd/seq` file descriptor, next to its periodic SysEx status
messages. A filter on libasound's `snd_seq_event_output*` functions did not
catch them; push-display now filters `write()` on that descriptor while
intercept is on. With it on, 22 of 22 LED events in 4 s of playback went
out as `SND_SEQ_EVENT_NONE`.

Two more facts for a hack that owns the surface:

- **Take it on a release.** Switching intercept on in the middle of a
  button chord hides the releases from Push3, which then believes the
  buttons are still held. Seen on device: Shift + Help to open, then Play
  acted as Shift + Play (the button lit, nothing played).
- **Push's User Mode button was seen to send no MIDI** in standalone on this date — later retested and found unreliable; see "User Mode" below for the corrected, repeatable finding (it does send MIDI, at least in every later test).

#### SysEx manufacturer / known messages

SysEx manufacturer ID: `00 21 1D` (Ableton). Every Push 3 message has the form
`F0 00 21 1D 01 01 <command> ... F7`. Command ids from `Push2/sysex.pyc` (Live 12.4.15, Push3 2.4.25-beta.1).
The values were read from the file on 2026-11-09:

| Id | Name | Notes |
|----|------|-------|
| `0x0A` | MODE_SWITCH | `00` Live mode, `01` User mode. Tested on device, see below. |
| `0x20` | PAD_VELOCITY_CURVE | Sent in chunks of 16 values |
| `0x26` | SET_PAD_PARAMETER | `26 07 <pad> <value> 00` |
| `0x37` | SET_AUDIO_CONTROLS | |
| `0x38` | GET_AUDIO_CONTROLS | The request lists control ids. The reply repeats each id with two value bytes. |
| `0x39` | POWER_COMMAND | `01` power off, `02` clear short press, `05` clear long press. Never send. |
| `0x3A` | GET_POWER_STATE | Battery and power button. See "Battery". |
| `0x3B` | SET_ARBITRARY_RGB_LED_COLOR | `3B 00 <led> r_lo r_hi g_lo g_hi b_lo b_hi`. Not tested on the device. |
| `0x3E` | GET_HOST_MODE | |
| `0x42` | GET_FIRMWARE_UPDATE_RESULTS | |
| `0x43` | GET_PAD_VELOCITY_CURVE | |

Audio-control ids: `0x0D` SAMPLE_RATE, `0x18` and `0x19` ADC_OVERFLOW_CH_0 and CH_1, `0x1E` DAC_VOLUME_MASTER,
`0x3A` EXT_SAMPLE_RATE, `0x3B` EXT_CLOCK_VALID, `0x3C` EXT_CLOCK_SEL. Touch-strip ids: `0x0C`, `0x0D`, `0x0E`
(X axis output type, CC number, relative down position) and `0x1A`, `0x1B`, `0x1C` (Y axis).

The hardware sends no SysEx on its own. At rest the Live Port and the User Port send only Active Sensing
(`FE`, about 3.7 per second). The External Port sends nothing (checked 2026-11-09). The other SysEx on the
Live Port are replies to polls from Push3: `0x3A` once a second and `0x38` about every 300 ms (sample rate,
external clock, ADC overflow flags). They carry no LED state and no touch data.

Full Push 2 MIDI implementation documented at https://github.com/Ableton/push-interface — Push 3 is a superset. For the exact Push 3 control→CC/Note assignments verified on hardware, see [`push3-button-map.md`](push3-button-map.md); for the LED color indices (same palette for pad Note-velocity and button CC-value), see [`push3-led-colors.md`](push3-led-colors.md).

#### User Mode — tested on device, standalone (2026-12-22)

Push 3's User mode is fully software-controllable — the physical "User Mode" button (CC 59, top-right cluster) is not required for any of this, and is just one more way to trigger the same switch.

**Trigger it with the `0x0A` MODE_SWITCH sysex**, sent to the Live Port: `F0 00 21 1D 01 01 0A 01 F7` (User mode), `F0 00 21 1D 01 01 0A 00 F7` (Live mode, reverts). Sent over the ALSA sequencer (python-rtmidi on-device; a raw `amidi -S` to `hw:0,0,0` fails with `Device or resource busy` since the kernel client already owns it — go through the sequencer, not the rawmidi device). The firmware echoes the exact sysex back out on both the Live Port and the User Port — no separate ack message.

**The physical button does the identical switch, and — corrected after retesting — does send MIDI.** Earlier in this same session it twice appeared to send nothing (subscribing to all three ports while pressing it showed only the input reroute, no button event), which is what the first version of this note said. Retested later the same day and it was completely reliable across repeated presses: the button sends **`CC 59` (127 on press, 0 on release)**, immediately followed by the firmware broadcasting the exact **`0x0A` MODE_SWITCH sysex** (`0A 01` or `0A 00`, alternating each press) as a notification — both the CC and the sysex land on **both** the Live Port and the User Port simultaneously. This is a complete, instant, reliable signal: a hack watching `16:0` (or `16:1`) for that sysex knows the instant the button is pressed and exactly which mode it's switching to, no polling or guessing needed. Why it looked silent twice earlier is unresolved — possibly a timing issue in that test, not reproduced since. Trust the repeated, reliable result over the earlier one until it's understood.

**What User mode does, confirmed either way it's triggered:**

- **Every control reroutes from the Live Port to the User Port**: pads, both encoder rows (CC 71–78), the jog wheel (CC 70/93/94/95), the tempo/volume wheel and their touches (CC 14/79, notes 8/10), the touch strip (pitch bend + note 12), and transport/edit buttons (CC 85/86/65 seen so far) all arrive on `16:1` instead of `16:0`. Pads also still carry full MPE (per-channel poly aftertouch, pitch bend, CC74) when the open track is an MPE instrument — confirmed, it is not stripped down to plain Note On/Off. The User Port already auto-connects to Live's own `midi_out_2` input (see the port topology above), so a hack reading `16:1` sees every raw control-surface event, independent of the Remote Script, with zero extra wiring needed to still reach Live.
- **LEDs follow the same split.** push-manager's `POST /api/midi/led` (and its other LED writes) target the Live Port and have no effect in User mode — a raw Note On (pad) or CC (button) sent **to the User Port instead**, velocity/value = palette index, lights it normally. Confirmed: two pads lit green over `16:1` while the display was simultaneously showing a custom color — input, LEDs and the screen are all independently drivable from a hack during User mode. A pad/button lit this way stays lit after reverting to Live mode until pressed or otherwise repainted — same already-documented pattern as Push Hack Home's surface hand-back (`CHANGELOG.md`, 0.2.1-alpha) — so a hack should clear or repaint what it lit before leaving User mode.
- SSH and push-manager's HTTP API stayed fully responsive throughout every test — the host side never hangs.

**One cosmetic difference between the two triggers**, and it doesn't matter in practice: pressed physically, the screen shows a plain logo (firmware-drawn — push-manager's `/api/display/screenshot` stayed byte-identical to the pre-switch Live frame, since it only sees what's written to the push-display shared framebuffer, not this). Triggered by the sysex instead, the screen just sits frozen on Live's last frame — Live's Remote Script never sees the rerouted input, so it has nothing new to draw, and nothing tells the firmware to swap to its logo either. Neither matters for a hack: **push-manager's display takeover reaches the real screen in both cases.** With Push 3 in User mode (either trigger), `POST /api/display/mode {"mode":2}` followed by `POST /api/display/frame` (raw BGR565) replaced whatever was showing with the pushed color on the physical panel — confirmed visually both times. So a hack can fully drive the screen *and* read raw control-surface MIDI from `16:1` at the same time, with Live running underneath untouched by either, triggered entirely from software.

**⚠ It could get stuck — root cause found and fixed 2026-12-23, after a long on-device investigation.** Across two sessions, User mode reliably wedged Push3 at the firmware level: every control stuck routed to the User Port, screen frozen, the physical User Mode button itself unresponsive, while push-manager's HTTP API and SSH stayed completely normal throughout (a firmware/input-layer hang, not a system hang). Only a full power cycle recovered it — an app-level `/etc/init.d/push3 stop`/`start` was tried many times, confirmed clean (the reacting hack verified dead first), and never once fixed it.

The actual cause: push-manager's MIDI intercept (`deviceIO.intercept`, `surface_io.go` — the mechanism that neutralizes button/pad events before Live's own RtMidi layer reads them, so a hack owning the surface doesn't leak input to Live) was never designed for a device already in User mode, where hardware has *already* rerouted every control away from the Live Port. Turning that software-level neutering on anyway — exactly what happens when an app calls `SurfaceOpen` right after the physical button, e.g. [push-hack-slate](https://github.com/anscarlett/push-hack-slate)'s User mode support — reliably wedges the firmware. This was isolated by bisection on real hardware: `connectTo`, `LightAll`/`ClearAll`, and even the raw display takeover API (`/api/display/mode` + `/api/display/frame`, no surface ownership at all) were each tested in heavy isolation and never wedged, repeatedly, under hard hammering of the button. Two delay-based fixes were tried first (on the theory it was a timing race) and neither helped — confirming it isn't about timing, but about the intercept flag being flipped on at all while in this state.

**The fix:** push-manager never has the intercept on while Push 3 is in User mode. One gate (`src/intercept.go`) makes every change to the intercept: Push Hack Home, the apps, `/api/midi/filter`, the chords and the MIDI tab. The gate reads the MODE_SWITCH broadcast:

- When Push goes to User mode, the gate switches the intercept off.
- If an app takes the buttons in User mode, the gate remembers the request and keeps the intercept off.
- When Push goes back to Live mode, the gate waits 120 ms. If the owner still holds the buttons, it then switches the intercept on.

The first version of the fix (skip the intercept in User mode) had no wedge in many enter and exit cycles on a device. The gate replaces that version. **The gate is not tested on a device yet.**

**Limit:** push-manager knows the mode only from the broadcast. If push-manager restarts while Push is in User mode, it assumes Live mode until the next switch.

Recovery, if it ever wedges again: `ssh root@push.local`, `/etc/init.d/push3 stop` then `start` restarts Push3 and Live (**loses unsaved Set changes**) but **does not fix this specific wedge** — confirmed repeatedly. Go straight to a full power cycle (hold power until off, wait ~15s, power on).

**BGR565 byte order note:** the field order is B(5) G(6) R(5), not R(5) G(6) B(5) — `0xF800` renders as pure blue, not red.

**`GET_HOST_MODE` is unrelated to Live/User state, for the record.** `0x3E` is a real, host-queryable command (`F0 00 21 1D 01 01 3E F7` gets a reply, unlike the passive-only `0x38`/`0x3A` polls) but its reply stayed `3E 01` in Live mode, in User mode, and after reverting, triggered either by sysex or the physical button — it does not track MODE_SWITCH state, so it's reporting something else (maybe "a host app is running"). Not needed anyway now that the button's own CC 59 + echoed sysex (above) gives a direct, instant signal.

**Confirmed working recipe: button-only entry/exit, screen and LEDs fully serialized to it.** A background process subscribed to the Live Port (`16:0`), watching for System Exclusive starting with `F0 00 21 1D 01 01 0A`: byte 8 `01` means the button just switched to User mode, `00` means it just switched back. Reacting to each: on `01`, `POST /api/display/mode {"mode":2}` then `/api/display/frame` paints the screen, and a raw Note On sent to the User Port (`16:1`) lights pads; on `00`, `POST /api/display/mode {"mode":0}` restores passthrough, and a Note On velocity 0 sent to the **Live Port** clears the pads (LEDs follow whichever port is currently live, per above). Tested over three full press/release cycles in a row — screen and pad row flipped instantly and correctly every time, fully reverted to normal Live operation after the last press, no wedge. No software-triggered sysex needed anywhere in this flow — the button alone drives the whole thing, which also sidesteps the button-entry/sysex-exit wedge pattern above by never mixing the two triggers.

### Audio — real hardware is exclusive, a virtual sound card works (2026-08-27)

The XMOS chip exposes Push 3's speaker and headphone jack as a standard
Linux USB audio device (`card 0`, id `A3`). Live opens this device once
and keeps it open. A second process that opens the same device gets a
`Device or resource busy` error, even when idle. This is normal Linux
behavior for a real sound card with one owner. It is confirmed with
`speaker-test` against `hw:0,0` while Live runs: the open fails right
away, with no visible process holding a matching file handle — the
Linux USB audio driver itself holds the device, below the level a
second process can see or share.

A working alternative is a virtual sound card, built from the Linux
kernel's own ALSA Loopback driver (`sound/drivers/aloop.c`, kernel
config option `CONFIG_SND_ALOOP`). Push 3's kernel supports this
option, but Ableton does not ship the built file. The GPL source
release for Push 3 firmware v2.4.2
(`resources/push-assets/push3-242-gpl-sources.tgz`, see the section
above for its origin) has the full kernel source and its exact build
config, so a matching module can be built outside the device and
loaded with `insmod`. Module signing is on for this kernel but not
enforced (`CONFIG_MODULE_SIG_FORCE` is not set), so an unloaded, unsigned
module still loads — it only marks the kernel as tainted.

This module, once loaded, shows up in Live's own audio device picker
on Push 3's screen, the same way any real audio device does. A small
patch renames it from the generic "Loopback" to "Push Hack Virtual
Audio", so a user can tell it apart from the real hardware. Full build
and deploy steps, plus a small test tool for feeding audio into it,
are at [federico-pepe/push-hack-audio-loopback](https://github.com/federico-pepe/push-hack-audio-loopback)
(a catalog-installable module split out of this repo).

This card is also how a third-party DSP plugin gets its audio out of
Push 3's real speaker — see
[`push3-dsp-hosting.md`](push3-dsp-hosting.md) for the full working
chain, built on [federico-pepe/push-hack-braids](https://github.com/federico-pepe/push-hack-braids).

One timing detail matters for clean audio through this virtual card.
Push 3's kernel updates its clock every 4 milliseconds
(`CONFIG_HZ=250`), and the Loopback driver uses this same clock by
default. Live's own audio buffer is often much smaller than this,
around 3 milliseconds. This mismatch causes audio to arrive in uneven
bursts, heard as clicks and stutter, even though no buffer error is
ever reported. **The fix: raise Live's own audio buffer size** (for
example to 512 samples) in its audio settings on Push 3's screen. A
larger buffer absorbs the mismatch and the audio comes through clean.
Pointing the Loopback driver at a faster clock instead does not work:
its `timer_source` setting only supports another real sound card's
clock, and Push 3's own USB audio driver does not support this kind of
clock sharing.

Full write-up, including the two approaches tried and dropped before
this one (Ableton Link's audio extension, and an LD_PRELOAD hook
inside Live's own process): `plans/2026-08-27-push-audio-virtual-device.md`.

### Audio — Ableton Link Audio between Live and a hack (2026-11-07)

Live 12.4 on Push 3 Standalone sends and receives Link Audio. A process on the Push joins the Link session as a peer, and Live lists its channels as an input type.
Tested with a small peer on a Push 3, then with push-audio-loopback:

- A peer on the same Push finds Live with no setup, over `wlan0`. It also works with Wi-Fi off.
- Live offers one channel for each track, return and Main. Buffers are stereo `int16`, 44100 Hz (Live at 48000, 88200 and 96000 Hz kept working), about 345 buffers per second.
- Live ignores buffers that carry its own timestamps, at any offset from +20 to -100 ms. It plays buffers stamped with a sample counter that starts 40 ms after "now". Stamps from the clock for each buffer play with glitches.
- A sink sends only while a source listens. Live sends a channel only while a source listens.
- A peer takes the tempo of the session. It must never set it.
- When Live uses `A3` for input only, the `A3` playback stream is free. A process can open `hw:A3,0` (`S24_3LE`, 16 channels) and play to the physical outputs. We did not build on this.

Build facts for a binary on the Push: glibc is 2.35 and there is no `/lib64`. The loader is `/lib/ld-linux-x86-64.so.2`.
A static libstdc++ from Debian bookworm (glibc 2.36) asks for `arc4random`, and the loader refuses the binary. push-audio-loopback defines its own copy.
`ps` and `pgrep` do not show a process by its name when it runs through the loader. Use `pidof ld-linux-x86-64.so.2`. `scp` to the Push needs `-O`.

See [audio-bus.md](audio-bus.md) and `plans/2026-11-05-link-audio-for-hacks.md`.

### External-facing USB personality — gadget theory tested and killed (2026-08-25)

Ableton's v2.4.2 GPL source release (`resources/push-assets/push3-242-gpl-sources.tgz`,
gitignored, ~725MB Yocto/OpenEmbedded dump — kernel + stock GPL package
sources, not the proprietary rootfs) has this in the kernel config
(`sources/x86_64-oe-linux/linux-push3-*/kernel.config`):

```
CONFIG_USB_GADGET=m
CONFIG_USB_LIBCOMPOSITE=m
CONFIG_USB_CONFIGFS=m
CONFIG_USB_CONFIGFS_F_MIDI=y / F_UAC1=y / F_UAC2=y / F_HID=y / F_FS=y
```

Read on its own, that looks like evidence the SoC composes the external,
host-facing personality (display/MIDI/audio/`xPort`) as a Linux USB gadget.
**Checked live on the device (SSH, 2026-08-25) and this is wrong** —
worth recording the correction, not just deleting the wrong guess:

```
$ ls /sys/kernel/config/usb_gadget/
ls: cannot access '/sys/kernel/config/usb_gadget/': No such file or directory
$ ls /sys/class/udc/
ls: cannot access '/sys/class/udc/': No such file or directory
```

No gadget instance, no USB Device Controller registered at all — the
kernel merely has the *capability* compiled in as loadable modules; nothing
instantiates it on this unit. The `pci_ep` configfs group is mounted
instead (`mount | grep configfs` → `configfs on /sys/kernel/config`,
containing only `pci_ep/`, unrelated to USB gadget).

**What `lsusb -t`/`lsusb` show instead, from the SoC's own perspective
(it is host, not device, on this link):**

```
Bus 01.Port 1: Dev 4, Class=Hub, Driver=hub/4p         <- 0424:2534 (SMSC/Microchip hub)
    Port 4: Dev 5, 2982:1969 "Ableton Push 3"          <- the XMOS-driven device, 7 interfaces
```

`2982:1969` — the exact same VID:PID and 7-interface layout (vendor
display, 4-5 audio-class interfaces including MIDI streaming, vendor
`xPort`) that push-tethered-app's docs describe seeing from an *external*
host computer over the tether cable. **Leading hypothesis now:** there is
no SoC-generated gadget at all. The XMOS chip's own USB device is what
directly presents to whichever side is currently allowed to see it — the
SoC itself in standalone mode (as captured above), an external tethered
computer in controller mode — mediated by the hub (`0424:2534`) and
whatever the leftmost mode-switch button actually toggles at the hub/mux
level. Simpler than the gadget theory, and fits the "mutually exclusive,
not concurrent" behavior push-tethered-app's docs already established
without needing a separate explanation for it. Still not proven — would
need catching the hub's port assignments changing between standalone and
controller mode to confirm.

This also means the previous version of this section's claim — that
`xPort` might be a *relay* of the SoC-composed gadget's own interface 6 —
doesn't hold up either; simpler explanation now is `xPort` (host-facing
interface 6) *is* XMOS's own interface 6 directly ("Purpose
unknown" per the table above), not a relay of anything.

### Live↔Push3 IPC sockets (2026-08-25/26)

Three Unix-domain sockets under `/data`, all standalone-mode only — this is
local IPC between Push3's *onboard* Live and its *onboard* hardware-control
app, not reachable over a USB tether from an external computer:

```
/data/live-to-push-midi-ipc-channel
/data/push-to-live-midi-ipc-channel
/data/push-flip-api-ipc-channel
```

**Topology** (via `strace -p` on both endpoint processes as root — both
processes' `/proc/<pid>/fd` need root even though `ps` shows owner
`ableton`): `/opt/push3/Push3 --faceless` is the server for
`live-to-push-midi-ipc-channel`; `/opt/push3/Live` is the server for the
other two.

**These sockets do not carry MIDI.** `aconnect -l` shows Push3's own
`--faceless` app doing its real MIDI over the kernel ALSA sequencer —
`RtMidi Input/Output Client` wired straight to Push 3's own `Live Port`,
the exact same kernel MIDI port an externally-tethered host uses. Traced
`push-to-live-midi-ipc-channel` and `live-to-push-midi-ipc-channel` live
during real pad touches and playback: both stayed completely silent every
time.

**`push-flip-api-ipc-channel` is active, Live→Push3 only, framed but not
decoded.** Every message so far has the same envelope: a 9-byte header
(`01 00 00 00 00 00 00 <hi> <lo>`, big-endian 16-bit at the end) followed
by a second, variable-length payload in the same `sendmsg` call — and that
second field's length is exactly what the header's trailing 16-bit value
encodes (confirmed: header said `0x00A0` = 160, the payload was 160 bytes).
So the header is a **type + length prefix**, not a value of its own — an
earlier pass mistook the length field for audio-meter data and drew a
now-retracted L/R-stereo conclusion from it. The actual payload is
structured binary containing readable ASCII fragments (`sig `,
`{ablelive`, repeated within a single message) — looks like an internal
Ableton object/signature serialization, not raw sensor or meter data.
Traffic only appears during real activity (touches, transport running) and
stops the instant the transport stops; the payload itself is undecoded.

**Next step, if picked back up:** capture full raw messages to a file for
offline, tool-assisted parsing instead of reading truncated `strace`
output live over SSH — the payload is real structured data and deserves
that, but is a bigger reverse-engineering task than this session's ad hoc
probing was set up for.

**Unrelated quirk found along the way — not a push-hack bug.**
`/data/logs/Push3.log` has logged `MidiHub: Failed to push MIDI message to
outgoing queue` at a rock-steady **~800/minute (~13.3/sec)** ever since its
first occurrence, **2026-06-17T12:32:06**, with no drift — the "escalating"
read in an earlier version of this note was a misread of a cumulative
counter, not an actual increase. `Push Hack Automation`'s CC-sending toggle
(bound to Push's Play button) was a suspect, but its on/off state only
changed today from deliberate button presses; the error rate stayed flat
for weeks before that with nobody touching the device, ruling it out.
`MidiHub` is Live's own internal (proprietary) subsystem — no source
access, so this isn't something fixable from push-hack or
push-tethered-app. Left as a known device quirk, not investigated further.

### Mouse/keyboard, live test — confirmed working end-to-end (2026-08-25)

`modprobe usbhid` loads cleanly. A Keychron K2 keyboard plugged into the
USB-A port enumerates as 4 separate HID input devices (base keyboard,
consumer control, system control, an extra keyboard interface — standard
for a composite USB keyboard), on hub port `1-1.2` — the same internal hub
(`0424:2534`) XMOS sits on at port `1-1.4` (see the USB gadget section
below). `dmesg` shows a clean `usbkbd`/`hid-generic` probe, `hidraw0`/
`hidraw1` created.

**Nothing else was holding the device** — `fuser` on every `/dev/input/eventN`
it created came back empty, meaning Xorg (confirmed running at boot) is
not consuming it, at least not by default. Raw keystrokes are delivered
correctly: reading `/dev/input/event4` while typing captured real
`input_event` structs, decoded (`EV_KEY`, codes 30/31/32 = KEY_A/S/D,
press then release) matching keys actually typed.

**One real constraint found:** the `ableton` account (the normal,
non-root SSH account) is **not** in the `input` group
(`groups ableton` → `users disk audio messagebus realtime`, no `input`),
and `/dev/input/eventN` is `root:input 0660` — so reading it requires
either running as `root`, or a one-time provisioning step (add `ableton`
to the `input` group, or a udev rule relaxing the permission) before a
hack running as the normal user can read keyboard/mouse input itself.

**Conclusion: the kernel/driver path is fully proven.** A standalone hack
*can* read a real mouse/keyboard plugged into the USB-A port today, once
`usbhid` is loaded and the permission issue above is provisioned for. See
below, though — the more direct, no-code-needed path turned out to be
even more useful.

### Keyboard shortcuts control the onboard Live, reflected on Push's own screen — no hack needed (2026-08-25)

The single most useful finding of this whole session. Federico typed real
Ableton Live keyboard shortcuts (`Ctrl+N` = New Live Set, `Ctrl+T` = new
audio track, `Ctrl+Shift+T` = new MIDI track) on the keyboard plugged into
the USB-A port, **and watched them execute live, visible on Push 3's own
physical screen** — new set created, new tracks appearing.

**Mechanism, traced end to end:**

1. `usbhid` enumerates the keyboard (see above).
2. There's a delay before anything claims it — the first `fuser` check
   (run right after plugging in) showed nothing holding
   `/dev/input/eventN`. A later check, after Federico's shortcut test,
   found **`Xorg` (PID 625) now holding `event4`-`event7` open** — udev
   hotplug detection with some startup lag, not instant.
3. `/opt/push3/Live` (PID 889, the full bundled Ableton Live, already
   confirmed running earlier this session — standalone mode) is a normal
   X11 client on display `:0`. Once Xorg owns the keyboard, Live receives
   ordinary X key events and runs its own native shortcuts exactly as it
   would on a desktop — nothing Push-specific about this part at all.
4. Live's resulting session-state change (new set, new tracks) reaches
   **Push3's own onboard app** (`--faceless`, direct DRM/KMS,
   confirmed earlier to never read X11/evdev itself — that part still
   holds) via IPC, not via any screen-sharing/mirroring — almost
   certainly through `push-flip-api-ipc-channel` (see the IPC sockets
   section above), which is exactly the kind of state-sync channel this
   finding implies must exist. Push3's app then redraws its own native
   Push-style UI to reflect the new state, using its own DRM/KMS
   framebuffer — Federico is seeing Push's own rendering of Live's state,
   not a pixel mirror of Live's X11 window.

**Practical consequence — bigger than the "read raw evdev, draw our own
UI" plan this section originally scoped:** a keyboard plugged into Push 3
standalone can *already*, today, with zero new code, drive real,
visible-on-Push's-own-screen actions, just by using Live's existing
keyboard shortcut set. No need to reverse-engineer the display protocol
or write a custom input-reading hack to get *this* class of interaction —
it's Live's own shortcut surface, for free. Untested but very likely true
by the same mechanism: text entry (e.g. typing to rename a track) and
mouse input, since both are ordinary X11 input Live already handles like
any desktop app.

**Still true, unchanged:** Push3's own app doesn't read keyboard/mouse
*directly* — everything above flows through Live. A hack wanting keyboard
input Live doesn't already expose a shortcut for still needs the
`/dev/input/eventN` route from the previous section.

### Intercepting XMOS traffic — LD_PRELOAD hook (`hacks/push-display`)

**Status: IMPLEMENTED and deployed.**

Push3 links against `/opt/push3/lib/libusb-1.0.so`. `LD_PRELOAD` resolves symbols before rpath, so a hook library in `/data/push-hack/` can intercept all `libusb_bulk_transfer` / `libusb_submit_transfer` calls.

**Injection point:** `/etc/init.d/push3` has `export LD_PRELOAD=/data/push-hack/hacks/push-display/push_hook.so` added before the `start-stop-daemon` line. Environment propagates through Python launcher → Push3.

**Deployed files:**
- `hacks/push-display/src/push_hook.c` — the hook (C, cross-compiled linux/amd64 via Docker gcc:12-bullseye)
- `hacks/push-display/Makefile` — Docker-based build: `docker run --rm --platform linux/amd64 gcc:12-bullseye`
- `hacks/push-display/hack.json` — `"binary": ""` (no Go binary; service.initd patches init.d/push3 and deploys the .so)
- Deployed to: `/data/push-hack/hacks/push-display/push_hook.so`
- Log: `/data/push-hack/logs/push-hook.log`

**Shared memory control block** (`framebuf`):
- File: `/data/push-hack/hacks/push-display/framebuf` (655,376 bytes, world-writable `0666`)
- Created by the hook constructor on first load; push-manager mmaps it R/W for control
- Layout (must stay in sync between `push_hook.c` and `display.go`):

```c
typedef struct __attribute__((packed)) {
    uint32_t magic;               // 0x50555348 ("PUSH")
    uint32_t version;             // 1
    uint32_t mode;                // 0=passthrough, 1=bar overlay, 2=full takeover
    uint32_t frame_seq;           // incremented by push-manager on each frame write
    uint8_t  pixels[655360];      // raw BGR565, no XOR — hook applies XOR on copy
} push_display_shm_t;             // total: 655376 bytes
```

**Permissions note:** `start-stop-daemon` fires the constructor as root before exec-ing as `ableton` (uid=1000). Root creates `framebuf` as `root:root 644`; ableton can't mmap R/W. Fix: `fchmod(fd, 0666)` after ftruncate in `shm_init()`.

**Display modes:**
- `0` = passthrough — hook does nothing, Ableton Live UI shows normally
- `1` = bar overlay — paints orange `#FF5500` bar (20px high) at top of every frame
- `2` = full takeover — replaces entire frame with `shm->pixels[]` content; push-manager writes images here

**What a hook could also enable (not yet implemented):**
- Write MIDI OUT to `ep_03` → LED control (custom pad colors)
- Probe `ep_84` → battery, other hardware state

**Note:** Reading MIDI IN (`ep_83`) from the libusb hook does NOT work — the ALSA kernel MIDI driver owns that endpoint. MIDI interception must go through the ALSA sequencer (see MIDI section above). `hacks/push-manager` implements this via direct ALSA seq ioctls in `src/midi.go`.

#### MIDI event neutralization via `snd_seq_event_input` hook

`push_hook.so` also intercepts `snd_seq_event_input` from `libasound.so`. This function is called by RtMidi inside Push3's process each time a sequencer event arrives. When `midiflt->enabled`, the hook overwrites the event's `type` byte with `0` (`SND_SEQ_EVENT_NONE`) before returning to the caller — Live sees no input. The event is not dropped; overwriting `type` instead avoids blocking or timing disruption to Push3's MIDI processing loop. SysEx (`type 0x82`) and Active Sensing (`type 0x28`) always pass through unchanged.

Our ALSA sequencer subscription in `src/midi.go` is a separate subscriber at the kernel level — it receives events directly from client 16 before they reach any application, so all events appear in the MIDI monitor regardless of filter state.

**`midiflt` shared memory file:** `/data/push-hack/hacks/push-display/midiflt`

Created by push_hook.so constructor alongside `framebuf`. 16 bytes, permissions `0666`:

```c
typedef struct __attribute__((packed)) {
    uint32_t magic;    // 0x4D464C54 ("MFLT")
    uint8_t  enabled;  // 0=passthrough, 1=intercept active
    uint8_t  reserved[11];
} push_midiflt_shm_t;
```

`push-manager` mmaps this file R/W and exposes `POST /api/midi/filter` and `GET /api/midi/filter/status`. Intercept state persists in the file across push-manager restarts; it is only reset when push_hook.so is reloaded (Push3 restart).

#### LED state after intercept OFF (2026-10-04)

Push3 does not track LEDs that another process wrote. `clearAllLEDs` (intercept
ON) sets every button and pad LED to 0 through the Live Port. Push3 sends an LED
only when its own state changes, so after intercept goes OFF the buttons and the
pad grid stay dark until something changes in the app. Tested on device:

- A **Shift** press makes Push3 repaint all **button** LEDs.
- A **pad-mode change** (press Session, then Note, or the reverse) makes it
  repaint the **pad grid**. Pressing the mode button you are already in does
  nothing.
- push-manager does the same at start. If the intercept was on when push-manager
  stopped (a restart, or a Push Hack update), the old process cleared the LEDs and
  never repainted them. At start, `clearStaleSurface` (`release.go`) notes this,
  and `main.go` sends the repaint once MIDI is up (2026-10-20).
- You can send these presses yourself. Push3's own MIDI input is the ALSA port
  `Ableton Internal Input` (client "RtMidi Input Client", client 128 on the
  tested device, `W` capability). A CC written to it reaches the app as if the
  hardware sent it. Find it by name, not by number. The Push hardware itself is
  client 16, and Push3's output port `Ableton Internal Output` (client 129) is
  not subscribable.

`led_restore.go` in push-manager uses this: 600 ms after intercept goes OFF it
taps Shift, then the other pad-mode button, then the current one.

**Reference implementation:** [schwung-spi](https://github.com/charlesvestal/schwung-spi) does this for Ableton Move (SPI instead of USB) — same shadow-buffer + callback pattern.

**Risk:** Requires Push3 restart. Hook bugs could crash Push3 / Live. Keep hook minimal and always call-through to real libusb.

**`usbmon` not available** — kernel module not present in `5.15.48-intel-pk-preempt-rt`. Cannot sniff traffic non-destructively.

---

## Restarting Push3 safely (2026-10-17)

`/etc/init.d/push3 stop` runs `kill -9` on Push3's launcher and every
process under it, Live included. Live then reports "Detected a prior
crash" at its next start, offers to recover the set, and loses
preferences it had not saved (for example Sync on a hack's MIDI port).
push-hack's `install.sh` and push-display's service restart Push3 this way
(three times per push-display install).

Ableton's own scripts ask Live to quit gracefully with SIGTERM:
`/opt/push3/power.sh` (power button) and `/opt/push3/reboot.sh` (used by the
software updater). `reboot.sh` only makes Live quit; the updater does the
reboot. Run outside an update, Live stays down until the next power cycle.
The safe way to restart today is the Push's own power button.

`power.sh` touches `/data/settings/.shutdown` before it asks Live to quit.
That file is a command, not a log: when Live exits and the file exists, the
launcher powers the device off and deletes it. Never create it to test
something.

### What a power-button press does (tested 2026-10-20)

A short press does not run `power.sh`. Push3 itself asks the question
"Asking user whether they want to shut down" on the Push screen. Push3 writes
this line to `/data/logs/Push3.log` (twice, or "repeated 2 time(s)"). The
script runs after the user answers yes. We did not test a long hold.

We tested a short press on a Push 3 (AbletonOS 3.23). While the question was
on screen:

- `/data/settings/.shutdown` did not appear.
- Live kept running (same PID).
- The four Linux input devices (`/dev/input/event0` to `event3`) gave no
  event. The two "Power Button" devices are ACPI devices, and the XMOS does
  not use them.

The press does show on MIDI. It is a flag in the power-state reply that Push3 polls once a second
(see "Battery"). `status` bit `0x08` is a short press and bit `0x10` is a long press:

```
F0 00 21 1D 01 01 3A 2A 64 F7     plugged in, 100 %, short press waiting
F0 00 21 1D 01 01 3A 08 5E F7     unplugged, 94 %, short press waiting
```

The flag stays up until Push3 clears it with `POWER_COMMAND` (`39 02` for a short press, `39 05` for a
long press). So the same message repeats while the flag is up. A listener must act on the change from
"no flag" to "flag", not on each message. On 2026-10-20 we saw four presses and four `2A` messages while the
Push was plugged in at 100 %. The `2A` message was `22` plus the flag `08`.

We read the port with `aseqdump -p 16:0,16:1,16:2`. We saw bit `0x08` only. We did not test the long hold
(bit `0x10` comes from `Push2/sysex.pyc`, `LONG_POWER_BUTTON_PRESS`). We also did not see a press on
battery power, but the level and supply bits do not change where the flag sits.

push-manager reads this port already. It decodes the reply in `power.go`. On the change to "flag up"
(short or long, any level, plugged in or not), it gives the surface to Live (`release.go`,
`Surface.PowerPress`). Then the question is visible and the buttons work. Nothing latches: after Cancel,
Shift + Help opens Home again. This covers Home, apps, the Shadow UI and old hacks that take the screen
themselves (Keyboard Visualizer): if the intercept is on or the screen is not Push3's, both go back to Live.
With nothing held, a press changes nothing.

Before 2026-11-09 push-manager matched only the exact bytes `3A 2A 64`. That is a short press with the
supply plugged in and the battery at 100 %. A press on battery, or at 94 %, did not release the surface.

An earlier version watched `/data/settings/.shutdown` (removed 2026-10-20).
That file changes only after the user answers the question, so that watcher
could never work.

## The notes played on the pads (2026-10-17)

The pads do not reach Live as a MIDI input. Push3 turns a pad into a pitch
with its own layout (scale, root, octave, In Key or Chromatic) and plays it
on the selected track by its own path. In `/proc/asound/seq/clients` the
Push's Live Port goes to Push3's RtMidi client, not to Live. Live's tracks
default to the input "Ext: All Ins", and that input hears none of the pads.

A track can take another track as its input, though, and then gets what
that track plays, the notes played on the pads included, after its MIDI
effects with the channel "Post FX". This is how a hack hears the pads:
PushHack's `listen_on` (push-manager `POST /api/live/listen`) keeps a
silent track whose input follows the selected track and whose output is
the hack's MIDI port. For Live to offer that port to a track, switch
**Track** on for it in Push's Settings > MIDI, once.

## Notes for hack authors

- **Install to `/data/push-hack/`** — writable by `ableton`, survives firmware updates that only touch `/opt`
- **Never write to `/opt`** — read-only, would require remount and risks bricking on OTA update
- **Nice 19 + memory cap** — hacks must not compete with Live's real-time audio engine
- **Port range for hacks**: 7701+ (stock Push only uses 22 and local 53)
- **Log to `/data/push-hack/logs/`** — follows Ableton's own convention (`/data/logs/`)
- **Python 3.10 available** for lightweight scripting hacks that don't need a compiled binary
- **D-Bus session** runs as `ableton` user — potential IPC avenue for future hacks that interact with Live
- **`/data/settings/Options.txt`** — Live options file, same format as desktop Live's `Options.txt`; may be useful for future hacks

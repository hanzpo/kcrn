# kcrn plan

kcrn is a terminal app that does what the Keychron Launcher does. It talks to the device over raw HID, from Go, with a Bubble Tea UI.

The research is in [docs/research/launcher.md](docs/research/launcher.md) (the Launcher bundle) and [docs/research/firmware-and-prior-art.md](docs/research/firmware-and-prior-art.md) (Keychron's QMK fork, VIA, other tools, Go libraries).

## Sources of truth

1. The Launcher bundle. It is what shipped firmware answers to. When it and the public source disagree, the Launcher wins. Example: the Launcher sends `A7 15` to jump to the bootloader, but the public `2025q3` branch has no handler for it.
2. Keychron's QMK fork, branch `2025q3`, `keyboards/keychron/common/`. Used for exact byte layouts and for the HE profile struct.
3. Upstream QMK `quantum/via.c` for the stock VIA commands.
4. Real hardware: a Keychron V1 Knob (`3434:0311`, firmware 2.0.0, STM32) and a Keychron Link-KM receiver (`3434:D026`).

## Scope

Every Launcher page, for every device class the Launcher supports:

| Area | Contents |
|---|---|
| Connect | Device list, receiver handling, version and feature detection, definition loading |
| Keymap | Layers, knobs, all keycode groups, Keychron custom keycodes, tap-hold, layer keys, reset single key, import/export (Launcher-compatible JSON with MD5) |
| Macros | 16 slots, text/tap/down/up/delay, macro repeat |
| Lighting | rgb_matrix effect/brightness/speed/colour, per-key RGB, mixed RGB regions, OS indicator LEDs, light strip |
| Key settings | Snap Click (SOCD), latch/turbo keys |
| Hall effect | Profiles, actuation, rapid trigger, DKS, toggle, DKR, turbo, gamepad axis and curves, snap tap, live travel view, calibration, switch type |
| Advanced | Debounce, sleep timers, poll rate (USB and 2.4G), NKRO, performance mode, DIP switch function, OS/language |
| Pointer boards | DPI levels, angle, combos, gestures, auto mouse layer, touch |
| Screen boards | Wallpaper upload, clock, font colour, wallpaper mode |
| Mice and trackballs | DPI, poll rate, sensor, debounce, buttons, macros, light, HE trigger, motor, scroll, angle, profiles, sleep |
| Receiver | Paired device state, gamepad switch, receiver key and light settings |
| Firmware | Main MCU (all bootloader types), wireless module, receiver, mouse |
| Tests | Matrix key test, HE live travel, typing test |

Left out, with reasons:
- Quick Start / assist: it needs Keychron's closed desktop helper on `localhost:23333`. kcrn still supports the A1-A55 keycodes in the keymap.
- Feedback form, AI chat, telemetry: these are Keychron services, not device features.

## Stack

| Part | Choice | Why |
|---|---|---|
| UI | Bubble Tea v2, Lip Gloss v2, Bubbles | Asked for. v2 has better key and mouse input and true colour |
| HID | `github.com/sstallion/go-hid` | Active, BSD-2, exposes usage page and usage on all OSes, has read timeouts. Needs cgo (bundles hidapi) |
| USB DFU | `github.com/google/gousb` | For DfuSe (STM32, AT32) and WB32 bulk, so the user does not need `dfu-util` |
| Serial | `go.bug.st/serial` | Nordic DFU for `PCA` boards |
| Config/cache | `os.UserCacheDir()/kcrn` | Definitions, keycode tables, firmware files |
| License | MIT | No bundled GPL definitions; they are downloaded at run time |

Platforms: macOS first, then Linux (udev rule doc) and Windows. Release builds with GoReleaser; cgo means one build per OS.

## Layout

```
cmd/kcrn/            main, flags (--device, --definition, --demo)
internal/hidio/      device enumeration, one-in-flight queue, reply routing, async events
internal/via/        stock VIA commands, keymap buffer, macros, lighting channels
internal/keychron/   0xA0-A3, 0xA7 misc, 0xA7 0x20 pointer, 0xA8 RGB, 0xA9 HE, 0xAC screen
internal/receiver/   0xB1-B5 receiver commands and forwarding
internal/mouse/      8k, 4k, 8k_nordic, 1k, kc_lite protocols, trackball
internal/keycode/    the four VIA keycode tables, names, Keychron custom keycodes
internal/definition/ fetch, cache, parse definitions and product data; local JSON
internal/device/     one model per device: feature set, state, read/write methods
internal/firmware/   download, bootloader jump, flashers (DfuSe, WB, XJ, XJ_NEW, Nations, NXP, PCA, BT module, CFU, mouse)
internal/emu/        fake devices with recorded replies, for tests and --demo
internal/tui/        app shell, pages, keyboard renderer, widgets
```

## How it talks to a device

- Open by usage page and usage: `FF60/61` (keyboard and receiver), `8C/1` (bridge, BT module), `FFC1/1` (8K mouse), `FF0A/1` (4K mouse).
- Packets are 32 bytes, report ID 0 (64 on screen boards and mice). Pad with zeros.
- One command in flight. Timeout 1 s, 3 retries, as the Launcher does. A timeout means "not supported".
- Match a reply on byte 0, and on byte 1 for grouped commands (`A7`, `A8`, `A9`, `AB`, `AC`). Do not check the full echo: Keychron puts a status byte at byte 2.
- Read every reply, sets included. A skipped reply becomes the answer to the next command.
- Route unasked reports to an event channel: `A3` layer change on each Fn press, `A7 11` after a factory reset, `A7 0D` on a poll-rate combo, `A9 11` profile change, `BC`/`E2` receiver link state, mouse `E1`/`E2`.
- Clamp every length to 28 and every index to the definition. Out-of-range reads hang some firmware until reconnect.

Connect sequence for a keyboard (from the Launcher):
1. `01` VIA protocol. `02 04` definition version N.
2. Fetch `static/device/{vpid}/json/{v2|v3}[-N].json` and `vapi/v2/product/{vpid}`.
3. `11` layers, `A0` Keychron version, `A2` feature bits, `A3` layers, `A1` firmware string.
4. Read only the settings the feature bits allow, then keymap, knobs, macros.
5. `A8 01` for per-key and mixed RGB. `A9 01` on HE boards.

Through a receiver: `B1`, then `B2` gives the paired board's VID/PID, then `B3`, then plain VIA through the receiver. Board silent for 2.5 s means wireless config is not supported for that board.

## Versions that change the wire format

| Version | From | Changes |
|---|---|---|
| VIA protocol | `01` | Definition v2 or v3, keycode table (≤9, 10, 11, 12-13), macro format, matrix test offset |
| Keychron version | `A0` | Feature-bit layout, NKRO bit layout |
| Misc version | `A7 01` | Poll-rate layout (v3 adds 2.4G) |
| HE version | `A9 01` | Profile layout, units (0.1, 0.01, 0.001 mm), field widths |

Each is a branch in the codec. Tests cover each branch with fixed byte vectors.

## Definitions and keycodes

- Primary: Keychron's endpoints (`launcher.keychron.com/static/...` and `/vapi/v2/...`), cached, with a plain generic User-Agent.
- Fallbacks: Keychron's `via_json/` files from their QMK fork, then `usevia.app/definitions/v3/{vpid}.json`, then a local file (`--definition`).
- `layouts` in Keychron files is already parsed (`keys[]` with x, y, w, h, r). VIA files use KLE; kcrn parses both.
- Custom keycodes come from the definition's `customKeycodes` order (`_QK_KB + i`). Never hard-code them; the list differs per board.
- Keycode names and groups come from `static/layouts/keycode-{lang}-{mac|win}.json`. Numeric values come from the protocol's table.

## UI

Follows the Launcher's layout, as a terminal app:

- Left: page list (Keymap, Lighting, Macros, Key settings, HE, Advanced, Firmware, Test). Only pages the device supports.
- Top: device name, connection (USB/2.4G/BT), firmware, layer tabs.
- Centre: the keyboard, drawn from the definition. One key unit is about 6 columns by 3 rows; a 75% board is about 100 columns. Smaller terminals get a compact 4x2 key size. Key legends from the keycode table.
- Bottom: the editor for the selected key or setting, and a one-line key help bar.
- Colour: per-key RGB shows as the key's background in true colour. The current HE actuation shows as a number in each key.
- Input: arrows/hjkl move, Enter edits, mouse click selects a key, `/` searches keycodes, `?` help. Writes go to the device on confirm; a status line reports failures.
- Look: system terminal colours, sentence case, no emoji, no gradients.

CLI subcommands for scripting: `kcrn list`, `kcrn info`, `kcrn keymap export|import`, `kcrn flash <file|latest>`.

## Order of work

Each step ends with tests passing, a commit, and a push.

1. `hidio` + `--probe`: enumerate, open the V1 and the Link-KM, send `01`, `A0`, `A1`, `A2`. Confirm framing on real hardware.
2. `emu`: fake K2 HE and M6 8K from the Launcher's built-in demo replies, plus a recorded V1. All later tests run on these.
3. `definition` + `keycode`: fetch, cache, parse both layout formats, all four keycode tables.
4. TUI shell and keyboard renderer, read-only keymap.
5. Keymap editing, knobs, tap-hold, layer keys, import/export.
6. Macros and macro repeat.
7. Lighting: VIA channels, per-key RGB, mixed RGB, indicators, light strip.
8. Advanced settings and key settings (Snap Click, latch).
9. Receiver path (Link-KM).
10. Hall effect: profiles, travel, advanced modes, snap tap, curves, gamepad, live travel, calibration.
11. Pointer and screen boards.
12. Mice and trackballs.
13. Firmware: STM DfuSe first (V1), then WB, AT32, HID bootloaders, Nordic, BT module, CFU, mouse.
14. Tests page, typing test, CLI subcommands, release builds.

## Hard parts

- **No hardware for most classes.** Only the V1 and the Link-KM are here. HE, screen, pointer and mouse code can be tested only against the emulator, which comes from the Launcher's demo replies and the firmware source. The research already found one byte-offset difference between source and shipped HE firmware.
- **Firmware flashing can brick a board.** The STM32 ROM bootloader cannot be overwritten, so the V1 is safe to test on. The other bootloaders (XJ, Nations, NXP, Nordic, BT module, CFU) have no test hardware. kcrn checks VID/PID in the file and asks for confirmation before each flash.
- **Several wire formats per feature.** Four version numbers branch the codecs. Old firmware must keep working.
- **Conflicting command IDs.** `A7 12` is NKRO get on some firmware and performance-mode set on others. Pick by `A2` feature bits.
- **Drawing a keyboard in a terminal.** Rotated keys (Alice layouts), ISO Enter and knobs need special cases.
- **cgo.** go-hid and gousb need cgo, so releases need per-OS builds.
- **Windows USB.** DfuSe through gousb needs a WinUSB driver for the bootloader device on Windows.
- **macOS input monitoring.** Opening keyboard HID interfaces may need the terminal app to have Input Monitoring permission. To be confirmed in step 1.

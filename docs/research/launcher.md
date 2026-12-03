# Keychron Launcher: protocol and feature report for kcrn

Source: the Angular bundle of https://launcher.keychron.com, build `main.e98bc085188e79a5.js` (December 2026), read with a JS beautifier. Line numbers refer to the beautified files. "min@" offsets are byte offsets in the minified file. The bundle was read only, never run.

---

## 1. Feature inventory

### 1.1 Device families and how the app picks one

`navigator.hid.requestDevice` uses four filters (main ~65383):

| Family | usagePage | usage | Notes |
|---|---|---|---|
| Keyboard (QMK/VIA raw HID) | 0xFF60 | 0x61 | All QMK Keychron boards, also HE and screen boards |
| Bridge / receiver ("Keychron Link", 1K) | 0x008C | 0x01 | 2.4 GHz dongle |
| Mouse 8K | 0xFFC1 | 0x01 | |
| Mouse 4K | 0xFF0A | 0x01 | |

The paired-device list (`navigator.hid.getDevices`) is filtered by packed keys `usagePage<<16 | usage` as signed int32: -10485663 (FF60/61), 9175041 (8C/1), -4128767 (FFC1/1), -16121855 (FF0A/1).

After the open, the app calls `GET vapi/v2/product/{vpid}` (vpid = `vid*65536 + pid`). `data.category.type` gives the class: 0 keyboard, 1 mouse, 2 bridge, 3 trackball. A keyboard whose `product.workMode == 1` is a board seen through a receiver (section 2.4).

The keyboard class then depends on the definition JSON: `definition.feature[0] == "HE"` → HE class, `"SCREEN"` → screen class, else the base class (main ~46432, createKeyboard).

### 1.2 Keyboard pages (routes, main ~67376 / 71228)

The menu gate is `showMenu()` (main ~71745). Each entry and the condition that shows it:

| Route | Feature | Shown when |
|---|---|---|
| `keymap` | Remap keys per layer, knobs (encoders), layer keys, macros, special keys, tap-hold, keymap import/export (JSON + MD5), "Action" menu (combo, launch app, launch web, macro, remap) | always |
| `magnet` | HE: actuation, rapid trigger, DKS, toggle, DKR, turbo, gamepad axis, snap tap, profiles, curves, calibration | `definition.feature` has `"HE"` |
| `keyset` | Snap Click (SOCD) and Latch/Toggle keys | `Support_Snap` or `Support_Latch`, and not the HE class |
| `light` | Backlight (rgb_matrix), per-key RGB, mixed RGB regions, LED indicators, light strip / "decorate" light | effect list not empty |
| `macro` | Macro editor (16 slots, VIA), macro repeat | always |
| `advance` | Debounce, sleep timers, poll rate (USB + 2.4G), NKRO, performance mode, DIP switch function, OS key mode, language | sleep or poll rate or debounce supported |
| `axis` | Switch type selection (HE switch axis) | HE and `heFeature.switchAxis` |
| `angle`, `pointer/dpi` | Boards with a pointing device (Nape group 0xA7 0x20) | product dict `o_menu` contains `ANGLE` / `POINTER_DPI` |
| `firmware/flash` | Main MCU update | `state == USB` and not a 3rd-party board |
| `firmware/bluetooth` | Wireless module update | USB, and `definition.extra.mode` (default `["USB","BLE","2.4G"]`) has `2.4G` |
| `firmware/frequency` | Receiver pairing / receiver firmware | `state == 2.4G` |
| `test` | Key test: browser keydown test, plus matrix test (polls VIA 0x02/0x03 every 50 ms), key sounds | always |
| `screen` | Screen boards: wallpaper upload, clock, font colour, UI icons | `SCREEN` class |
| `assist` | "Quick Start": AI-tool shortcuts (ChatGPT/Gemini/Grok/Codex/Claude), app launch; needs a desktop helper (KeychronAssist .dmg/.zip) on `ws://localhost:23333` | always, not Linux for mice |
| `exp-tools` | Typing test | always |
| `json` | Load a local VIA-style definition (3rd-party boards) | category missing or "第三方键盘" (third-party) |
| `doctor`, `help/issue`, `cross` | Diagnostics, feedback form (`vapi/v2/feedback`), misc | always |

### 1.3 Mouse, trackball, bridge pages

Mouse: `mouse/he` (trigger sense, gated by `feature.triggerSenseSupport`), `key`, `pointer/dpi`, `pollingrate`, `assist`, `advance`, `trackball` (custom key), `macro`, `light` (`json.light`), `firmware` (USB and not 4K / 8k_nordic, or bootloader `nordic`), `scroll` (macOS only, not 8k_nordic), `angle` (`json.angle`), `profile`.

Trackball: `trackball/key`, `dpi`, `pollingrate`, `angle`, `assist`, `advance`, `macro`, `firmware/kld` (workMode 0); `firmware/frequency` (workMode 1).

Bridge: `bridge/key`, `bridge/light`.

See section 7 for the protocol of these families.

### 1.4 Product "dict" switches

`product.dict` is a list of `{dictKey, dictValue}`. Helper `G.get/getList` (main 69484). Keys seen: `o_menu` (comma list: `ANGLE`, `POINTER_DPI`), `ks_menu` (`touchpad`), `km_beta`, `km_os_switch`, `o_onboarding`, `update_desc`, `screen_tab`, `lc_aliases`.

---

## 2. HID transport

### 2.1 Keyboard (VIA raw HID)

- Interface: usagePage 0xFF60, usage 0x61. This is the QMK `RAW_USAGE_PAGE/ID`.
- Output: `device.sendReport(0, Uint8Array(N))`. N = 32 by default. N = `Number(product.desc)` when `desc` is numeric (screen boards use 64). Code: `new Uint8Array(fe.byteLen || 32)`.
- Input: `inputreport` events, N bytes, no report ID. Byte 0 echoes the command. The app matches replies on byte 0, and on byte 1 for grouped commands (0xA7, 0xA8, 0xA9, 0xAB, 0xAC).
- Queue: one command in flight. Timeout 1 s per command, 3 retries (main ~61892).
- Unused bytes are 0. A reply with byte 0 = 0xFF means "unhandled" (stock VIA behaviour; the app treats a timeout as "not supported").


### 2.2 VID/PID

- Keychron VID: 0x3434 (13364). Lemokey and other white-label brands use the same API with a brand whitelist (`product.brand[]` must contain `location.hostname`, else error `brand-domain-mismatch`).
- Example: Q1 Pro ANSI Knob = 0x3434/0x0610 → vpid 875824656. K2 HE ANSI = 0x3434/0x0E20 → vpid 875826720.
- Bootloader VIDs seen: 0x0483 (STM32 DFU, through WebUSB), 13495 (0x34B7, "XJ"), 6645 (0x19F5) and 13364 (Nations), NXP blhost HID.

### 2.3 Feature reports (mouse / 1K receiver)

Some mouse and receiver classes use `sendFeatureReport` / `receiveFeatureReport` with data from byte 1. Details are in section 7.

### 2.4 Keyboard through a 2.4 GHz receiver (main ~9789, class `O`, workMode 1)

The receiver exposes the same 0xFF60/0x61 collection. It answers its own 0xB1..0xBC commands and forwards other packets to the board over the air. Report 0, 32 bytes.

Enum (min@1544794):

| Cmd | Request | Reply |
|---|---|---|
| 0xB1 FR_GET_PROTOCOL_VERSION | `[B1]` | version = `b1 | b2<<8`; `b3` bits: 0 state_notify_over_via, 1 support_multi_device_connect, 2 support_mouse_driver_over_via, 3 support_via_disable_gamepad_input |
| 0xB2 FR_GET_STATE | `[B2]` | board vid = `b2 | b3<<8`, pid = `b4 | b5<<8`, connected = `b6` |
| 0xB3 FR_GET_FW_VERSION | `[B3]` | ASCII from byte 1 |
| 0xB5 FR_CTL_GAMEPAD_RPT_ENABLE | `[B5, 1, en]` set, `[B5, 2]` get | |
| 0xBA FR_DFU_OVER_VIA | receiver firmware update over VIA (see 7) | |
| 0xBC | start state notify | async input `0xBC` carries kb1/kb2/mouse link state; async input `0xE2` byte 2 = connect state |

Flow: B1 → B2 (learn the board vid/pid, fetch its product + definition) → B3 → plain VIA 0x01 and 0x02/0x04 sent through. If the board does not answer in 2.5 s: error `keyboard_not_support_wireless`.

---

## 3. Command reference (keyboard)

Command enum `WL` (main 57776, min@1546672):

Notation: `[a, b, c]` = bytes 0, 1, 2 of the 32-byte packet. `bN` = byte N of the reply. LE = little-endian.

### 3.1 Stock VIA commands used

| Byte | Name | Request | Reply / notes |
|---|---|---|---|
| 0x01 | GET_PROTOCOL_VERSION | `[01]` | protocol = `b2` (the app uses `b2` only; default 5). ≥11 → VIA v3 definitions and v3 keycodes |
| 0x02 | GET_KEYBOARD_VALUE | `[02, id]` | id 0x03 = switch matrix state: bitmap from `b2` (protocol < 12) or `b3` (≥ 12); `ceil(cols/8)` bytes per row, big-endian per row. id 0x04 = definition JSON version (Keychron use of the firmware-version slot): value > 100 is treated as 0 |
| 0x04 | DYNAMIC_KEYMAP_GET_KEYCODE | `[04, layer, row, col]` | `b4<<8 | b5` |
| 0x05 | DYNAMIC_KEYMAP_SET_KEYCODE | `[05, layer, row, col, hi, lo]` | echo |
| 0x06 | DYNAMIC_KEYMAP_RESET | `[06]` | clear all to default |
| 0x07/08/09 | CUSTOM_SET/GET/SAVE (backlight config) | `[07, ch, id, ...]`, `[08, ch, id]`, `[09, ch]` | see 3.4 |
| 0x0C | MACRO_GET_COUNT | `[0C]` | `b1` |
| 0x0D | MACRO_GET_BUFFER_SIZE | `[0D]` | `b1<<8 | b2` |
| 0x0E | MACRO_GET_BUFFER | `[0E, off_hi, off_lo, len≤28]` | data from `b4` |
| 0x0F | MACRO_SET_BUFFER | `[0F, off_hi, off_lo, len, data…]` | chunk = `N-4` bytes (28 on 32-byte boards); the app checks the echo, then reads back to verify |
| 0x10 | MACRO_RESET | `[10]` | |
| 0x11 | DYNAMIC_KEYMAP_GET_LAYER_COUNT | `[11]` | `b1` |
| 0x12 | DYNAMIC_KEYMAP_GET_BUFFER | `[12, off_hi, off_lo, 28]` | 14 big-endian u16 from `b4`. offset = `layer*rows*cols*2 + 28*chunk` |
| 0x14 | DYNAMIC_KEYMAP_GET_ENCODER | `[14, layer, id, dir]` | `b4<<8 | b5` (dir 0 = CCW/left, 1 = CW/right) |
| 0x15 | DYNAMIC_KEYMAP_SET_ENCODER | `[15, layer, id, dir, hi, lo]` | |

0x03 (SET_KEYBOARD_VALUE), 0x0A (EEPROM reset) and 0x0B (BOOTLOADER_JUMP) are not used for normal flows. Keychron uses 0xA7 0x15 for the jump.

### 3.2 Connect sequence (main ~46432 createKeyboard, ~33985 getHidDeviceConf)

1. `0x01` → protocol.
2. `0x02 0x04` → definition JSON version N.
3. Fetch `static/device/{vpid}/json/{v3|v2}[-N].json` (section 4). Pick the class by `feature[0]`.
4. `0x11` → layer count.
5. `0xA0` → `kcVersion = b1`, `instruction_set = b3`.
6. `0xA2` → feature bits (3.3).
7. `0xA3 [A3, 0, 255]` → default layer `b1`, current layer `b2` (255 = unknown).
8. "monkeyPatch": a fixed key remap only for 0x3434/0x0A35.
9. `0xA1` → firmware version string.
10. Read sleep, OS/lang, debounce, poll rate, NKRO, light strip (only for supported features).
11. Read keymap (0x12), encoders (0x14), macros.
12. RGB detect: `[A8, 01]` → per-key RGB if `(b3<<8 | b4) == 1`; mixed RGB if `(b2<<8 | b3) == 1` (second check, different offsets, as in the code). Light strip probe: `[08, 07, 02]`.

### 3.3 0xA0..0xA3 Keychron basics

| Cmd | Request | Reply |
|---|---|---|
| 0xA0 KC_GET_PROTOCOL_VERSION | `[A0]` | `b1` = kcVersion, `b3` = instruction set |
| 0xA1 KC_FIRMWARE_VERSION | `[A1]` | ASCII from `b1`, NUL-terminated, e.g. `v1.2.1 2025-06-17-10:09:52`. The UI strips `-.*$` |
| 0xA2 KC_GET_SUPPORT_FEATURE | `[A2]` | see below |
| 0xA3 KC_GET_CURRENT_LAYER | `[A3, 0, 255]` | `b1` default layer, `b2` current layer |

Feature bits, kcVersion ≤ 3. The 8 bits come from `b1` (or `b2`, depending on instruction set), MSB first, in this order: Get_Default_Layer, Support_Le, Support_Rf, Support_Mock_Key, Upload_Default_Layer, Support_DEBOUNCE, Support_Snap, Support_Keychron_Rgb. The next byte: bit0 Performance_Mode, bit3 Bootloader_Jump.

Feature bits, kcVersion ≥ 4. `ce = b3<<8 | b4` (bit0 Le, bit1 Rf). `Tt` = the 24 bits of `b6..b8`, as a reversed bit string. Bits (min@562825):
Others: 0 default layer, 6 debounce, 12 upload default layer.

### 3.4 Lighting through VIA custom channels (0x07/0x08/0x09)

Protocol ≥ 11 (definition `menus`):
- Channel 3 = rgb_matrix: id 1 brightness (0-255), id 2 effect, id 3 speed, id 4 colour `[h, s]`. Save `[09, 3]`.
- Channel 6/7 = light strip / "decorate" light; save `[09, 7]`. Effects: 0 Off, 1 Solid, 2 Breathing, 3 Cycle Hue, 4 Horse Race.

Protocol < 11: v2 definitions carry a `lighting` block (`extends: qmk_rgblight`, `underglowEffects` list). The app uses the old VIA v2 ids.

Effect list (from the definition `menus` and i18n `lights`): 0 None, 1 Solid Color, 2 Breathing, 3 Band Spiral Val, 4 Cycle All, 5 Cycle Left Right, 6 Cycle Up Down, 7 Rainbow Moving Chevron, 8 Cycle Out In, 9 Cycle Out In Dual, 10 Cycle Pinwheel, 11 Cycle Spiral, 12 Dual Beacon, 13 Rainbow Beacon, 14 Jellybean Raindrops, 15 Pixel Rain, 16 Typing Heatmap, 17 Digital Rain, 18 Reactive Simple, 19 Reactive Multiwide, 20 Reactive Multinexus, 21 Splash, 22 Solid Splash, 23 Per Key RGB, 24 Mix RGB (K2 HE). The menu JSON also gives `showIf` rules: speed shown for 2..22, colour for 1-3, 18-20, 22.

### 3.5 0xA7 MISC group

All replies: `b0 = A7`, `b1 = sub`. `b2` is usually a status (0 = ok).

| Sub | Name | Request | Reply |
|---|---|---|---|
| 0x01 | info | `[A7, 01]` | `b3..b4` misc version LE, `b5`, `b6` flags (bit1 single-key reset). Version 3 → new poll-rate layout |
| 0x02 | DFU info | `[A7, 02, 3]` | `b4` = len, name chars from `b5` (bootloader / DFU device name) |
| 0x03 / 0x04 | OS/lang type get / set | get → `b3`; set `[A7, 04, v]` | |
| 0x05 | debounce get | `[A7, 05, 255]` | `b3` type. Type 0 (QMK): `b4` subType, `b5` time ms. Type 1 (TeLink): `b4` press, `b5` release |
| 0x06 | debounce set | QMK `[A7, 06, subType, time]`; TeLink `[A7, 06, press, release]` | |
| 0x07 | Snap Click count | `[A7, 07]` | count |
| 0x08 | Snap Click get | `[A7, 08, start, n]` | from `b4`: 3 bytes each `type, kc1_idx, kc2_idx` |
| 0x09 | Snap Click set | `[A7, 09, start, n, triples…]` | |
| 0x0A | Snap Click save | `[A7, 0A]` | |
| 0x0B | sleep get | `[A7, 0B]` | backlight-off s = `b3 | b4<<8`, sleep s = `b5 | b6<<8`, HE scan-off s = `b7 | b8<<8` |
| 0x0C | sleep set | `[A7, 0C, bl_lo, bl_hi, sl_lo, sl_hi, sc_lo, sc_hi]` | `b2 == 0` ok. UI minimums: sleep 60 s, backlight 5 s |
| 0x0D | poll rate get | `[A7, 0D]` | old: `b3` = level idx (rate = 8000 >> idx Hz), `b4` support mask. misc v3: `b5` USB mask, `b6` USB idx, `b10` 2.4G mask, `b11` 2.4G idx |
| 0x0E | poll rate set | old `[A7, 0E, idx]`; v3 `[A7, 0E, usb_idx, fr_idx]` | |
| 0x0F / 0x10 | DIP-switch function get / set | get → `b5`; set `[A7, 10, v]` | |
| 0x11 | performance mode get | `[A7, 11]` | `b3` version, `b4` mode |
| 0x12 | performance mode set | `[A7, 12, version, mode]` | |
| 0x12 / 0x13 | NKRO get / set | get `[A7, 12]`; set `[A7, 13, on]` | kcVersion ≥ 4: `b3` bit0 support, bit1 auto, bit2 status. Older: bit0 status, bit1 support. **Conflict:** the code uses 0x12 for both perf-mode set and NKRO get. A board has one or the other |
| 0x14 | reset single key | `[A7, 14, 1<<layer, n, (row, col)…]` | |
| 0x15 | jump to bootloader | `[A7, 15]` | `b3` state: 0 IDLE, 1 WAITING, 2 HOLDING, 3 AWAIT_CONFIRM (send `[A7, 15]` again), 4 CONFIRMED, 5 TIMEOUT, 6 EXCEEDED |
| 0x16 | latch count | `[A7, 16]` | `b3` count, `b4` limit |
| 0x17 | latch get | `[A7, 17, off, n≤5]` | 5-byte entries `layer, row, col, type, repeat` |
| 0x18 | latch set | `[A7, 18, 1, layer, row, col, type, repeat]` | type: 0 DELETE, 1 KEY, 2 TURBO, 3 MACRO |
| 0x1B | macro repeat get | `[A7, 1B, 0]` | `b3` count, data from `b5` |
| 0x1C | macro repeat set | `[A7, 1C, 1, idx, times]` | |
| 0x20 | Nape (pointer) group | `[A7, 20, sub, …]` | `b3 == 0` ok; see 3.6 |

Legacy debounce (older kcVersion): `[B0, scan, press, release]` set; `[B1]` get → `b1 scan, b2 press, b3 release`. Note 0xB1 is also the receiver's FR_GET_PROTOCOL_VERSION; the app never mixes the two on one device class.

Debounce algorithms (i18n `advance.debounce`, index = QMK subType): none, defer_global (sym_defer_g), defer_per_key (sym_defer_pk), eager_defer_per_key, eager_per_key (sym_eager_pk), asym_eager_defer_pk. Each with min/default/max ms in the app config.

### 3.6 0xA7 0x20 Nape group (keyboards with a pointing device)

All multi-byte values LE. `[A7, 20, sub, …]`.

| Sub | Function | Payload |
|---|---|---|
| 0x01 / 0x02 | get / set current DPI index | `[idx]` |
| 0x03 / 0x04 | set / get DPI value | `[idx, lo, hi]` |
| 0x05 / 0x06 | DPI level count get / set | |
| 0x07 / 0x08 / 0x0F | tap-hold get / set / count | `[layer, row, col, tap u16, hold u16, term u16]` |
| 0x09 / 0x0A / 0x0E | combos get / set / count | `[idx, timeout u16, layerMask, 4 positions (255 = none), tap u16, held u16]` |
| 0x0B / 0x0C | gesture get / set | up, down, left, right as u16 keycodes |
| 0x12 / 0x13 | force gesture / scroll | |
| 0x14 / 0x15 | angle get / set | u16 |
| 0x18 / 0x19 | per-layer angle | |
| 0x21 / 0x22 | auto mouse layer on/off | |
| 0x23 / 0x24 | auto mouse params | `[threshold, timeout u16, layer, 4 hold keys]` |
| 0x25 / 0x26 | touch | `[speed, leftTap, rightTap]` |

Tap-hold marker keycode "TH-KP" = `_QK_KB + 240`, or `_QK_KB +` its index in `customKeycodes`.

### 3.7 0xA8 Keychron RGB group

| Sub | Function | Request / reply |
|---|---|---|
| 0x01 | version | reply: per-key flag `b3<<8 | b4`; mixed flag `b2<<8 | b3` |
| 0x02 | save | `[A8, 02]` |
| 0x03 / 0x04 | OS LED indicators | get → `b3` support mask, `b4` disable mask, `b5` h, `b6` s. set `[A8, 04, mask, h, s, v]` |
| 0x05 | LED count | `b3` |
| 0x06 | LED index map row | `[A8, 06, row, 255, 255, 255]` → `b3..b25` LED index per column (255 = none) |
| 0x07 / 0x08 | per-key effect get / set | get → `b3`; set `[A8, 08, v]` then save |
| 0x09 | per-key colour get | `[A8, 09, start, n]` → HSV triples from `b3` |
| 0x0A | per-key colour set | `[A8, 0A, start, n, h,s,v …]` (triples from `b4`) |
| 0x0B | mixed RGB info | `b3` regions, `b4` effects per region |
| 0x0C / 0x0D | region map get / set | `[A8, 0C, start, n]`; `[A8, 0D, start, n, data…]` (region id per LED) |
| 0x0E | mixed effect list get | `[A8, 0E, region, start, n]` → 8-byte records: effect, hue, sat, speed, duration u32 LE |
| 0x0F | mixed effect list set | `[A8, 0F, region, start, n, records…]` from `b5`; sat forced to 255 for effects 4..17, 21, 23 |

### 3.8 0xA9 Hall-effect (analog matrix) group

Version from `[A9, 01]`: `b2` = version (1..5), `b4` feature bits: 0 switchAxis, 1 resetSingleKey, 2 DKR, 3 turbo, 4 gamepadDisable, 5 supportMechanical.

Sub-command enum (AMC_*):

| Sub | Name | Layout |
|---|---|---|
| 0x01 | GET_VERSION | above |
| 0x10 | PROFILES_INFO | `b2` current, `b3` total, `b4..b5` profile size LE; v3+: `b6` DKS count, `b7` snap-tap count; v5: `b8` unit (2 → 0.01 mm, 3 → 0.001 mm; else 0.1 mm) |
| 0x11 | SELECT_PROFILE | `[A9, 11, p]`; also an async event, `b3` = profile |
| 0x12 | GET_PROFILE_BUFFER | `[A9, 12, p, off_lo, off_hi, len≤26]` → data from `b6` |
| 0x13 | SET_PROFILE_NAME | name UTF-16BE, 30 bytes (v5: 26) |
| 0x14 | SET_TRAVEL | v1-4: `[A9, 14, p, workMode, press, rt_press, rt_release, keyMode, bitmap 24 B]`; v5: values are u16 LE at `b4..b9`, keyMode `b10`, bitmap from `b11`. workMode 0 Global, 1 Static, 2 Rapid Trigger. keyMode 1 = all keys, 0 = selected keys. Bitmap = 3 bytes per row, LSB = col 0 |
| 0x15 | SET_ADVANCE_MODE | v1-4: `[A9, 15, p, mode, row, col, param, d0, d3, d1, d2, kc×4 (u16 LE, b11..b18), DKS nibbles from b19]`; v5: distances u16 at `b7..b14`, keycodes `b15..b22`, buf from `b23`. mode 0 = remove, 1 DKS, 2 gamepad axis, 3 toggle, 4 DKR, 5 turbo. `param` = position / index / times / speed |
| 0x16 | SET_ACT_ON_AXIS / snap tap (v5) | `[A9, 16, p, r1, c1, r2, c2, idx, type]`; type 2 snap click, 3 last-key priority, 4 absolute priority, 6 neutral |
| 0x1D | RESET_SINGLE_KEY | |
| 0x1E | CLEAR_PROFILE | |
| 0x1F | SAVE_PROFILE | after every change |
| 0x20 / 0x21 | GET / SET_CURVE | 4 points (x, y) at `b2..b9` |
| 0x22 / 0x23 | joystick (gamepad) get / set | bit fields |
| 0x30 | REALTIME_TRAVEL | `[A9, 30, row, col]` → v5 `b5 | b6<<8`; older `b2` |
| 0x40 | CALIBRATE | `[A9, 40, 2]` start, `[A9, 40, 4]` stop |
| 0x41 | CALIBRATE_STATE | `b3` state, `b4..b21` bitmaps |
| 0x42 | CALIBRATED_VALUE | |
| 0x50 / 0x51 | GET / SET_AXIS_TYPE | get → `b2` type, max = `(b3 | b4<<8) × unit`; set `[A9, 51, type]` |
| 0x52 | mechanical/magnetic map | `b2` rows, `b3` cols, then 3 bytes per row (1 = mechanical) |

Profile buffer layout (read with 0x12):
- v1-4: 4-byte global header; 4 bytes per key (bit fields: mode 2, distance 6, press 6, release 6, advMode 4, index 8); then 20 DKS records × 19 bytes. advMode on read: 3 DKS, 4 gamepad, 5 toggle, 7 DKR, 8 turbo.
- v5: 7 bytes per key (mode 2, distance 14, press 14, release 14, advMode 4, index 8); 20 DKS records × 21 bytes (four 10-bit travels in 5 bytes); 20 snap-tap records × 3 bytes (`[0]` col5|row3 of key 1, `[1]` key 2, `[2]` type).
- Profile name: at `size-32` (v1: `size-33`), 30 bytes (v5: 26), UTF-16BE.

The full decoded excerpts are in `analysis/he_part1.txt` and `analysis/he_v5.txt`.

### 3.9 0xAB factory group

`[AB, sub, …, b30 = sub]` (the sub is repeated at byte 30 as a check).
Subs: 1 backlight test, 2 OS switch, 3 jump bootloader, 4 INT pin, 5 transport (`b?` dip: 1 USB, 2 BT, 4 2.4G), 6 charging ADC, 7 radio carrier, 8 build time, 9 device ID (`b2` len, data from `b3`).

### 3.10 0xAC screen group (64-byte reports)

Packet = `[AC, op, …]`, 16-bit byte-sum at `b62..b63` (on 32-byte links `b30..b31`). Reply op 0x77.
Ops: 1 flash write, 2 flash read, 3 erase, 4 file open (`name_len, mode, name`), 5 file write (24-bit offset, len ≤ 56; reply carries a byte sum), 6 read, 7 close, 8 remove, 9 format, 0x0B eflash edit, 0x0C set count, 0x0F get time, 0x10 set time (`year-2000, month, day, hour, min, sec`), 0x20 font colour (RGB565), 0x21 wallpaper mode (UI 1→0, 2→2, 3→3, 4→4).
File names: `user{n}.bin` (wallpapers), `ui_l1_icon_p{r}.bin` (icons). Images: max 240×240, 300 KB, converted to an LVGL image format in chunk 429.

### 3.11 Macro encoding (main 57900)

Macro actions enum: Terminate 0, Tap 1, Down 2, Up 3, Delay 4, CharacterStream 5, MouseButtonDown 6, MouseButtonUp 7, DelayTerminate 124 (`|`).

Protocol ≥ 11 (`toMacroBufForV11`): each macro ends with 0x00. Text = raw ASCII. Tap/Down/Up = `01, action, keycode(8-bit)`. Delay = `01 04 <decimal ASCII digits> 7C`.
Protocol < 11 (`toMacroBufForV9`): `action, keycode`; delays are dropped.

Text form for the UI: `{ms}` delay, `{KC}` tap, `{+KC}` down, `{-KC}` up.

### 3.12 Keymap file format (chunk 147, ~11760)

Export: `{ id, keymap: [layer][{col,row,val}], version, MD5, tapHold?, knobs? | knob? }`. `MD5 = md5(JSON.stringify(keymap))`. Import rejects a file if `id` is not the current device id or the MD5 does not match. Writes use 0x05 per key with 10 ms between keys, knobs with 300 ms gaps.

---

## 4. Keyboard definitions

### 4.1 Source

Hosts (main ~56812, ~67744): `newAPI = https://launcher.keychron.com/vapi/`, `newStatic = https://launcher.keychron.com/static/`. A `.cn` mirror uses the same paths.

| What | URL |
|---|---|
| Product info | `GET vapi/v2/product/{vpid}` |
| Firmware history | `GET vapi/v2/firmware/{vpid}` |
| Keyboard languages | `GET vapi/v2/layouts` |
| App version | `GET vapi/v2/version` |
| Feedback | `POST vapi/v2/feedback` |
| Definition | `GET static/device/{vpid}/json/{file}` |
| Keycode tables | `GET static/layouts/keycode-{lang}-{mac|win}.json` |
| UI strings | `GET static/i18n/en-US.json` |
| Assist helper | `static/assist/KeychronAssist-{ver}.dmg|.zip` |


File name: `v3` when VIA protocol ≥ 11, else `v2`. If 0x02 0x04 returns N > 0, the file is `v3-N.json`. On failure the app falls back to `v2.json` (main 54404). The chosen URL is cached in localStorage (`DEVICE_JSON_VERSION_CACHE`, `DEVICE_PROTOCOL_VERSION_CACHE`). `product.json[]` lists the known versions.

Product response (K2 HE, fetched):
`firmware/{vpid}` returns `data.list[]` of `{version, path, update_time, type, languageDesc}` (1.3.0, 1.2.1, 1.2.0 for K2 HE).

### 4.2 Schema

The files are VIA v2/v3 definitions with Keychron extras. Fetched:
- `kb_875824656_v3.json` (Q1 Pro ANSI Knob), `kb_875824656_v2.json`
- `kb_875826720_v3.json`, `kb_875826720_v3-1.json` (K2 HE)

Top-level keys (v3): `name`, `vendorProductId` (number), `firmwareVersion` (the N above), `layers` (optional names, e.g. `["Mac","Mac","Win","Win"]`), `feature` (`["HE"]`, `["SCREEN"]`), `extra`, `menus` (VIA v3 menus with Keychron ids), `keycodes` (`["qmk_lighting"]`), `customKeycodes` (`{name,title,shortName}` list; index i → `_QK_KB + i`), `matrix {rows, cols}`, `layouts`.

`layouts` is already parsed (not KLE): `{width, height, optionKeys, keys:[{row, col, x, y, r, rx, ry, d, h, w, color, ei?}]}`. `ei` = encoder id on a knob key. v2 adds `url` per key and a `lighting` block.

`extra` keys used by the app: `mode` (`["USB","BLE","2.4G"]`), `sort`, `disableKey [[row,col],…]`, `he.preventSwitchProfile`, `he.preventSwitchProfileTip`, `he.distance`, `touchKeys`, `bootloader` (also top-level `bootloader`: `STM` default, `WB`, `PCA`, `XJ`, `XJ_NEW`, `Nations`, `NXP`, `KLD`).

Q1 Pro custom keycodes (index → `_QK_KB + i`): LOpt, ROpt, LCmd, RCmd, MCtl, LPad, Task, File, SShot, Cortana, Siri, BT1, BT2, BT3, Batt. K2 HE v3-1 adds Globe/Fn and Focus Mode, which shifts the indices. So kcrn must read the list from the definition, not hard-code it.

### 4.3 Matching

There is no fuzzy match. The key is the exact vpid from the HID descriptor (or from 0xB2 for a receiver), plus the protocol (v2/v3) and N from 0x02 0x04. Third-party boards get no product data; the user loads a local JSON (`json` route).

### 4.4 Keycodes

`static/layouts/keycode-us-win.json` (fetched) = 9 categories: basic (115), wt_lighting (14), media (11), macro (16), mouse (16), modtap (7), special (72, e.g. `S(KC_GRV)`), qmk_lighting (18), custom (16, `CUSTOM(n)`). Entries: `{name, code, title?, shortName?, capName?, keys?}`. `code` is a QMK name or expression.

Numeric values come from one of four enums chosen by VIA protocol (main 66578):

| Enum | Protocol | _QK_MOD_TAP | _QK_TO | _QK_MOMENTARY | _QK_MACRO | _QK_KB | RESET | KC_LPAD / KC_MIC |
|---|---|---|---|---|---|---|---|---|
| j4 | ≤ 9 | 0x6000 | 0x5010 | 0x5100 | 0x5F12 | 0x5F80 | 0x5C00 | 0xC1 / 0xC2 |
| Lf | 10 | 0x6000 | 0x5000 | 0x5100 | 0x5F12 | 0x5F80 | 0x5C00 | 0xC2 / 0xC1 |
| qh | 11 | 0x2000 | 0x5200 | 0x5220 | 0x7702 | 0x7F00 | 0x7C00 | |
| xV | 12, 13 | 0x2000 | 0x5200 | 0x5220 | 0x7700 | 0x7E00 | 0x7C00 | |

The full enums are in `analysis/enums.txt` (main lines 57794, 57800, 57803, 57806). KC_LPAD and KC_MIC are Keychron's use of the 0xC1/0xC2 basic slots.

Quick Start ("assist") binds AI keys to KC_F16..KC_F20 ("A1".."A5") and to `0x7F00 + n` ("A6".."A55", USB usage `0x01CC + n`). The desktop helper on `ws://localhost:23333` listens for those.

---

## 5. Firmware update

### 5.1 Main MCU (route `firmware/flash`, chunk 311, main ~70990-71200 and ~45440-46330)

1. File: `product.firmware.lasted.path` (Shopify CDN `.bin`), downloaded as a blob. A local `.bin` upload is also allowed. An optional check searches the bin for the board's VID/PID bytes (error `firmware.error.diff_model`).
2. Enter the bootloader: if `Bootloader_Jump` is supported, send `[A7, 15]` and loop on `b3` (3 → send again to confirm, 4 → done). Else the user does it by hand (Esc + plug in, or the reset button).
3. Pick the flasher by `definition.bootloader`:

| bootloader | Transport | Protocol |
|---|---|---|
| default (`STM`) | WebUSB | productName contains `STM` or `DFU in FS Mode` → DfuSe (webdfu, `findDeviceDfuInterfaces`, `do_download(TransferSize, ManifestationTolerant)`) to 0x08000000 |
| `WB` | WebUSB bulk, endpoint 1 | erase `[5E, F0]`; write 268-byte packets `[6A, 0, 0, 0, addr LE32 (from 0x08000000), 0, 1, 0, 0, 256 data bytes]` |
| `PCA` | Web Serial 115200 | Nordic DFU zip (manifest.json, .dat, .bin), SLIP + HCI + CRC16, 512-byte chunks |
| `XJ` | HID, vendorId 13495, report ID 1 | `0xA5` framing, ack `0xA1`: erase, 508-byte chunks, reset |
| `XJ_NEW` | HID usagePage 0xFF00 usage 1 | `[99, 55, 80, 03]` = version query; 64-byte chunks |
| `Nations` | HID vendorId 6645 or 13364 | 128-byte blocks `[1, 1, seq, len, data, two's-complement checksum]`, sent as 64-byte reports |
| `NXP` | HID usagePage 0xFF00 (blhost) | command report 1, data report 2, response report 3; frame `[0, len LE16, packet]`, 59 bytes; get-property 7, flash-erase 2, write-memory 4 (56-byte data), reset 11 |

Bootloader product names seen: `HPM DFU Device`, `LPC5516`, `Keychron N32 DFU Device`, `Boot ROM Open` (vpid 908920144). The standalone updater finds HID bootloaders by vendorId 13495 / 13364 / 6645 and a name matching `/DFU|Bootloader|Boot ROM|XJ/`.

Full excerpts: `analysis/dfu_hid.txt`.

### 5.2 Wireless module (route `firmware/bluetooth`, chunk 311 ~760-1000)

- Device: HID usagePage 0x8C usage 1 (the receiver / module), class `V.E`.
- Version: `getBluetoothDfuVersion()` → `fwVersion`, `moduleModel`; `getDFUVersion()`.
- Check: the file must contain the `moduleModel` byte string (skipped for `KLD`).
- Packets: `[AA, 55 (no ack) | 56 (ack), len, ~len, cmd, …]`, replies `[AA, 57, …]`. Commands: 0x60 version, 0x61 DFU version, 0x62 start, 0x63 start with DFU version, 0x64 data (16-byte chunks + seq + 16-bit sum), 0x65 CRC32 verify, 0x66 switch image, 0x67 bootloader, 0x6E patch version. Report ID 178 (0xB2) in one class, 0 in the other.
- `KLD` boards with patch version ≤ `1.0.183.14` and a `firmware.patch` entry use **CFU** instead: device vendorId 3034 (0x0BDA, Realtek) productId 18274 (0x4762); zip with `offer` and `payload`; offer sent as report 45.

---

## 6. Other items

- Version checks: VIA protocol (0x01) picks v2/v3 definitions, keycode enum, macro format, matrix offset (≥ 12 → `b3`). kcVersion (0xA0) picks the feature-bit layout and the NKRO bit layout. Misc version (0xA7 0x01) picks the poll-rate layout. HE version (0xA9 0x01) picks the profile layout and the units.
- Feature detection is three-layer: definition (`feature`, `menus`, `extra`), product dict (`o_menu`, `ks_menu`), and firmware bits (0xA2, 0xA9 0x01 b4, 0xA7 0x01 b6). A timeout means "not supported".
- Demo devices: a fake K2 HE (0x3434/0x0E20) and a fake M6 8K with canned replies. Useful as test vectors, e.g. `[A7, 0B]` → `[167,11,0,88,2,32,28,8,7]` = backlight 600 s, sleep 7200 s, scan 1800 s.
- Telemetry: `erpapik.keychron.cn`, `statistic.keychron.com`. AI chat: `launcher.keychron.cn/api/v1/chat/completions`. Windows driver: `launcher.keychron.com/api/driver.exe`. kcrn needs none of these.
- White-label config (main ~111401): per-domain `disMenuIds` and `feat`.

---

## 7. Mouse, trackball, receiver

The full text of the second analysis pass follows (also in `analysis/nonkeyboard-report.md`). Headings are shifted one level down. Line numbers refer to the beautified main bundle unless a chunk is named.

## Keychron Launcher: non-keyboard protocols (mice, trackball, receivers, DFU)

Source: `pretty/main.e98bc085188e79a5.js` (called `main` below) and lazy chunks `pretty/NNN.*.js`.
All line numbers are in the pretty-printed files. Byte offsets are 0-based in the WebHID payload (the report ID is not part of the payload).
"LE" = little-endian. "(guess)" marks an inference that the code does not prove.

---

### 0. Device discovery and protocol selection

#### 0.1 requestDevice filters (main 65386-65398)
`{usagePage: 0xFF60, usage: 0x61}` (keyboard / VIA), `{usagePage: 0x8C, usage: 1}` (bridge / BT module), `{usagePage: 0xFFC1, usage: 1}` (8K mouse), `{usagePage: 0xFF0A, usage: 1}` (4K mouse / Nordic).

#### 0.2 Collections (getDeviceInfo, main 65466+)
Key is `usage<<16 | usagePage`. The result is `colls.keyboard`, `colls.mouse` (0xFFC1), `colls.mouse_4k` (0xFF0A), `colls.bridge` (0x8C).
Category enum `VU` (main 32669): Keyboard 0, Mouse 1, Bridge 2, Trackball 3.

#### 0.3 Product metadata
- Product: `GET https://launcher.keychron.com/vapi/v2/product/{vpid}` (main 33596).
- Device JSON: `${newStatic}device/${vpid}/json/v3.json`, newStatic = `https://launcher.keychron.com/static/` (main 57220).
- Battery table: `${newAPI}v2/firmware/power?productId&version`.
- vpid is the decimal of `vid<<16 | pid`.

#### 0.4 createByMouse (main 65580)
- `colls.mouse` present: protocol `"8k"`.
- `colls.bridge` present: `"1k"`.
- `colls.mouse_4k` present: run detectProtocol.
- The device JSON `protocol` field overrides all of this. `"kc_lite"` is reachable only through that field.

#### 0.5 detectProtocol (main 65917)
Request: `sendReport(0, 64 bytes)`: `[0]=0x01, [2]=0x81, [3]=0x01, [63]=0xA1 - sum([0..62])`.
Reply with `[0]==1`: if `([6],[7])` is `(52,52)` or `(45,54)`, the protocol is `"8k_nordic"`. Otherwise it is `"4k"`. Without `colls.mouse_4k`, the result is `"1k"`.

#### 0.6 Transceivers (main 61892; selection in class r at 5497)
| Name | Use | Behaviour |
|---|---|---|
| JU | 1k wired (workMode 0) | `sendFeatureReport(id,data)` then `receiveFeatureReport(id)`; the reply loses byte 0; one command at a time |
| _Y | 1k through receiver | same, but waits 200 ms before the read; input report with `[0]` 0xE4 or 0x52: `[1]==1` ready, `[1]==0` retry after 500 ms |
| Ke | 4k/8k wired | plain `sendReport`, no wait |
| Ze | 4k/8k through receiver, bridge-config, trackball, FR keyboard | serial queue, waits for any input report, 1 s timeout, 3 retries |

workMode: 0 = wired, 1 = through 2.4 GHz receiver ("dongle").

---

### 1. 8K mouse protocol `"8k"` (usagePage 0xFFC1)

#### 1.1 Framing
- Output report ID **0xB5 (181)**, payload **20 bytes**, or report ID **0xB3 (179)**, payload **63 bytes**. `[0]` = command.
- Input report: `[0]` = command echo, or ACK `[0xE4, status (0 = ok), cmd]`.
- An emulator (main 29316) keys canned replies on the zero-trimmed request: `6`, `2`, `4`, `97`, `98-9`, `15-…`, `67-8`, `14-0-x`, `11-2`, `73`, `75`. This list confirms the request shapes.

#### 1.2 Commands
| Cmd | Name | Report/len | Request | Response | Ref |
|---|---|---|---|---|---|
| 0x02 | base info | 181/20 (also 179/63 at 38742) | `[2, workMode]` | `[1..2]` proto version LE, `[3..4]` vid LE, `[5..6]` pid LE, `[7]` fw minor<<4\|patch, `[8]` fw major, `[9]&7` workMode, `[10]` bridgeSupport, `[11],[12],[13],[15],[16]` feature1..5 | 37750, 98004 (29724) |
| 0x03 | bond list | 181/20 or 179/63 | `[3]` | `[1]` count; 5-byte entries from `2+5i`: vid LE, pid LE, state | 41870, 41899 |
| 0x04 | fw version string | 179/63 | `[4, workMode]` | `[1]` len, then ASCII | 37843 |
| 0x06 | full config | 179/63 | `[6]` | see 1.3 | 38131 (class G) |
| 0x08 | appearance set | 181 | `[8, shell, middle, side]` | ACK | 42150 |
| 0x0A | sleep | 181 | get `[10,2]`; set `[10,1,time\|\|255]` | `[10,?,time]` | 41587 |
| 0x0B | receiver pair key | 181 | get `[11,2]`; set `[11,1,mask\|\|17,time]` | `[11,?,mask,time]` | 41296 |
| 0x0E | profile switch | 181 | `[14, profile, x]` | ACK `E4 00 0E` | 39644 |
| 0x0F | factory reset | 181 | all: `[15, mask]`; else `[15, 0, profile, mask1, mask2]` | ACK | 41777 |
| 0x21/0x23/0x24 | lighting | 181 | get `[35]`; set `[36, mode, level, speed, r, g, b]` | `[33, mode, brightness, speed, r, g, b]` | 41497 |
| 0x26 | indication | 181 | get `[38,0]`; set `[38,1,v]` | value at `[2]` | 42092 |
| 0x2A/0x2B | charge indicator (bridge-config) | 181 | get `[42, target]`; set `[43, target, _, _, chargingIndicator]` | `[4]` | 29747 |
| 0x40 | DPI | 181 | `[64, lvl, lvl, lvl, 5×u16 LE at 4..13, levelNum at 14]` | ACK | 40534 |
| 0x41 | polling rate | 181 | `[65, lvl, lvl, vals from 3, levelNum at 9]` | ACK | 40754 |
| 0x42 | sensor | 181 | see 1.4 | ACK `E4 00 42` | 41055 |
| 0x43 | debounce | 181 | `[67, value]` or `[67, value, 17, profile, value]` | ACK | 40948 |
| 0x45 | wheel | 181 | `[69, speed, inertia, spl]` | waits for `[0]==181` | 41564 |
| 0x48/0x49 | DPI X/Y | 179 | `[1..3]` (Y<<4\|X) levels, `[4]` levelNum, `[5..20]` X u16 LE ×8, `[21..36]` Y, `[37..44]` enable; v≥6: raw levels, `[37]` enable bitmask | same layout | 40561 |
| 0x4A/0x4B | separate polling rate | 181 | `[74, lvl0, lvl1, num0, num1, 6 vals at 5, 6 vals at 11]` | get `[75]`, same layout | 40754 area |
| 0x4E/0x4F | dynamic DPI curve | 179 | `[78, profile, enabled, mode, _, n, n×(speed u16 LE, gain, pad)]` | get `[79, profile]` | 42164 |
| 0xAA | live speed watch | 181 | `[170]` | `[170, 1\|2, speed u16 /10]` | 42164 area |
| 0x52/0x56 | key set (base / Fn layer) | 179 | `[82, index, 0, funType, data…]` | ACK | 39878 |
| 0x61 | all keys | 179 | `[97]` | `[97, count, packed entries]` | 39878 area |
| 0x62/0x66 | key get (base / Fn) | 179 | `[98\|102, index]` | `[cmd, idx, ?, funType, data]` | 39878 area |
| 0x54 | macro | 179 | `[84, idx, 0, len+6 LE16, 1, loop LE16 (loopMode<<13\|num), delay LE16, count, data]` | ACK | 40187 |
| 0x71/0x72 | macro long chunks | 179 | `[113, seq<<2\|more, len, data≤59]` | ACK cmd 0x72 | 40187 |
| 0x64 | macro get | 179 | `[100, idx]` | | 40187 area |
| 0x55/0x65 | Hall-effect (HE) set/get | 179 | 22-byte sections from `[2]` (see 1.5) | | 41971 |
| 0x59/0x69 | haptic motor | 181 | `[89, count, l00, l01, l10, l11]` | get `[105]` → `[105, total, count, 4 levels]` | 42052 |
| 0x5A/0x6A | scroll guard | 181 | `[90, profile, status?3:0, time LE16, time LE16]` | get `[106,p]` → `[2]==3` on, `[3..4]` time | 41680 |
| 0x30 | bridge-config key set | 179 | `[48, idx, _, funType, data from 4]` | ACK `E4 00 30` | 29905 |
| 0x31/0x32 | bridge-config key get / all | 179 | `[49, idx]` / `[50]` | `[3]` funType, data from `[4]`; all: `[1]` count, entries `2+(b0>>5)` bytes, idx = `b0&31` | 29848 |
| 0x20 | bridge-config light get | 181 | `[32, target]` | `[4]` mode, `[5]` brightness, `[6]` speed, `[7..9]` rgb | 29767 |


Reset masks (0x0F): mask1 bits = key, dpi, light, sensor, profile, scroll, reportRate; mask2 = debounce, he, xyAccel (bit order from the enum at 41777).
Pair-key mask (0x0B): left, middle/right, forward, backward buttons.
Polling-rate index table: `[125, 500, 1000, 2000, 4000, 8000, 250]`.

#### 1.3 0x06 config reply layout (class G, main 38131)
| Offset | Field |
|---|---|
| 1 | current profile |
| 2..4 | per mode: low nibble DPI level, high nibble polling-rate level |
| 5..14 | 5 DPI values u16 LE |
| 15 | bits: 0-1 lod, 2 wave (ripple), 3 line (angle snap), 4 motion-sync, 6 scroll direction |
| 16 | DPI level count |
| 17 | debounce |
| 18 | sleep time |
| 19 | battery: bits 0-6 percent, bit 7 charging |
| 26, 53, 60 | feature flags used when version < 6 |
| 27..29 | scroll speed, inertia, spl |
| 30..39 | debounce value table |
| 40..41 | DPI max |
| 42 | DPI step (default 50) |
| 43..48 | polling-rate table |
| 49 | polling-rate count |
| 50 | profile count |
| 51 | rouseOrigin (wake source) flags |
| 52 | bit 0 fps20k |
| 55 | angle (signed if > 90) |
| 57..59 | colors: shell, middle wheel, side wheel |
| 61 | lodLevel low nibble, lodCount high nibble |

Feature bits (from 0x02 reply):
- feature1: 1 scroll, 2 debounce, 8 maxStep, 16 pollingGears, 32 profile, 64 rouseOrigin, 128 fps20k.
- feature2: bit1 pairKey, bit2 angle, bit7 scrollSustain, bits 3/5/6 trigger sense ALL/LIGHT/MAGNETIC.
- feature3: bit0 dpiSeparate, bit1 reportRateSeparate, bit7 7-level rate.
- feature4: bit1 customKey, bit2 motor, bit4 lodLevel, bit5 dynamicDpi.
- feature5: bit0 scrollGuard.
- bridgeSupport (`[10]`): bit 4 (16) with version ≥ 6 means bridge-config device (2.4 GHz receiver holds keys/light).

`kc_lite` variant of the config parser: class z, main 38761. kc_lite macros use cmd 84 with flags 64/128 (main 40355). kc_lite async events: 0xE7 sub 1/2.

#### 1.4 0x42 sensor (main 41055)
`[66, lod, wave+1, line+1, motion+1, _, scrollDir+1, _, fps20k+1, _, _, lodLevel]`. Values use "+1" encoding (1 = off, 2 = on) (guess for wave/line/motion: code writes `sensor[0..2]` or 2; exact meaning of each of `sensor[0..2]` is not proven).
Angle variant: `[9] = enable ? 2 : 0`, `[10] = angle`, `[11] = 255` when lodLevel is supported.

#### 1.5 HE section (0x55/0x65, main 41971)
22 bytes per key from offset 2: index, deadBand[2], percentPoint[2], scalePoint 2×u16, percentValue, scaleValue u16, `rt<<4 | triggerMode`, rtValue 2×u16. The get reply adds adcFlag, adc, irTrigger.

#### 1.6 Key data by funType (EFunKey, main 42750-42930)
EFunKey: Remove 0, Mouse 1, Keyboard 2, Media 3, Macro 4, Dpi 5, Light 6, Game 7, ShortCut 8, Disable 9, Profile 10, Fn 11, PollingRate 13, Custom 15.
- Mouse (basic): 3-byte big-endian EBasicKey. 8k values: left 0x10000, right 0x20000, middle 0x40000, forward 0x100000, backward 0x80000, leftDouble 0x800000, upScroll 512, downScroll 65024, leftScroll 254, rightScroll 2. The 1k enum swaps forward and backward.
- Keyboard: `[mods, key…]`. Media: 2-byte LE HID consumer code (volume up 233 …). Dpi / PollingRate: 2 bytes.
- Game: `[type, key, rate LE16, count LE16]`.
- Custom 15: `[1, 15, 10, 10]` cursor scroll, or `[2, dir, 7, mods, key]`; irHeMode: `[15, [3, target, action]]` (bridge-config at 29962).

#### 1.7 Async input reports (class Te, main 39497)
- 0xE1 light change.
- 0xE2 base: `[workMode, connect, powerState, powerVal, dpiLvl, rateLvl, dpiNum]`.
- 0xE5 profile change.
- 0xE3 sub 3: HE button trigger.

---

### 2. 4K mouse `"4k"` and Nordic 8K `"8k_nordic"` (usagePage 0xFF0A)

#### 2.1 Framing (function y at 37632, checksum function _ at 37636)
Report ID **0**, **64 bytes**.
Reply: `[0]` = group or group|0x40, `[3]` = sub.

#### 2.2 Groups
| Group | Sub | Meaning | Layout | Ref |
|---|---|---|---|---|
| 0x00 | 0 (`[2]=0x81`) | version | `[8]` minor/patch, `[9]` major | 37632 area |
| 0x01 | 1 | power / status | 4k: `[5]` state, `[6]` value, `[7]` profile, `[10]` rateMax. Nordic (38494): `[4]` connect, `[5]` rateMax, `[6..9]` vpid, `[10]` charge (3 → 0), `[11]` battery, `[12]` profile, `[13]` dpiIdx, `[14..17]` dpi X/Y, `[18]` rate, `[19..24]` lighting | 38494 |
| 0x02 | 1 / 2 | set profile (4k / nordic) | | 39630 |
| 0x03 | 1 | all buttons | 4 bytes per key at `4+4i` | |
| 0x03 | 3 | one button | | |
| 0x03 | 4 | set button | `[3, 0, 0x80\|n+1, 4, idx, data(4 bytes BE, enum 45710)]`; macro bind `[3,0,0x88,4,idx,9,loop/1,macro,mode]` | |
| 0x04 | 1 / 2 | sensor get / set | 4k (40497): `[4]` bits line0 / wave4 / motion5 / scroll7, `[5]` rate+1, `[6]` dpi mask, `[7]` level, `[8..]` DPI pairs, `[43]` lod, `[50..53]` sleep, `[54]` debounce. Nordic (38643): `[2]=0xBC`, `[4..]` angleSnap, ripple, motion, fullSpeed, maxSpeed, liftDown, glass, LOD, angle, dpiLevel, dpiFlag, 5×(X u16, Y u16) at 15, RGB×5 at 43 | 40497, 38643 |
| 0x04 | 3 / 4 | system get / set | `[2]=0x80\|24` or `0x80\|32`: sleep u16, bleSleep u16, rate, debounce, quickResp, wake flags, wheelReverse, ir, L/R key mode, rfPower, bleNum, rptFlag, rptTable[6], separate second set at 28..35 | 38711 |
| 0x07 | | macro write | 4k 40141; nordic setAllMacros 40277 (46/44-byte headers, 34-byte ASCII id) | 40141, 40277 |
| 0x09 | | recover / factory reset | | 41741 |
| 0x0A | 1 | save config | `[10, 0, 0x81, 1]` (not used by 1k/8k) | 38328 |
| 0x01 push | 1 | status push | `[2]` 0x8C / 0x8E / 0x99 | monitor |
| 0x01 push | 3 | sleep event | `[2]=0x87` | monitor |

4k key enum (main 45710): 32-bit values, for example left = 0x01010100. 4k macro loop enum: main 86408 (loop 4/2/3/5).

Bug: `W.setSensorParams` / `setSystemParams` switch on `"nordic_8k"`, but the protocol string is `"8k_nordic"`. That branch is dead; other classes call class `pe` directly.

---

### 3. 1K mouse `"1k"` (feature reports)

Feature report ID **0x51 (81)**, 20 bytes, or **0x52 (82)**, 64 bytes. `[0]` = command. Reply via `receiveFeatureReport`, first byte removed.

| Cmd | Request | Response |
|---|---|---|
| 0x06 info | `[6]` | `[1..2]` ver, vid, pid, fw, `[9]` mode, `[10]` power, `[11]` state, `[13]` loopD |
| 0x04 | `[4]` | version string |
| 0x07 config | `[7]` | `[1]` profile, `[2..4]` levels, `[5..14]` DPI, `[15]` sys flags, `[16]` num, `[17]` debounce |
| 0x40 DPI | `[64, l, l, l, vals LE, [14]=num]` | |
| 0x41 rate | `[65, l, l, vals]` | |
| 0x42 sensor | `[66, lod, s0, s1, s2, _, scroll+1]` | |
| 0x43 debounce | `[67, v]` | |
| 0x36 / 0x46 | pair key get / set | |
| 0x12, 0x18 | light get | |
| 0x22, 0x23, 0x27, 0x28 | light set: mode, level, speed, color | |
| 0x0B reset | `[11, 0xAA]` all, or `[11, 1, mask]` | |
| 0x03 | bond list | |
| 0x61 / 0x62 | keys (report 0x52) | |
| 0x52 | key set `[82, idx, 0, funType, data]` | |
| 0x55 | macro chunks `[85, idx, more, offset LE16, len, header(1, loop, delay, count), data 52/58]` | |

Async: 0xE1 / 0xE2 as in 8k.

---

### 4. Trackball ("Nape")

#### 4.1 Device class Mt (main 44597-44966), protocol module near main 69830
Report ID **0**, **32 bytes**, Ze transceiver. Frame: `[0xA7, KC_USER_CMD_NAPE_x, args…]`. Newer commands put status at `[2]` (0 = ok).

| Code | Name | Args |
|---|---|---|
| 0x20 / 0x34 | ORI (orientation) | value × 45 degrees |
| 0x21 / 0x22 | DPI level get/set | |
| 0x23 / 0x24 | DPI value set/get | `[idx, u16]` |
| 0x25 / 0x26 / 0x2F | tap-hold | |
| 0x27 / 0x28 / 0x2E | combos (simultaneous keys) | |
| 0x29 / 0x2A | gesture | 4 × u16 |
| 0x2D | layer | |
| 0x30 / 0x31 | battery | `[value, status]` |
| 0x36 / 0x37 | custom DPI | |
| 0x38 / 0x39 | layer ORI | |
| 0x3C / 0x3D | DPI counts | |
| 0x3E / 0x3F | layer DPI value | `[layer, slot, u16]` |
| 0x40 / 0x41 | layer DPI | |
| 0x42 / 0x43 | angle | u16 mod 360 |
| 0x44 / 0x45 | layer angle | |
| 0x46 / 0x47 | reset | |
| 0x48 / 0x49 | layer DPI counts | |

Other trackball frames (non-Nape):
- `0xA7` sub 13 / 14: polling rate. Reply `[5]` support mask, `[6]` level as `8000>>n`, `[10..11]` same for the receiver.
- `0xA7` sub 11 / 12: sleep. `0xA7` sub 51 / 50: force gesture / scroll.
- `0xA1`: firmware version. `0xAB` sub 9: chip id.
- `0xA3`: live watch `[layer, angle/45, dpi]`.
- `0xB2` / `0xBC`: dongle (see section 5).

#### 4.2 Keyboard-class Nape_Settings (module 50993, main 32726-34175; used by chunks 147 and 498)
Frame `[0xA7, 0x20, sub, …]`. Set reply `[3]` status (Ok = 0). Get reply data from `[3]`.
Subs: Get_Dpi 1, Set_Dpi 2, Set_Dpi_Value 3, Get_Dpi_Value 4, Dpi_Counts 5/6, Tapholds 7/8/15, Combos 9/10/14, Gesture 11/12, Force 18/19, Ori 20/21, Custom_Dpi 22/23, Layer_Ori 24/25, Layer_Dpi 29/30, Layer_Dpi_Value 31/32, Auto_Mouse 33-36, Touch_Speed 37/38.
Trackball chunks 44, 626, 145, 112, 772 use the legacy class `om`.

---

### 5. 2.4 GHz receivers ("FR", bridge, dongle)

#### 5.1 Receiver state (getKReciverState, main 65869)
- Keyboard collection: `sendReport(0, 32 bytes [0xB2])`.
- Mouse collection: `sendReport(181, 20 bytes [3])`.
- Reply `[0]` 0xB2 or 3. Three slots: vid LE `[2..3]`, pid LE `[4..5]`, status `[6]`; next `[7..11]`; next `[12..16]`.

#### 5.2 Bridge state (listenBridgeState, main 65958)
Send 32 bytes `[0xBC]` on the keyboard collection. Input `[0xBC, kb1, kb2, mouse]` = state of each sub-device.

#### 5.3 Bridge class E (main 24823, 30007)
`isNordicMouse` is set when `collection[0]` is (usage 1, usagePage 0xFF0A). Then `write()` does nothing. `startNotify` sends `[188]` (0xBC). Input 0xE2 gives connect state. For Nordic dongles, the receiver version comes from `mouse[0].getDongleVersion()` (main 69940).

#### 5.4 FR keyboard through receiver (main 9789, 30332)
Report ID **0**, **32 bytes**, on the receiver's 0xFF60 collection, Ze transceiver.
| Cmd | Request | Response |
|---|---|---|
| 0xB1 | `[0xB1]` | `[1..2]` version LE, `[3]` features: bit0 state_notify, bit1 multi_device, bit2 mouse_driver, bit3 disable_gamepad |
| 0xB2 | `[0xB2]` | slots of vid/pid/connect (as 5.1) |
| 0xB3 | `[0xB3]` | firmware version ASCII |
| 0xB5 | set `[181, 1, en]`, get `[181, 2]` | gamepad report enable |
| 0xBA | FR_DFU_OVER_VIA | defined, not used in main |

After this handshake, normal VIA commands (0x01, 0x02, …) go through the same collection with no prefix. The receiver forwards them.

#### 5.5 Mouse through receiver
- 4k / Nordic dongle: same 0xFF0A collection; `[0] |= 0x40`.
- 8k dongle: same 0xFFC1 reports 181/179, Ze transceiver.
- 1k receiver: feature-report path with transceiver _Y.

#### 5.6 How the app learns the paired vpid (createByDangle 65701, tryGetReceiverInfo 65838)
Read the slot list (5.1 / 8k cmd 0x03 / Nordic group 1 `[6..9]` vpid), build the vpid, fetch product info, then call createByMouse / createKeyboard / createTrackball with workMode = 1.

#### 5.7 Bridge-config device (class Ye, main 46325; protocol module 98004 at main 29720-30010)
Chosen when the 0x02 reply has `bridgeSupport & 16` and version ≥ 6. Keys and light live on the receiver. Commands: 0x02, 0x20 / 0x24 light, 0x2A / 0x2B charge indicator, 0x30 / 0x31 / 0x32 keys (table 1.2). Async 0xE1 = light `[1]` mode, `[3]` speed, `[4]` brightness (main 29823).

#### 5.8 Local helper over WebSocket (not HID)
Scroll page (chunk 596) and assist page (chunk 443) do not use HID. They send JSON `{cmd, data}` with channel `"Mos"` to `ws://localhost:40003` (main 68499). The helper app also gets a receiver-to-device vpid map (`setReceiverVpidMap`, main 68547). Scroll fields: enable, speed, speed_key, step, duration (ms), reverse_key, auto_enable, detect_distance, interval.

---

### 6. Bluetooth-module DFU (0xAA 0x55 / 0x56)

Class J / E, main 30111-30245. Older variant at main 29496-29667 uses report ID 0, replies prefixed by 3, and `AA 57`.

Report ID **0xB2 (178)**, **32 bytes**, on usagePage 0x8C.
Request:
Reply: `AA 55, [2] len, [3] ~len, …, [6] seq, [7] cmd, [8] status (0xFF = error)`. Multi-report replies are joined; total length = `[2] + 5`.

| Cmd | Name | Notes |
|---|---|---|
| 0x60 | get version (seq 1) | data from offset 5: `[4..13]` module model, `[16..25]` fw, `[26..35]` hw |
| 0x61 | DFU version (seq 2) | `[9]` = 1 or 2, `[10]` upgrade version |
| 0x62 | start | `[len 4, seq 2, 0x62, 0, 0x62]` |
| 0x63 | set version | `[0x63, ver, 0x63+ver]` |
| 0x64 | data | 16-byte chunks: `[AA, 56, n+3, ~, seq (from 4, wraps at 255), 0x64, (0, seq if ver==1), data, sum LE]`, sum = 0x64 + sum(data) |
| 0x65 | verify | CRC32 without final XOR, LE, written twice, then checksum |
| 0x66 | switch (run new image) | |
| 0x67 | bootloader switch | |
| patch version | | `[AA, 56, 03, FC, 01, 6E, 6E]` |

Model check: the app searches the firmware file for the ASCII module model string. Known models (chunk 311 line 62): CKBT51 → product 4288282520, KCH_KB1 → 4288282521, KCH_KB2 → 4288282519.

---

### 7. Firmware update pages (chunk 311, routes at 311:1060)

| Route | Component | Transport |
|---|---|---|
| `flash` | kt | MCU bootloaders (see 7.3) |
| `bluetooth` | X (311:40) | BT DFU (section 6) on `hidDeviceRaw` |
| `frequency` | It (311:702) | receiver: BT DFU via `getBridgeDevice(0)`; after `bootloaderSwitch` (0x67) re-requests `{usagePage: 0x8C, usage: 1}` (311:771) |
| `kld` | B (311:883) | BT DFU, or CFU mode |
| `telink` | B | same component as kld |

Receiver ("frequency") flash rule: refuses unless DFU version is 1 or 2 (311:740), and the module model string must be in the file.

#### 7.1 CFU mode (chunk 311, 976-1029)
Used when bootloader is `KLD` and patch version ≤ `1.0.183.14` and product info has `firmware.patch`. Device filter `{vendorId: 3034 (0x0BDA), productId: 18274 (0x4762)}` (311:969). Zip has `*offer*` and `*payload*` files.
- Offer: `sendReport(45, offer)` (311:993).
- Payload: slices of 52 bytes taken from each 57-byte record (skip 5). Report **42**, 60 bytes: `[0]` 0x80 first / 0x40 last / 0, `[1]` len, `[2..3]` index (high-low), `[4..7]` address = 52×index (high-low), `[8..]` data. 10 ms gap. No reply is read.
(311:1010-1016)

#### 7.2 Misc DFU name (chunk 311, 165-177)
`[KC_MISC_CMD_GROUP, 2, 3]` on the keyboard; reply `[0]==group, [1]==2`, string at `[5..]` with length `[4]`.

#### 7.3 MCU flashers (main 45412-46295), chosen by bootloader name
- STM: webdfu.
- WB: WebUSB, base 0x08000000, 268-byte packets, cmd 0x6A.
- PCA: Nordic serial DFU over WebSerial (SLIP + CRC16, 512-byte chunks).
- XJ / XJ_NEW: 0xA5 / `0x99 0x55` framing.
- Nations: 128-byte blocks, two's-complement checksum.
- NXP: blhost over HID. Report 1 commands, report 2 data (56-byte chunks), report 3 response. Payload `[0, len LE16, tag, flags, 0, nparams, u32 LE params]`. getProperty 7, erase 2, write 4, reset 11. Status u32 at offset 4.
- Bootloader name tweaks (311:177): `"HPM DFU Device"` becomes `"HPM DFU Device/L0_HE_8K OTA"`; `LPC5516` gets `/ USB COMPOSITE DEVICE`.
- Firmware source: product info `firmware.lasted.path` or `patch.path`; relative paths get newStatic as prefix (main 56417).

#### 7.4 Telink / GUIF screen protocol (module 73306, main 36783-37078)
This enum is for a screen module (file system, wallpaper, clock). It is not a firmware flasher. Frame on the keyboard VIA channel: `[0] = KC_SCREEN, [1] = opcode`. Most frames carry a 16-bit sum of `[1..]` at `[62..63]` (64-byte) or `[30..31]` (32-byte), low byte last (`M[62]=A[1], M[63]=A[0]`, so `[62]` high, `[63]` low (guess from hexSplit order)). Reply `[0]=KC_SCREEN, [2]=opcode`.
Opcodes: FLASH_WRITE 1, FLASH_READ 2, FLASH_ERASE 3, FS_FILE_OPEN 4, FS_FILE_WRITE 5, FS_FILE_READ 6, FS_FILE_CLOSE 7, FS_FILE_REMOVE 8, FS_FORMAT 9, EFLASH_EDIT_ENABLE 11, SET_COUNT 12, RESPONSE 119, GETTIME 15, SETTIME 16, SET_FONT_COLOR 32 (RGB565 BE), SET_WALLPAPER 33.
- FILE_WRITE: 56-byte chunks, `[2..4]` offset 24-bit LE, `[5]` len, data at 6; reply `[3]==0` and `[4..6]` = byte sum of chunk.
- FILE_OPEN: `[2]` name len, `[3]` mode, name at 4; reply `[4..7]` handle/size LE.
- GETTIME reply: `[3]` year-2000, `[4]` month, `[5]` day, `[6..8]` h/m/s.

---

### 8. Mouse firmware update, Nordic route (chunk 495, lines 111-381)

Report ID **0**, **64 bytes**, checksum `0xA1 - sum` at `[63]`. Ze transceiver on the mouse HID, or on `bridge.hidRaw` when workMode = 1.
| Step | Request | Notes |
|---|---|---|
| getMcuInfo | `[0, 0, 0x81]` | `[4..9]` and `[16..26]`: pid / vid / version for MCU and RF |
| updateRequest | `[29 \| mcu<<5, 0, 0x8B, 1, pid/vid bytes]` | |
| validate | `[.., 0x8D, 2, mac5, bin[70..78]]` | |
| upgrade | `[.., 0x8D, 6, addr4, size4, crc4]` | |
| data | `[158 \| mcu<<5, idx LE16, len \| last<<7, 59 bytes]` | |
| complete | `[.., 0x89, 7, _, 4 random-derived bytes, version 2]` | |

Bin header fields at 12/16/20/24 and 56/60/64/68; data starts at 78. The zip holds `mcu1*.bin` and `mcu2*.bin`. The USB MCU (index 1) is flashed first, then the wireless MCU (index 0).
Chunk 495 route `""` uses BT DFU (section 6) when the file holds the module model string.

---

### 9. UI chunk to API map (mouse pages)
| Chunk | Page | Device calls |
|---|---|---|
| 439 | pointer / performance | getBaseInfo, setDpi, setPollingRate, setSysFeature, recover, calcBatteryLifeLevels |
| 450, 808, 765 | keys | getAllKeysInfo, getKeyInfo, setKey, macro, recover |
| 247 | light | light().get / set |
| 690 | advanced | sleep, receiverPairKey, scrollGuard, setDebounce, setQuickResponse, setIndication, get/setDynamicDpi, watchDynamicDpiSpeed, recover |
| 785 | angle | setAngle |
| 810 | HE / motor | getAllKeysInfo, setHeInfo, get/setMotorInfo |
| 864 | profile | setProfile, getHeInfo, setHeInfo, setMode |
| 596 | scroll | WebSocket helper only (5.8) |
| 443 | assist | WebSocket helper only (5.8) |

---

### 10. Not determined
- Exact meaning of each of `sensor[0..2]` in the 8k 0x42 request (wave / line / motion is a guess from field order).
- Fields at 8k 0x06 offsets 20..25, 54, 56 are not read by the app.
- FR_DFU_OVER_VIA (0xBA) has no user in main or the checked chunks; its layout is unknown.
- The trackball reply byte layout for older Nape commands (0x20-0x31) beyond `[2]` status is partly inferred.
- No receiver firmware flasher specific to Telink exists; the `telink` route reuses the BT DFU / CFU component.
- The local helper on `ws://localhost:40003` is a separate native app; its HID traffic is not in this bundle.
- Checksum direction of the GUIF 16-bit sum (byte order at [62..63]) depends on helper `hexSplit`, not re-verified.

---

## 8. Not determined

- The exact meaning of 0xA7 0x01 `b5` and of some 0xAB factory reply fields. The app reads them but does not label them.
- The byte offset of the transport ("dip") value in the 0xAB 0x05 reply is not clear in the code path I read.
- The full v1-4 HE global header (4 bytes) is read but only partly used.
- The 0x12 overlap between NKRO get and performance-mode set: the code does this; I could not confirm which firmware answers which.
- `static/device/{vpid}/json/v1.json` returns 404; I found no other file names.
- The DfuSe transfer size and alt setting come from the USB descriptor at run time, not from the app.
- FR_DFU_OVER_VIA (0xBA) is defined but nothing in the bundle uses it. Receiver updates (`firmware/frequency`) use the 0xAA Bluetooth-DFU framing on usagePage 0x8C after a 0x67 jump.
- Mouse 8K command 0x42 sensor fields, 0x06 config offsets 20-25, 54, 56, and the reply layout of old Nape trackball commands 0x20-0x31 after the status byte.
- What the local helper apps (`ws://localhost:23333` for keyboard Quick Start, `ws://localhost:40003` for mouse scroll/assist) send over HID. They are separate programs.
- `setSensorParams`/`setSystemParams` check for `nordic_8k`, but the protocol string is `8k_nordic`, so that branch never runs in the launcher.

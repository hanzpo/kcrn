# kcrn: firmware side and prior art

Research date: 2026-12-02. All sources were read from shallow or sparse clones in this folder. No build scripts or project code were run.

Sources and the commits I read:

| Repo | Branch / commit | Local path |
|---|---|---|
| Keychron/qmk_firmware | `2025q3` @ 57e682c (2026-10-30), the newest | `kc-2025q3/` |
| Keychron/qmk_firmware | `wireless_playground` @ 666862c (2026-03-16) | `kc-wireless_playground/` |
| Keychron/qmk_firmware | `hall_effect_playground` @ bc56b3c (2025-12-01, "Add notification message for deprecated") | `kc-hall_effect_playground/` |
| Keychron/qmk_firmware | `wls_2025q1` @ c8b2b23 (2025-09-11) | `kc-wls_2025q1/` |
| qmk/qmk_firmware | master @ 261e936 (2026-11-26) | `qmk-upstream/` |
| the-via/app, the-via/keyboards, the-via/reader | master | `proj/the-via_app`, `via-keyboards/`, `via-reader/` |
| Other projects | see section 3 | `proj/`, `kcproj/`, `golibs/` |

The other branches in the fork are `master`, `playground`, `old_playground`, `bluetooth_playground`, `wired_wb`, `k8_pro_lightless`, and some dependabot branches. `2025q3` holds the HE (analog) code, the wireless code, and the RGB/misc code all together, so it is the reference. In the text below, "KC" means `Keychron/qmk_firmware@2025q3`, and the path is relative to `keyboards/keychron/common/` unless a full path is given.

Permalink pattern: `https://github.com/Keychron/qmk_firmware/blob/2025q3/keyboards/keychron/common/<file>#L<n>`.

---

## 0. Transport basics (applies to everything)

- Raw HID interface: usage page `0xFF60`, usage `0x61`. Defaults are in upstream `tmk_core/protocol/usb_descriptor_common.h:44-49`. The report size is `RAW_EPSIZE = 32` (`tmk_core/protocol/usb_descriptor.h:304`), and there are no report IDs.
- With hidapi you write 33 bytes: `0x00` (report ID) + 32 data bytes. You read 32 bytes. Every byte index in this report is an index into the 32-byte payload, so `data[0]` is the command ID.
- Keychron VID is `0x3434`. Of 97 `info.json` files in `2025q3` with a VID, 96 use `0x3434` and 1 uses `0x362D` (Lemokey).
- The Keychron fork changes the QMK raw HID API to add a source argument: `raw_hid_receive(uint8_t src, ...)` (`quantum/raw_hid.h`, `RAW_HID_SRC_USB = 0`), and `RAW_HID_SRC_WIRELESS = 1` (`wireless/wireless.h:28`). `via_command_kb(src, ...)` and a weak `via_raw_hid_send(src, ...)` are added in KC `quantum/via.c:289-297, 483`.
- `VIA_INSECURE` is defined for all Keychron boards (`keychron_common.mk:1`), so the VIA matrix tester (`id_switch_matrix_state`) returns real data. Upstream returns zeros unless that flag is set.
- **Unsolicited reports:** `state_notify.c` is always compiled (`keychron_common.mk:2,14`). The keyboard sends reports that the host did not ask for (see §1.9). The host reader must route these, not treat them as the reply to the pending command.
- **Echo check:** VIA app and qmk-via-api check that the reply starts with the request bytes (`the-via_app/src/utils/keyboard-api.ts`, `_hidCommand`; `qmk-via-api/src/api.rs:182-201`). This fails for Keychron commands, because the firmware writes a status byte over `data[2]`. For Keychron commands, match only on `data[0]` (and `data[1]` for groups).

---

## 1. Keychron raw HID extensions (KC `keychron_raw_hid.[ch]` and modules)

### 1.1 Dispatch

`keychron_raw_hid.c:131-272` `kc_raw_hid_rx()` runs before the standard VIA handler (through `via_command_kb`, line 275). It returns `true` when it handled the command.

- If the source is USB and `data[0]==0x02 && data[1]==0x03` (VIA `get_keyboard_value / switch_matrix_state`) on an analog board, it sends the **virtual (post-actuation) matrix** instead of the digital matrix (lines 132-136, 80-99).
- If `data[0]==0x01` (VIA `get_protocol_version`) comes from **wireless**, it appends `VID hi, VID lo, PID hi, PID lo, DEVICE_VER hi, DEVICE_VER lo` at `data[3..8]`, then lets VIA fill `data[1..2]` (lines 141-150). A host that talks through a receiver uses this to find out which keyboard is behind it.
- Every Keychron sub-handler writes `data[2] = 0 (ok) / 1 (fail)` after it runs. The real payload of a GET therefore starts at `data[3]`. Unknown sub-commands give `data[0]=0xFF` (and `data[1]=0x00` for the misc group).

Top-level command IDs (`keychron_raw_hid.h:23-33`):

| ID | Name | Handler |
|---|---|---|
| 0xA0 | KC_GET_PROTOCOL_VERSION | raw_hid.c:152 |
| 0xA1 | KC_GET_FIRMWARE_VERSION | raw_hid.c:158, 102-114 |
| 0xA2 | KC_GET_SUPPORT_FEATURE | raw_hid.c:162, 48-75 |
| 0xA3 | KC_GET_DEFAULT_LAYER | raw_hid.c:166 |
| 0xA4-0xA6 | (unused) | |
| 0xA7 | KC_MISC_CMD_GROUP | raw_hid.c:171-235 |
| 0xA8 | KC_KEYCHRON_RGB | rgb/keychron_rgb.c:331 |
| 0xA9 | KC_ANALOG_MATRIX (HE) | analog_matrix/analog_matrix.c:862 |
| 0xAA | KC_WIRELESS_DFU (BT/2.4G module firmware pass-through) | wireless/lkbt51.c:776, ckbt51.c:453 |
| 0xAB | KC_FACTORY_TEST | factory_test.c:420 |

### 1.2 0xA0-0xA3

| Cmd | Request | Response |
|---|---|---|
| 0xA0 | `[A0]` | `[A0, 0x02 (PROTOCOL_VERSION), 0x00, 0x02 (QMK_COMMAND_SET)]` (h:19-21) |
| 0xA1 | `[A1]` | `[A1, ASCII "vX.Y.Z YYYY-MM-DD-hh:mm:ss\0"]`. Each nibble of `DEVICE_VER` is printed in hex. A leading digit appears only if the top nibble is non-zero (c:102-114). Example: `0x0121` gives `"v1.2.1 …"`. |
| 0xA2 | `[A2]` | `[A2, feat0, feat1]`. `feat0` bits (h:37-44): 0 default-layer (always), 1 Bluetooth, 2 2.4 GHz (P24G), 3 analog matrix, 4 state notify, 5 dynamic debounce, 6 snap click (non-HE only), 7 Keychron RGB. `feat1`: bit0 quick start, bit1 NKRO. **Both feat1 bits are always set** (c:74). |
| 0xA3 | `[A3]` | `[A3, highest default layer, highest active layer]`. The keyboard also sends this unasked on every layer change (§1.9). |

### 1.3 0xA7 misc group (`keychron_raw_hid.h:61-81`)

Request form: `[A7, sub, args…]`. The response keeps `data[0..1]`, puts status in `data[2]`, and the payload from `data[3]`.

| Sub | Name | Request args | Response (from data[2]) | Source |
|---|---|---|---|---|
| 0x01 | MISC_GET_PROTOCOL_VER | – | `00, 0x02, 0x00` (u16 LE = 2), then a capability mask: bit0 DFU_INFO, 1 LANGUAGE, 2 DEBOUNCE, 3 SNAP_CLICK, 4 WIRELESS_LPM, 5 REPORT_RATE, 6 QUICK_START (always), 7 NKRO | raw_hid.c:173-195, h:50-59 |
| 0x02 | DFU_INFO_GET | – | `00`, then TLVs: `01 (CHIP), len, ASCII QMK_MCU` (for example "STM32F401"), then `02 (TYPE), 01, bl` where bl is 1=STM32 DFU, 2=WB32 DFU, 0=other. **AT32 boards report 0.** | dfu_info.c:30-49 |
| 0x03 | LANGUAGE_GET | – | `00, lang` (one byte from EEPROM; the meaning is up to the Launcher) | language/language.c:28-61 |
| 0x04 | LANGUAGE_SET | `lang` (data[2]) | `status` | same |
| 0x05 | DEBOUNCE_GET | – | `00, 0x00 (DEBOUNCE_SET_QMK), type, time_ms` | debounce/keychron_debounce.c:193-198 |
| 0x06 | DEBOUNCE_SET | `type, time_ms` | `status`. Saved to EEPROM at once. | :200-209 |
| 0x07 | SNAP_CLICK_GET_INFO | – | `00, SNAP_CLICK_COUNT` | snap_click/snap_click.c:131 |
| 0x08 | SNAP_CLICK_GET | `start, count(≤9)` | `status`, then from data[3] `count × {type, key1, key2}` | :137-145 |
| 0x09 | SNAP_CLICK_SET | `start, count(≤9)`, then entries from data[4] `{type, key1, key2}` | `status` (RAM only) | :147-165 |
| 0x0A | SNAP_CLICK_SAVE | – | `status` (writes EEPROM) | :167 |
| 0x0B | WIRELESS_LPM_GET | – | `00, backlight_off_s u16 LE, idle_sleep_s u16 LE` | wireless/wireless.c:665-672, 722-740 |
| 0x0C | WIRELESS_LPM_SET | `backlight_off_s u16 LE, idle_s u16 LE` | `status`. Fails (and reloads) if backlight < 5 or idle < 60. Saved at once. | wireless.c:674-700 |
| 0x0D | REPORT_RATE_GET | – | `00, div, 0x7F (supported-div mask)`. Rate = 8000 >> div Hz (0=8k, 1=4k, 2=2k, 3=1k, 4=500, 5=250, 6=125). | usb_report_rate.c:68-72 |
| 0x0E | REPORT_RATE_SET | `div (0..6)` | `status`. Saved and applied at once. | :74-89 |
| 0x0F/0x10 | DIP_SWITCH_GET/SET | – | declared, **not handled**, gives `[FF, 00]` | h:76-77 |
| 0x11 | FACTORY_RESET | – | notification only (§1.9). As a request it gives `[FF,00]`. | state_notify.c:43-52 |
| 0x12 | NKRO_GET | – | `00, flags`: bit0 NKRO on, bit1 NKRO switchable, bit2 adaptive NKRO | nkro.c:26-36 |
| 0x13 | NKRO_SET | `0/1` | `status`. **Always fails on 2025q3 builds**, because `keychron_common.mk:1` defines `APDAPTIVE_NKRO_ENABLE` (sic). | nkro.c:38-50 |

Each sub-command is compiled in only if its feature is on. A missing feature gives `[FF, 00]`. Use the 0x01 mask to find out what is there.

Debounce types (`debounce/keychron_debounce.h`): 0 sym_defer_g, 1 sym_defer_pr, 2 sym_defer_pk, 3 sym_eager_pr, 4 sym_eager_pk (default), 5 asym_eager_defer_pk (time clamped to 127), 6 none. Time 0 forces "none".

Snap-click types (`snap_click.c:29-37`): 0 none, 1 regular, 2 last input, 3 first key, 4 second key, 5 neutral. The keys are **8-bit basic keycodes**. HE boards do not compile it (they use SOCD in 0xA9 instead).

### 1.4 0xA8 Keychron RGB (`rgb/keychron_rgb.c:45-61, 331-402`)

Form: `[A8, sub, args from data[2]]`. The response has status in `data[2]` and data from `data[3]`.

| Sub | Name | Request | Response payload (data[3]…) |
|---|---|---|---|
| 0x01 | RGB_GET_PROTOCOL_VER | – | `0x01, 0x00` (u16 LE, PER_KEY_RGB_VER=1) |
| 0x02 | RGB_SAVE | – | – (writes the OS-indicator config, per-key type, per-key colours, regions and effect list to EEPROM) |
| 0x03 | GET_INDICATORS_CONFIG | – | `avail_mask, disable_mask, h, s, v`. Mask bits: 0 num, 1 caps, 2 scroll, 3 compose, 4 kana. |
| 0x04 | SET_INDICATORS_CONFIG | `disable_mask, h, s, v` (v clamped ≥128) | – (RAM until 0x02) |
| 0x05 | RGB_GET_LED_COUNT | – | `RGB_MATRIX_LED_COUNT` (u8) |
| 0x06 | RGB_GET_LED_IDX | `row, colmask (3 bytes LE)` | `led_index[col]` for col 0..MATRIX_COLS-1, `0xFF` = none or masked out |
| 0x07 | PER_KEY_RGB_GET_TYPE | – | `type` (0 solid, 1 breathing, 2 reactive simple, 3 reactive multi-wide, 4 reactive splash) |
| 0x08 | PER_KEY_RGB_SET_TYPE | `type` | – |
| 0x09 | PER_KEY_RGB_GET_COLOR | `start_led, count(≤9)` | `count × {h, s, v}` |
| 0x0A | PER_KEY_RGB_SET_COLOR | `start_led, count(≤9)`, then `{h,s,v}×count` from data[4] | – (**no bounds check on start+count**) |
| 0x0B | MIXED_EFFECT_RGB_GET_INFO | – | `EFFECT_LAYERS (default 2), EFFECTS_PER_LAYER (default 5)` |
| 0x0C | MIXED_EFFECT_RGB_GET_REGIONS | `start_led, count(≤29)` | `region[led]` × count |
| 0x0D | MIXED_EFFECT_RGB_SET_REGIONS | `start_led, count(≤28)`, then regions from data[4] (each < EFFECT_LAYERS) | – |
| 0x0E | MIXED_EFFECT_RGB_GET_EFFECT_LIST | `region, start, count(≤3)` | `count × 8 bytes {effect, hue, sat, speed, time_ms u32 LE}` |
| 0x0F | MIXED_EFFECT_RGB_SET_EFFECT_LIST | `region, start, count(≤3)`, then 8-byte entries from data[5] | – (effect must be < `RGB_MATRIX_CUSTOM_MIXED_RGB`) |

Notes:
- The per-key and mixed modes are custom RGB-matrix effects, `RGB_MATRIX_EFFECT(PER_KEY_RGB)` and `(MIXED_RGB)` (`rgb/rgb_matrix_kb.inc`). Their **mode numbers depend on which effects each board enables**. Select them with VIA channel 3 value 2 (`id_qmk_rgb_matrix_effect`). Take the numbers from the board's definition JSON (the effect dropdown), not from a constant.
- `effect` in the mixed list is also an RGB-matrix mode number. The firmware rejects values ≥ MIXED_RGB.
- Struct `effect_config_t` is packed `{u8 effect, u8 hue, u8 sat, u8 speed, u32 time}` (`rgb/keychron_rgb_type.h`).
- The KC `via.c` save path for the RGB-matrix channel is changed so that it writes only the one changed field (KC `quantum/via.c:741-763`).

### 1.5 0xA9 analog matrix / Hall effect (`analog_matrix/analog_matrix.c:80-102, 862-977`, `profile.c`, `game_controller_common.c`)

These replies go out through `raw_hid_send` (USB only). There is **no general status byte**: each sub-command says where it puts status.

| Sub | Name | Request | Response |
|---|---|---|---|
| 0x01 | AMC_GET_VERSION | – | `data[2] = 0x04` (low byte of `KC_ANALOG_MATRIX_VERSION 0x34340004`, `analog_matrix_eeconfig.h:33`) |
| 0x10 | AMC_GET_PROFILES_INFO | – | `data[2]` current profile, `[3]` PROFILE_COUNT (3), `[4..5]` PROFILE_SIZE u16 LE, `[6]` OKMC_COUNT (20), `[7]` SOCD_COUNT (20) |
| 0x11 | AMC_SELECT_PROFILE | `[2]` idx | `[2]` status. Saves the current profile index. |
| 0x12 | AMC_GET_PROFILE_RAW | `[2]` idx, `[3..4]` offset u16 LE, `[5]` size (≤26) | raw bytes at `data[6..]`. **No status is written.** The header echoes the request. Bytes past PROFILE_SIZE come back as zero. |
| 0x13 | AMC_SET_PROFILE_NAME | `[2]` idx, `[3]` len (≤28), name from `[4]` | `[2]` status |
| 0x14 | AMC_SET_TRAVAL (sic) | `[2]` profile, `[3]` mode (0 global, 1 regular, 2 rapid trigger), `[4]` actuation (0-39, unit 0.1 mm), `[5]` RT press sensitivity, `[6]` RT release sensitivity, `[7]` entire (1 = set the profile's global values), `[8..]` 3-byte LE column mask per row (MATRIX_ROWS rows) | `[2]` status. `mode` must be ≤2. With entire=1, mode must not be 0. |
| 0x15 | AMC_SET_ADVANCE_MODE | `[2]` profile, `[3]` adv (0 clear, 1 OKMC/DKS, 2 game controller, 3 toggle), `[4]` row, `[5]` col, `[6]` index (OKMC slot, or gamepad axis/button id < 45). For DKS: `[7..10]` shallow_act, shallow_deact, deep_act, deep_deact (0.1 mm); `[11..18]` 4 × u16 LE keycodes; `[19..26]` 4 × `okmc_action_t` (2 bytes each: 4 nibbles shallow_act/shallow_deact/deep_act/deep_deact) | `[2]` status |
| 0x16 | AMC_SET_SOCD | `[2]` profile, `[3]` row1, `[4]` col1, `[5]` row2, `[6]` col2, `[7]` slot, `[8]` type (0 none/clear, 1 deeper travel, 2 deeper travel single, 3 last keystroke, 4 key1 wins, 5 key2 wins, 6 neutral; `action_socd.h`) | `[2]` status |
| 0x1E | AMC_RESET_PROFILE | `[2]` idx | `[2]` status (resets and saves) |
| 0x1F | AMC_SAVE_PROFILE | `[2]` idx | `[2]` status. **0x13-0x16 change RAM only, so call this after them.** |
| 0x20 | AMC_GET_CURVE | – | `[2..9]` 4 points `{x, y}` (x in 0.1 mm 0-40, y 0-127). Default `{0,0},{10,31},{30,95},{40,127}`. |
| 0x21 | AMC_SET_CURVE | `[2..9]` 4 points | `[2]` status. Bug: it checks the *old* curve for monotonic x, not the new one (`game_controller_common.c:65-76`). |
| 0x22 | AMC_GET_GAME_CONTROLLER_MODE | – | `[2]` status, `[3]` mode: bit0 XInput (else HID joystick), bit1 "typing" (gamepad keys also type) |
| 0x23 | AMC_SET_GAME_CONTROLLER_MODE | `[2]` mode | No status. Returns false if the mode is unchanged. |
| 0x30 | AMC_GET_REALTIME_TRAVEL | `[2]` row, `[3]` col | `[2]` status, `[3]` row, `[4]` col, `[5]` travel/6 (0.1 mm), `[6]` travel (internal units, scale 6), `[7..8]` raw ADC u16 LE, `[9..10]` zero-travel cal u16 LE, `[11..12]` full-travel cal u16 LE, `[13]` 0x10, or 0x11 if pressed |
| 0x40 | AMC_CALIBRATE | `[2]` state: 2 = start manual zero-travel calibration, 4 = save and exit. Other values fail. | `[2]` status |
| 0x41 | AMC_GET_CALIBRATE_STATE | – | `[2]` calibrated flags (bit0 zero, bit1 full), `[3]` state (0 off, 1 power-on zero, 2 zero manual, 3 full manual, 4 save, 5 clear), `[4..]` 3-byte LE mask per row of keys that finished calibration |
| 0x42 | AMC_GET_CALIBRATED_VALUE | `[2]` row, `[3]` col | `[4]` status, `[5..6]` zero u16 LE, `[7..8]` full u16 LE, `[9..12]` scale factor float32 LE. Passing `0xFF,0xFF` is meant to return the dimensions, but the code then reads `saved_calib_values[255][255]` (out of bounds). Do not use it. |

Profile blob layout (read it with 0x12). It is packed with `#pragma pack(1)` (`analog_matrix_type.h:43-162`). It matches `PROFILE_SIZE = 2 + 4*(R*C+1) + 30 + 19*20 + 3*20` (`analog_matrix_eeconfig.h:42-48`):

```
analog_key_config_t global;                       // 4 bytes
analog_key_config_t key_config[ROWS][COLS];       // 4 bytes each
okmc_config_t       okmc[20];                     // 19 bytes each
socd_config_t       socd[20];                     // 3 bytes each
uint8_t             name[30];
uint16_t            crc16;
```

- `analog_key_config_t`, as a 32-bit LE bit stream from bit 0: mode:2, act_pt:6, rpd_trig_sen:6, rpd_trig_sen_deact:6, adv_mode:4, adv_mode_data:8. The fields straddle byte borders. The struct comment says "4 bytes". **I worked out the bit order from GCC packed-bitfield rules on ARM. Check it against a real dump.** In `key_config`, mode 0 = "use global". adv_mode uses the `AKM_*` values (3 DKS, 4 gamepad, 5 toggle; `analog_matrix_type.h:23-32`). This is **not** the 0-3 numbering of the 0x15 request.
- `okmc_config_t`: travel 3 bytes (4×6 bits), keycode[4] u16 LE, action[4] 2 bytes.
- `socd_config_t`: byte0 = key1_row:3 | key1_col:5, byte1 = key2_row:3 | key2_col:5, byte2 = type.

Value limits: actuation 1-40 is valid on load and 0-39 on set (unit 0.1 mm, full travel 4.0 mm = `FULL_TRAVEL_UNIT 40`). RT sensitivity 1-39. Defaults: actuation 20 (2.0 mm), RT sensitivity 4 (0.4 mm) (`analog_matrix.h:26-34`, `profile.c:128-135`).

HE custom keycodes PROF1-3 exist, and the default combo is Fn + P + 1/2/3 (`profile.c:343-363`).

`hall_effect_playground` has the same 0xA9 protocol as `2025q3`. Only the EEPROM offsets were refactored. Its last commit says it is deprecated.

### 1.6 0xAA wireless-module DFU pass-through (USB only)

`wireless/lkbt51.c:776-805`. Request frame: `[AA, 55|56, len, ~len, sn, payload[len]]`. The payload ends with a u16 LE checksum, which is the sum of `payload[0..len-3]`. `payload[0] & 0xF0` must be `0x60` (module DFU commands, for example `LKBT51_CMD_GET_DFU_VER = 0x60`, line 98). `0x56` asks for an ack. A repeated `sn` means retry. The keyboard forwards the payload to the BT/2.4G module over SPI/UART.

The module's reply comes back as unsolicited raw reports built by `lkbt51_dfu_tx` (lines 737-774): `[0x03, AA, 57, len, ~len, sn, rsp, data…]` and continuation reports that start with `0x03`. The exact checksum placement is cut off in the source I read, so check it. CKBT51 boards use `ckbt51_dfu_rx` (`ckbt51.c:453`), which I did not read in detail.

This is for updating the **radio module** firmware, not the MCU. Code bug: when `src != USB`, `case 0xAA` falls through into `case 0xAB` (`keychron_raw_hid.c:249-263`).

### 1.7 0xAB factory test (`factory_test.c:115-125, 400-556`)

Frame: `[AB, cmd, …]`. Checksum u16 LE in bytes 30-31 = sum of bytes 1..28. Commands: 1 backlight test, 2 OS-switch report, 3 jump to bootloader (**commented out**, line 448), 4 INT pin test, 5 get transport, 6 charging ADC, 7 radio carrier, 8 build time, 9 device ID (12-byte MCU UID from `UID_BASE`). Commands ≤ 7 work over USB only. Most of this is for the factory, but `0x09` (device UID) could serve as a stable serial number.

### 1.8 MCU DFU entry (bootloader jump)

- **The public firmware has no raw-HID bootloader jump.** VIA `id_bootloader_jump` (0x0B) has no handler in the KC or upstream `via.c`, so it returns `0xFF`. The factory jump is commented out. VIA app and qmk_hid send 0x0B anyway. The Framework firmware implements it, but QMK and Keychron do not.
- Ways to enter DFU: the `QK_BOOT` keycode if it is in the keymap; bootmagic (97 boards have `"bootmagic": true`, default key matrix [0,0] = Esc held while plugging in); or the reset button under the space bar on many boards (Keychron help-centre flashing guides).
- The Launcher flashes over WebUSB DFU. The Linux helpers add `ENV{ID_USB_INTERFACES}=="*:fe0102:*"` (DFU class) udev rules (`kcproj/linuxgamerlife_lgl-keychron-helper/resources/udev/70-lgl-usb-dfu.rules`).

MCU and bootloader mix (from `info.json` across branches):

| MCU | Bootloader | Count (2025q3) | DFU VID:PID | Flash tool |
|---|---|---|---|---|
| STM32F401 | stm32-dfu | 53 | 0483:DF11 | `dfu-util -d 0483:DF11 -a 0 -s 0x08000000:leave -D fw.bin` |
| STM32L432 | stm32-dfu | 47 | 0483:DF11 | same |
| WB32F3G71 | wb32-dfu | 11 (K-series v3) | 342D:DFA0 | `wb32-dfu-updater_cli -D fw.bin && wb32-dfu-updater_cli -R` (dfu-util does not work) |
| AT32F405 | at32-dfu | 7 (8K boards: C1/C2/C3 Pro 8K, etc.) | 2E3C:DF11 | `dfu-util -d 2E3C:DF11 -a 0 -s 0x08000000:leave` |
| atmega32u4 | atmel-dfu | 1 (Q1 v1) | 03EB:2FF4 | dfu-programmer |

Sources: upstream `platforms/chibios/bootloader.mk:56-63, 119-130`, `platforms/chibios/flash.mk:26-38, 112-117`, `lib/python/qmk/constants.py:91-98`. All HE boards in the public tree are STM32F401.

### 1.9 Unsolicited notifications (`state_notify.c`)

| Report | When |
|---|---|
| `[A3, default_layer, active_layer]` | every `layer_state_set_kb` / `default_layer_state_set_kb` call, so every Fn press (lines 22-41) |
| `[A7, 0x11]` | factory reset (lines 43-52) |
| `[A7, 0x0D, 00, div, 7F]` | report rate changed by key combo (lines 55-67) |
| 0xAA / 0xAB frames | module DFU / factory replies |

### 1.10 Dongle / receiver forwarding

- Keyboard side: raw HID from the radio arrives as `LKBT51_CMD_RAW_HID_RX (0x92)`, then becomes `EVT_RAW_HID`, then `via_raw_hid_receive(RAW_HID_SRC_WIRELESS, …)` (`lkbt51.c:878-884`, `wireless.c:610-616`). Replies go out through `LKBT51_CMD_RAW_HID_TX (0x93)` (`lkbt51.c:465-473`). This only happens when connected (`kc_raw_hid_send`, `keychron_raw_hid.c:116-129`). The 0x01 reply then carries VID/PID/version (§1.1).
- **That receive path is behind `WILRESS_RAW_ENABLE`, and no board in the public `2025q3` tree defines it** (checked every `rules.mk` and `config.h`). This matches ggresillion/keychron-analog: "the stock firmware does not forward raw HID over the 2.4 GHz receiver". Release binaries may differ. **I could not confirm.**
- Receiver side (closed firmware; from community projects, not verified by me): Keychron Link 3434:D030/D031, Ultra-Link 8K 3434:D028. The D028 has a VIA-style interface (0xFF60/0x61, interface 2) and a vendor interface (usage page 0xFFC1/0x01, interface 4) with report IDs 0xB3/0xB4 (mouse status: battery in byte 19, bit7 = charging) and 0xB5/0xB6 (paired slots) (`kcproj/mammadow_keychron-battery-tray/src/protocol.h`, `kcproj/JGussey_keychron-battery-monitor/keychron_hid.py`). The Q6 Ultra 8K (wired PID 0x1260) does not report keyboard battery through the receiver, according to JGussey's README.
- **Battery:** there is no raw-HID battery command in the public keyboard firmware (`wireless/battery.c` has only internal getters). Battery is shown with the `BAT_LVL` key, or reported to the OS over BLE Battery Service.

### 1.11 Keychron custom keycodes (`keychron_common.h:23-110`)

They start at `QK_KB_0 = 0x7E00`: LOPTN, ROPTN, LCMMD, RCMMD, MISSION_CONTROL, LAUNCHPAD, TASK_VIEW, FILE_EXPLORER, SCREEN_SHOT, CORTANA, [WIN_LOCK_SCREEN], [MAC_LOCK_SCREEN], SIRI, [BT_HST1-3, P2P4G, TP_USB, BAT_LVL], [OS_TOGGL], [OS_WIN, OS_MAC], [PROF1-3], [BL_SPI, BL_SPD]. **Entries in brackets exist only with the matching build flag, so the numbering changes per board.** Use the order of the board definition's `customKeycodes` array, which maps index i to 0x7E00+i in VIA protocol ≥ 12. The K2 HE JSON order matches the firmware enum.

### 1.12 Version facts that matter

- KC `quantum/via.h`: `VIA_PROTOCOL_VERSION 0x000C` (12). There is no `id_keycodes_version`. The fork's keycode table is `QMK_KEYCODES_VERSION "0.0.7"`.
- Upstream is 0x000D (13), with `id_keycodes_version = 0x06` and keycodes 0.0.9.
- VIA app: protocol ≥13 needs the keycodes version (supported 8-9). Protocol 12 uses its `v12` keycode table (`the-via_app/src/utils/key-to-byte/dictionary-store.ts`). **kcrn should pick its keycode table by protocol version: 12 means the v12 table.**

---

## 2. Standard VIA protocol (upstream `quantum/via.h`, `via.c`)

Command IDs (`via.h:55-76`):

| ID | Name | Request (data[]) | Response |
|---|---|---|---|
| 0x01 | get_protocol_version | – | `[1]` hi, `[2]` lo |
| 0x02 | get_keyboard_value | `[1]` value id | see below |
| 0x03 | set_keyboard_value | `[1]` id, args | echo |
| 0x04 | dynamic_keymap_get_keycode | `[1]` layer, `[2]` row, `[3]` col | `[4..5]` keycode BE |
| 0x05 | dynamic_keymap_set_keycode | `[1]` layer, `[2]` row, `[3]` col, `[4..5]` keycode BE | echo |
| 0x06 | dynamic_keymap_reset | – | echo (resets the keymap to firmware defaults) |
| 0x07 | custom_set_value | `[1]` channel, `[2]` value id, `[3..]` data | echo |
| 0x08 | custom_get_value | `[1]` channel, `[2]` value id | `[3..]` data |
| 0x09 | custom_save | `[1]` channel | echo |
| 0x0A | eeprom_reset | – | only if `VIA_EEPROM_ALLOW_RESET` |
| 0x0B | bootloader_jump | – | **unhandled (0xFF) in QMK and Keychron** |
| 0x0C | macro_get_count | – | `[1]` count |
| 0x0D | macro_get_buffer_size | – | `[1..2]` u16 BE |
| 0x0E | macro_get_buffer | `[1..2]` offset BE, `[3]` size ≤28 | `[4..]` bytes |
| 0x0F | macro_set_buffer | `[1..2]` offset BE, `[3]` size ≤28, `[4..]` data | echo |
| 0x10 | macro_reset | – | echo |
| 0x11 | get_layer_count | – | `[1]` count |
| 0x12 | dynamic_keymap_get_buffer | `[1..2]` offset BE, `[3]` size ≤28 | `[4..]` keymap bytes |
| 0x13 | dynamic_keymap_set_buffer | `[1..2]` offset BE, `[3]` size ≤28, `[4..]` data | echo |
| 0x14 | get_encoder | `[1]` layer, `[2]` encoder id, `[3]` clockwise | `[4..5]` keycode BE |
| 0x15 | set_encoder | `[1]` layer, `[2]` id, `[3]` clockwise, `[4..5]` keycode BE | echo |
| 0xFF | unhandled | – | `[0]` is replaced with 0xFF |

The VIA app also defines `0x16 UI_SYNC_REQUEST`, a keyboard-to-host report that asks the app to re-read custom menus. It is **not in upstream QMK** (`the-via_app/src/utils/keyboard-api.ts:45-118`).

Keyboard value IDs (`via.h:79-86`), used with 0x02/0x03:
- 0x01 uptime: `[2..5]` u32 BE
- 0x02 layout_options: `[2..5]` u32 BE (get and set)
- 0x03 switch_matrix_state: request `[2]` row offset. Reply from `[3]`: per row `ceil(cols/8)` bytes BE, rows = `28 / ceil(cols/8)` per request.
- 0x04 firmware_version: u32 BE `VIA_FIRMWARE_VERSION`
- 0x05 device_indication (set only): `[2]` value. The host sends it to flash the LEDs.
- 0x06 keycodes_version: upstream only

Custom value channels (`via.h:88-125`, dispatch `via.c:236-280`). Form: `[cmd, channel, value_id, data…]`.

| Channel | Values |
|---|---|
| 0 custom | keyboard-defined (`via_custom_value_command_kb`); default reply is unhandled |
| 1 backlight | 1 brightness (0-255 scaled), 2 effect (breathing 0/1) |
| 2 rgblight | 1 brightness, 2 effect (mode, 0=off), 3 speed, 4 color (h, s) |
| 3 rgb_matrix | 1 brightness (scaled to RGB_MATRIX_MAXIMUM_BRIGHTNESS), 2 effect (mode, 0=off), 3 speed, 4 color (h, s) |
| 4 audio | 1 enable, 2 clicky enable |
| 5 led_matrix | 1 brightness, 2 effect, 3 speed |

Set commands use `_noeeprom` and only take effect in RAM. `custom_save` (0x09) with the channel ID writes EEPROM.

Keymap buffer: a flat array `[layer][row][col]` of u16 **big-endian**. Byte offset = `(layer*R*C + row*C + col)*2`. VIA reads 28 bytes (14 keycodes) per request (`keyboard-api.ts` `fastReadRawMatrix`).

Macro buffer: macros are NUL-terminated. Macro N is after the N-th NUL. Escape codes: `0x01` then `0x01|0x02|0x03` + 8-bit keycode (tap/down/up), or `0x01 0x04` + ASCII digits + `'|'` (delay ms). VIA sets the last buffer byte to 0xFF while writing and to 0x00 when done, and the firmware refuses to play macros while it is not 0 (upstream `quantum/dynamic_keymap.c:139-168`, `send_string_keycodes.h:417-422`, VIA `macro-api.v11.ts:187-232`). VIA's protocol ≥11 encoder supports delays. Vial uses a different 16-bit extension that stock QMK and Keychron do not support.

---

## 3. Existing projects

| Project | Lang | License | Last commit | Notes |
|---|---|---|---|---|
| the-via/app | TS (WebHID) | GPL-3.0 | 2026-11-19 | Reference client |
| vial-kb/vial-gui | Python (hidapi) | GPL-2.0 (COPYING) | 2026-05-25 | Vial + VIA |
| @bryceo/keyvia (bryceosterhaus/keyvia) | TS/Bun, node-hid | MIT | 2026-07-17 | **A TUI**, closest in spirit to kcrn |
| srwi/qmk-via-api | Rust (hidapi crate) | GPL-3.0-only | 2026-11-15 | Library, PyO3 bindings |
| srwi/via-cli | Rust | GPL-3.0 | 2026-03-30 | CLI over qmk-via-api |
| bskaplou/vitaly | Rust (hidapi) | MIT | 2026-02-25 | Vial CLI, can also read VIA boards (README shows a Keychron K6 Pro) |
| ianmclinden/qmk-go | Go (karalabe/hid) | BSD-3 (LGPL-2.1 on Linux per file headers) | 2022-02-25 | The only Go VIA client. Stale. |
| FrameworkComputer/qmk_hid | Rust (hidapi) | BSD-3 | 2026-11-13 | CLI |

Design points and problems found in each:

- **the-via/app**
  - Single per-device command queue: write, then wait for the next input report.
  - The response must echo the request prefix, or it is an error.
  - Writes 33 bytes (`[0x00, cmd, …]`).
  - WebHID filter is `usagePage 0xFF60 / usage 0x61`. Also accepts the console page 0xFF31/0x74.
  - Drops input reports buffered before the last write (`fastForwardGlobalBuffer`).
  - Has an input-report handler chain for unsolicited reports (UI sync).
  - Reads the keymap in 28-byte chunks. Treats protocol < 8 as 4 layers.
  - Sends a per-key-RGB custom-channel command `[0, 1]`. This is not Keychron's.
  - Files: `src/utils/keyboard-api.ts`, `src/shims/node-hid.ts`, `src/utils/macro-api/*`, `src/utils/key-to-byte/*`.
- **vial-gui**
  - `hid_send` pads to 32, prefixes `0x00`, uses a 500 ms read timeout, and retries with a 0.5 s sleep (`util.py:40-67`).
  - `is_rawhid` checks usage page 0xFF60/0x61. On Linux it also tries to open the device to detect permission errors. It does not re-open on macOS, because macOS does not allow that (`util.py:70-93`).
  - Vial boards are found by serial magic `vial:f64c2b3c`. Vial commands use the 0xFE prefix.
- **keyvia**
  - Filters `usagePage 0xFF60 && usage 0x61`. Uses a promise queue.
  - After a write it polls `readTimeout(50)` up to 20 times and keeps the first report where `resp[0] == cmd`. This tolerates stray reports.
  - Gets definitions from `https://usevia.app/definitions/{v3|v2}/{(vid<<16|pid)}.json` and caches the raw JSON for offline use. Builds a name catalogue from `supported_kbs.json` (`src/via/online.ts`, `scripts/prefetch-definitions.ts`).
  - Shows vendor custom keycodes (Keychron BT keys) as `USRn`.
- **qmk-via-api / via-cli**
  - Has a transport trait (write_report/read_report with an optional timeout), so it is easy to mock.
  - Strict echo check (`buffer.starts_with(command_bytes)`).
  - Scan filters on usage page only.
  - Has a Linux permission check helper and a full lighting/audio getter/setter set.
- **vitaly**
  - 500 ms read timeout.
  - Maps VIA boards to definitions in the-via/keyboards using a bundled `via_meta_refs.json` (vid_pid → path under `raw.githubusercontent.com/the-via/keyboards/refs/heads/master/src/`).
- **qmk-go** (Go)
  - `ListKeyboards` filters `UsagePage==0xFF60 && Usage==0x61` through `karalabe/hid`. On Linux that library uses its libusb backend, which does not report usage page, so **it finds nothing on Linux**.
  - `NewClient(vid, pid, serial)` **ignores vid/pid**.
  - It requires protocol == 9 exactly, so it rejects Keychron's 12.
  - It writes 32 bytes with no leading report-ID byte, and it does not check the echo.
  - Use it only as a list of what to avoid.
- **FrameworkComputer/qmk_hid**
  - Fills unused bytes with 0xFE.
  - Writes only 32 bytes including the report ID, so only 31 data bytes are sent.
  - Uses blocking reads with no timeout.
  - Does not read the reply for "no response" commands such as 0x0B and 0x09, which leaves stale replies in the queue. QMK always replies, as Ruventium also observed.

Keychron-specific community code (none implements the full extended protocol; none uses Go except a doubtful one):

- `ggresillion/keychron-analog` (C, MIT): polls `0xA9 0x30 row col` for live travel on a K2 HE (firmware 1.3.0) over cable. **Real firmware put the values one byte earlier than the 2025q3 source.** The code detects which layout it got: if `r[12]` has 0x10 it uses offset 6, if `r[13]` does it uses offset 7. **Shipped binaries can differ from the public source**, so parse defensively.
- `Ruventium/keychron-via` (Python, no license): hidraw VIA client for the Q14 Pro. It found that the Keychron firmware **replies to every command, including sets**. If you do not read the reply, the next read gets it. It flushes before each command and checks `resp[0]`. It reports that **`get_buffer` with size > 28 and `get_encoder` with an out-of-range index hang the firmware** until a USB re-bind. Clamp sizes and indices. It finds the VIA hidraw node by scanning `report_descriptor` for `06 60 FF` and `09 61`.
- `mammadow/keychron-battery-tray` (C, MIT) and `JGussey/keychron-battery-monitor` (Python, MIT): receiver vendor protocol 0xFFC1 for mice (§1.10).
- `dolfbarr/keychron-battery` (Go, MIT): Linux hidraw via raw syscalls. Its "Link" adapter always returns "100%", so **the protocol claims in its README look made up. Do not rely on them.**
- `linuxgamerlife/lgl-keychron-helper` (TS, MIT), `santoja/keyLauncher` (Rust, MIT), and several shell repos: Electron/udev wrappers around the official Launcher. Useful only for udev rules: `SUBSYSTEM=="hidraw", ATTRS{idVendor}=="3434", TAG+="uaccess"`, plus the DFU-class rule.
- `Nabhya-Shah/Keychron-CLI` (Rust, no license): K10 Pro, needs third-party SRGBmods firmware. Not relevant.
- GitHub searches for "keychron hid", "keychron rapid trigger" and "keychron raw hid" found **no Go, Rust or Python implementation of 0xA7/0xA8/0xA9 beyond the single 0xA9 0x30 call above.** kcrn would be the first.

---

## 4. Go building blocks

HID libraries:

| Library | cgo | Platforms | Usage page/usage | Maintained | License |
|---|---|---|---|---|---|
| `github.com/sstallion/go-hid` | **yes** (vendors hidapi 0.15.0 C sources; links IOKit/CoreFoundation on mac, `-ludev -lrt` on Linux, hidraw by default, `-tags libusb` optional) | macOS, Linux, Windows, FreeBSD | **yes**, `DeviceInfo.UsagePage/Usage` (hid.go:112-127). On Linux hidraw, hidapi ≥0.10 parses the descriptor. | active, v0.15.0 2025-05-23 | BSD-2 |
| `rafaelmartins.com/p/usbhid` (GitHub mirror archived; development moved to git.rafaelmartins.com, updated 2026-10) | **no** (pure Go; purego on macOS, hidraw on Linux, Win32 syscalls) | macOS, Linux, Windows | **yes**, `UsagePage()`/`Usage()` | active on Forgejo | BSD-3 |
| `github.com/karalabe/hid` | yes (vendored hidapi + libusb) | mac/Win/Linux | Windows/mac only; on Linux the **libusb backend gives 0 and detaches the kernel driver** | **archived** | LGPL/BSD mix |
| `github.com/karalabe/usb` | yes | same | Windows/mac only | **archived** (2024) | LGPL-3.0 |
| `github.com/bearsh/hid` | yes (karalabe fork) | same | – | low activity | mixed |
| `github.com/zserge/hid`, `boombuler/hid` | no | Linux only / partial | – | stale (2020-21) | MIT |

- **Recommendation: `sstallion/go-hid`.** It is mature hidapi, has proper usage-page filtering, read timeouts (`ReadWithTimeout`), and works on all three OSes. The costs are cgo and a C toolchain per target (cross-compiling needs CGO + a cross C compiler; Linux builds need libudev headers).
- **If static, cgo-free binaries matter, use `usbhid`.** Things to handle: `GetInputReport()` blocks with no timeout, so read in a goroutine and close the device to stop it. `Open(lock)`: pass `false` (true uses `flock` on Linux and seize on macOS). `SetOutputReport(0, data)` pads to the report length. It has a smaller user base.
- **macOS:** reading raw HID needs no Input Monitoring permission (usage page 0xFF60 is vendor-defined). Keyboard-usage collections do need it, but kcrn does not open them.
- **Linux:** needs a udev rule for hidraw access (above).
- **Windows:** hidapi gives one path per top-level collection. Filter by usage page.

DFU / flashing:

- There is **no maintained Go DFU library.** Small or old options: `willtoth/go-dfuse` (2019, STM32F3 DfuSe), `dalefarnsworth-dmr/dfu` (LGPL-3), `arduino/dfu-discovery`, which only discovers.
- Option 1: **shell out** to `dfu-util` (STM32 0483:DF11, AT32 2E3C:DF11) and `wb32-dfu-updater_cli` (WB32 342D:DFA0). The commands are in §1.8.
- Option 2: implement DfuSe (DFU 1.1 + ST extensions: set address 0x21, erase 0x41, `:leave`) over `github.com/google/gousb` (cgo + libusb, Apache-2.0, active).
  - **On Windows, the STM32/AT32 ROM bootloaders need a WinUSB driver (Zadig or the ST driver) before libusb or dfu-util can see them.** On macOS and Linux they work as is (Linux needs a udev rule).
  - WB32 uses its own protocol (wb32-dfu-updater), not standard DFU.
- Use `0x02 DFU_INFO_GET` (§1.3) to choose the flasher. AT32 boards report bootloader type 0, so fall back to the VID/PID or the MCU string.
- Firmware files: Keychron publishes `.bin` files on its "firmware and JSON files" pages (below). The Launcher has its own firmware feed, which the JS-bundle work should cover.

---

## 5. Keyboard definition JSON

Where definitions live:

1. **the-via/keyboards** (GPL-3.0). `src/keychron/*` holds 115 v2 definitions and `v3/keychron/*` holds 31 folders. VIA's compiled index `https://usevia.app/definitions/supported_kbs.json` lists 1484 v2 and 580 v3 vendor-product IDs, of which Keychron (0x3434) has 115 v2 and 14 v3. Compiled per-board files: `https://usevia.app/definitions/v3/<(vid<<16)|pid>.json`. These already contain parsed `layouts.keys` / `optionKeys`, not KLE.
2. **Keychron's own fork**: 284 `via_json/*.json` files in `Keychron/qmk_firmware@2025q3/keyboards/keychron/*/via_json/` (GPL-2.0-or-later repo), covering newer models: HE, 8K, C Pro, Max, etc. Example: `k2_he/via_json/k2_he_ansi_rgb.json` (PID 0x0E20). Three files are `*_launcher.json` variants (C3 Pro 8K) that add a non-VIA top-level key, **`IsolatedLed`** (LEDs not under keys: `{i, x, y, w}`). 22 files have `firmwareVersion`. **For kcrn this is the best offline source**, because it is versioned with the firmware.
3. **Keychron website** pages: `https://www.keychron.com/pages/firmware-and-json-files-of-the-keychron-qmk-keyboards`, `…-k-pro-and-k-max-series-keyboards`, `…-v-and-v-max-series-keyboards`, `…-he-series-keyboards`, `…-qmk-s-and-c-pro-series-keyboards`, plus per-product posts. They are hand-maintained downloads. Licence terms are not stated.
4. Keychron Launcher's own definition feed: left to the JS-bundle agent.

Schema (v3), from `the-via/reader/src/types.v3.ts`:

```
{ name, vendorId: "0x3434", productId: "0x0E20", firmwareVersion?, matrix: {rows, cols},
  menus?: (VIAMenu | "qmk_rgb_matrix" etc.)[], keycodes?: ["qmk_lighting", "qmk_rgb_matrix_keycodes", …],
  customKeycodes?: [{name, title, shortName?}],
  layouts: { keymap: KLE JSON, labels?: (string | [groupName, ...optionNames])[], presets? } }
```

- **KLE legends** (`reader/src/kle-parser.ts:233-260`, label index after normalising):
  - 0 (top-left) = `"row,col"`.
  - 8 (bottom-right) = `"group,option"` for layout options.
  - 4 = `"e<n>"` for an encoder.
  - 6 = `"l<n>"` for an LED index.
  - Key properties `w`, `h`, `x`, `y`, `r`, `rx`, `ry`, colour `c`.
- **Layout options:** the selected option per group comes from keyboard value 0x02 (layout_options u32). The bits are packed from the last group upward. See the VIA app `utils/bit-pack.ts`; I did not read it in detail.
- **Menus:** `content: ["id_qmk_rgb_matrix_brightness", channel, value_id]`, plus `type` (range / dropdown / color / toggle / keycode) and `options`. Keychron JSONs use channel 3 values 1-4 and list effect names with mode numbers. Use these numbers for PER_KEY/MIXED modes.
- **customKeycodes:** index i maps to keycode `0x7E00 + i` (protocol ≥12), so the order must match the firmware enum (§1.11).

Licensing: the-via/keyboards and the-via/reader are GPL-3.0, and the Keychron fork is GPL-2.0-or-later. JSON data files are probably not "programs", but if kcrn bundles them, keep kcrn GPL-compatible or download them at run time. Fetching from usevia.app or GitHub at run time avoids bundling.

---

## 6. Things I could not confirm

- Whether shipped Keychron firmware turns on `WILRESS_RAW_ENABLE` (raw HID over 2.4 GHz/BT). The public source does not, and one user reports it does not work.
- Exact bit order of the packed `analog_key_config_t` and `okmc_travel` bitfields. I derived it from the source and have not checked it on a device.
- The full 0xAA reply framing (checksum position) and the CKBT51 variant.
- Receiver (Link/Ultra-Link) protocols for keyboards (battery, pairing). Only community mouse work exists.
- Whether newer "Ultra"/8K product lines run firmware from this repo. AT32 8K boards are in `2025q3`. The Q6 Ultra 8K PID 0x1260 is not in the trees I checked.
- The 0xA9 0x30 reply layout differs between the K2 HE 1.3.0 binary and the public source. Other replies may also differ.
- The meaning of the `LANGUAGE` byte values (Launcher-side).

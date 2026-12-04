# kcrn

A terminal app for Keychron keyboards, mice, trackballs and receivers. It does what the [Keychron Launcher](https://launcher.keychron.com) does, without a browser.

kcrn is not made by or affiliated with Keychron.

## Install

Download a build from [Releases](https://github.com/hanzpo/kcrn/releases), or build it yourself:

```sh
# macOS
brew install libusb pkgconf
# Debian, Ubuntu
sudo apt install libusb-1.0-0-dev libudev-dev pkg-config

go install github.com/hanzpo/kcrn/cmd/kcrn@latest
```

kcrn needs cgo: it uses hidapi for HID and libusb for DFU bootloaders.

## Use

```
kcrn                 open the configurator
kcrn --demo          open it with an emulated keyboard
kcrn --offline       use only cached definitions
kcrn --def FILE      use a local definition file
kcrn list            list connected devices
kcrn info            show the first keyboard, or --device N
kcrn flash           install the latest firmware
kcrn probe           print raw replies from each device
```

In the app, `tab` moves between pages, the arrow keys move and change values, `enter` edits, and `q` quits. The mouse works too.

Changes go to the device when you make them, as in the Launcher. There is no save step.

## What it does

| Device | Pages |
|---|---|
| Keyboard | Keymap (layers, knobs, every keycode group), macros, lighting (effects, per-key colour, mixed regions, indicators), key settings (Snap Click, latch and turbo keys), settings (debounce, sleep, polling rate, NKRO, performance mode, DIP switch, keymap backup to a file), tests (matrix, key events, typing) |
| Hall effect keyboard | Profiles, actuation, rapid trigger, DKS, toggle, gamepad axes and curves, live switch travel, calibration |
| Keyboard with a pointer | DPI levels, angle, tap-hold, combos, gestures |
| Keyboard with a screen | Clock, clock colour, wallpaper style, image and GIF upload |
| Mouse | DPI, polling rate, sensor, debounce, sleep, buttons, macros, lighting, click trigger, click feel, scroll guard, dynamic DPI, pairing shortcut, profiles |
| Trackball | DPI, angle, scroll, buttons, layers, tap-hold, combos |
| Receiver | Paired devices, gamepad mode, dock keys and dock lighting |
| All | Firmware updates from Keychron's server or from a file |

Keyboard layouts come from Keychron's definition server and are cached. VIA keyboards that Keychron does not list work with `--def`.

## Firmware

`kcrn flash --list` shows what can be updated. `kcrn flash` asks before it writes. Do not unplug the device while it flashes.

If the board does not enter its bootloader by itself, use `--manual` and hold the reset button or Esc while you plug it in.

## Linux

Give your user access to the devices, then plug them in again:

```sh
sudo tee /etc/udev/rules.d/50-kcrn.rules <<'EOF'
KERNEL=="hidraw*", ATTRS{idVendor}=="3434", MODE="0660", TAG+="uaccess"
SUBSYSTEM=="usb", ATTRS{idVendor}=="3434", MODE="0660", TAG+="uaccess"
SUBSYSTEM=="usb", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="df11", MODE="0660", TAG+="uaccess"
SUBSYSTEM=="usb", ATTRS{idVendor}=="2e3c", ATTRS{idProduct}=="df11", MODE="0660", TAG+="uaccess"
SUBSYSTEM=="usb", ATTRS{idVendor}=="342d", ATTRS{idProduct}=="dfa0", MODE="0660", TAG+="uaccess"
EOF
sudo udevadm control --reload-rules && sudo udevadm trigger
```

## Windows

Flashing a board with a DFU bootloader needs the WinUSB driver on the bootloader device. Put the board in its bootloader and install WinUSB for it with [Zadig](https://zadig.akeo.ie). Everything else works with the built-in drivers.

## Not included

The Launcher's scroll and assist pages talk to Keychron's closed desktop helper, not to the device, so kcrn does not have them.

## Develop

```sh
go test ./...
go run ./cmd/kcrn --demo
```

`internal/emu` emulates keyboards and receivers, and `internal/mouse` emulates mice, so the tests run without hardware. Set `KCRN_HW=1` to also run the read-only tests against connected devices.

The protocol notes are in [docs/research](docs/research).

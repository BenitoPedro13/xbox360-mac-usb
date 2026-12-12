# x360pad: Xbox 360 controllers on Apple Silicon Macs

![macOS 26 Tahoe](https://img.shields.io/badge/macOS-26%20Tahoe-black?logo=apple)
![Apple Silicon](https://img.shields.io/badge/Apple%20Silicon-M1%E2%80%93M4-blue)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![License: MIT](https://img.shields.io/badge/license-MIT-green)

**Your wired Xbox 360 controller's ring light flashes once and goes dark on your Mac?** This repo
explains why, diagnoses your exact case in one command, and fixes it in software: no new controller
and no adapter.

- 🔍 **`-diagnose`** tells you in seconds why your pad isn't working: firmware bug, an app holding it
  (Chrome!), or nothing wrong at all.
- 🧩 **`-make-kext`** fixes clone pads with broken firmware. It builds a *codeless* kext that hands
  macOS the correct USB descriptor through Apple's own override mechanism, so Apple's native driver
  takes over (LED, rumble, Game Controllers, BlueStacks Air).
- 🎮 **User-space driver** for 360-protocol pads macOS doesn't claim: keystroke mode for keymapping
  apps, or a virtual DualSense gamepad with rumble.
- 📚 **Research notes**: reverse-engineered behaviour of macOS 26.2's USB stack and Xbox driver.

## Symptoms

- When you plug in the controller, its ring light flashes once and then turns off (or keeps blinking).
- System Information › USB lists it as `Controller`, `Microsoft Inc.`, `0x045e` / `0x028e`, 12 Mb/s.
- No app or game reacts to it, and the old 360Controller / TattieBogle kext doesn't install on Apple Silicon.

## Start here: diagnose

```bash
brew install go libusb
git clone https://github.com/BenitoPedro13/xbox360-mac-usb.git && cd xbox360-mac-usb
make build && ./bin/x360pad -diagnose
```

| `-diagnose` says | What it means | What to do |
|---|---|---|
| **Apple's driver is running it** | macOS 26 already supports genuine `045e:028e` pads natively (`XboxGamepad.dext`). | Nothing. It's in System Settings › Game Controllers. |
| **Another app holds it** | Chrome (its built-in Xbox driver), Steam, or another driver opened it exclusively. | Quit that app (⌘Q) and replug. [Details](#if-it-says-another-app-holds-it-exclusively). |
| **FIRMWARE BUG** | A clone that answers macOS's 9-byte descriptor request with 8 bytes, so macOS never configures it. | [docs/HARDWARE-BUG.md](docs/HARDWARE-BUG.md), then the software fix [docs/KEXT-FIX.md](docs/KEXT-FIX.md). |
| **Descriptors look sane** | A 360-protocol pad that Apple's driver doesn't claim. | Use the user-space driver below. |

## Project status

Honest status, because this was built around one clone pad (Kapbom KAP-360):

| Part | Status |
|---|---|
| `-diagnose` | ✅ Verified on hardware. It identified the clone's firmware bug. |
| Root-cause analysis | ✅ Verified with kernel logs plus static analysis of the macOS 26.2 kernelcache ([KEXT-FIX.md](docs/KEXT-FIX.md#evidence)). |
| `-make-kext` (codeless kext fix) | ✅ Verified on hardware (Kapbom KAP-360, macOS 26.2, M2): Apple's driver takes over, LED, Game Controllers and BlueStacks Air work. |
| Keystroke and gamepad modes | 🧪 Report decoding is unit-tested. Not yet run end to end on a pad, because the test pad was the broken clone. |

Tested it on your pad? Please [open an issue](../../issues/new/choose) with your `-diagnose` output,
whatever the result.

## The user-space driver

A small Go + libusb driver for 360-protocol pads that macOS doesn't claim. It lights the player-1
LED, gives a short buzz on connect, and has two output modes:

| Mode | What apps see | System change needed |
|---|---|---|
| **Gamepad** (`-gamepad`) | A real controller (virtual DualSense): System Settings, BlueStacks Air gamepad, Steam, emulators, browsers. **Rumble works.** | AMFI boot argument, one time, reversible. See [docs/GAMEPAD.md](docs/GAMEPAD.md). |
| **Keystrokes** (default) | Key presses that keymapping editors (BlueStacks Air, emulators) bind | None. Only the Accessibility permission. |

> Creating a virtual gamepad needs Apple's restricted entitlement
> `com.apple.developer.hid.virtual.device`, which is why gamepad mode needs the AMFI step.
> Background and sources: [docs/RESEARCH.md](docs/RESEARCH.md).

## Quick start

```bash
# 1. Tools (once)
brew install go libusb

# 2. Build
git clone https://github.com/BenitoPedro13/xbox360-mac-usb.git && cd xbox360-mac-usb
make build test

# 3. Check the controller. This sends no keystrokes and needs no permission.
./bin/x360pad -dump
#    Move the sticks and press buttons: the line updates live. Ctrl+C to quit.

# 4. Send keystrokes, for example for BlueStacks Air
./bin/x360pad -config configs/bluestacks.json

# 5. Or real gamepad mode (after the one-time AMFI step in docs/GAMEPAD.md)
make gamepad && ./bin/x360pad-gamepad -gamepad
```

### If it says "another app holds it exclusively"

macOS lets only one process open the controller at a time. The usual culprits:

- **Google Chrome.** Chromium has its own Xbox 360 USB driver for the web Gamepad API. It grabs the
  controller as soon as any tab touches gamepads, and it keeps it until you quit Chrome.
- **Steam**, through its SDL/libusb controller support.
- Another 360 driver (Xenon360, King of Drivers, and so on).

To fix it, quit that app completely (⌘Q), then unplug the controller and plug it back in. x360pad
retries every 2 seconds, so it connects as soon as the controller is free. To see which process has
the controller:

```bash
ioreg -r -c IOUSBHostDevice -n Controller -l -w0 | grep IOUserClientCreator
```

## Permissions (macOS Privacy & Security)

| Permission | Needed? | Why |
|---|---|---|
| **Accessibility** | **Yes**, for keystroke mode | `CGEventPost` (synthetic key events) is blocked without it. |
| Input Monitoring | No | That permission covers *reading* HID keyboards and mice. x360pad reads a vendor-specific USB interface through libusb, which macOS doesn't gate behind TCC. |
| Full Disk Access, kexts, SIP | No | |

macOS gives the permission to the **app that launches x360pad**, not to the binary:

1. Run `./bin/x360pad` once. macOS shows "Terminal would like to control this computer…". If it doesn't
   appear, go on to the next step anyway.
2. Open **System Settings › Privacy & Security › Accessibility**.
3. Turn on your terminal app (Terminal, iTerm2, Ghostty, Warp…). If it isn't listed, add it with **+**.
4. Quit the terminal completely (⌘Q), reopen it, and run x360pad again.

## BlueStacks Air setup

BlueStacks Air's native gamepad support only recognizes controllers that macOS itself supports
(PS4/PS5, Xbox One/Series). In **gamepad mode** the 360 pad shows up as a PS5 controller, so
BlueStacks recognizes it directly and there is nothing to set up. In **keystroke mode**, use the keyboard
controls:

1. Start x360pad (`./bin/x360pad -config configs/bluestacks.json`) and keep that terminal open.
2. Open the game in BlueStacks Air, then open the **Game controls / Controls editor** (keyboard icon
   in the side toolbar).
3. Drag the controls you need onto the screen and give each one the keys below, or press the
   controller button while a control's key field is selected (x360pad types the key for you).
   - **D-pad / movement** control → `W A S D` (left stick)
   - **Look / aim**: bind the four arrow keys (right stick), or keep using the trackpad.
   - **Tap spots** → `Space`, `F`, `R`, `G`, `Q`, `E`, `C`, `V`, `B`, `N`, `1`–`4`
4. Save the scheme. BlueStacks keeps it for each game.

Default map (`configs/bluestacks.json`):

| Controller | Key | Controller | Key |
|---|---|---|---|
| Left stick ↑←↓→ | `W A S D` | A / B / X / Y | `Space` / `F` / `R` / `G` |
| Right stick ↑←↓→ | `↑ ← ↓ →` | LB / RB | `Q` / `E` |
| D-pad ↑↓←→ | `1 2 3 4` | LT / RT | `C` / `V` |
| Start / Back | `Return` / `Escape` | LS click / RS click | `B` / `N` |

The default map leaves the Guide button unmapped. Inputs: `a b x y lb rb lt rt start back guide ls rs
dpad_* lstick_* rstick_*`. Keys: letters, digits, `space return escape tab delete up down left right
f1–f12 kp0–kp9 shift control option command` and the symbol keys on the US layout. Run
`./bin/x360pad -config bad.json` with an invalid name to get the full list.

To tune how far you push a stick or pull a trigger before it registers, change `stick_threshold`
(0–32767, default 13000) and `trigger_threshold` (0–255, default 60).

## Other 360-protocol pads

Third-party pads (Mad Catz, PDP, PowerA, Afterglow…) that use the same protocol work if you pass their
ID, which System Information shows:

```bash
./bin/x360pad -id 0e6f:0213 -dump
```

If such a pad shows the firmware bug in `-diagnose -id ...`, see
[Adapting it to your controller](docs/KEXT-FIX.md#adapting-it-to-your-controller).

## How it works

```
Xbox 360 pad ──USB, vendor class FF/5D/01──▶ libusb (user space)
   ▶ set configuration 1, claim interface 0, LED "player 1"
   ▶ 20-byte input reports on EP 0x81
   ▶ decode (buttons, triggers, int16 sticks)
   ▶ threshold sticks and triggers into digital inputs
   ▶ CGEventPost key down/up on change ──▶ BlueStacks / emulator keymapping
```

When you unplug the controller, x360pad releases every held key and waits for it to come back. Ctrl+C
also releases every key.

## Uninstall

Delete the folder. To remove the permission, turn your terminal off again in Accessibility.

## Documentation

| Doc | What's in it |
|---|---|
| [HARDWARE-BUG.md](docs/HARDWARE-BUG.md) | The clone firmware bug, kernel logs, every workaround tried |
| [KEXT-FIX.md](docs/KEXT-FIX.md) | The codeless kext fix: evidence, install, adapting it to your pad |
| [RECOVERY.md](docs/RECOVERY.md) · [pt-BR](docs/RECOVERY.pt-BR.md) | Emergency guide: undo the kext fix, even if the Mac won't boot |
| [GUIA-SIMPLES.md](docs/GUIA-SIMPLES.md) | Passo a passo simples em português para testar a correção (e desfazer) |
| [GAMEPAD.md](docs/GAMEPAD.md) | Virtual DualSense mode and the AMFI boot argument |
| [RESEARCH.md](docs/RESEARCH.md) | macOS versions, existing projects, entitlements, the Chrome gotcha |

## Contributing

Pad reports are the most useful contribution: run `./bin/x360pad -diagnose` and open an issue with
the output and the pad's brand and model. If the kext fix works or fails on your pad, say so; the
tested-pads table in [KEXT-FIX.md](docs/KEXT-FIX.md#tested-pads) grows from those reports. PRs are
welcome; run `make test` first.

## License

MIT. The wired 360 report layout is public knowledge, documented in Linux `xpad.c`, Free60, and Parts
Not Included. The virtual DualSense code is adapted from [x360w](https://github.com/zeromiyi/x360w)
(MIT); see [NOTICE](NOTICE).

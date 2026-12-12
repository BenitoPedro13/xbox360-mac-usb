# Research notes (checked 2026-12-12)

Test machine: MacBook Air M2, macOS Tahoe 26.2 (25C56), arm64, original wired Xbox 360 controller
`045e:028e`, USB product version `0x0110`.

## 1. Does a newer macOS add native wired Xbox 360 support?

> **Correction (same day, from the test machine itself):** macOS 26.2 **already ships** a driver for a
> genuine `045e:028e` pad. `/System/Library/DriverExtensions/XboxGamepad.dext` contains the
> `Xbox360Device` and `Xbox360Gamepad` personalities. Apple doesn't document it, and the web sources
> below miss it. The test pad fails because of a clone firmware bug, not because a driver is missing.
> See [HARDWARE-BUG.md](HARDWARE-BUG.md). Updating macOS changes nothing for that bug.

What Apple's documentation and the web say (no mention of 360 support):

- Apple's update notes for macOS Tahoe 26 ([support.apple.com/122868](https://support.apple.com/en-us/122868))
  cover 26.0.1 through 26.7.3. The only controller line is "Connected controller support" under
  **26.2**, the version on the test machine. No entry mentions Xbox 360, or Xbox at all.
- Apple added **wired Xbox One/Series** support in macOS Sequoia / iOS 18
  ([MacRumors](https://www.macrumors.com/2024/10/07/ios-18-wired-xbox-controllers/)). That work uses the
  GIP protocol. The 360 controller speaks the older XUSB protocol (vendor class `FF/5D/01`, not HID),
  and Apple never added a driver for it.
- **About "26.5.2":** that version is real (released 2026-06-29), but it adds nothing for 360 pads.
  The number probably comes from the README of [zeromiyi/x360w](https://github.com/zeromiyi/x360w),
  which says that *third-party driver* was "Tested: macOS 26.5.2". That doesn't mean Apple support.
- On the test Mac, `ioreg` shows Apple's `XboxUSBDevice` attaching and then stopping, with the device
  left **unconfigured**. Logs show why: the pad answers the 9-byte configuration-descriptor request with
  8 bytes. Chrome was holding the device earlier, but that turned out to be a side issue.
- Forum reports of a 360 pad working "plug and play" (for example in the native Steam app) come from
  apps that ship their own user-space driver: Steam/SDL, and Chrome, as noted below.

## 2. Projects that exist and work today (all links checked live)

| Project | What it does | Virtual gamepad? | Caveats |
|---|---|---|---|
| [Vesanerie/Xenon360](https://github.com/Vesanerie/Xenon360) (v0.3.3, Nov 2026, signed .pkg) | libusb user-space driver for **wired** 360 pads. Turns input into keystrokes. | Only with `-g`, which needs **SIP and AMFI disabled** | Its keymap targets Clone Hero (guitar frets). It leaves the sticks and the D-pad's left/right unmapped, so it isn't enough for BlueStacks games. |
| [zeromiyi/x360w](https://github.com/zeromiyi/x360w) (v1.0.0, Aug 2026, MIT) | libusb plus `IOHIDUserDevice`. Presents itself as a **DualSense clone**, so GameController.framework accepts it. | Yes | Supports the **wireless receiver only** (`045e:0291/0719/02a9`), not wired pads. Needs `amfi_get_out_of_my_way=1`. |
| [ddwang/king-of-drivers](https://github.com/ddwang/king-of-drivers) (Oct 2026) | Sandboxed menu bar app. Reads wired 360 pads with IOUSBLib. | Waiting for Apple to grant the entitlement | Reads input but can't output it to games yet. Building it needs the full Xcode. |
| [pqrs-org/Karabiner-DriverKit-VirtualHIDDevice](https://github.com/pqrs-org/Karabiner-DriverKit-VirtualHIDDevice) (v9.0.0) | Signed DriverKit virtual **keyboard and pointer** | **No gamepad** | Useful as a keyboard output only, and `CGEventPost` already covers that. |
| [360Controller/360Controller](https://github.com/360Controller/360Controller) | The old kext. Last commit in 2022, last release in 2019. | — | Doesn't work on Apple Silicon. |

Not used: `Nahdabber/360ControllerToMac`. It is a single unexplained zip with no source and no stars.

### Why a true virtual gamepad is blocked

- Creating a virtual HID device from user space (`IOHIDUserDevice` / CoreHID `HIDVirtualDevice`)
  requires the managed entitlement **`com.apple.developer.hid.virtual.device`**. Apple grants it
  case by case. An ad-hoc-signed binary that claims it is killed, unless you weaken AMFI with
  `nvram boot-args="amfi_get_out_of_my_way=1"` from Recovery. That boot argument lets **any**
  ad-hoc binary claim restricted entitlements, which is a real security cost.
- GameController.framework (what BlueStacks Air and native games read) **ignores generic virtual
  HID gamepads**. x360w works around this by copying a real DualSense's USB IDs and descriptor.
- A DriverKit gamepad extension also needs Apple-granted DriverKit entitlements, or SIP disabled.

### Gotcha: Google Chrome claims the controller

Chromium includes its own wired Xbox 360 driver for the web Gamepad API (`xbox_controller_mac`).
It opens the USB device **exclusively**, so every other app gets `kIOReturnExclusiveAccess`. On the
test machine, `ioreg` showed `IOUserClientCreator = "pid …, Google Chrome"` on the controller.
Quit Chrome before you run any 360 driver.

## 3. The approach this repo uses

Keyboard output needs no system modifications: libusb reads the controller, `CGEventPost` sends the
keys, and macOS asks only for the Accessibility permission. BlueStacks Air's keymapping editor then
binds those keys. Its native gamepad path is closed to 360 pads anyway: according to the
[BlueStacks support article](https://support.bluestacks.com/hc/en-us/articles/32442639283725-Gamepads-on-BlueStacks-Air),
it lists only PS4/PS5 and Xbox controllers connected **wirelessly**.

If you want GameController-level support and accept the AMFI trade-off, the next step would be a
"DualSense clone" output mode following x360w's design, applied to wired pads (same report layout).

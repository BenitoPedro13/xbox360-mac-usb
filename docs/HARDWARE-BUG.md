# The "flashes once and goes dark" bug (clone firmware)

Found on the test machine on 2026-12-12: MacBook Air M2, macOS 26.2, a wired pad reporting
`045e:028e`, manufacturer string `Microsoft Inc.`, serial `1667246`, bcdDevice `0x0110`.

## What happens

Run `./bin/x360pad -diagnose` to check your own pad.

```
Config descriptor, wLength=255 → 153 bytes (wTotalLength 153)
Config descriptor, wLength=9   → 8 bytes
User-client open               → 0xe00002d8 (kIOReturnNotReady)
```

During enumeration, macOS asks for the first **9 bytes** of the configuration descriptor. This pad
returns **8**: with an 8-byte control endpoint, it never sends the last 1-byte packet. Asked for 18,
32, 64 or 255 bytes, it answers correctly. The kernel log shows the chain:

```
IOUSBHostDevice::getDescriptorGated: type 0x02 index 0 length 9: completed with 0xe00002cd bytesTransferred 0
IOUSBHostDevice::_GetDescriptor_Impl: descriptor not found
USBDriverKit: CopyDescriptor(2,...) failed (result = 0xe00002f0)
#NOTE CopyConfigurationDescriptor(0) returned NULL.
```

So macOS never sends SET_CONFIGURATION and never publishes the pad's USB interfaces. Apple's own
driver, x360pad, Chrome and everything else then fail to talk to it. A raw SET_CONFIGURATION from
user space is refused (`kIOReturnNotFound`), because the kernel checks it against the configuration
descriptor it failed to cache. The LED flashes once at power-up and goes dark, because no host ever
configures the pad.

Windows asks for 255 bytes first, which is why the same pad works there.

The manufacturer string gives it away: genuine Microsoft pads report `©Microsoft Corporation`.

## macOS already supports the genuine pad

`/System/Library/DriverExtensions/XboxGamepad.dext` (v13.2.8 on macOS 26.2) contains the personalities
`Xbox360Device` (IOUSBHostDevice `1118/654`) and `Xbox360Gamepad` (IOUSBHostInterface `FF/5D/01`), so
macOS 26.2 drives a well-behaved `045e:028e` natively. On this pad, that same driver attaches
(`XboxUSBDevice`) and then gives up, because of the bug above.

## Fixes, in order of effort

1. **Use a pad with correct firmware.** A genuine Microsoft wired 360 controller, or any pad that
   passes `-diagnose`, should work with Apple's driver without installing anything: LED, GameController,
   BlueStacks Air. Test it with `-diagnose` before you buy.
2. **Try the pad's mode switch**, if it has one. Many clones switch protocol when you hold the Guide
   (center) button for about 10 seconds, or have a mode button. Run `-diagnose` again afterwards: a
   different PID, or a 9-byte answer, means it changed.
3. **Put an RP2040 USB-host adapter between the pad and the Mac** (about US$10–20). This is the fix
   that keeps *this* pad. The microcontroller becomes the USB host, reads the pad itself (its own
   enumeration code, which we can patch), and presents itself to the Mac as a **correct** `045e:028e`
   XInput pad that Apple's driver accepts.
   - Ready-made firmware: [OGX-Mini](https://github.com/wiredopposite/OGX-Mini). It takes wired Xbox 360
     pads as input. Its XInput output mode (hold Start + D-pad Up for 3 s) uses `045e:028e` with a clean
     48-byte configuration. Boards: [Adafruit Feather RP2040 USB Host](https://www.adafruit.com/product/5723)
     (has a USB-A port, no soldering), or a Raspberry Pi Pico or RP2040-Zero with a USB-A breakout on two
     GPIOs ([Pico-PIO-USB](https://github.com/sekigon-gonnoc/Pico-PIO-USB)).
   - Not yet verified: whether TinyUSB's host enumeration tolerates the short 9-byte answer. It reads
     `wTotalLength` from bytes 2–3, which the 8 bytes contain, so it most likely does. If it doesn't,
     the fix is to request the full descriptor directly in TinyUSB's enumeration step and rebuild.
   - Rumble and the player LED pass through OGX-Mini to the pad.
4. **Codeless kext that hands macOS the descriptor** ([KEXT-FIX.md](KEXT-FIX.md)). Free, and it keeps
   this pad: `x360pad -make-kext` writes an `Info.plist`-only kext that uses Apple's own
   `kUSBDescriptorOverride` mechanism, so Apple's driver works natively. The cost: it needs Reduced
   Security plus SIP's kext protection off. Confirmed working on this pad (macOS 26.2, M2).
5. Keep the pad for a Windows PC or a console.

## Software workarounds tried (all fail on stock macOS 26.2)

| Attempt | Result |
|---|---|
| Raw standard SET_CONFIGURATION(1) via `DeviceRequest` | `kIOReturnNotFound`: the kernel checks it against the configuration descriptor it never cached |
| SET_CONFIGURATION sent with non-standard request types (interface, endpoint, class, vendor recipients) | The pad stalls each one (`kIOUSBPipeStalled`). Its firmware validates the request type correctly. |
| `USBDeviceOpen` / `libusb_open` | `kIOReturnNotReady` |
| `USBDeviceReEnumerate` | `kIOReturnNotOpen` (needs an open device) |
| Holding Guide for 10 s, or plugging in while holding it | No change in IDs or descriptors |
| Opening the device the instant it is published (`kIOFirstPublishNotification`, retrying every 1 ms for 3 s) | Within 12 ms Apple's `XboxUSBDevice` dext already holds it. Results alternate `kIOReturnExclusiveAccess` / `kIOReturnNotReady` and the device never opens. Chrome sometimes wins that race, but even then the pad stays at configuration 0 and the LED goes dark. |

Kernel log of one replug: the 9-byte read returns 8 bytes, then `enumerated 0x045e/028e/0110`, then every
cached lookup fails with `kIOReturnNotOpen` / `descriptor not found`. The device can't be read before
the kernel configures it, so a user-space program has nothing to work with. The remaining lever is on
the kernel side. Static analysis of the 26.2 kernelcache found that it needs no kernel code: IOUSBHostFamily
caches descriptors supplied through `kUSBDescriptorOverride` and checks that cache before asking the
device. See [KEXT-FIX.md](KEXT-FIX.md).

# Kernel-side fix: hand macOS the configuration descriptor (codeless kext)

For pads with the firmware bug in [HARDWARE-BUG.md](HARDWARE-BUG.md): they answer the 9-byte
configuration-descriptor request with 8 bytes. This fix keeps the pad and needs no extra hardware.
It **lowers your Mac's boot security**, and so far it has been **confirmed on one pad** (see
[Tested pads](#tested-pads)). Read the whole
page before you start, and keep the emergency guide [RECOVERY.md](RECOVERY.md) (in Portuguese:
how to undo everything, including when the Mac won't boot) open on another device.

## The idea

macOS's USB stack has a built-in override, `kUSBDescriptorOverride`. A driver personality can give
the kernel a descriptor's bytes, and the kernel caches them instead of reading them from the device.
Apple uses it itself: IOBluetoothFamily ships a personality named `MacPro6_1 BRCM20702B0 Hub` that
overrides that hub's 25-byte configuration descriptor in exactly this way.

`x360pad -make-kext` reads the pad's correct 153-byte descriptor (the pad answers a 255-byte request
correctly) and writes `X360DescriptorFix.kext`. It is a **codeless** kext: an `Info.plist` with no
executable, so no third-party code runs in the kernel. Its only personality reuses Apple's own class
`AppleUSBHostMergeProperties` and matches the pad by `idVendor`, `idProduct` and `bcdDevice`. That
last key keeps it off genuine pads that report a different revision.

Expected sequence after a replug:

1. The pad enumerates as before: the 9-byte read comes back short, and the device is still registered.
2. `AppleUSBHostMergeProperties::probe()` merges `kUSBDescriptorOverride` into the device and returns
   NULL, so it never competes with Apple's Xbox driver.
3. `IOUSBHostDevice::setProperty` sees the key and caches the descriptor (type 2, index 0, language 0).
4. Apple's `XboxGamepad.dext` asks for the configuration descriptor. `getDescriptorGated` checks the
   cache *before* talking to the device, so it gets the 153 bytes and never sends the 9-byte request.
5. The dext sets configuration 1, the four interfaces appear, and `Xbox360Gamepad` attaches. That
   should give you the LED, rumble, and System Settings › Game Controllers, so BlueStacks Air sees a
   normal controller and you don't need x360pad.

## Evidence

macOS 26.2 (25C56), kernel `xnu-12377.61.12~1/RELEASE_ARM64_T8112` (MacBook Air M2, T8112).

This is static analysis of the booted kernelcache, extracted read-only from the Preboot volume
(IM4P → LZFSE → Mach-O fileset). Offsets are into that build's `com.apple.iokit.IOUSBHostFamily`
`__TEXT_EXEC`, which starts at `0xfffffe000b867850`.

| Fact | Where |
|---|---|
| `IOUSBHostDevice::setProperty` compares the key with `"kUSBDescriptorOverride"`, reads `descriptor` (OSData), `index` and `languageID`, then calls a cache routine (vtable +0xa58). On failure it logs `failed to cacheDescriptor %u %u %u %u`. | function at `0xfffffe000b8c1b98` |
| `IOUSBHostDevice::getDescriptorGated` first calls the descriptor-cache lookup (`AppleUSBCommon`, `0xfffffe000a7ba30c`). A hit returns immediately with the cached length. Only on a miss does it build the request, with a minimum of 9 bytes for type 2. No quirk or property changes that length. | function at `0xfffffe000b8d0698` |
| The cache lookup matches type, then index and language ID, and returns the stored bytes and length. It does not compare against the requested length. | `AppleUSBCommon` `0xfffffe000a7ba30c` |
| `AppleUSBHostMergeProperties::probe` applies `IOProviderParentMergeProperties` to the parent and `IOProviderMergeProperties` to the provider, then returns NULL. | `0xfffffe000ba14328` |
| User space can't set the key. `IOUSBHostDevice::setProperties` accepts only `kUSBDebugOptions`, `UsbForcePower`, `UsbLinkSpeed`, `kUSBHostDeviceForceSuspend`, `kUSBPreferredConfiguration`, `UsbPowerSinkCapability`, and `InterfaceProperties`/`Authenticated`, the last two behind an entitlement. | around `0xfffffe000b8c7540` |
| `kmutil print-diagnostics` on the generated kext: `Dependencies: OK`. It refused the kext only for ownership (fixed by installing as root) and the code signature. It still reports `Bad code signature` after an ad-hoc signature: the diagnostic doesn't take the SIP state into account, so ignore that line. | run on this Mac |
| With SIP's kext protection off, an **unsigned** kext is dropped silently: `kmutil load` prints nothing and exits 0, but logs `MacOS error: -67062` (unsigned) and never asks `kernelmanagerd`. After `codesign --force -s -` (ad-hoc), the same command reaches `syspolicyd`, which logs `Kernel Extension ALLOWED`, and the kernel logs `AuxKC bundle io.github.x360pad.descriptorfix marked as loadable`. | first install, 2026-12-12 |

### Confirmed on hardware (2026-12-12)

After the reboot and a replug, on the Kapbom pad:

- The ioreg tree shows `Xbox360Gamepad` (Apple's `XboxGamepad.dext`) attached to interface 0 and all
  four `IOUSBHostInterface`s published, including *Xbox Security Method 3*. Before the fix it said
  "no USB interfaces published".
- The 9-byte configuration-descriptor request now returns 9 bytes. The answer comes from the kernel's
  descriptor cache, so the cache routine accepted the bytes and SET_CONFIGURATION went through.
- The ring lights player 1, the pad appears in System Settings › Game Controllers, and BlueStacks Air
  uses it.
- `kmutil showloaded` does **not** list the kext (it has no executable, so nothing is "loaded"; only
  its personality is), and `/Library/KernelCollections` stayed empty. Neither means it failed.

## Costs and risks

- **Security.** You need *Reduced Security* with user-managed kexts, plus SIP's kext protection off,
  because the kext can't carry Apple's kext signature without a paid Developer ID with kext rights.
  While those settings stay lowered, an admin account can load *any* kext. The rest of SIP stays on
  if `--without kext` is accepted.
- **Stability.** There is no third-party code in the kernel, and the code path is one Apple itself
  uses. The realistic failure is "the pad still doesn't work", not a crash. If boot ever misbehaves,
  see *Undo* below.
- **Updates.** A macOS update can change this code. Re-check the evidence after major updates.

## Adapting it to your controller

The generator isn't tied to the Kapbom pad. It reads whatever device you point it at and writes a
personality for that exact VID, PID and revision, so you don't edit any XML by hand.

1. **Check you have the same bug.** Run `./bin/x360pad -diagnose -id VID:PID`, using the IDs from
   System Information › USB. The fix only applies when the output says **FIRMWARE BUG**: the full
   descriptor (`wLength=255`) is complete, but the 9-byte request comes back short. If the full read
   is also broken, overriding it with those bytes won't help.
2. **Generate the kext:**
   ```bash
   ./bin/x360pad -make-kext ./build -id VID:PID
   ```
   It refuses to write anything if the descriptor isn't one complete, well-formed configuration
   descriptor.
3. **Check who will drive the pad after the fix.**
   - VID/PID `045e:028e`: Apple's `XboxGamepad.dext` matches it natively.
   - Any other 360-protocol pad: Apple's driver won't claim it. With the descriptor fixed, macOS can
     configure it, and x360pad's user-space modes can open it (x360pad sets configuration 1 itself).
     This combination is untested.
4. **Several pads?** Generate each one into its own folder, then copy the personality dictionaries
   into one `Info.plist` under `IOKitPersonalities` (each needs a unique key). One kext can carry
   them all.
5. **Report back** with an issue, so your pad goes into the table below.

The same mechanism can override other descriptor types. The `index` and `languageID` keys follow
the descriptor's own index, and Apple uses symbolic string indexes such as
`UsbDescriptorOverrideProductStringIndex` for string descriptors. The generator only handles the
configuration descriptor, because that's the only case seen so far.

## Tested pads

| Pad | IDs (VID:PID rev) | Symptom | Kext fix result |
|---|---|---|---|
| Kapbom KAP-360 (wired, sold in Brazil) | `045e:028e` `0110` | 9-byte config read returns 8 bytes | ✅ Works (macOS 26.2, MacBook Air M2): LED, Game Controllers, BlueStacks Air |

## Install (Apple Silicon)

1. **Recovery.** Shut down, hold the power button until *Options* appears, then choose Options → Continue.
2. In Utilities › **Startup Security Utility**, select the system disk and click *Security Policy*.
   Choose **Reduced Security** and tick *Allow user management of kernel extensions from identified
   developers*.
3. In Utilities › **Terminal**, run:
   ```bash
   csrutil enable --without kext
   ```
   It asks *"Allow booting unsigned operating systems and any kernel extensions"*: answering `y`
   moves the disk to **Permissive Security**, which is expected. It should end with
   *"System Integrity Protection is on. Restart the machine…"*. If it refuses, `csrutil disable`
   also works, but it turns all of SIP off. Then restart, and check with `csrutil status`: the list
   must show `Kext Signing: disabled`.
4. Back in macOS, with the pad plugged in:
   ```bash
   make build && ./bin/x360pad -make-kext ./build
   sudo cp -R build/X360DescriptorFix.kext /Library/Extensions/
   sudo chown -R root:wheel /Library/Extensions/X360DescriptorFix.kext
   sudo codesign --force -s - /Library/Extensions/X360DescriptorFix.kext
   sudo kmutil load -p /Library/Extensions/X360DescriptorFix.kext
   ```
   **Don't skip the `codesign` line.** An unsigned kext is dropped silently: `kmutil load` prints
   nothing and exits 0, but nothing happens. The ad-hoc signature (`-s -`) is enough once SIP's kext
   protection is off.

   `kmutil load` prints nothing even when it works. To confirm, check the log:
   ```bash
   /usr/bin/log show --last 5m --style compact --predicate 'process == "kernel" OR process == "syspolicyd"' | grep -i descriptorfix
   ```
   You want `Kernel Extension ALLOWED` and `AuxKC bundle io.github.x360pad.descriptorfix marked as
   loadable`. `kmutil showloaded` never lists a codeless kext, and `/Library/KernelCollections` may
   stay empty even when it works.
5. **Restart.** Under Permissive Security, System Settings › Privacy & Security shows **no Allow
   button**: the kext is approved automatically. The auxiliary kernel collection is built at boot,
   and the Mac may ask for a second restart.
6. Replug the pad and check:
   ```bash
   ./bin/x360pad -diagnose        # ✓ Apple's native driver; the 9-byte read now returns 9 bytes
   ioreg -r -c IOUSBHostDevice -n Controller -l | grep -c IOUSBHostInterface   # > 0
   /usr/bin/log show --last 5m --predicate 'sender == "IOUSBHostFamily"' | grep -i -E "cacheDescriptor|0x045e"
   ```
   The ring should light player 1, and the pad should appear in System Settings › Game Controllers.

## Undo

Step by step, including a Mac that won't boot: [RECOVERY.md](RECOVERY.md).

```bash
sudo rm -rf /Library/Extensions/X360DescriptorFix.kext
```

Restart and replug the pad. `./bin/x360pad -diagnose` should report the FIRMWARE BUG again (the
9-byte read returns 8 bytes). `kmutil showloaded` can't tell you, because it never lists a codeless
kext. If the pad still works, run `kmutil trigger-panic-medic --volume-root "/Volumes/Macintosh HD"`
from Recovery Terminal. That removes **all** third-party kexts from the auxiliary collection. Finally, restore the
security settings in Recovery: run `csrutil enable`, then set Startup Security Utility back to
**Full Security**.

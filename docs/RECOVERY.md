# Emergency guide: undo the kext fix and get your Mac back to normal

*Versão em português: [RECOVERY.pt-BR.md](RECOVERY.pt-BR.md).*

This guide undoes [KEXT-FIX.md](KEXT-FIX.md). If your Mac isn't usable, **read it on your phone or
another computer**. Sections go from simplest to most drastic. Stop at the first one that works.

---

## 0. Write down your current state first (this is what you return to)

Before you change anything, run these commands and keep the output somewhere off the Mac:

```bash
csrutil status          # factory default: "System Integrity Protection status: enabled."
nvram boot-args         # factory default: "data was not found" (no boot-args)
fdesetup status         # if FileVault is On, Recovery will ask for your user's password
diskutil apfs list | grep -E "Name:|Role"   # names of your System and Data volumes
```

Also open Startup Security Utility in Recovery and note the policy. **Full Security** is the factory
default.

The values on the Mac where the fix was developed (MacBook Air M2, macOS 26.2 25C56, 2026-12-12):

| Item | Original value |
|---|---|
| SIP | `enabled` |
| `boot-args` | none |
| Startup security policy | Full Security |
| FileVault | On |
| Volumes | system `Macintosh HD`, data `Macintosh HD - Data` |
| Third-party kexts | none |

The fix changes only these three things, so these are all you need to undo:

1. Security policy → **Reduced Security** + "Allow user management of kernel extensions from
   identified developers".
2. SIP → `csrutil enable --without kext` (or `csrutil disable`, if the first was refused).
3. `/Library/Extensions/X360DescriptorFix.kext` installed and approved.

The kext has no executable code. It is only an `Info.plist` that gives macOS the controller's correct
configuration descriptor, and it only acts on the exact controller (VID, PID, revision) it was
generated from.

---

## How to enter macOS Recovery (used in sections 2–4)

1. Shut down the Mac. If it is frozen, hold the power (Touch ID) button for about 10 s until it turns off.
2. **Press and hold** the power button until "Loading startup options" appears.
3. Click **Options** → **Continue**. Choose your user and enter its password (FileVault requires it).
4. The **Utilities** menu has **Terminal** and **Startup Security Utility**.

---

## 1. The Mac boots normally and you just want to undo everything

In the normal macOS Terminal:

```bash
sudo rm -rf /Library/Extensions/X360DescriptorFix.kext
```

Then:

1. Restart and replug the pad. `./bin/x360pad -diagnose` should report the FIRMWARE BUG again (the
   9-byte read returns 8 bytes). `kmutil showloaded` doesn't help here: it never lists a codeless kext.
2. Enter Recovery → Terminal:
   ```bash
   csrutil enable
   ```
3. Still in Recovery: Utilities → Startup Security Utility → select the disk → Security Policy →
   **Full Security** → OK.
4. Restart. In macOS, `csrutil status` should say `enabled`.

---

## 2. The Mac won't boot, restarts by itself (kernel panic), or hangs at startup

**The simplest way out is going back to Full Security.** In Full Security the Mac **loads no
third-party kernel extensions at all**, so this one is skipped automatically.

1. Enter Recovery (see above).
2. Utilities → Startup Security Utility → disk → Security Policy → **Full Security** → OK.
3. Terminal → `csrutil enable`.
4. Restart normally.

Once the Mac works again, delete the file from the normal macOS Terminal:
`sudo rm -rf /Library/Extensions/X360DescriptorFix.kext`.

### Alternative: Safe Mode

Safe Mode starts the Mac without non-Apple extensions.

1. With the Mac off, **press and hold** the power button until "Loading startup options".
2. Click the **Macintosh HD** disk, **hold Shift**, and click **Continue in Safe Mode**.
3. Inside macOS, delete the kext, then follow section 1:
   ```bash
   sudo rm -rf /Library/Extensions/X360DescriptorFix.kext
   ```

---

## 3. Remove the kext from Recovery directly

Use this if the sections above didn't help. In Recovery Terminal:

```bash
# Removes ALL third-party kexts from the auxiliary kernel collection
kmutil trigger-panic-medic --volume-root "/Volumes/Macintosh HD"
```

If the file is still on disk, delete it too. It lives on the Data volume, which you may need to mount
first: Utilities → Disk Utility → select "Macintosh HD - Data" → **Mount** (asks for your password).

```bash
ls /Volumes                       # check your volume names
rm -rf "/Volumes/Macintosh HD - Data/Library/Extensions/X360DescriptorFix.kext"
csrutil enable
```

Then set the policy back to **Full Security** (section 2, step 2) and restart.

---

## 4. Last resort: nothing above worked

- **Reinstall macOS from Recovery.** In Options, choose **Reinstall macOS**. It reinstalls the system
  and **keeps your files and apps**. Afterwards, apply section 1 to remove the kext and restore security.
- If Recovery itself won't open, the most drastic step is to **revive or restore the firmware from
  another Mac**. You need a Mac with macOS 14 or later, a USB-C to USB-C cable, and the broken Mac in
  DFU mode; the other Mac's Finder offers "Revive Mac" / "Restore Mac". Apple's guide: "How to revive
  or restore Mac firmware", https://support.apple.com/en-us/108900. Or take it to an Apple
  Authorized Service Provider. A code-free kext shouldn't get you here, but the option is listed.

---

## Why the risk is low, but not zero

- None of our code runs in the kernel. The kext only reuses an Apple mechanism
  (`AppleUSBHostMergeProperties` + `kUSBDescriptorOverride`) that Apple itself uses to fix a Mac Pro
  Bluetooth hub. Evidence: [KEXT-FIX.md](KEXT-FIX.md).
- If it fails, the likely outcome is that the controller still doesn't work, not that the Mac breaks.
- The real risk is leaving security lowered for a long time: in that state any admin account can
  approve kernel extensions. If the fix doesn't work for your controller, undo everything (section 1)
  the same day.

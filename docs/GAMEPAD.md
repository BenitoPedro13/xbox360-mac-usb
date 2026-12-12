# Gamepad mode: the 360 pad as a real controller (LED, rumble, GameController)

In this mode x360pad creates a **virtual DualSense** (PS5 controller) and feeds it from your Xbox 360
pad. macOS, BlueStacks Air, Steam/SDL, emulators, browsers and native games then see a real,
supported gamepad:

- System Settings › Game Controllers lists it.
- BlueStacks Air shows "Gamepad connected" and uses its gamepad controls. Prompts show PlayStation
  glyphs: ✕ = A, ○ = B, □ = X, △ = Y.
- **Rumble works.** When a game vibrates the "DualSense", x360pad drives the 360 pad's motors.
- The 360 pad's ring lights quadrant 1 and gives a short buzz when x360pad connects.

## The catch: Apple's entitlement and AMFI

macOS only lets a program create a virtual HID device if the program is signed with
`com.apple.developer.hid.virtual.device`. Apple grants that entitlement case by case, through a paid
developer account and manual approval. If an ad-hoc-signed binary claims it, AMFI (Apple Mobile File
Integrity) kills the binary at launch. On the test Mac (macOS 26.2, SIP on, no boot-args),
`bin/x360pad-gamepad` exited with `Killed: 9` (137).

For personal use, the usual workaround (the one [x360w](https://github.com/zeromiyi/x360w) uses,
reported working up to 26.5.2) is to relax AMFI's entitlement checks with a boot argument.

**What that costs, in plain terms:** after the change, *any* ad-hoc-signed program on this Mac can
claim restricted entitlements, not only x360pad. A malicious program you run could do more than it
could before, for example create fake input devices. Gatekeeper, the signed system volume and the
rest of SIP stay on. You can undo the change at any time with one command.

If that trade-off is not acceptable, use keystroke mode (see the [README](../README.md)), which needs
no system change.

## Apply (one time, about 5 minutes)

1. Build: `make gamepad`. This produces `bin/x360pad-gamepad`, signed with the entitlement.
2. **Shut down** the Mac (don't restart).
3. Press and hold the power button until you see "Loading startup options". Choose **Options** ›
   **Continue** and log in.
4. Menu bar: **Utilities › Terminal**, then run:
   ```
   nvram boot-args="amfi_get_out_of_my_way=1"
   ```
5. Apple menu › **Restart**.
6. Back in macOS, check that the argument took effect:
   ```bash
   sysctl kern.bootargs          # must contain amfi_get_out_of_my_way=1
   ```

> If `kern.bootargs` is empty after the restart, macOS ignored the argument under your current
> startup security policy. Some Apple Silicon setups only accept boot-args with lowered security
> (`csrutil disable` in the same Recovery Terminal). That is a much bigger trade-off. Decide
> deliberately, and don't do it just to try.

## Run

```bash
# Quit Google Chrome / Steam first (they grab the 360 pad exclusively)
./bin/x360pad-gamepad -gamepad
```

Expected:

```
x360pad: virtual DualSense created (System Settings > Game Controllers).
x360pad: connected 045e:028e, player-1 LED on. Driving the virtual DualSense. Ctrl+C to quit.
```

Check it in **System Settings › Game Controllers**, or on a gamepad tester page in Safari. Then open
BlueStacks Air.

Gamepad mode needs no Accessibility permission, because it sends no keystrokes.

## Revert

Boot into Recovery again (steps 2–4) and run:

```
nvram -d boot-args
```

Then restart. `bin/x360pad-gamepad` gets killed again, and keystroke mode keeps working.

## Mapping

| Xbox 360 | DualSense |
|---|---|
| A / B / X / Y | ✕ / ○ / □ / △ |
| LB / RB | L1 / R1 |
| LT / RT (analog) | L2 / R2 (analog) |
| Back / Start | Create / Options |
| Guide | PS |
| LS / RS click | L3 / R3 |
| Sticks, D-pad | Sticks, D-pad |

// x360pad: user-space driver for wired Xbox 360 controllers on Apple Silicon
// macOS. Reads the controller over USB with libusb (no kext, no DriverKit,
// no SIP changes) and turns its inputs into keyboard events, which apps with
// a keymapping editor (BlueStacks Air, many emulators) can bind.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	var (
		configPath = flag.String("config", "", "JSON mapping file (default: built-in BlueStacks-friendly map)")
		dump       = flag.Bool("dump", false, "print decoded input only; send no keystrokes (no permissions needed)")
		extraID    = flag.String("id", "", "extra VID:PID to try for third-party 360 pads, e.g. 0e6f:0213")
		gamepad    = flag.Bool("gamepad", false, "present the pad as a virtual DualSense (real gamepad, rumble). Needs the binary from 'make gamepad' and AMFI relaxed: docs/GAMEPAD.md")
		diag       = flag.Bool("diagnose", false, "explain why the controller is not working (ownership, firmware descriptor bug) and exit")
		kextDir    = flag.String("make-kext", "", "write X360DescriptorFix.kext for the connected pad into this directory and exit (installs nothing): docs/KEXT-FIX.md")
	)
	flag.Parse()

	if *diag || *kextDir != "" {
		id := knownDevices[0]
		if *extraID != "" {
			var err error
			if id, err = parseID(*extraID); err != nil {
				fatal(err)
			}
		}
		if *kextDir != "" {
			if err := makeKext(id[0], id[1], *kextDir); err != nil {
				fatal(err)
			}
			return
		}
		diagnose(id[0], id[1])
		return
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fatal(err)
	}
	keymap, err := cfg.resolve()
	if err != nil {
		fatal(err)
	}

	var extra [][2]uint16
	if *extraID != "" {
		id, err := parseID(*extraID)
		if err != nil {
			fatal(err)
		}
		extra = append(extra, id)
	}

	var vpad *virtualPad
	if *gamepad && !*dump {
		vpad, err = newVirtualPad()
		if err != nil {
			fatal(err)
		}
		defer vpad.destroy()
		fmt.Println("x360pad: virtual DualSense created (System Settings > Game Controllers).")
	}

	if !*dump && vpad == nil && !accessibilityTrusted(true) {
		fmt.Fprintln(os.Stderr, "x360pad: Accessibility permission is missing, so keystrokes would be dropped.")
		fmt.Fprintln(os.Stderr, "  Open System Settings > Privacy & Security > Accessibility, enable the app")
		fmt.Fprintln(os.Stderr, "  you launched x360pad from (Terminal, iTerm, ...), then run x360pad again.")
		fmt.Fprintln(os.Stderr, "  Use -dump to test the controller without this permission.")
		os.Exit(2)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	held := map[string]bool{} // inputs whose key is currently down
	releaseAll := func() {
		for input := range held {
			if code, ok := keymap[input]; ok && !*dump {
				postKey(code, false)
			}
			delete(held, input)
		}
	}

	lastMsg := ""
	say := func(msg string) { // avoid spamming the same retry message
		if msg != lastMsg {
			fmt.Println(msg)
			lastMsg = msg
		}
	}

	for {
		dev, err := openController(extra)
		if err != nil {
			switch {
			case errors.Is(err, errBusy):
				say("x360pad: controller found but another app holds it exclusively.\n" +
					"  Usually Google Chrome (built-in Xbox 360 support for the web Gamepad API) or Steam.\n" +
					"  Quit that app completely (Cmd+Q), then unplug and replug the controller. Retrying...")
			case errors.Is(err, errNotReady):
				say("x360pad: controller found, but macOS could not configure it (or another app holds it).\n" +
					"  Run: ./bin/x360pad -diagnose   Retrying...")
			case errors.Is(err, errGone):
				say("x360pad: waiting for a wired Xbox 360 controller...")
			default:
				say("x360pad: " + err.Error() + " (retrying)")
			}
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}

		dev.rumble(0x60, 0x60) // short hello buzz
		time.Sleep(250 * time.Millisecond)
		dev.rumble(0, 0)
		if vpad != nil {
			vpad.attach(dev)
		}
		say(fmt.Sprintf("x360pad: connected %s, player-1 LED on. %s", dev.name, modeLine(*dump, vpad != nil)))
		err = runDevice(dev, cfg, keymap, held, *dump, vpad, stop)
		releaseAll()
		if vpad != nil {
			vpad.detach()
			vpad.neutral()
		}
		dev.close()
		if err == nil { // stopped by signal
			fmt.Println("\nx360pad: stopped.")
			return
		}
		say("x360pad: " + err.Error())
	}
}

// runDevice reads reports until disconnect (returns error) or signal (nil).
func runDevice(dev *usbDevice, cfg Config, keymap map[string]uint16, held map[string]bool, dump bool, vpad *virtualPad, stop <-chan os.Signal) error {
	buf := make([]byte, 32)
	for {
		select {
		case <-stop:
			return nil
		default:
		}
		n, ok, err := dev.read(buf, 200)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		pressed, raw, valid := decode(buf[:n], cfg)
		if !valid {
			continue
		}
		if dump {
			fmt.Printf("\rLT %3d RT %3d  L(%6d,%6d) R(%6d,%6d)  %-60s", raw.LT, raw.RT, raw.LX, raw.LY, raw.RX, raw.RY, pressedList(pressed))
			continue
		}
		if vpad != nil {
			vpad.submit(pressed, raw)
			continue
		}
		for input, code := range keymap {
			now := pressed[input]
			if now != held[input] {
				postKey(code, now)
				if now {
					held[input] = true
				} else {
					delete(held, input)
				}
			}
		}
	}
}

func modeLine(dump, gamepad bool) string {
	if dump {
		return "Dump mode (no keystrokes). Ctrl+C to quit."
	}
	if gamepad {
		return "Driving the virtual DualSense. Ctrl+C to quit."
	}
	return "Sending keystrokes. Ctrl+C to quit."
}

func parseID(s string) ([2]uint16, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return [2]uint16{}, fmt.Errorf("bad -id %q, want VID:PID in hex", s)
	}
	v, err1 := strconv.ParseUint(parts[0], 16, 16)
	p, err2 := strconv.ParseUint(parts[1], 16, 16)
	if err1 != nil || err2 != nil {
		return [2]uint16{}, fmt.Errorf("bad -id %q, want VID:PID in hex", s)
	}
	return [2]uint16{uint16(v), uint16(p)}, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "x360pad:", err)
	os.Exit(1)
}

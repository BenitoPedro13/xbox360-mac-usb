package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include "diag.h"
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unsafe"
)

const (
	kIOReturnExclusiveAccess = 0xe00002c5
	kIOReturnNotReady        = 0xe00002d8

	kextInstallPath = "/Library/Extensions/" + kextName
)

// diagnose explains why a controller isn't usable. It checks, in order:
// who owns the device in the IORegistry, whether the device answers the
// 9-byte configuration-descriptor request macOS sends while enumerating
// (broken on some clones), and whether macOS lets a user client open it.
func diagnose(vid, pid uint16) {
	fmt.Printf("x360pad diagnose %04x:%04x\n\n", vid, pid)
	if C.diag_open(C.int(vid), C.int(pid)) != 0 {
		fmt.Println("✗ Device not found on USB. Check the cable/adapter and `system_profiler SPUSBHostDataType`.")
		return
	}
	defer C.diag_close()

	buf := make([]byte, 512)
	get := func(typ, idx, lang, n int) (uint32, []byte) {
		var got C.int
		rc := C.diag_get_descriptor(C.int(typ), C.int(idx), C.int(lang), C.int(n), (*C.uchar)(unsafe.Pointer(&buf[0])), &got)
		return uint32(rc), append([]byte(nil), buf[:int(got)]...)
	}
	str := func(idx int) string {
		rc, b := get(3, idx, 0x0409, 255)
		if rc != 0 || len(b) < 2 {
			return "?"
		}
		var s []rune
		for i := 2; i+1 < len(b); i += 2 {
			s = append(s, rune(uint16(b[i])|uint16(b[i+1])<<8))
		}
		return string(s)
	}

	fmt.Printf("  Manufacturer: %q  Product: %q  Serial: %q\n", str(1), str(2), str(3))
	if m := str(1); m != "©Microsoft Corporation" && vid == 0x045e {
		fmt.Println("  ⚠ Manufacturer string is not \"©Microsoft Corporation\": likely a third-party/clone pad using Microsoft's IDs.")
	}

	owner := registryOwner()
	fmt.Printf("  IORegistry: %s\n\n", owner)

	_, full := get(2, 0, 0, 255)
	rc9, short := get(2, 0, 0, 9)
	total := 0
	if len(full) >= 4 {
		total = int(full[2]) | int(full[3])<<8
	}
	fmt.Printf("  Config descriptor, wLength=255 → %d bytes (wTotalLength %d)\n", len(full), total)
	fmt.Printf("  Config descriptor, wLength=9   → %d bytes (rc 0x%08x)\n", len(short), rc9)

	openRC := uint32(C.diag_try_open())
	fmt.Printf("  User-client open               → 0x%08x\n\n", openRC)

	switch {
	case len(short) != 9 && len(full) == total && total > 0:
		fmt.Println("✗ FIRMWARE BUG: the pad answers a 9-byte request with", len(short), "bytes.")
		fmt.Println("  macOS reads exactly 9 bytes while enumerating, gets a short answer and never")
		fmt.Println("  configures the device. Nothing in user space can use it (not Apple's driver,")
		fmt.Println("  not x360pad, not Chrome): the LED flashes once on power and goes dark.")
		fmt.Println("  Windows asks for 255 bytes first, so the bug doesn't show there.")
		fmt.Println("  Fixes: docs/HARDWARE-BUG.md. Software-only: `x360pad -make-kext DIR` builds a")
		fmt.Println("  codeless kext that hands macOS the correct descriptor (docs/KEXT-FIX.md;")
		fmt.Println("  needs Reduced Security and SIP kext protection off).")
	case strings.Contains(owner, "Xbox360Gamepad"):
		// Checked before the exclusive-access case: once Apple's driver runs
		// the pad, WindowServer holds it and the open fails, which is fine.
		fmt.Println("✓ Apple's native driver (XboxGamepad.dext → Xbox360Gamepad) is running the pad.")
		fmt.Println("  It should appear in System Settings > Game Controllers. No x360pad needed.")
		if _, err := os.Stat(kextInstallPath); err == nil {
			fmt.Println("  The descriptor-fix kext is installed and doing its job.")
		}
	case openRC == kIOReturnExclusiveAccess || strings.Contains(owner, "Chrome") || strings.Contains(owner, "steam"):
		fmt.Println("✗ Another app holds the pad exclusively. Quit it (⌘Q) and replug.")
	case openRC == kIOReturnNotReady:
		fmt.Println("✗ macOS did not finish configuring the device (kIOReturnNotReady). Replug; try another port/adapter.")
	default:
		fmt.Println("✓ Descriptors look sane. x360pad should be able to drive this pad.")
	}
}

// registryOwner summarizes which driver or app sits on the device.
func registryOwner() string {
	out, err := exec.Command("ioreg", "-r", "-c", "IOUSBHostDevice", "-n", "Controller", "-l", "-w0").Output()
	if err != nil {
		return "unknown"
	}
	s := string(out)
	var parts []string
	for _, key := range []string{"Xbox360Gamepad", "XboxUSBDevice"} {
		if strings.Contains(s, `"IOUserClass" = "`+key+`"`) {
			parts = append(parts, "Apple driver "+key)
		}
	}
	for _, line := range strings.Split(s, "\n") {
		if i := strings.Index(line, `"IOUserClientCreator" = "`); i >= 0 && !strings.Contains(line, "x360pad") {
			parts = append(parts, "user client "+strings.Trim(line[i+len(`"IOUserClientCreator" = `):], `"`))
		}
	}
	if !strings.Contains(s, "IOUSBHostInterface") {
		parts = append(parts, "no USB interfaces published (device unconfigured)")
	}
	if len(parts) == 0 {
		return "no driver attached"
	}
	return strings.Join(parts, "; ")
}

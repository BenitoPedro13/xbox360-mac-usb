package main

/*
#include "diag.h"
*/
import "C"

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

const kextName = "X360DescriptorFix.kext"

// padIdentity is what the generated personality matches on, plus the
// configuration descriptor macOS will be handed instead of reading it.
type padIdentity struct {
	VID, PID, BcdDevice uint16
	Config              []byte
}

// readPadIdentity reads the device descriptor and the full configuration
// descriptor with a 255-byte request, which this firmware answers correctly
// (only the 9-byte request macOS uses during enumeration comes back short).
func readPadIdentity(vid, pid uint16) (padIdentity, error) {
	if C.diag_open(C.int(vid), C.int(pid)) != 0 {
		return padIdentity{}, fmt.Errorf("%04x:%04x not found on USB", vid, pid)
	}
	defer C.diag_close()

	buf := make([]byte, 512)
	get := func(typ, n int) ([]byte, error) {
		var got C.int
		rc := C.diag_get_descriptor(C.int(typ), 0, 0, C.int(n), (*C.uchar)(unsafe.Pointer(&buf[0])), &got)
		if rc != 0 {
			return nil, fmt.Errorf("GET_DESCRIPTOR type %d failed: 0x%08x", typ, uint32(rc))
		}
		return append([]byte(nil), buf[:int(got)]...), nil
	}

	dev, err := get(1, 18)
	if err != nil {
		return padIdentity{}, err
	}
	if len(dev) != 18 || dev[1] != 1 {
		return padIdentity{}, fmt.Errorf("unexpected device descriptor (%d bytes)", len(dev))
	}
	cfg, err := get(2, 255)
	if err != nil {
		return padIdentity{}, err
	}
	id := padIdentity{
		VID:       uint16(dev[8]) | uint16(dev[9])<<8,
		PID:       uint16(dev[10]) | uint16(dev[11])<<8,
		BcdDevice: uint16(dev[12]) | uint16(dev[13])<<8,
		Config:    cfg,
	}
	return id, validateConfig(cfg)
}

// validateConfig refuses anything that is not one complete configuration
// descriptor: the kernel caches these bytes verbatim and builds the device's
// interfaces from them.
func validateConfig(cfg []byte) error {
	if len(cfg) < 9 || cfg[0] != 9 || cfg[1] != 2 {
		return errors.New("not a configuration descriptor")
	}
	total := int(cfg[2]) | int(cfg[3])<<8
	if total != len(cfg) {
		return fmt.Errorf("incomplete configuration descriptor: got %d bytes, wTotalLength says %d", len(cfg), total)
	}
	for i := 0; i < len(cfg); {
		n := int(cfg[i])
		if n < 2 || i+n > len(cfg) {
			return fmt.Errorf("malformed descriptor chain at byte %d", i)
		}
		i += n
	}
	return nil
}

// kextInfoPlist renders a codeless kext: no executable, only an IOKit
// personality that reuses Apple's AppleUSBHostMergeProperties class. Its
// probe() merges IOProviderMergeProperties into the matched IOUSBHostDevice
// and returns NULL, so it never competes with the real driver. The merged
// kUSBDescriptorOverride entry makes IOUSBHostDevice::setProperty cache the
// descriptor; getDescriptorGated checks that cache before asking the device.
// Apple ships the same override for a Mac Pro Bluetooth hub (IOBluetoothFamily).
func kextInfoPlist(id padIdentity) string {
	b64 := base64.StdEncoding.EncodeToString(id.Config)
	var data strings.Builder
	for len(b64) > 0 {
		n := min(len(b64), 60)
		data.WriteString("\t\t\t\t\t" + b64[:n] + "\n")
		b64 = b64[n:]
	}
	name := fmt.Sprintf("%04x:%04x rev %04x config descriptor", id.VID, id.PID, id.BcdDevice)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>English</string>
	<key>CFBundleIdentifier</key>
	<string>io.github.x360pad.descriptorfix</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>X360DescriptorFix</string>
	<key>CFBundlePackageType</key>
	<string>KEXT</string>
	<key>CFBundleShortVersionString</key>
	<string>1.0</string>
	<key>CFBundleVersion</key>
	<string>1.0</string>
	<key>IOKitPersonalities</key>
	<dict>
		<key>%s</key>
		<dict>
			<key>CFBundleIdentifier</key>
			<string>com.apple.driver.AppleUSBHostMergeProperties</string>
			<key>IOClass</key>
			<string>AppleUSBHostMergeProperties</string>
			<key>IOProviderClass</key>
			<string>IOUSBHostDevice</string>
			<key>idVendor</key>
			<integer>%d</integer>
			<key>idProduct</key>
			<integer>%d</integer>
			<key>bcdDevice</key>
			<integer>%d</integer>
			<key>IOProviderMergeProperties</key>
			<dict>
				<key>kUSBDescriptorOverride</key>
				<dict>
					<key>descriptor</key>
					<data>
%s					</data>
					<key>index</key>
					<integer>0</integer>
					<key>languageID</key>
					<integer>0</integer>
				</dict>
			</dict>
		</dict>
	</dict>
	<key>OSBundleRequired</key>
	<string>Root</string>
</dict>
</plist>
`, name, id.VID, id.PID, id.BcdDevice, data.String())
}

// makeKext writes dir/X360DescriptorFix.kext built from the connected pad.
// It only writes files; installing is a separate, deliberate step
// (docs/KEXT-FIX.md) because it needs lowered boot security.
func makeKext(vid, pid uint16, dir string) error {
	id, err := readPadIdentity(vid, pid)
	if err != nil {
		return err
	}
	contents := filepath.Join(dir, kextName, "Contents")
	if err := os.MkdirAll(contents, 0o755); err != nil {
		return err
	}
	path := filepath.Join(contents, "Info.plist")
	if err := os.WriteFile(path, []byte(kextInfoPlist(id)), 0o644); err != nil {
		return err
	}
	fmt.Printf("Wrote %s\n", filepath.Join(dir, kextName))
	fmt.Printf("  matches %04x:%04x bcdDevice %04x, overrides a %d-byte configuration descriptor\n",
		id.VID, id.PID, id.BcdDevice, len(id.Config))
	fmt.Println("  Nothing was installed. Read docs/KEXT-FIX.md before installing it.")
	return nil
}

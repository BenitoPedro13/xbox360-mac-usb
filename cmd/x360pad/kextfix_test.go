package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Apple's own kUSBDescriptorOverride for the Mac Pro 6,1 Bluetooth hub
// (IOBluetoothFamily personality "MacPro6_1 BRCM20702B0 Hub"): a complete
// 25-byte configuration descriptor.
var appleHubConfig, _ = base64.StdEncoding.DecodeString("CQIZAAEBAOAvCQQAAAEJAAAABwWBAwEA/w==")

func TestValidateConfig(t *testing.T) {
	if err := validateConfig(appleHubConfig); err != nil {
		t.Fatalf("Apple's descriptor rejected: %v", err)
	}
	// The clone's broken answer to a 9-byte request: 8 bytes.
	if err := validateConfig([]byte{0x09, 0x02, 0x99, 0x00, 0x04, 0x01, 0x00, 0xa0}); err == nil {
		t.Fatal("accepted a truncated descriptor")
	}
	// wTotalLength larger than what we have.
	if err := validateConfig(appleHubConfig[:20]); err == nil {
		t.Fatal("accepted a descriptor shorter than wTotalLength")
	}
	bad := append([]byte(nil), appleHubConfig...)
	bad[9] = 0 // zero-length sub-descriptor would loop forever in a parser
	if err := validateConfig(bad); err == nil {
		t.Fatal("accepted a malformed descriptor chain")
	}
}

func TestKextInfoPlist(t *testing.T) {
	id := padIdentity{VID: 0x045e, PID: 0x028e, BcdDevice: 0x0110, Config: appleHubConfig}
	dir := t.TempDir()
	path := filepath.Join(dir, "Info.plist")
	if err := os.WriteFile(path, []byte(kextInfoPlist(id)), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Fatalf("plutil -lint: %v\n%s", err, out)
	}
	read := func(keyPath string) string {
		out, err := exec.Command("plutil", "-extract", keyPath, "raw", "-o", "-", path).Output()
		if err != nil {
			t.Fatalf("extract %s: %v", keyPath, err)
		}
		return strings.TrimSpace(string(out))
	}
	pers := "IOKitPersonalities.045e:028e rev 0110 config descriptor."
	checks := map[string]string{
		pers + "IOClass":            "AppleUSBHostMergeProperties",
		pers + "CFBundleIdentifier": "com.apple.driver.AppleUSBHostMergeProperties",
		pers + "IOProviderClass":    "IOUSBHostDevice",
		pers + "idVendor":           "1118",
		pers + "idProduct":          "654",
		pers + "bcdDevice":          "272",
		pers + "IOProviderMergeProperties.kUSBDescriptorOverride.index":      "0",
		pers + "IOProviderMergeProperties.kUSBDescriptorOverride.languageID": "0",
	}
	for k, want := range checks {
		if got := read(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	got, err := base64.StdEncoding.DecodeString(read(pers + "IOProviderMergeProperties.kUSBDescriptorOverride.descriptor"))
	if err != nil || !bytes.Equal(got, appleHubConfig) {
		t.Errorf("descriptor round-trip mismatch: %x", got)
	}
}

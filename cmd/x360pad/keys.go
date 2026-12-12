package main

/*
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation
#include <ApplicationServices/ApplicationServices.h>
#include <stdbool.h>

static void postKey(CGKeyCode key, bool down) {
	CGEventRef e = CGEventCreateKeyboardEvent(NULL, key, down);
	if (e) {
		CGEventPost(kCGHIDEventTap, e);
		CFRelease(e);
	}
}

// Posting synthetic keyboard events requires the Accessibility permission
// (Privacy & Security > Accessibility) for the app that runs this binary.
static bool accessibilityTrusted(bool prompt) {
	const void *keys[] = { kAXTrustedCheckOptionPrompt };
	const void *vals[] = { prompt ? kCFBooleanTrue : kCFBooleanFalse };
	CFDictionaryRef opts = CFDictionaryCreate(NULL, keys, vals, 1,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	bool ok = AXIsProcessTrustedWithOptions(opts);
	CFRelease(opts);
	return ok;
}
*/
import "C"

import (
	"fmt"
	"sort"
	"strings"
)

func postKey(code uint16, down bool) { C.postKey(C.CGKeyCode(code), C.bool(down)) }

func accessibilityTrusted(prompt bool) bool { return bool(C.accessibilityTrusted(C.bool(prompt))) }

// macOS virtual keycodes (HIToolbox/Events.h, ANSI layout positions).
var keyCodes = map[string]uint16{
	"a": 0x00, "s": 0x01, "d": 0x02, "f": 0x03, "h": 0x04, "g": 0x05, "z": 0x06, "x": 0x07,
	"c": 0x08, "v": 0x09, "b": 0x0B, "q": 0x0C, "w": 0x0D, "e": 0x0E, "r": 0x0F, "y": 0x10,
	"t": 0x11, "1": 0x12, "2": 0x13, "3": 0x14, "4": 0x15, "6": 0x16, "5": 0x17, "=": 0x18,
	"9": 0x19, "7": 0x1A, "-": 0x1B, "8": 0x1C, "0": 0x1D, "]": 0x1E, "o": 0x1F, "u": 0x20,
	"[": 0x21, "i": 0x22, "p": 0x23, "l": 0x25, "j": 0x26, "'": 0x27, "k": 0x28, ";": 0x29,
	"\\": 0x2A, ",": 0x2B, "/": 0x2C, "n": 0x2D, "m": 0x2E, ".": 0x2F, "`": 0x32,
	"return": 0x24, "tab": 0x30, "space": 0x31, "delete": 0x33, "escape": 0x35,
	"shift": 0x38, "control": 0x3B, "option": 0x3A, "command": 0x37,
	"f1": 0x7A, "f2": 0x78, "f3": 0x63, "f4": 0x76, "f5": 0x60, "f6": 0x61,
	"f7": 0x62, "f8": 0x64, "f9": 0x65, "f10": 0x6D, "f11": 0x67, "f12": 0x6F,
	"left": 0x7B, "right": 0x7C, "down": 0x7D, "up": 0x7E,
	"home": 0x73, "end": 0x77, "pageup": 0x74, "pagedown": 0x79,
	"kp0": 0x52, "kp1": 0x53, "kp2": 0x54, "kp3": 0x55, "kp4": 0x56,
	"kp5": 0x57, "kp6": 0x58, "kp7": 0x59, "kp8": 0x5B, "kp9": 0x5C,
}

func lookupKey(name string) (uint16, error) {
	code, ok := keyCodes[strings.ToLower(name)]
	if !ok {
		names := make([]string, 0, len(keyCodes))
		for k := range keyCodes {
			names = append(names, k)
		}
		sort.Strings(names)
		return 0, fmt.Errorf("unknown key %q (valid: %s)", name, strings.Join(names, " "))
	}
	return code, nil
}

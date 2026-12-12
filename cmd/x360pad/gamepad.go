package main

/*
#cgo LDFLAGS: -framework CoreFoundation -framework IOKit
#include <stdlib.h>
#include "vpad.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// virtualPad is the DualSense-clone gamepad that games and BlueStacks Air see.
type virtualPad struct{ p *C.VPad }

func newVirtualPad() (*virtualPad, error) {
	buf := make([]byte, 256)
	p := C.vpad_create((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	if p == nil {
		return nil, errors.New(C.GoString((*C.char)(unsafe.Pointer(&buf[0]))))
	}
	return &virtualPad{p: p}, nil
}

func (v *virtualPad) attach(d *usbDevice) { C.vpad_set_rumble_target(v.p, d.handle) }
func (v *virtualPad) detach()             { C.vpad_set_rumble_target(v.p, nil) }
func (v *virtualPad) neutral()            { C.vpad_submit(v.p, 0, 8, 0, 0, 0, 0, 0, 0) }
func (v *virtualPad) destroy()            { C.vpad_destroy(v.p) }

// submit forwards one decoded 360 report. The 360 reports Y up-positive,
// HID expects down-positive, hence the inversion.
func (v *virtualPad) submit(p map[string]bool, raw Raw) {
	var b C.uint16_t
	set := func(name string, bit C.uint16_t) {
		if p[name] {
			b |= bit
		}
	}
	set("a", C.VB_A)
	set("b", C.VB_B)
	set("x", C.VB_X)
	set("y", C.VB_Y)
	set("lb", C.VB_LB)
	set("rb", C.VB_RB)
	set("back", C.VB_BACK)
	set("start", C.VB_START)
	set("ls", C.VB_LS)
	set("rs", C.VB_RS)
	set("guide", C.VB_GUIDE)

	C.vpad_submit(v.p, b, C.uint8_t(hat(p)),
		C.int16_t(raw.LX), C.int16_t(invert(raw.LY)),
		C.int16_t(raw.RX), C.int16_t(invert(raw.RY)),
		C.uint8_t(raw.LT), C.uint8_t(raw.RT))
}

func invert(v int16) int16 {
	if v == -32768 {
		return 32767
	}
	return -v
}

// hat: 0=up, clockwise, 8=centered.
func hat(p map[string]bool) int {
	u, d, l, r := p["dpad_up"], p["dpad_down"], p["dpad_left"], p["dpad_right"]
	switch {
	case u && r:
		return 1
	case d && r:
		return 3
	case d && l:
		return 5
	case u && l:
		return 7
	case u:
		return 0
	case r:
		return 2
	case d:
		return 4
	case l:
		return 6
	}
	return 8
}

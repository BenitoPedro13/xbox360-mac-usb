package main

/*
#cgo LDFLAGS: -lusb-1.0
#include <libusb.h>
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// Xbox 360 wired ("XUSB") protocol constants.
// Interface 0 is class 0xFF / subclass 0x5D / protocol 0x01.
const (
	xusbInterface = 0
	epIn          = 0x81
	epOut         = 0x01
	reportLen     = 20
	ledPlayer1On  = 0x06 // LED pattern: quadrant 1 solid
)

// Known VID:PID pairs that speak the wired Xbox 360 protocol. Extend with -vid/-pid.
var knownDevices = [][2]uint16{
	{0x045e, 0x028e}, // Microsoft Xbox 360 Controller (wired)
	{0x045e, 0x028f}, // Microsoft Xbox 360 Controller (plug-and-charge cable)
}

var errBusy = errors.New("controller is held exclusively by another app")
var errGone = errors.New("controller disconnected")
var errNotReady = errors.New("macOS has not configured the controller (kIOReturnNotReady)")

type usbDevice struct {
	ctx    *C.libusb_context
	handle *C.libusb_device_handle
	name   string
}

func usbError(code C.int) string {
	return C.GoString(C.libusb_error_name(code))
}

// openController finds the first matching device, configures it, claims the
// XUSB interface and turns on the player-1 LED.
func openController(extra [][2]uint16) (*usbDevice, error) {
	var ctx *C.libusb_context
	if rc := C.libusb_init(&ctx); rc != 0 {
		return nil, fmt.Errorf("libusb_init: %s", usbError(rc))
	}

	candidates := append(append([][2]uint16{}, extra...), knownDevices...)
	var handle *C.libusb_device_handle
	var name string
	var lastErr error

	for _, id := range candidates {
		var list **C.libusb_device
		n := C.libusb_get_device_list(ctx, &list)
		if n < 0 {
			C.libusb_exit(ctx)
			return nil, fmt.Errorf("libusb_get_device_list: %s", usbError(C.int(n)))
		}
		devs := unsafe.Slice(list, int(n))
		for _, dev := range devs {
			var desc C.struct_libusb_device_descriptor
			if C.libusb_get_device_descriptor(dev, &desc) != 0 {
				continue
			}
			if uint16(desc.idVendor) != id[0] || uint16(desc.idProduct) != id[1] {
				continue
			}
			rc := C.libusb_open(dev, &handle)
			if rc != 0 {
				handle = nil
				// Another process holding the device surfaces as ACCESS/BUSY.
				if rc == C.LIBUSB_ERROR_ACCESS || rc == C.LIBUSB_ERROR_BUSY {
					lastErr = errBusy
				} else if rc == C.LIBUSB_ERROR_OTHER {
					// libusb maps kIOReturnNotReady (device left unconfigured) and
					// some exclusive-access cases to OTHER; -diagnose tells them apart.
					lastErr = errNotReady
				} else {
					lastErr = fmt.Errorf("libusb_open: %s", usbError(rc))
				}
				continue
			}
			name = fmt.Sprintf("%04x:%04x", id[0], id[1])
			break
		}
		C.libusb_free_device_list(list, 1)
		if handle != nil {
			break
		}
	}

	if handle == nil {
		C.libusb_exit(ctx)
		if lastErr == nil {
			lastErr = errGone
		}
		return nil, lastErr
	}

	d := &usbDevice{ctx: ctx, handle: handle, name: name}

	// Some hosts leave the device unconfigured; select configuration 1.
	var cfg C.int
	if C.libusb_get_configuration(handle, &cfg) != 0 || cfg == 0 {
		if rc := C.libusb_set_configuration(handle, 1); rc != 0 {
			d.close()
			return nil, fmt.Errorf("set_configuration: %s", usbError(rc))
		}
	}

	if rc := C.libusb_claim_interface(handle, xusbInterface); rc != 0 {
		d.close()
		if rc == C.LIBUSB_ERROR_ACCESS || rc == C.LIBUSB_ERROR_BUSY {
			return nil, errBusy
		}
		return nil, fmt.Errorf("claim_interface: %s", usbError(rc))
	}

	d.setLED(ledPlayer1On)
	return d, nil
}

func (d *usbDevice) setLED(pattern byte) {
	buf := []byte{0x01, 0x03, pattern}
	var sent C.int
	C.libusb_interrupt_transfer(d.handle, epOut, (*C.uchar)(unsafe.Pointer(&buf[0])), C.int(len(buf)), &sent, 500)
}

// read blocks up to timeoutMs for one input report. ok=false means timeout
// (no state change, the controller only reports on change).
func (d *usbDevice) read(buf []byte, timeoutMs int) (n int, ok bool, err error) {
	var got C.int
	rc := C.libusb_interrupt_transfer(d.handle, epIn, (*C.uchar)(unsafe.Pointer(&buf[0])), C.int(len(buf)), &got, C.uint(timeoutMs))
	switch rc {
	case 0:
		return int(got), true, nil
	case C.LIBUSB_ERROR_TIMEOUT:
		return 0, false, nil
	case C.LIBUSB_ERROR_NO_DEVICE, C.LIBUSB_ERROR_IO, C.LIBUSB_ERROR_PIPE:
		return 0, false, errGone
	default:
		return 0, false, fmt.Errorf("interrupt_transfer: %s", usbError(rc))
	}
}

func (d *usbDevice) close() {
	if d.handle != nil {
		C.libusb_release_interface(d.handle, xusbInterface)
		C.libusb_close(d.handle)
		d.handle = nil
	}
	if d.ctx != nil {
		C.libusb_exit(d.ctx)
		d.ctx = nil
	}
}

// rumble drives the two motors directly (0..255 each).
func (d *usbDevice) rumble(strong, weak byte) {
	buf := []byte{0x00, 0x08, 0x00, strong, weak, 0x00, 0x00, 0x00}
	var sent C.int
	C.libusb_interrupt_transfer(d.handle, epOut, (*C.uchar)(unsafe.Pointer(&buf[0])), C.int(len(buf)), &sent, 500)
}

// Virtual DualSense gamepad via IOHIDUserDevice.
// Adapted from x360w (https://github.com/zeromiyi/x360w), MIT License,
// Copyright (c) 2026 古董修复师. See NOTICE.
#ifndef X360PAD_VPAD_H
#define X360PAD_VPAD_H

#include <stdbool.h>
#include <stdint.h>
#include <libusb.h>

// Button bits passed to vpad_submit.
enum {
    VB_A = 1 << 0, VB_B = 1 << 1, VB_X = 1 << 2, VB_Y = 1 << 3,
    VB_LB = 1 << 4, VB_RB = 1 << 5, VB_BACK = 1 << 6, VB_START = 1 << 7,
    VB_LS = 1 << 8, VB_RS = 1 << 9, VB_GUIDE = 1 << 10,
};

typedef struct VPad VPad;

// Creates the virtual controller. Returns NULL (and fills err) when macOS
// refuses, which happens unless the binary carries the
// com.apple.developer.hid.virtual.device entitlement and AMFI allows it.
VPad *vpad_create(char *err, int err_len);

// hat: 0..7 clockwise from up, 8 = centered. Axes are HID convention
// (Y positive = down). Triggers 0..255.
bool vpad_submit(VPad *p, uint16_t buttons, uint8_t hat,
                 int16_t lx, int16_t ly, int16_t rx, int16_t ry,
                 uint8_t lt, uint8_t rt);

// Rumble from games is forwarded to this USB handle (NULL to detach).
void vpad_set_rumble_target(VPad *p, libusb_device_handle *h);

void vpad_destroy(VPad *p);

#endif

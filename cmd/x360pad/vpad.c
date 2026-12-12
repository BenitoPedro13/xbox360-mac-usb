// Virtual DualSense gamepad via IOHIDUserDevice.
// Adapted from x360w (https://github.com/zeromiyi/x360w), MIT License,
// Copyright (c) 2026 古董修复师. See NOTICE.
//
// Why a DualSense clone: GameController.framework (System Settings > Game
// Controllers, BlueStacks Air, native games) ignores generic virtual HID
// gamepads, but accepts a device with a real DualSense's IDs and descriptor.
//
// IOHIDUserDevice symbols are bound with dlsym because the Command Line Tools
// SDK ships no public header for them.
#include "vpad.h"
#include "ds_desc.h"

#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOReturn.h>
#include <dispatch/dispatch.h>
#include <dlfcn.h>
#include <mach/mach_time.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct __IOHIDUserDevice *IOHIDUserDeviceRef;
typedef IOHIDUserDeviceRef (*CreateFn)(CFAllocatorRef, CFDictionaryRef, uint32_t);
typedef void (*SetQueueFn)(IOHIDUserDeviceRef, dispatch_queue_t);
typedef void (*SetCancelFn)(IOHIDUserDeviceRef, dispatch_block_t);
typedef void (*ActivateFn)(IOHIDUserDeviceRef);
typedef void (*CancelFn)(IOHIDUserDeviceRef);
typedef IOReturn (*ReportFn)(IOHIDUserDeviceRef, uint64_t, uint8_t *, CFIndex);
typedef IOReturn (*ReportCb)(void *, int, uint32_t, uint8_t *, CFIndex);
typedef void (*RegCbFn)(IOHIDUserDeviceRef, ReportCb, void *);

static CreateFn pCreate;
static SetQueueFn pSetQueue;
static SetCancelFn pSetCancel;
static ActivateFn pActivate;
static CancelFn pCancel;
static ReportFn pReport;
static RegCbFn pRegSetCb, pRegGetCb;

static bool bind_api(void) {
    static bool done = false, ok = false;
    if (done) return ok;
    done = true;
    pCreate    = (CreateFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceCreateWithProperties");
    pSetQueue  = (SetQueueFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceSetDispatchQueue");
    pSetCancel = (SetCancelFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceSetCancelHandler");
    pActivate  = (ActivateFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceActivate");
    pCancel    = (CancelFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceCancel");
    pReport    = (ReportFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceHandleReportWithTimeStamp");
    pRegSetCb  = (RegCbFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceRegisterSetReportCallback");
    pRegGetCb  = (RegCbFn)dlsym(RTLD_DEFAULT, "IOHIDUserDeviceRegisterGetReportCallback");
    ok = pCreate && pSetQueue && pSetCancel && pActivate && pCancel && pReport;
    return ok;
}

struct VPad {
    IOHIDUserDeviceRef dev;
    dispatch_queue_t queue;
    uint8_t seq;
    uint32_t ts;
    pthread_mutex_t mu;            // guards usb
    libusb_device_handle *usb;     // real controller, for rumble
};

static void cf_num(CFMutableDictionaryRef d, CFStringRef k, int32_t v) {
    CFNumberRef n = CFNumberCreate(0, kCFNumberSInt32Type, &v);
    CFDictionarySetValue(d, k, n);
    CFRelease(n);
}

// Output reports from games. DualSense output report 0x02 (USB):
// [3] = right (weak) motor, [4] = left (strong) motor. Everything else
// (lightbar, haptics config) must still be acknowledged, otherwise
// GameController treats the device as degraded.
static IOReturn on_set_report(void *refcon, int type, uint32_t reportID, uint8_t *r, CFIndex len) {
    VPad *p = refcon;
    if (type == 1 /* output */ && reportID == 0x02 && len >= 5) {
        uint8_t msg[8] = {0x00, 0x08, 0x00, r[4], r[3], 0x00, 0x00, 0x00}; // 360 rumble
        int sent = 0;
        pthread_mutex_lock(&p->mu);
        if (p->usb) libusb_interrupt_transfer(p->usb, 0x01, msg, sizeof msg, &sent, 100);
        pthread_mutex_unlock(&p->mu);
    }
    return kIOReturnSuccess;
}

// Feature reports requested by hosts. 0x09 = pairing info (fake MAC),
// 0x05 calibration etc. are answered with zeros.
static IOReturn on_get_report(void *refcon, int type, uint32_t reportID, uint8_t *r, CFIndex len) {
    (void)refcon; (void)type;
    if (len > 0) {
        memset(r, 0, len);
        r[0] = (uint8_t)reportID;
        if (reportID == 0x09 && len >= 7) {
            r[1] = 0x00; r[2] = 0x11; r[3] = 0x22; r[4] = 0x33; r[5] = 0x44; r[6] = 0x55;
        }
    }
    return kIOReturnSuccess;
}

VPad *vpad_create(char *err, int err_len) {
    if (!bind_api()) {
        snprintf(err, err_len, "IOHIDUserDevice API not found in this macOS");
        return NULL;
    }
    CFMutableDictionaryRef props = CFDictionaryCreateMutable(
        0, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFDataRef desc = CFDataCreate(0, kDSDesc, sizeof kDSDesc);
    CFDictionarySetValue(props, CFSTR("ReportDescriptor"), desc);
    CFRelease(desc);
    cf_num(props, CFSTR("VendorID"), 0x054C);
    cf_num(props, CFSTR("ProductID"), 0x0CE6);
    cf_num(props, CFSTR("VersionNumber"), 0x0100);
    cf_num(props, CFSTR("PrimaryUsagePage"), 0x01);
    cf_num(props, CFSTR("PrimaryUsage"), 0x05);
    cf_num(props, CFSTR("LocationID"), 0x360000);
    CFDictionarySetValue(props, CFSTR("Manufacturer"), CFSTR("Sony Interactive Entertainment"));
    CFDictionarySetValue(props, CFSTR("Product"), CFSTR("DualSense Wireless Controller"));
    CFDictionarySetValue(props, CFSTR("SerialNumber"), CFSTR("X360PAD-1"));
    CFDictionarySetValue(props, CFSTR("Transport"), CFSTR("USB"));

    IOHIDUserDeviceRef dev = pCreate(kCFAllocatorDefault, props, 0);
    CFRelease(props);
    if (!dev) {
        snprintf(err, err_len,
                 "macOS refused to create the virtual gamepad (needs the entitlement-signed "
                 "binary from 'make gamepad' and AMFI relaxed, see docs/GAMEPAD.md)");
        return NULL;
    }

    VPad *p = calloc(1, sizeof *p);
    p->dev = dev;
    pthread_mutex_init(&p->mu, NULL);
    p->queue = dispatch_queue_create("x360pad.vpad", DISPATCH_QUEUE_SERIAL);
    pSetQueue(dev, p->queue);
    IOHIDUserDeviceRef held = dev;
    pSetCancel(dev, ^{ CFRelease(held); });
    if (pRegSetCb) pRegSetCb(dev, on_set_report, p);
    if (pRegGetCb) pRegGetCb(dev, on_get_report, p);
    pActivate(dev);
    vpad_submit(p, 0, 8, 0, 0, 0, 0, 0, 0); // neutral frame
    return p;
}

static inline uint8_t axis8(int16_t v) { return (uint8_t)((v >> 8) + 128); }

// DualSense USB input report 0x01 (64 bytes):
// [1..4] LX LY RX RY (0..255, 128 center), [5] L2, [6] R2, [7] seq,
// [8] hat (low nibble) + square/cross/circle/triangle (high nibble),
// [9] L1 R1 L2 R2 Create Options L3 R3, [10] bit0 PS, [12..15] timestamp.
bool vpad_submit(VPad *p, uint16_t b, uint8_t hat,
                 int16_t lx, int16_t ly, int16_t rx, int16_t ry,
                 uint8_t lt, uint8_t rt) {
    if (!p || !p->dev) return false;
    uint8_t r[64];
    memset(r, 0, sizeof r);
    r[0] = 0x01;
    r[1] = axis8(lx); r[2] = axis8(ly); r[3] = axis8(rx); r[4] = axis8(ry);
    r[5] = lt; r[6] = rt;
    r[7] = p->seq++;
    r[8] = hat & 0x0F;
    if (b & VB_X) r[8] |= 0x10;   // square
    if (b & VB_A) r[8] |= 0x20;   // cross
    if (b & VB_B) r[8] |= 0x40;   // circle
    if (b & VB_Y) r[8] |= 0x80;   // triangle
    if (b & VB_LB) r[9] |= 0x01;
    if (b & VB_RB) r[9] |= 0x02;
    if (lt > 30) r[9] |= 0x04;
    if (rt > 30) r[9] |= 0x08;
    if (b & VB_BACK) r[9] |= 0x10;   // Create
    if (b & VB_START) r[9] |= 0x20;  // Options
    if (b & VB_LS) r[9] |= 0x40;
    if (b & VB_RS) r[9] |= 0x80;
    if (b & VB_GUIDE) r[10] |= 0x01; // PS
    p->ts += 1000;
    r[12] = p->ts & 0xFF; r[13] = (p->ts >> 8) & 0xFF;
    r[14] = (p->ts >> 16) & 0xFF; r[15] = (p->ts >> 24) & 0xFF;
    return pReport(p->dev, mach_absolute_time(), r, sizeof r) == kIOReturnSuccess;
}

void vpad_set_rumble_target(VPad *p, libusb_device_handle *h) {
    if (!p) return;
    pthread_mutex_lock(&p->mu);
    p->usb = h;
    pthread_mutex_unlock(&p->mu);
}

void vpad_destroy(VPad *p) {
    if (!p) return;
    vpad_submit(p, 0, 8, 0, 0, 0, 0, 0, 0);
    vpad_set_rumble_target(p, NULL);
    IOHIDUserDeviceRef dev = p->dev;
    p->dev = NULL;
    pCancel(dev); // cancel handler releases it
    // The struct is leaked on purpose: a set-report callback may still be
    // queued; this happens once per disconnect and is a few bytes.
}

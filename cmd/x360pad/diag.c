// Raw USB probe used by -diagnose. Talks to the device through IOUSBLib's
// default control pipe, which works even when macOS failed to configure the
// device (the case libusb cannot open).
#include "diag.h"

#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOCFPlugIn.h>
#include <IOKit/IOKitLib.h>
#include <IOKit/usb/IOUSBLib.h>
#include <string.h>

static IOUSBDeviceInterface650 **g_dev;

int diag_open(int vid, int pid) {
    CFMutableDictionaryRef m = IOServiceMatching(kIOUSBHostDeviceClassName);
    CFNumberRef v = CFNumberCreate(0, kCFNumberIntType, &vid);
    CFNumberRef p = CFNumberCreate(0, kCFNumberIntType, &pid);
    CFDictionarySetValue(m, CFSTR(kUSBHostMatchingPropertyVendorID), v);
    CFDictionarySetValue(m, CFSTR(kUSBHostMatchingPropertyProductID), p);
    CFRelease(v);
    CFRelease(p);
    io_service_t s = IOServiceGetMatchingService(kIOMainPortDefault, m);
    if (!s) return -1;
    IOCFPlugInInterface **plugin = NULL;
    SInt32 score;
    IOReturn kr = IOCreatePlugInInterfaceForService(s, kIOUSBDeviceUserClientTypeID,
                                                    kIOCFPlugInInterfaceID, &plugin, &score);
    IOObjectRelease(s);
    if (kr != kIOReturnSuccess || !plugin) return -2;
    (*plugin)->QueryInterface(plugin, CFUUIDGetUUIDBytes(kIOUSBDeviceInterfaceID650),
                              (LPVOID *)&g_dev);
    (*plugin)->Release(plugin);
    return g_dev ? 0 : -3;
}

// Standard GET_DESCRIPTOR. Returns the IOReturn code; *got = bytes received.
unsigned int diag_get_descriptor(int type, int index, int langid, int len,
                                 unsigned char *buf, int *got) {
    IOUSBDevRequestTO r;
    memset(&r, 0, sizeof r);
    r.bmRequestType = 0x80;
    r.bRequest = 6;
    r.wValue = (UInt16)((type << 8) | index);
    r.wIndex = (UInt16)langid;
    r.wLength = (UInt16)len;
    r.pData = buf;
    r.noDataTimeout = 500;
    r.completionTimeout = 1000;
    IOReturn kr = (*g_dev)->DeviceRequestTO(g_dev, &r);
    *got = (int)r.wLenDone;
    return (unsigned int)kr;
}

unsigned int diag_try_open(void) {
    IOReturn kr = (*g_dev)->USBDeviceOpen(g_dev);
    if (kr == kIOReturnSuccess) (*g_dev)->USBDeviceClose(g_dev);
    return (unsigned int)kr;
}

void diag_close(void) {
    if (g_dev) {
        (*g_dev)->Release(g_dev);
        g_dev = NULL;
    }
}

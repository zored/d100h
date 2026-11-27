//go:build darwin && cgo

#include "hid_darwin.h"
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/hid/IOHIDManager.h>
#include <IOKit/hidsystem/IOHIDLib.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct DialHID {
    IOHIDManagerRef manager;
    IOHIDDeviceRef device;
    uint8_t *buffer;
    uintptr_t handle;
};

static void receive(void *context, IOReturn result, void *sender, IOHIDReportType type,
                    uint32_t id, uint8_t *report, CFIndex size) {
    DialHID *hid = context;
    if (result) {
        char error[80];
        snprintf(error, sizeof error, "HID input: 0x%08x", (unsigned)result);
        dialError(hid->handle, error);
        return;
    }
    dialReport(hid->handle, id, report, (int)size);
}

static void removed(void *context, IOReturn result, void *sender, IOHIDDeviceRef device) {
    DialHID *hid = context;
    if (hid->device && CFEqual(hid->device, device))
        dialError(hid->handle, "D100H HID device disconnected");
}

static int number(IOHIDDeviceRef device, CFStringRef key) {
    CFTypeRef property = IOHIDDeviceGetProperty(device, key);
    int value = 0;
    if (property && CFGetTypeID(property) == CFNumberGetTypeID())
        CFNumberGetValue(property, kCFNumberIntType, &value);
    return value;
}

void dial_hid_close(DialHID *hid) {
    if (hid->device) {
        IOHIDDeviceUnscheduleFromRunLoop(hid->device, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
        CFRelease(hid->device);
    }
    if (hid->manager) {
        IOHIDManagerUnscheduleFromRunLoop(hid->manager, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
        IOHIDManagerClose(hid->manager, kIOHIDOptionsTypeNone);
        CFRelease(hid->manager);
    }
    free(hid->buffer);
    free(hid);
}

DialHID *dial_hid_open(int usage_page, uintptr_t handle, char *err, size_t size) {
    DialHID *hid = calloc(1, sizeof *hid);
    if (!hid) {
        snprintf(err, size, "allocate HID state");
        return NULL;
    }
    hid->handle = handle;
    hid->manager = IOHIDManagerCreate(NULL, kIOHIDOptionsTypeNone);
    if (!hid->manager) {
        snprintf(err, size, "create IOHIDManager");
        goto fail;
    }
    int vendor = 0xfff1, product = 0x82;
    const void *keys[] = {CFSTR(kIOHIDVendorIDKey), CFSTR(kIOHIDProductIDKey), CFSTR(kIOHIDDeviceUsagePageKey)};
    const void *values[] = {
        CFNumberCreate(NULL, kCFNumberIntType, &vendor),
        CFNumberCreate(NULL, kCFNumberIntType, &product),
        CFNumberCreate(NULL, kCFNumberIntType, &usage_page),
    };
    CFDictionaryRef matching = CFDictionaryCreate(NULL, keys, values, usage_page < 0 ? 2 : 3,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    IOHIDManagerSetDeviceMatching(hid->manager, matching);
    CFRelease(matching);
    for (int i = 0; i < 3; i++) CFRelease(values[i]);

    IOReturn result = IOHIDManagerOpen(hid->manager, kIOHIDOptionsTypeNone);
    if (result) {
        snprintf(err, size, "IOHIDManagerOpen: 0x%08x (Input Monitoring: %d)",
                 (unsigned)result, dial_hid_access());
        goto fail;
    }
    CFSetRef devices = IOHIDManagerCopyDevices(hid->manager);
    CFIndex count = devices ? CFSetGetCount(devices) : 0;
    IOHIDDeviceRef selected = NULL;
    if (count) {
        const void **entries = calloc((size_t)count, sizeof *entries);
        if (!entries) {
            CFRelease(devices);
            snprintf(err, size, "allocate HID device list");
            goto fail;
        }
        CFSetGetValues(devices, entries);
        for (CFIndex i = 0; i < count; i++) {
            IOHIDDeviceRef device = (IOHIDDeviceRef)entries[i];
            if (number(device, CFSTR(kIOHIDMaxOutputReportSizeKey)) < 64) continue;
            if (selected) {
                free(entries);
                CFRelease(devices);
                snprintf(err, size, "multiple output-capable D100H devices matched");
                goto fail;
            }
            selected = device;
        }
        free(entries);
        if (selected) hid->device = (IOHIDDeviceRef)CFRetain(selected);
    }
    if (devices) CFRelease(devices);
    if (!hid->device) {
        snprintf(err, size, "no output-capable D100H matched (usage page %d)", usage_page);
        goto fail;
    }
    int input_size = number(hid->device, CFSTR(kIOHIDMaxInputReportSizeKey));
    hid->buffer = input_size > 0 ? malloc((size_t)input_size) : NULL;
    if (!hid->buffer) {
        snprintf(err, size, "invalid or unavailable HID input buffer (size %d)", input_size);
        goto fail;
    }
    IOHIDManagerRegisterDeviceRemovalCallback(hid->manager, removed, hid);
    IOHIDManagerScheduleWithRunLoop(hid->manager, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
    IOHIDDeviceRegisterInputReportCallback(hid->device, hid->buffer, input_size, receive, hid);
    IOHIDDeviceScheduleWithRunLoop(hid->device, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
    return hid;

fail:
    dial_hid_close(hid);
    return NULL;
}

int dial_hid_send(DialHID *hid, const unsigned char *frame) {
    uint8_t report[65] = {0xfb};
    memcpy(report + 1, frame, 64);
    return IOHIDDeviceSetReport(hid->device, kIOHIDReportTypeOutput, report[0], report, sizeof report);
}

void dial_hid_poll(void) {
    CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0, false);
}

int dial_hid_access(void) {
    return IOHIDCheckAccess(kIOHIDRequestTypeListenEvent);
}

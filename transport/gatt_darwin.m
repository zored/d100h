//go:build darwin && cgo

#import <CoreBluetooth/CoreBluetooth.h>
#import "hid_darwin.h"
#include <stdio.h>

@interface DialGATT : NSObject <CBCentralManagerDelegate, CBPeripheralDelegate>
@property(nonatomic) uintptr_t handle;
@property(nonatomic, strong) dispatch_queue_t queue;
@property(nonatomic, strong) dispatch_semaphore_t ready;
@property(nonatomic, strong) CBCentralManager *central;
@property(nonatomic, strong) CBPeripheral *device;
@property(nonatomic, strong) CBCharacteristic *write;
@property(nonatomic, strong) NSString *failure;
@property(nonatomic, strong) NSString *phase;
@property(nonatomic) BOOL opened;
@property(nonatomic) BOOL stopped;
@end

@implementation DialGATT
- (void)fail:(NSString *)message {
    if (self.stopped) return;
    if (self.opened) {
        char text[512];
        snprintf(text, sizeof text, "%s", message.UTF8String);
        dialError(self.handle, text);
    } else if (!self.failure) {
        self.failure = message;
        dispatch_semaphore_signal(self.ready);
    }
}

- (void)centralManagerDidUpdateState:(CBCentralManager *)central {
    if (self.stopped || central.state == CBManagerStateUnknown || central.state == CBManagerStateResetting) return;
    if (central.state != CBManagerStatePoweredOn) {
        [self fail:[NSString stringWithFormat:@"CoreBluetooth state %ld (authorization %ld)",
                    (long)central.state, (long)CBCentralManager.authorization]];
        return;
    }
    if (self.device) return;
    NSArray *services = @[[CBUUID UUIDWithString:@"1971"], [CBUUID UUIDWithString:@"1812"],
                          [CBUUID UUIDWithString:@"180A"], [CBUUID UUIDWithString:@"180F"],
                          [CBUUID UUIDWithString:@"FD00"], [CBUUID UUIDWithString:@"FD01"]];
    for (CBPeripheral *device in [central retrieveConnectedPeripheralsWithServices:services]) {
        if ([device.name caseInsensitiveCompare:@"Ulanzi Dial"] != NSOrderedSame || !device.name) continue;
        if (self.device) {
            [self fail:@"multiple connected Ulanzi Dial peripherals"];
            return;
        }
        self.device = device;
    }
    if (!self.device) {
        [self fail:@"no connected Ulanzi Dial found via CoreBluetooth"];
        return;
    }
    self.phase = @"connecting to Ulanzi Dial";
    [central connectPeripheral:self.device options:nil];
}

- (void)centralManager:(CBCentralManager *)central didConnectPeripheral:(CBPeripheral *)device {
    if (self.stopped) return;
    self.phase = @"discovering service 1971";
    device.delegate = self;
    [device discoverServices:@[[CBUUID UUIDWithString:@"1971"]]];
}

- (void)centralManager:(CBCentralManager *)central didFailToConnectPeripheral:(CBPeripheral *)device error:(NSError *)error {
    [self fail:[NSString stringWithFormat:@"GATT connect: %@", error.localizedDescription ?: @"failed"]];
}

- (void)centralManager:(CBCentralManager *)central didDisconnectPeripheral:(CBPeripheral *)device error:(NSError *)error {
    [self fail:[NSString stringWithFormat:@"GATT disconnected: %@", error.localizedDescription ?: @"link closed"]];
}

- (void)peripheral:(CBPeripheral *)device didDiscoverServices:(NSError *)error {
    if (self.stopped) return;
    CBService *vendor = nil;
    for (CBService *service in device.services) {
        if ([service.UUID isEqual:[CBUUID UUIDWithString:@"1971"]]) vendor = service;
    }
    if (error || !vendor) {
        [self fail:[NSString stringWithFormat:@"GATT service 1971: %@", error.localizedDescription ?: @"not found"]];
        return;
    }
    self.phase = @"discovering FD01 and FD00";
    [device discoverCharacteristics:@[[CBUUID UUIDWithString:@"FD01"], [CBUUID UUIDWithString:@"FD00"]]
                          forService:vendor];
}

- (void)peripheral:(CBPeripheral *)device didDiscoverCharacteristicsForService:(CBService *)service error:(NSError *)error {
    if (self.stopped) return;
    CBCharacteristic *notify = nil;
    for (CBCharacteristic *characteristic in service.characteristics) {
        if ([characteristic.UUID isEqual:[CBUUID UUIDWithString:@"FD01"]]) self.write = characteristic;
        if ([characteristic.UUID isEqual:[CBUUID UUIDWithString:@"FD00"]]) notify = characteristic;
    }
    if (error || !notify || !(self.write.properties & (CBCharacteristicPropertyWrite | CBCharacteristicPropertyWriteWithoutResponse))) {
        [self fail:[NSString stringWithFormat:@"GATT FD01/FD00: %@", error.localizedDescription ?: @"write or notify characteristic missing"]];
        return;
    }
    self.phase = @"subscribing to FD00";
    [device setNotifyValue:YES forCharacteristic:notify];
}

- (void)peripheral:(CBPeripheral *)device didUpdateNotificationStateForCharacteristic:(CBCharacteristic *)characteristic error:(NSError *)error {
    if (self.stopped || self.opened) return;
    if (error || !characteristic.isNotifying) {
        [self fail:[NSString stringWithFormat:@"GATT FD00 subscribe: %@", error.localizedDescription ?: @"not notifying"]];
        return;
    }
    self.opened = YES;
    dispatch_semaphore_signal(self.ready);
}

- (void)peripheral:(CBPeripheral *)device didUpdateValueForCharacteristic:(CBCharacteristic *)characteristic error:(NSError *)error {
    if (self.stopped) return;
    if (error) {
        [self fail:[NSString stringWithFormat:@"GATT FD00 notify: %@", error.localizedDescription]];
    } else {
        dialReport(self.handle, 0xfd00, (void *)characteristic.value.bytes, (int)characteristic.value.length);
    }
}

- (void)peripheral:(CBPeripheral *)device didWriteValueForCharacteristic:(CBCharacteristic *)characteristic error:(NSError *)error {
    if (error) [self fail:[NSString stringWithFormat:@"GATT FD01 write: %@", error.localizedDescription]];
}

- (void)stop {
    self.stopped = YES;
    self.device.delegate = nil;
    self.central.delegate = nil;
    if (self.device) [self.central cancelPeripheralConnection:self.device];
}
@end

void *dial_gatt_open(uintptr_t handle, char *err, size_t size) {
    @autoreleasepool {
        DialGATT *gatt = [DialGATT new];
        gatt.handle = handle;
        gatt.phase = @"waiting for Bluetooth state";
        gatt.queue = dispatch_queue_create("d100h.gatt", DISPATCH_QUEUE_SERIAL);
        gatt.ready = dispatch_semaphore_create(0);
        dispatch_sync(gatt.queue, ^{
            gatt.central = [[CBCentralManager alloc] initWithDelegate:gatt queue:gatt.queue options:nil];
        });
        long timeout = dispatch_semaphore_wait(gatt.ready, dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC));
        __block BOOL opened;
        dispatch_sync(gatt.queue, ^{
            opened = !timeout && gatt.opened;
            if (!opened) {
                NSString *message = gatt.failure ?: [NSString stringWithFormat:
                    @"CoreBluetooth timed out %@ (state %ld, authorization %ld)", gatt.phase,
                    (long)gatt.central.state, (long)CBCentralManager.authorization];
                snprintf(err, size, "%s", message.UTF8String);
                [gatt stop];
            }
        });
        return opened ? (__bridge_retained void *)gatt : NULL;
    }
}

int dial_gatt_send(void *opaque, const unsigned char *frame, char *err, size_t size) {
    @autoreleasepool {
        DialGATT *gatt = (__bridge DialGATT *)opaque;
        NSData *data = [NSData dataWithBytes:frame length:20];
        __block int result = 0;
        dispatch_sync(gatt.queue, ^{
            CBCharacteristicWriteType type = (gatt.write.properties & CBCharacteristicPropertyWrite)
                ? CBCharacteristicWriteWithResponse : CBCharacteristicWriteWithoutResponse;
            if (gatt.device.state != CBPeripheralStateConnected ||
                (type == CBCharacteristicWriteWithoutResponse && !gatt.device.canSendWriteWithoutResponse)) {
                snprintf(err, size, "GATT FD01 cannot accept a write");
                result = -1;
            } else {
                [gatt.device writeValue:data forCharacteristic:gatt.write type:type];
            }
        });
        return result;
    }
}

void dial_gatt_close(void *opaque) {
    @autoreleasepool {
        DialGATT *gatt = (__bridge_transfer DialGATT *)opaque;
        dispatch_sync(gatt.queue, ^{ [gatt stop]; });
    }
}

//go:build production || dev

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>

static void requestProfileWindow(const char *lockID) {
    @autoreleasepool {
        // Wails listens on the profile's single-instance ID and expects a JSON object.
        [[NSDistributedNotificationCenter defaultCenter]
            postNotificationName:[NSString stringWithUTF8String:lockID]
            object:@"{}"
            userInfo:nil
            deliverImmediately:YES];
    }
}
*/
import "C"

import "unsafe"

func requestProfileWindow(lockID string) {
	id := C.CString(lockID)
	defer C.free(unsafe.Pointer(id))
	C.requestProfileWindow(id)
}

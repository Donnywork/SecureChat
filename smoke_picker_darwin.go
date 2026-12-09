//go:build production && smoke && darwin

package main

/*
#cgo CFLAGS: -x objective-c -fblocks
#import <AppKit/AppKit.h>
#include <stdatomic.h>
static atomic_bool sawPicker;

// Only act on a visible save panel or folder chooser belonging to this test process.
static void cancelPickerWhenVisible(bool folder, int attempts) {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 50 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        for (NSWindow *window in NSApp.windows) {
            NSWindow *sheet = [window isKindOfClass:NSSavePanel.class] ? window : window.attachedSheet;
            if (![sheet isKindOfClass:NSSavePanel.class] || !sheet.visible) continue;
            if ([sheet isKindOfClass:NSOpenPanel.class] != folder) continue;
            if (folder) {
                NSOpenPanel *open = (NSOpenPanel *)sheet;
                if (!open.canChooseDirectories || open.canChooseFiles) continue;
            }
            atomic_store(&sawPicker, true);
            [(NSSavePanel *)sheet cancel:nil];
            return;
        }
        if (attempts > 1) cancelPickerWhenVisible(folder, attempts - 1);
    });
}
static void watchPicker(bool folder) {
    atomic_store(&sawPicker, false);
    cancelPickerWhenVisible(folder, 90);
}
static bool observedPicker(void) { return atomic_load(&sawPicker); }
*/
import "C"

import (
	"context"
	"errors"
	"fmt"

	rt "github.com/wailsapp/wails/v2/pkg/runtime"
)

func init() {
	cancelSmokeFolder = func(ctx context.Context, opts rt.OpenDialogOptions) (string, error) {
		C.watchPicker(true)
		path, err := rt.OpenDirectoryDialog(ctx, opts)
		if !C.observedPicker() {
			return "", errors.New("macOS folder browser did not appear")
		}
		fmt.Println("Native macOS folder browser appeared and was cancelled")
		return path, err
	}
	cancelSmokeBackup = func(ctx context.Context, opts rt.SaveDialogOptions) (string, error) {
		C.watchPicker(false)
		path, err := rt.SaveFileDialog(ctx, opts)
		if !C.observedPicker() {
			return "", errors.New("macOS backup save dialog did not appear")
		}
		fmt.Println("Native macOS backup save dialog appeared and was cancelled")
		return path, err
	}
}

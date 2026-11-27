//go:build production && smoke && darwin

package main

/*
#cgo CFLAGS: -x objective-c -fblocks
#import <AppKit/AppKit.h>
#include <stdatomic.h>
static atomic_bool sawFolderBrowser;

// Only act on a visible folder chooser belonging to this test process.
static void cancelFolderWhenVisible(int attempts) {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 50 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        for (NSWindow *window in NSApp.windows) {
            NSWindow *sheet = [window isKindOfClass:NSOpenPanel.class] ? window : window.attachedSheet;
            if (![sheet isKindOfClass:NSOpenPanel.class] || !sheet.visible) continue;
            NSOpenPanel *panel = (NSOpenPanel *)sheet;
            if (panel.canChooseDirectories && !panel.canChooseFiles) {
                atomic_store(&sawFolderBrowser, true);
                [panel cancel:nil];
                return;
            }
        }
        if (attempts > 1) cancelFolderWhenVisible(attempts - 1);
    });
}
static bool observedFolderBrowser(void) { return atomic_load(&sawFolderBrowser); }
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
		C.cancelFolderWhenVisible(90)
		path, err := rt.OpenDirectoryDialog(ctx, opts)
		if !C.observedFolderBrowser() {
			return "", errors.New("macOS folder browser did not appear")
		}
		fmt.Println("Native macOS folder browser appeared and was cancelled")
		return path, err
	}
}

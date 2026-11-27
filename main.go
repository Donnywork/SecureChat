//go:build production || dev

package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var embedded embed.FS

// Set only by the desktop smoke-test build tag.
var smokeSetup func(*Desktop, *options.App) func()

func main() {
	name := flag.String("profile", "", "open a named local profile, e.g. --profile alice")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	root, err := os.UserConfigDir()
	if err != nil {
		panic("user profile unavailable")
	}
	assets, err := fs.Sub(embedded, "frontend/dist")
	if err != nil {
		panic(err)
	}
	dataRoot := filepath.Join(root, "SecureChat")
	p, err := resolveProfile(dataRoot, *name)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	d := &Desktop{path: filepath.Join(p.dir, "vault"), dataRoot: dataRoot}
	app := &options.App{
		Title: p.title, Width: 1180, Height: 780, MinWidth: 720, MinHeight: 530,
		AssetServer: &assetserver.Options{Assets: assets}, OnStartup: d.start,
		OnShutdown: func(context.Context) { d.Cancel(); d.mu.Lock(); defer d.mu.Unlock(); d.closeSession() },
		Bind:       []interface{}{d},
		// WebView2 supplies native file objects to its DOM drop handler. GTK and
		// AppKit receive their drops on the native window instead.
		DragAndDrop:        &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: runtime.GOOS != "windows"},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: p.lockID}, Mac: &mac.Options{ContentProtection: true},
	}
	if *name != "" {
		app.Windows = &windows.Options{WebviewUserDataPath: filepath.Join(p.dir, "webview")}
	}
	if smokeSetup != nil {
		defer smokeSetup(d, app)()
	}
	err = wails.Run(app)
	if err != nil {
		println("Secure Chat could not start")
		os.Exit(1)
	}
}

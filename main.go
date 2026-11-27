//go:build production || dev

package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"securechat/internal/profilelock"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	rt "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var embedded embed.FS

// Set only by the desktop smoke-test build tag.
var smokeSetup func(*Desktop, *options.App) func()

func main() {
	name, forward, err := launchArgs(os.Args[1:], wailsDevFlags, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Args = append(os.Args[:1], forward...)
	root, err := os.UserConfigDir()
	if err != nil {
		panic("user profile unavailable")
	}
	assets, err := fs.Sub(embedded, "frontend/dist")
	if err != nil {
		panic(err)
	}
	dataRoot := filepath.Join(root, "SecureChat")
	p, err := resolveProfile(dataRoot, name)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		panic("home directory unavailable")
	}
	d := &Desktop{path: filepath.Join(p.dir, "vault"), dataRoot: dataRoot, exchangeDir: filepath.Join(home, "Secure Chat Exports"), pickFolder: rt.OpenDirectoryDialog, pickFiles: rt.OpenMultipleFilesDialog, saveMessages: rt.SaveFileDialog}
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
	if name != "" {
		app.Windows = &windows.Options{WebviewUserDataPath: filepath.Join(p.dir, "webview")}
	}
	if smokeSetup != nil {
		defer smokeSetup(d, app)()
	}
	lock, err := profilelock.Acquire(filepath.Dir(d.path))
	if errors.Is(err, profilelock.ErrInUse) {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not lock the profile:", err)
		os.Exit(1)
	}
	defer lock.Close()
	err = wails.Run(app)
	if err != nil {
		println("Secure Chat could not start")
		os.Exit(1)
	}
}

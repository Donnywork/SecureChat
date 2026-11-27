//go:build production && smoke

package main

import (
	"context"
	_ "embed"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	rt "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed tests/desktop-smoke.js
var desktopSmoke string

// Exercise the embedded assets, Wails bindings and actual native WebView in
// an isolated profile. This code is excluded from the distributed executable.
func init() {
	smokeSetup = func(d *Desktop, app *options.App) func() {
		root, err := os.MkdirTemp("", "securechat-smoke-")
		if err != nil {
			panic(err)
		}
		d.path = filepath.Join(root, "vault")
		d.dataRoot = root
		peer := &Desktop{path: filepath.Join(root, "peer")}
		if err := peer.Open("Smoke peer", "smoke password", "smoke password", true); err != nil {
			panic(err)
		}
		identity := pem.EncodeToMemory(&pem.Block{Type: "PQ IDENTITY", Bytes: peer.session.Bundle})
		peer.closeSession()
		app.SingleInstanceLock = nil
		passed := false
		timer := time.AfterFunc(45*time.Second, func() { fmt.Fprintln(os.Stderr, "Desktop smoke timed out"); os.RemoveAll(root); os.Exit(1) })
		app.OnDomReady = func(ctx context.Context) {
			rt.EventsOnce(ctx, "smoke-result", func(data ...interface{}) {
				passed = len(data) == 1 && data[0] == "ok"
				fmt.Println("Native WebView lifecycle and composer export:", data)
				rt.Quit(ctx)
			})
			rt.WindowExecJS(ctx, "("+desktopSmoke+")("+strconv.Quote(string(identity))+")")
		}
		return func() {
			timer.Stop()
			os.RemoveAll(root)
			if !passed {
				os.Exit(1)
			}
		}
	}
}

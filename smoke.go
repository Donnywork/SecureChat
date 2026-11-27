//go:build production && smoke

package main

import (
	"bytes"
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
	"securechat/internal/chat"
)

//go:embed tests/desktop-smoke.js
var desktopSmoke string

// macOS exercises the real AppKit sheet on the first Browse action.
var cancelSmokeFolder = func(context.Context, rt.OpenDialogOptions) (string, error) { return "", nil }

// Exercise the embedded assets, Wails bindings and actual native WebView in
// an isolated profile. This code is excluded from the distributed executable.
func init() {
	smokeSetup = func(d *Desktop, app *options.App) func() {
		root, err := os.MkdirTemp("", "securechat-smoke-")
		if err != nil {
			panic(err)
		}
		d.dataRoot = filepath.Join(root, "profile")
		d.path = filepath.Join(d.dataRoot, "vault")
		d.exchangeDir = filepath.Join(root, "exchange")
		chosen := filepath.Join(root, "chosen folder")
		if err := os.Mkdir(chosen, 0700); err != nil {
			panic(err)
		}
		picks := 0
		d.pickFolder = func(ctx context.Context, opts rt.OpenDialogOptions) (string, error) {
			picks++
			if picks == 1 {
				return cancelSmokeFolder(ctx, opts)
			}
			return chosen, nil
		}
		var inputFiles []string
		for _, name := range []string{"first.pqmsg", "second.pqmsg"} {
			path := filepath.Join(root, name)
			if err := os.WriteFile(path, []byte(name), 0600); err != nil {
				panic(err)
			}
			inputFiles = append(inputFiles, path)
		}
		d.pickFiles = func(context.Context, rt.OpenDialogOptions) ([]string, error) { return inputFiles, nil }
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
				if passed {
					err := d.with(func(c *chat.Chat) error {
						entries, err := os.ReadDir(chosen)
						if err != nil || len(entries) != 1 {
							return fmt.Errorf("expected one identity file in the exchange folder")
						}
						bundle, err := os.ReadFile(filepath.Join(chosen, entries[0].Name()))
						if err != nil || !bytes.Equal(bundle, c.Bundle) {
							return fmt.Errorf("public identity export differs from signed bundle")
						}
						_, contact, err := chat.InspectIdentity(bundle)
						if err != nil || contact.ID != c.Self.ID {
							return fmt.Errorf("exported identity did not verify")
						}
						return nil
					})
					if err != nil {
						passed = false
						data = []interface{}{err.Error()}
					}
				}
				fmt.Println("Native WebView lifecycle, public identity file and composer export:", data)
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

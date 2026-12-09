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

// macOS exercises the real AppKit sheets on the first location choices.
var cancelSmokeFolder = func(context.Context, rt.OpenDialogOptions) (string, error) { return "", nil }
var cancelSmokeBackup = func(context.Context, rt.SaveDialogOptions) (string, error) { return "", nil }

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
		bundlePath := filepath.Join(root, "roundtrip.pqbatch")
		backupPath := filepath.Join(root, "smoke.pqbackup")
		saveCount, backupChoices := 0, 0
		d.saveDialog = func(ctx context.Context, opts rt.SaveDialogOptions) (string, error) {
			if filepath.Ext(opts.DefaultFilename) == ".pqbackup" {
				backupChoices++
				if backupChoices == 1 {
					return cancelSmokeBackup(ctx, opts)
				}
				return backupPath, nil
			}
			saveCount++
			if filepath.Ext(opts.DefaultFilename) != ".pqbatch" {
				return "", fmt.Errorf("expected multi-message file")
			}
			if saveCount == 1 {
				return "", nil
			}
			return bundlePath, nil
		}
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
						if saveCount != 2 {
							return fmt.Errorf("expected one cancelled and one successful batch save, got %d", saveCount)
						}
						backup, err := os.Open(backupPath)
						if err != nil {
							return err
						}
						defer backup.Close()
						summary, err := chat.Restore(d.ctx, filepath.Join(root, "restored"), "smoke password", backup, nil)
						if err != nil || summary.Messages != 3 || summary.Drafts != 1 {
							return fmt.Errorf("backup did not restore three messages and one draft: %v", err)
						}
						report := peer.importBatch([]string{bundlePath})
						if len(peer.pending) != 1 || len(peer.pending[0].blobs) != 2 {
							return fmt.Errorf("expected one identity review for both messages: %v", report)
						}
						if err := peer.Decide(peer.pending[0].Token, true); err != nil {
							return err
						}
						messages, err := peer.session.Messages(contact.ID)
						if err != nil || len(messages) != 2 || messages[0].Text != "first message" || messages[1].Text != "second message" || len(messages[0].Files) != 2 || len(messages[1].Files) != 0 {
							return fmt.Errorf("two separate messages and their attachments did not reach the peer: %v", err)
						}
						for _, file := range messages[0].Files {
							var data bytes.Buffer
							if err := peer.session.Vault.ReadBlob(file.Blob, &data); err != nil || data.String() != file.Name {
								return fmt.Errorf("attachment changed in transit")
							}
						}
						return nil
					})
					if err != nil {
						passed = false
						data = []interface{}{err.Error()}
					}
				}
				fmt.Println("Native WebView lifecycle, paste import, message selection, and backup:", data)
				rt.Quit(ctx)
			})
			rt.WindowExecJS(ctx, "("+desktopSmoke+")("+strconv.Quote(string(identity))+")")
		}
		return func() {
			timer.Stop()
			peer.closeSession()
			os.RemoveAll(root)
			if !passed {
				os.Exit(1)
			}
		}
	}
}

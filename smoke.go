//go:build production && smoke

package main

import (
	"bytes"
	_ "embed"
	"encoding/pem"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"securechat/internal/chat"
)

//go:embed tests/desktop-smoke.js
var desktopSmoke string

// macOS exercises the real AppKit sheets on the first location choices.
var setSmokeDark func(bool)
var cancelSmokeFolder = func(string, string) (string, error) { return "", nil }
var cancelSmokeBackup = func(string, string) (string, error) { return "", nil }

// Exercise the embedded assets, Wails bindings and actual native WebView in
// an isolated profile. This code is excluded from the distributed executable.
func init() {
	smokeSetup = func(d *Desktop, app *application.Options, profile *launchProfile) func() {
		if root := os.Getenv("SECURECHAT_SMOKE_WINDOW_ROOT"); root != "" {
			return smokeSecondaryWindow(root, d, app, profile)
		}
		root, err := os.MkdirTemp("", "securechat-smoke-")
		if err != nil {
			panic(err)
		}
		d.dataRoot = filepath.Join(root, "profile")
		d.path = filepath.Join(d.dataRoot, "vault")
		profile.dir = d.dataRoot
		if err := os.Setenv("SECURECHAT_SMOKE_WINDOW_ROOT", root); err != nil {
			panic(err)
		}
		d.exchangeDir = filepath.Join(root, "exchange")
		chosen := filepath.Join(root, "chosen folder")
		if err := os.Mkdir(chosen, 0700); err != nil {
			panic(err)
		}
		picks := 0
		d.pickFolder = func(title, directory string) (string, error) {
			picks++
			if picks == 1 {
				return cancelSmokeFolder(title, directory)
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
		thumbPath := filepath.Join(root, "diagram.png")
		var thumb bytes.Buffer
		if err := png.Encode(&thumb, image.NewRGBA(image.Rect(0, 0, 320, 180))); err != nil {
			panic(err)
		}
		if err := os.WriteFile(thumbPath, thumb.Bytes(), 0600); err != nil {
			panic(err)
		}
		releasePicker := make(chan struct{})
		filePicks := 0
		d.pickFiles = func(string) ([]string, error) {
			filePicks++
			if filePicks == 2 {
				// Hold an action open so the lock test doesn't depend on CPU speed.
				<-releasePicker
			}

			if filePicks == 1 {
				return inputFiles, nil
			}
			// Before the backup, simulate losing the cached export file for
			// the last text-only message in this temporary smoke vault.
			if filePicks == 3 {
				err := d.with(func(c *chat.Chat) error {
					rows, err := c.Vault.DB.Query("SELECT envelope FROM messages WHERE sender=? ORDER BY created DESC,id DESC LIMIT 1", c.Self.ID)
					if err != nil || len(rows) != 1 {
						return fmt.Errorf("missing smoke message: %v", err)
					}
					return os.Rename(filepath.Join(c.Vault.Dir, "files", string(rows[0][0])), filepath.Join(root, "missing-export"))
				})
				if err != nil {
					return nil, err
				}
			}
			return []string{thumbPath}, nil
		}
		peer := &Desktop{path: filepath.Join(root, "peer")}
		if err := peer.Open("Smoke peer", "smoke password", "smoke password", true); err != nil {
			panic(err)
		}
		identity := pem.EncodeToMemory(&pem.Block{Type: "PQ IDENTITY", Bytes: peer.session.Bundle})
		peer.closeSession()
		d.pickVaultFile = func() (string, error) { return filepath.Join(peer.path, "bootstrap"), nil }
		bundlePath := filepath.Join(root, "roundtrip.pqbatch")
		backupPath := filepath.Join(root, "smoke.pqbackup")
		saveCount, backupChoices := 0, 0
		d.saveDialog = func(title, filename string) (string, error) {
			if filepath.Ext(filename) == ".pqbackup" {
				backupChoices++
				if backupChoices == 1 {
					return cancelSmokeBackup(title, filename)
				}
				return backupPath, nil
			}
			saveCount++
			if filepath.Ext(filename) != ".pqbatch" {
				return "", fmt.Errorf("expected multi-message file")
			}
			if saveCount == 1 {
				return "", nil
			}
			return bundlePath, nil
		}
		app.SingleInstance.UniqueID = "org.securechat.smoke." + filepath.Base(root) + "." + profile.lockID
		timer := time.AfterFunc(90*time.Second, func() { fmt.Fprintln(os.Stderr, "Desktop smoke timed out"); os.RemoveAll(root); os.Exit(1) })
		cleanup := func() {
			timer.Stop()
			d.Lock()
			peer.closeSession()
			os.RemoveAll(root)
		}
		smokeReady = func(win *application.WebviewWindow) {
			runtime := application.Get()
			runtime.Event.OnMultiple("smoke-drop", func(*application.CustomEvent) {
				d.importPaths([]string{thumbPath})
			}, 2)
			runtime.Event.OnMultiple("smoke-disconnect", func(*application.CustomEvent) {
				if err := os.Rename(filepath.Join(d.path, "files"), filepath.Join(root, "offline")); err != nil {
					panic(err)
				}
				runtime.Event.Emit("smoke-offline")
			}, 1)
			runtime.Event.OnMultiple("smoke-release-picker", func(*application.CustomEvent) {
				close(releasePicker)
			}, 1)
			if setSmokeDark != nil {
				runtime.Event.On("smoke-appearance", func(event *application.CustomEvent) {
					setSmokeDark(event.Data == "dark")
				})
			}
			runtime.Event.OnMultiple("smoke-result", func(event *application.CustomEvent) {
				data := event.Data
				passed := data == "ok"
				if passed {
					err := d.read(func(c *chat.Chat) error {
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
						if err := peer.Open("", "smoke password", "", false); err != nil {
							return err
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
						data = err.Error()
					}
				}
				fmt.Println("Native WebView lifecycle, appearance, message selection, vault opening and backup restore:", data)
				// AppKit can terminate the process from Quit without returning to Go.
				cleanup()
				if !passed {
					os.Exit(1)
				}
				runtime.Quit()
			}, 1)
			// Each child reports after unlocking and checking the identity in its WebView.
			go func() {
				for _, action := range []string{"restore", "open"} {
					for {
						result, err := os.ReadFile(filepath.Join(root, action+".result"))
						if err == nil && len(result) > 0 {
							d.emit("smoke-window", action+" "+string(result))
							break
						}
						if err != nil && !os.IsNotExist(err) {
							return
						}
						select {
						case <-d.ctx.Done():
							return
						case <-time.After(50 * time.Millisecond):
						}
					}
				}
			}()
			win.ExecJS("(" + desktopSmoke + ")(" + strconv.Quote(string(identity)) + "," + strconv.FormatBool(setSmokeDark != nil) + ")")
		}
		return cleanup
	}
}

//go:embed tests/desktop-window-smoke.js
var windowSmoke string

func smokeSecondaryWindow(root string, d *Desktop, app *application.Options, profile *launchProfile) func() {
	app.SingleInstance.UniqueID = "org.securechat.smoke." + filepath.Base(root) + "." + profile.lockID
	d.dataRoot = filepath.Join(root, "profile")
	action := "open"
	if d.startRestore {
		action = "restore"
		// Keep discovery, the process lock and WebView data inside the smoke fixture.
		target, err := resolveProfile(d.dataRoot, "smoke-recovered")
		if err != nil || target.lockID != profile.lockID {
			panic("unexpected restore target")
		}
		*profile = target
		d.path = target.vault
		d.pickFile = func(string) (string, error) { return filepath.Join(root, "smoke.pqbackup"), nil }
	} else if profile.vault != filepath.Join(root, "peer") {
		// The native picker may resolve a /var or /tmp volume alias.
		want, err := os.Stat(filepath.Join(root, "peer"))
		got, statErr := os.Stat(profile.vault)
		if err != nil || statErr != nil || !os.SameFile(want, got) {
			panic("unexpected chosen vault")
		}
	}
	app.Windows.WebviewUserDataPath = filepath.Join(root, action+"-webview")
	smokeReady = func(win *application.WebviewWindow) {
		runtime := application.Get()
		runtime.Event.OnMultiple("smoke-window-result", func(event *application.CustomEvent) {
			result := []byte(fmt.Sprint(event.Data))
			if err := os.WriteFile(filepath.Join(root, action+".result"), result, 0600); err != nil {
				panic(err)
			}
			runtime.Quit()
		}, 1)
		win.ExecJS("(" + windowSmoke + ")(" + strconv.Quote(action) + ")")
	}
	return func() {}
}

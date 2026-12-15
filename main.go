//go:build production || dev

package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"securechat/internal/profilelock"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var embedded embed.FS

// Set only by the desktop smoke-test build tag.
var smokeSetup func(*Desktop, *application.Options, *launchProfile) func()

var smokeReady func(*application.WebviewWindow)

func openFolder(title, directory string) (string, error) {
	app := application.Get()
	win, _ := app.Window.GetByName("main")
	return app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Window: win, Title: title, Directory: directory, CanChooseDirectories: true, CanCreateDirectories: true,
	}).PromptForSingleSelection()
}

func saveFile(title, filename string) (string, error) {
	app := application.Get()
	win, _ := app.Window.GetByName("main")
	return app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Window: win, Title: title, Filename: filename, CanCreateDirectories: true,
	}).PromptForSingleSelection()
}

func confirmReplace(path string, file os.FileInfo) bool {
	app := application.Get()
	win, _ := app.Window.GetByName("main")
	dialog := app.Dialog.Question().AttachToWindow(win).SetTitle("Replace existing file?").
		SetMessage(fmt.Sprintf("%s\n\n%d bytes, last modified %s\n\nReplacing this file will erase its current contents.",
			path, file.Size(), file.ModTime().Local().Format("2006-01-02 15:04:05 MST")))
	answer := make(chan bool, 1)
	dialog.AddButton("Replace").OnClick(func() { answer <- true })
	dialog.AddButton("Cancel").SetAsCancel().SetAsDefault().OnClick(func() { answer <- false })
	dialog.Show()
	select {
	case ok := <-answer:
		return ok
	case <-app.Context().Done():
		return false
	}
}

func launchDesktop(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func main() {
	args, err := launchArgs(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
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
	p, err := resolveProfile(dataRoot, args.profile)
	if args.vaultFile != "" {
		p, err = profileForVault(dataRoot, args.vaultFile)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		panic("home directory unavailable")
	}
	d := &Desktop{
		path: p.vault, dataRoot: dataRoot, startRestore: args.restore,
		launchWindow: launchDesktop,
		exchangeDir:  filepath.Join(home, "Secure Chat Exports"),
		pickFolder:   openFolder, saveDialog: saveFile,
		confirmReplace: confirmReplace, portable: p.dir == p.vault,
	}
	openFiles := func(title, directory string) *application.OpenFileDialogStruct {
		app := application.Get()
		win, _ := app.Window.GetByName("main")
		return app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
			Window: win, Title: title, Directory: directory, CanChooseFiles: true,
		})
	}
	d.pickFiles = func(title string) ([]string, error) { return openFiles(title, "").PromptForMultipleSelection() }
	d.pickFile = func(title string) (string, error) { return openFiles(title, "").PromptForSingleSelection() }
	d.pickVaultFile = func() (string, error) {
		return openFiles("Open another vault — choose its bootstrap file", d.dataRoot).PromptForSingleSelection()
	}
	opts := application.Options{
		Name:       "Secure Chat",
		Assets:     application.AssetOptions{Handler: application.BundledAssetFileServer(assets), DisableLogging: true},
		Services:   []application.Service{application.NewService(d)},
		OnShutdown: func() { d.Cancel(); d.mu.Lock(); defer d.mu.Unlock(); d.closeSession() },
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: p.lockID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win, ok := application.Get().Window.GetByName("main"); ok {
					win.UnMinimise()
					win.Show()
					win.Focus()
				}
			},
		},
	}
	if p.dir == p.vault {
		// Keep the WebView's data outside a portable vault.
		opts.Windows.WebviewUserDataPath = filepath.Join(dataRoot, "webviews", p.lockID)
	} else if p.dir != dataRoot {
		opts.Windows.WebviewUserDataPath = filepath.Join(p.dir, "webview")
	}
	if smokeSetup != nil {
		defer smokeSetup(d, &opts, &p)()
	}
	if err := os.MkdirAll(d.dataRoot, 0700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	lock, err := profilelock.Acquire(p.dir)
	if errors.Is(err, profilelock.ErrInUse) {
		requestProfileWindow(p.lockID)
		fmt.Fprintf(os.Stderr, "%s is already open. Switch to its existing window.\n", p.title)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not lock the profile:", err)
		os.Exit(1)
	}
	defer lock.Close()
	app := application.New(opts)
	d.emit = app.Event.Emit
	d.copyText = app.Clipboard.SetText
	d.start(app.Context())
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: p.title, URL: "/",
		Width: 1180, Height: 780, MinWidth: 720, MinHeight: 530,
		EnableFileDrop: true, ContentProtectionEnabled: true,
	})
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		d.importPaths(e.Context().DroppedFiles())
	})
	if smokeReady != nil {
		win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { smokeReady(win) })
	}
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Secure Chat could not start:", err)
		os.Exit(1)
	}
}

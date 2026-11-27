//go:build dev

package main

func init() {
	wailsDevFlags = []string{"assetdir", "devserver", "frontenddevserverurl", "loglevel"}
}

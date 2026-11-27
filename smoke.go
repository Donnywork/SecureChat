//go:build production && smoke

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	rt "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Exercise the embedded assets, Wails bindings and actual native WebView in
// an isolated profile. This code is excluded from the distributed executable.
func init() {
	smokeSetup = func(d *Desktop, app *options.App) func() {
		root, err := os.MkdirTemp("", "securechat-smoke-")
		if err != nil {
			panic(err)
		}
		d.path = filepath.Join(root, "vault")
		app.SingleInstanceLock = nil
		passed := false
		timer := time.AfterFunc(45*time.Second, func() { fmt.Fprintln(os.Stderr, "Desktop smoke timed out"); os.RemoveAll(root); os.Exit(1) })
		app.OnDomReady = func(ctx context.Context) {
			rt.EventsOnce(ctx, "smoke-result", func(data ...interface{}) {
				passed = len(data) == 1 && data[0] == "ok"
				fmt.Println("Native WebView onboarding, unlock, identity view and lock:", data)
				rt.Quit(ctx)
			})
			rt.WindowExecJS(ctx, `(async()=>{
 const until=(f)=>new Promise((ok,fail)=>{if(f()){ok();return}const observer=new MutationObserver(()=>{if(f()){observer.disconnect();clearTimeout(timer);ok()}});const timer=setTimeout(()=>{observer.disconnect();fail(Error('missing UI: '+document.body.innerText.slice(0,180)))},5000);observer.observe(document.body,{childList:true,subtree:true,characterData:true})});
 const has=(s)=>document.body.innerText.includes(s);const click=s=>[...document.querySelectorAll('button')].find(x=>x.textContent===s).click();
 try{await until(()=>has('Create your vault'));await window.go.main.Desktop.Open('Synthetic smoke identity','smoke password','smoke password',true);window.runtime.EventsEmit('imports','');await until(()=>has('Start a conversation'));click('My identity');await until(()=>has('Signing key'));click('Close');await window.go.main.Desktop.Lock();await until(()=>has('Welcome back'));await window.go.main.Desktop.Open('','smoke password','',false);window.runtime.EventsEmit('imports','');await until(()=>has('Start a conversation'));window.runtime.EventsEmit('smoke-result','ok')}catch(e){window.runtime.EventsEmit('smoke-result',String(e))}})()`)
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

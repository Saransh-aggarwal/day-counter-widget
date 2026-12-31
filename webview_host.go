//go:build windows

package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/wailsapp/go-webview2/pkg/edge"
)

//go:embed ui/index.html
var embeddedUIHTML string

type hostIncomingMessage struct {
	Type    string    `json:"type"`
	State   *AppState `json:"state,omitempty"`
	Width   int32     `json:"width,omitempty"`
	Height  int32     `json:"height,omitempty"`
	Enabled *bool     `json:"enabled,omitempty"`
}

func webViewDataPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "DayCounterWidget", "WebView2")
}

func newWebViewHost(hwnd uintptr, onMessage func(msg hostIncomingMessage)) *edge.Chromium {
	wv := edge.NewChromium()
	wv.DataPath = webViewDataPath()
	wv.AdditionalBrowserArgs = []string{
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-translate",
		"--disable-default-apps",
		"--no-first-run",
		"--js-flags=--max-old-space-size=32",
	}

	wv.MessageCallback = func(raw string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		var msg hostIncomingMessage
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			return
		}
		if onMessage != nil {
			onMessage(msg)
		}
	}

	wv.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if settings, err := wv.GetSettings(); err == nil && settings != nil {
			_ = settings.PutAreDefaultContextMenusEnabled(false)
			_ = settings.PutAreDevToolsEnabled(false)
			_ = settings.PutIsStatusBarEnabled(false)
			_ = settings.PutIsZoomControlEnabled(false)
			_ = settings.PutIsPinchZoomEnabled(false)
			_ = settings.PutIsSwipeNavigationEnabled(false)
			_ = settings.PutAreBrowserAcceleratorKeysEnabled(false)
			_ = settings.PutIsBuiltInErrorPageEnabled(false)
		}
		trimWorkingSet()
	}

	wv.SetErrorCallback(func(err error) {
		if err != nil {
			logAndShowError("WebView2 Error", err.Error())
		}
	})

	if !wv.Embed(hwnd) {
		return nil
	}

	wv.SetBackgroundColour(0, 0, 0, 0)
	wv.Resize()
	_ = wv.Show()
	wv.NavigateToString(embeddedUIHTML)
	return wv
}

func pushToJS(wv *edge.Chromium, payload any) {
	if wv == nil {
		return
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	wv.Eval("if (window.__onHostMessage) { window.__onHostMessage(" + string(b) + "); }")
}

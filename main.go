//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

const (
	windowClassName = "DayCounterWidgetClass"
	singleMutexName = `Local\DayCounterWidget_SingleInstance_v1`
)

type appController struct {
	hwnd             uintptr
	wv               *edge.Chromium
	tray             *trayManager
	statePath        string
	state            AppState
	startupEnabled   bool
	taskbarCreatedId uint32
	currentWidth     int32
	currentHeight    int32
	dpi              uint32
	lastOpacityZero  bool
}

var app *appController

func stateFilePath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "DayCounterWidget", "state.json")
}

func (a *appController) save() {
	_ = SaveStateAtomic(a.statePath, a.state)
}

func (a *appController) defaultPosition(w, h int32) (int32, int32) {
	wa := getPrimaryWorkArea()
	margin := scaleDPI(24, a.dpi)
	x := wa.right - w - margin
	y := wa.top + margin
	return ClampWindowRect(x, y, w, h, wa.left, wa.top, wa.right, wa.bottom)
}

func (a *appController) clampAndMove(x, y, w, h int32) {
	wa := getWorkAreaForWindow(a.hwnd)
	cx, cy := ClampWindowRect(x, y, w, h, wa.left, wa.top, wa.right, wa.bottom)
	procSetWindowPos.Call(a.hwnd, hwndBottom, uintptr(cx), uintptr(cy), uintptr(w), uintptr(h), swpNoActivate)
	a.currentWidth = w
	a.currentHeight = h
	if a.wv != nil {
		a.wv.Resize()
	}
}

func (a *appController) pushBackgroundLuminance() {
	lum := sampleBackgroundLuminance(a.hwnd)
	if lum < 0 {
		return
	}
	isLight := a.state.AutoContrast && a.state.Opacity < 55 && lum > 0.52
	setImmersiveDarkMode(a.hwnd, !isLight)
	pushToJS(a.wv, map[string]any{
		"type": "bgLuminance",
		"lum":  lum,
	})
}

func (a *appController) syncBackdropIfNeeded(opacity, frost int) {
	isZero := opacity <= 0 && frost <= 0
	if isZero != a.lastOpacityZero {
		a.lastOpacityZero = isZero
		applyAcrylicEffects(a.hwnd, opacity, frost)
	}
}

func (a *appController) handleResetPosition() {
	x, y := a.defaultPosition(a.currentWidth, a.currentHeight)
	a.state.Pos = WindowPos{X: x, Y: y, HasPos: true}
	procSetWindowPos.Call(a.hwnd, hwndBottom, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoActivate)
	a.save()
	a.pushBackgroundLuminance()
}

func (a *appController) pushFlags() {
	pushToJS(a.wv, map[string]any{
		"type":      "syncFlags",
		"spotlight": a.state.Spotlight,
		"locked":    a.state.Locked,
		"startup":   a.startupEnabled,
	})
}

func (a *appController) handleJSMessage(msg hostIncomingMessage) {
	switch msg.Type {
	case "ready":
		if enabled, err := IsStartupEnabled(); err == nil {
			a.startupEnabled = enabled
		}
		pushToJS(a.wv, map[string]any{
			"type":    "init",
			"state":   a.state,
			"startup": a.startupEnabled,
		})
		a.pushBackgroundLuminance()
	case "saveState":
		if msg.State != nil {
			msg.State.Initialized = a.state.Initialized
			msg.State.Pos = a.state.Pos
			NormalizeState(msg.State, time.Now())
			a.state = *msg.State
			a.syncBackdropIfNeeded(a.state.Opacity, a.state.GlassFrost)
			a.save()
		}
	case "drag":
		if !a.state.Locked {
			startWindowDrag(a.hwnd)
		}
	case "resize":
		if msg.Width > 0 && msg.Height > 0 {
			w := scaleDPI(msg.Width, a.dpi)
			h := scaleDPI(msg.Height, a.dpi)
			if w != a.currentWidth || h != a.currentHeight {
				r := getWindowRect(a.hwnd)
				a.clampAndMove(r.left, r.top, w, h)
			}
		}
	case "setLocked":
		if msg.Enabled != nil {
			a.state.Locked = *msg.Enabled
			a.save()
		}
	case "setStartup":
		if msg.Enabled != nil {
			if err := SetStartupEnabled(*msg.Enabled); err == nil {
				a.startupEnabled = *msg.Enabled
			} else {
				if enabled, err2 := IsStartupEnabled(); err2 == nil {
					a.startupEnabled = enabled
				}
				a.pushFlags()
			}
		}
	}
}

func (a *appController) handleTrayCommand(cmd int) {
	switch cmd {
	case menuCmdResetPos:
		a.handleResetPosition()
	case menuCmdSpotlight:
		a.state.Spotlight = !a.state.Spotlight
		a.save()
		a.pushFlags()
	case menuCmdLockPos:
		a.state.Locked = !a.state.Locked
		a.save()
		a.pushFlags()
	case menuCmdStartup:
		next := !a.startupEnabled
		if err := SetStartupEnabled(next); err == nil {
			a.startupEnabled = next
		}
		a.pushFlags()
	case menuCmdQuit:
		procDestroyWindow.Call(a.hwnd)
	}
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if app != nil && app.taskbarCreatedId != 0 && message == app.taskbarCreatedId {
		attachToDesktopOwner(hwnd)
		if app.tray != nil {
			app.tray.recreate()
		}
		return 0
	}

	switch message {
	case wmWindowPosChanging:
		if lParam != 0 {
			wp := (*windowPos)(unsafe.Pointer(lParam))
			wp.hwndInsertAfter = hwndBottom
			wp.flags &^= swpNoZOrder
		}
		return 0

	case wmActivate:
		sendToBottom(hwnd)
		return 0

	case wmSize:
		if app != nil && app.wv != nil {
			app.wv.Resize()
		}
		return 0

	case wmExitSizeMove:
		if app != nil {
			r := getWindowRect(hwnd)
			wa := getWorkAreaForWindow(hwnd)
			cx, cy := ClampWindowRect(r.left, r.top, app.currentWidth, app.currentHeight, wa.left, wa.top, wa.right, wa.bottom)
			if cx != r.left || cy != r.top {
				procSetWindowPos.Call(hwnd, hwndBottom, uintptr(cx), uintptr(cy), 0, 0, swpNoSize|swpNoActivate)
			}
			app.state.Pos = WindowPos{X: cx, Y: cy, HasPos: true}
			app.save()
			app.pushBackgroundLuminance()
		}
		return 0

	case wmDpiChanged:
		if app != nil {
			app.dpi = uint32(wParam & 0xFFFF)
			if lParam != 0 {
				suggested := (*rect)(unsafe.Pointer(lParam))
				w := scaleDPI(WidgetDefaultWidth, app.dpi)
				h := app.currentHeight
				app.clampAndMove(suggested.left, suggested.top, w, h)
			}
		}
		return 0

	case wmDisplayChange:
		if app != nil {
			r := getWindowRect(hwnd)
			app.clampAndMove(r.left, r.top, app.currentWidth, app.currentHeight)
			app.pushBackgroundLuminance()
		}
		return 0

	case wmTimer:
		if wParam == trimTimerID {
			if app != nil {
				app.pushBackgroundLuminance()
			}
			trimWorkingSet()
		}
		return 0

	case wmTrayCallback:
		if app != nil && app.tray != nil {
			switch uint32(lParam) {
			case wmRButtonUp:
				cmd := app.tray.showMenu(app.state.Spotlight, app.state.Locked, app.startupEnabled)
				if cmd != 0 {
					app.handleTrayCommand(cmd)
				}
			case wmLButtonDblClk:
				app.handleResetPosition()
			}
		}
		return 0

	case wmDestroy:
		procKillTimer.Call(hwnd, trimTimerID)
		if app != nil {
			if app.tray != nil {
				app.tray.destroy()
				app.tray = nil
			}
			if app.wv != nil {
				app.wv.ShuttingDown()
			}
		}
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func main() {
	runtime.LockOSThread()
	initCOM()
	defer uninitCOM()

	defer func() {
		if r := recover(); r != nil {
			logAndShowError("Day Counter Widget Panic", fmt.Sprintf("%v\n\n%s", r, string(debug.Stack())))
		}
	}()

	enableDPIAwareness()

	mutex, ok := acquireSingleInstance(singleMutexName)
	if !ok {
		return
	}
	if mutex != 0 {
		defer windows.CloseHandle(windows.Handle(mutex))
	}

	now := time.Now()
	sPath := stateFilePath()
	st, _, _ := LoadState(sPath, now)

	// Automatically enable Run-at-Startup on first launch.
	if !st.Initialized {
		if err := SetStartupEnabled(true); err == nil {
			st.Initialized = true
			_ = SaveStateAtomic(sPath, st)
		}
	}
	startupOn, _ := IsStartupEnabled()

	app = &appController{
		statePath:       sPath,
		state:           st,
		startupEnabled:  startupOn,
		dpi:             96,
		lastOpacityZero: st.Opacity <= 0 && st.GlassFrost <= 0,
	}

	taskbarStr, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarStr)))
	app.taskbarCreatedId = uint32(tbMsg)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	hCursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	classNamePtr, _ := syscall.UTF16PtrFromString(windowClassName)
	windowTitlePtr, _ := syscall.UTF16PtrFromString("Day Counter Widget")

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInstance,
		hCursor:       hCursor,
		lpszClassName: classNamePtr,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	wa := getPrimaryWorkArea()
	initW := int32(WidgetDefaultWidth)
	initH := int32(WidgetDefaultHeight)
	initX := wa.right - initW - 24
	initY := wa.top + 24
	if st.Pos.HasPos {
		initX = st.Pos.X
		initY = st.Pos.Y
	}
	initX, initY = ClampWindowRect(initX, initY, initW, initH, wa.left, wa.top, wa.right, wa.bottom)

	hwnd, _, err := procCreateWindowExW.Call(
		wsExToolWindow,
		uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(windowTitlePtr)),
		wsPopup|wsClipChildren|wsClipSiblings,
		uintptr(initX),
		uintptr(initY),
		uintptr(initW),
		uintptr(initH),
		0,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		logAndShowError("Window Creation Failed", fmt.Sprintf("CreateWindowExW failed: %v", err))
		return
	}
	app.hwnd = hwnd
	app.dpi = getWindowDPI(hwnd)
	app.currentWidth = scaleDPI(WidgetDefaultWidth, app.dpi)
	app.currentHeight = scaleDPI(WidgetDefaultHeight, app.dpi)

	if st.Pos.HasPos {
		app.clampAndMove(st.Pos.X, st.Pos.Y, app.currentWidth, app.currentHeight)
	} else {
		x, y := app.defaultPosition(app.currentWidth, app.currentHeight)
		app.clampAndMove(x, y, app.currentWidth, app.currentHeight)
	}

	setImmersiveDarkMode(hwnd, true)
	applyAcrylicEffects(hwnd, st.Opacity, st.GlassFrost)
	attachToDesktopOwner(hwnd)

	procShowWindow.Call(hwnd, swShowNoActivate)
	procUpdateWindow.Call(hwnd)

	app.wv = newWebViewHost(hwnd, app.handleJSMessage)
	if app.wv == nil {
		logAndShowError("WebView2 Failed", "Could not initialize Microsoft Edge WebView2 runtime.")
		return
	}
	app.tray = newTrayManager(hwnd)

	procSetTimer.Call(hwnd, trimTimerID, trimTimerMs, 0)
	trimWorkingSet()

	var msg msgW
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

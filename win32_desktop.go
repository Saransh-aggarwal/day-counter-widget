//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	psapi    = windows.NewLazySystemDLL("psapi.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")

	procCoInitializeEx                = ole32.NewProc("CoInitializeEx")
	procCoUninitialize                = ole32.NewProc("CoUninitialize")
	procMessageBoxW                   = user32.NewProc("MessageBoxW")
	procGetDC                         = user32.NewProc("GetDC")
	procReleaseDC                     = user32.NewProc("ReleaseDC")
	procGetPixel                      = gdi32.NewProc("GetPixel")
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procFindWindowExW                 = user32.NewProc("FindWindowExW")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	procMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procCreateIconFromResourceEx      = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon                   = user32.NewProc("DestroyIcon")
	procSetWindowCompositionAttribute = user32.NewProc("SetWindowCompositionAttribute")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")

	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	procCreateMutexW          = kernel32.NewProc("CreateMutexW")
	procGetCurrentProcess     = kernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSet  = kernel32.NewProc("SetProcessWorkingSetSize")
	procEmptyWorkingSet       = psapi.NewProc("EmptyWorkingSet")

	procDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wsPopup        = 0x80000000
	wsClipChildren = 0x02000000
	wsClipSiblings = 0x04000000
	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000

	swShowNoActivate = 4

	hwndBottom = uintptr(1) // (HWND)1 == HWND_BOTTOM

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	gwlpHwndParent = -8

	wmDestroy           = 0x0002
	wmSize              = 0x0005
	wmActivate          = 0x0006
	wmWindowPosChanging = 0x0046
	wmDisplayChange     = 0x007E
	wmNcLButtonDown     = 0x00A1
	wmTimer             = 0x0113
	wmExitSizeMove      = 0x0232
	wmDpiChanged        = 0x02E0
	wmApp               = 0x8000

	htCaption = 2

	spiGetWorkArea = 0x0030

	monitorDefaultToNearest = 2

	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwaSystemBackdropType     = 38
	dwmwcpRound                 = 2
	dwmwaColorNone              = uint32(0xFFFFFFFE)
	dwmsbtNone                  = 1
	dwmsbtTransientWindow       = 3 // Acrylic

	wcaAccentPolicy               = 19
	accentDisabled                = 0
	accentEnableAcrylicBlurBehind = 4

	idcArrow = 32512

	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

	trimTimerID = 1001
	trimTimerMs = 60_000
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type msgW struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type point struct {
	x int32
	y int32
}

type rect struct {
	left   int32
	top    int32
	right  int32
	bottom int32
}

type windowPos struct {
	hwnd            uintptr
	hwndInsertAfter uintptr
	x               int32
	y               int32
	cx              int32
	cy              int32
	flags           uint32
}

type margins struct {
	leftWidth    int32
	rightWidth   int32
	topHeight    int32
	bottomHeight int32
}

type accentPolicy struct {
	accentState   int32
	accentFlags   int32
	gradientColor uint32
	animationId   int32
}

type windowCompositionAttribData struct {
	attrib int32
	data   uintptr
	size   uintptr
}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

func enableDPIAwareness() {
	if procSetProcessDpiAwarenessContext.Find() == nil {
		ret, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
		if ret != 0 {
			return
		}
	}
	if procSetProcessDPIAware.Find() == nil {
		procSetProcessDPIAware.Call()
	}
}

const coinitApartmentThreaded = 0x2

func initCOM() {
	if procCoInitializeEx.Find() == nil {
		procCoInitializeEx.Call(0, coinitApartmentThreaded)
	}
}

func uninitCOM() {
	if procCoUninitialize.Find() == nil {
		procCoUninitialize.Call()
	}
}

func logAndShowError(title, msg string) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "DayCounterWidget")
	_ = os.MkdirAll(dir, 0o755)
	logPath := filepath.Join(dir, "error.log")
	line := fmt.Sprintf("[%s] %s: %s\n", time.Now().Format(time.RFC3339), title, msg)
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString(line)
		_ = f.Close()
	}

	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(msg + "\n\nLog: " + logPath)
	const mbIconError = 0x00000010
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), mbIconError)
}

func acquireSingleInstance(name string) (uintptr, bool) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, true
	}
	handle, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if handle == 0 {
		return 0, true
	}
	if lastErr == windows.ERROR_ALREADY_EXISTS {
		return handle, false
	}
	return handle, true
}

func getWindowDPI(hwnd uintptr) uint32 {
	if procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi > 0 {
			return uint32(dpi)
		}
	}
	return 96
}

func scaleDPI(px int32, dpi uint32) int32 {
	if dpi == 0 {
		return px
	}
	return (px*int32(dpi) + 48) / 96
}

func getWorkAreaForWindow(hwnd uintptr) rect {
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	hMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if hMon != 0 {
		ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if ok != 0 {
			return mi.rcWork
		}
	}
	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	return wa
}

func getPrimaryWorkArea() rect {
	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if wa.right > wa.left && wa.bottom > wa.top {
		return wa
	}
	return rect{left: 0, top: 0, right: 1920, bottom: 1040}
}

// findDesktopOwner locates Progman or the WorkerW hosting SHELLDLL_DefView so
// owning our window to it keeps it visible across Win+D (Show Desktop).
func findDesktopOwner() uintptr {
	progmanStr, _ := syscall.UTF16PtrFromString("Progman")
	shellViewStr, _ := syscall.UTF16PtrFromString("SHELLDLL_DefView")
	workerWStr, _ := syscall.UTF16PtrFromString("WorkerW")

	progman, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(progmanStr)), 0)
	if progman != 0 {
		defView, _, _ := procFindWindowExW.Call(progman, 0, uintptr(unsafe.Pointer(shellViewStr)), 0)
		if defView != 0 {
			return progman
		}
	}

	var prevWorker uintptr
	for {
		worker, _, _ := procFindWindowExW.Call(0, prevWorker, uintptr(unsafe.Pointer(workerWStr)), 0)
		if worker == 0 {
			break
		}
		defView, _, _ := procFindWindowExW.Call(worker, 0, uintptr(unsafe.Pointer(shellViewStr)), 0)
		if defView != 0 {
			return worker
		}
		prevWorker = worker
	}

	return progman
}

func attachToDesktopOwner(hwnd uintptr) {
	if owner := findDesktopOwner(); owner != 0 {
		idx := ^uintptr(7) // (int)(-8) == GWLP_HWNDPARENT
		procSetWindowLongPtrW.Call(hwnd, idx, owner)
	}
	sendToBottom(hwnd)
}

func sendToBottom(hwnd uintptr) {
	procSetWindowPos.Call(hwnd, hwndBottom, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func setImmersiveDarkMode(hwnd uintptr, dark bool) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	v := int32(0)
	if dark {
		v = 1
	}
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
}

func applyAcrylicEffects(hwnd uintptr, opacity, frost int) {
	if procDwmExtendFrameIntoClientArea.Find() == nil {
		m := margins{leftWidth: -1, rightWidth: -1, topHeight: -1, bottomHeight: -1}
		procDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&m)))
	}

	useBlur := opacity > 0 || frost > 0

	if procDwmSetWindowAttribute.Find() == nil {
		corner := int32(dwmwcpRound)
		procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner))

		// Hide default DWM 1px outline so the rounded CSS border sits flush with the window corner.
		noBorder := dwmwaColorNone
		procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&noBorder)), unsafe.Sizeof(noBorder))

		backdrop := int32(dwmsbtTransientWindow)
		if !useBlur {
			backdrop = int32(dwmsbtNone)
		}
		hr, _, _ := procDwmSetWindowAttribute.Call(hwnd, dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&backdrop)), unsafe.Sizeof(backdrop))
		if hr == 0 {
			return
		}
	}

	// Fallback for Windows 10 / older Windows 11 builds
	if procSetWindowCompositionAttribute.Find() == nil {
		state := int32(accentEnableAcrylicBlurBehind)
		eff := opacity
		if frost > eff {
			eff = frost / 2
		}
		alpha := uint32((eff * 255) / 100)
		if !useBlur {
			state = int32(accentDisabled)
			alpha = 0
		}
		pol := accentPolicy{
			accentState:   state,
			accentFlags:   2,
			gradientColor: (alpha << 24) | 0x00181C26, // ABGR dark translucent tint
		}
		data := windowCompositionAttribData{
			attrib: wcaAccentPolicy,
			data:   uintptr(unsafe.Pointer(&pol)),
			size:   unsafe.Sizeof(pol),
		}
		procSetWindowCompositionAttribute.Call(hwnd, uintptr(unsafe.Pointer(&data)))
	}
}

// sampleBackgroundLuminance estimates the brightness (0.0 dark .. 1.0 light) of
// the desktop around the widget by sampling perimeter pixels just outside hwnd.
func sampleBackgroundLuminance(hwnd uintptr) float64 {
	if procGetDC.Find() != nil || procReleaseDC.Find() != nil || procGetPixel.Find() != nil {
		return -1
	}
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return -1
	}
	defer procReleaseDC.Call(0, hdc)

	r := getWindowRect(hwnd)
	w := r.right - r.left
	h := r.bottom - r.top
	if w <= 0 || h <= 0 {
		return -1
	}

	const offset = 6
	pts := []point{
		// Top strip
		{r.left + w/6, r.top - offset},
		{r.left + w/2, r.top - offset},
		{r.left + (5*w)/6, r.top - offset},
		// Bottom strip
		{r.left + w/6, r.bottom + offset},
		{r.left + w/2, r.bottom + offset},
		{r.left + (5*w)/6, r.bottom + offset},
		// Left strip
		{r.left - offset, r.top + h/4},
		{r.left - offset, r.top + h/2},
		{r.left - offset, r.top + (3*h)/4},
		// Right strip
		{r.right + offset, r.top + h/4},
		{r.right + offset, r.top + h/2},
		{r.right + offset, r.top + (3*h)/4},
	}

	const clrInvalid = 0xFFFFFFFF
	sum := 0.0
	count := 0.0
	for _, pt := range pts {
		colorRef, _, _ := procGetPixel.Call(hdc, uintptr(pt.x), uintptr(pt.y))
		c := uint32(colorRef)
		if c == clrInvalid {
			continue
		}
		red := float64(c&0xFF) / 255.0
		green := float64((c>>8)&0xFF) / 255.0
		blue := float64((c>>16)&0xFF) / 255.0
		sum += 0.2126*red + 0.7152*green + 0.0722*blue
		count += 1.0
	}
	if count == 0 {
		return -1
	}
	return sum / count
}

func trimWorkingSet() {
	if procGetCurrentProcess.Find() != nil {
		return
	}
	hProc, _, _ := procGetCurrentProcess.Call()
	if hProc == 0 {
		return
	}
	if procEmptyWorkingSet.Find() == nil {
		procEmptyWorkingSet.Call(hProc)
	}
	if procSetProcessWorkingSet.Find() == nil {
		minusOne := ^uintptr(0)
		procSetProcessWorkingSet.Call(hProc, minusOne, minusOne)
	}
}

func startWindowDrag(hwnd uintptr) {
	procReleaseCapture.Call()
	procSendMessageW.Call(hwnd, wmNcLButtonDown, htCaption, 0)
}

func getWindowRect(hwnd uintptr) rect {
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

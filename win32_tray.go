//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"syscall"
	"unsafe"
)

var (
	shell32             = syscall.NewLazyDLL("shell32.dll")
	procShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
)

const (
	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	wmTrayCallback = wmApp + 42

	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfChecked   = 0x00000008
	mfUnchecked = 0x00000000

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmNonotify    = 0x0080

	menuCmdResetPos  = 2001
	menuCmdSpotlight = 2002
	menuCmdLockPos   = 2003
	menuCmdStartup   = 2004
	menuCmdQuit      = 2005
)

type notifyIconDataW struct {
	cbSize           uint32
	hwnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

// buildTrayIconHandle procedurally creates a crisp 32x32 rounded cyan/slate
// badge icon in memory so no external .ico file is required.
func buildTrayIconHandle() uintptr {
	const size = 32
	var buf bytes.Buffer

	hdr := bitmapInfoHeader{
		biSize:        40,
		biWidth:       size,
		biHeight:      size * 2, // color + AND mask
		biPlanes:      1,
		biBitCount:    32,
		biCompression: 0,
		biSizeImage:   size * size * 4,
	}
	_ = binary.Write(&buf, binary.LittleEndian, hdr)

	// Bottom-up BGRA pixels
	pixels := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx := float64(x) + 0.5
			fy := float64(size-1-y) + 0.5 // flip Y for top-down geometry

			// Rounded square SDF centered at (16,16), half-size 13, radius 7
			dx := math.Max(math.Abs(fx-16.0)-6.0, 0)
			dy := math.Max(math.Abs(fy-16.0)-6.0, 0)
			dist := math.Hypot(dx, dy) - 7.0

			alpha := 0.0
			if dist < -0.5 {
				alpha = 1.0
			} else if dist < 0.5 {
				alpha = 0.5 - dist
			}

			r, g, b := 24.0, 32.0, 48.0 // dark slate base

			// Subtle cyan border ring
			if dist > -2.0 && dist < 0.4 {
				r, g, b = 56.0, 189.0, 248.0
			}

			// Minimal calendar header bar
			if fy >= 8.5 && fy <= 11.5 && fx >= 9.0 && fx <= 23.0 {
				r, g, b = 56.0, 189.0, 248.0
			}

			// Crisp center dot representing "day"
			if math.Hypot(fx-16.0, fy-19.0) <= 3.2 {
				r, g, b = 248.0, 250.0, 252.0
			}

			idx := (y*size + x) * 4
			pixels[idx+0] = byte(b)
			pixels[idx+1] = byte(g)
			pixels[idx+2] = byte(r)
			pixels[idx+3] = byte(alpha * 255.0)
		}
	}
	buf.Write(pixels)

	// AND mask (all zero since alpha channel handles transparency)
	andMask := make([]byte, size*4)
	buf.Write(andMask)

	raw := buf.Bytes()
	hIcon, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(len(raw)),
		1, // TRUE = icon
		0x00030000,
		size,
		size,
		0,
	)
	return hIcon
}

type trayManager struct {
	hwnd  uintptr
	hIcon uintptr
}

func newTrayManager(hwnd uintptr) *trayManager {
	t := &trayManager{
		hwnd:  hwnd,
		hIcon: buildTrayIconHandle(),
	}
	t.add()
	return t
}

func (t *trayManager) add() {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hwnd = t.hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = t.hIcon

	tip, _ := syscall.UTF16FromString("Day Counter Widget")
	copy(nid.szTip[:], tip)

	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (t *trayManager) recreate() {
	t.add()
}

func (t *trayManager) destroy() {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hwnd = t.hwnd
	nid.uID = 1
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	if t.hIcon != 0 {
		procDestroyIcon.Call(t.hIcon)
		t.hIcon = 0
	}
}

func (t *trayManager) showMenu(spotlight, locked, startup bool) int {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(hMenu)

	appendItem := func(flags uintptr, id uintptr, label string) {
		txt, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(txt)))
	}

	checkFlag := func(b bool) uintptr {
		if b {
			return mfString | mfChecked
		}
		return mfString | mfUnchecked
	}

	appendItem(mfString, menuCmdResetPos, "Reset Position")
	appendItem(checkFlag(spotlight), menuCmdSpotlight, "Spotlight Mode")
	appendItem(checkFlag(locked), menuCmdLockPos, "Lock Position")
	appendItem(checkFlag(startup), menuCmdStartup, "Start with Windows")
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendItem(mfString, menuCmdQuit, "Quit")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	// Required so clicking outside dismisses the popup menu cleanly.
	procSetForegroundWindow.Call(t.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightButton|tpmReturnCmd|tpmNonotify,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		t.hwnd,
		0,
	)
	// Push back behind normal windows immediately after menu closes.
	sendToBottom(t.hwnd)
	return int(cmd)
}

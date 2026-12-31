# Day Counter Widget (Windows)

A lightweight, native Windows desktop countdown widget built with **Go + Win32 API + Edge WebView2** (`github.com/wailsapp/go-webview2`). It compiles to a single standalone executable with zero bundled browser runtime, uses native Windows Acrylic translucency, stays strictly on the desktop behind other windows, never appears in Alt+Tab / Win+Tab / Taskbar, and auto-starts on Windows sign-in.

## Preview

![Day Counter Widget on Windows Desktop](assets/desktop-overview.png)

| Hover Controls & Reveal | Settings & Multi-Unit Breakdown | Spotlight Mode |
| :---: | :---: | :---: |
| ![Hover Controls](assets/hover-controls.png) | ![Settings Panel](assets/settings-panel.png) | ![Spotlight Mode](assets/spotlight-mode.png) |

## Features

- **Desktop-only & Hidden from Tab Switchers**: Uses `WS_EX_TOOLWINDOW`, attaches as a child-owned window to `Progman` / `WorkerW` (`SHELLDLL_DefView`) to survive `Win+D` (Show Desktop), and forces `HWND_BOTTOM` on `WM_WINDOWPOSCHANGING` / `WM_ACTIVATE`.
- **Translucent Modern Glass**: Native Windows 11 DWM Acrylic (`DWMWA_SYSTEMBACKDROP_TYPE = DWMSBT_TRANSIENTWINDOW`) with rounded corners (`DWMWCP_ROUND`) and a Windows 10 `SetWindowCompositionAttribute` fallback, layered with a refined Fluent Reveal mouse-tracking spotlight UI.
- **Low Memory & 0% Idle CPU**:
  - Uses the system Edge WebView2 runtime instead of bundling Chromium/Electron.
  - Passes `--js-flags=--max-old-space-size=32` and disables extensions, background networking, sync, translate, autofill, devtools, and context menus.
  - Zero external font downloads (uses native `Segoe UI Variable`).
  - No 1-second polling loop — schedules updates on the exact next minute boundary (when Hours are visible or 1 day remains) or next local midnight.
  - Calls `EmptyWorkingSet` / `SetProcessWorkingSetSize` after startup and every 60 seconds.
- **Auto-Start on Sign-In**: Automatically registers in `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` on first launch and exposes a toggle in both the widget Settings panel and the system tray menu.
- **Mouse & Keyboard Interactions**:
  - Hover spotlight reveal + hover-only action buttons (Add, Edit, Delete, Settings, Spotlight toggle).
  - Drag anywhere on the widget background to move it (persists position in `%APPDATA%\DayCounterWidget\state.json`).
  - Lock Position toggle to prevent accidental dragging.
  - Double-click countdown area to toggle compact **Spotlight Mode**.
  - Scroll wheel or `←` / `→` arrow keys to cycle events; `Esc` closes inline panels.
- **System Tray Controls**: Right-click the tray icon for **Reset Position**, **Spotlight Mode**, **Lock Position**, **Start with Windows**, and **Quit**. Double-click the tray icon to reset the widget to the top-right corner.

## Running on Windows

1. Copy `dist/DayCounterWidget.exe` to any permanent folder (for example, `%LOCALAPPDATA%\Programs\DayCounterWidget\DayCounterWidget.exe`) before running it so the startup registry entry points to its final location.
2. Double-click `DayCounterWidget.exe`. It will appear on the top-right corner of your desktop and add its icon to the system tray.
3. Requires **Windows 10 or Windows 11** with the **Microsoft Edge WebView2 Runtime** (pre-installed on Windows 11 and modern Windows 10).

## Data Locations

- Widget state & events: `%APPDATA%\DayCounterWidget\state.json`
- WebView2 cache: `%LOCALAPPDATA%\DayCounterWidget\WebView2\`
- Startup registry key: `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` → `DayCounterWidget`

## Building from Source

```bash
# Run unit tests
go test -v ./...

# Build standalone Windows GUI executable (works from Linux, macOS, or Windows)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build \
  -trimpath \
  -ldflags="-H=windowsgui -s -w" \
  -o dist/DayCounterWidget.exe .
```

## Project Layout

- `main.go` — Windows entrypoint, message loop, JS bridge routing, first-run startup registration
- `win32_desktop.go` — Win32 desktop-only window owner attachment, `HWND_BOTTOM` pinning, DPI awareness, DWM Acrylic, working-set trimming
- `win32_tray.go` — Procedural 32×32 RGBA icon and `Shell_NotifyIconW` tray menu
- `webview_host.go` — Embedded WebView2 host (`//go:embed ui/index.html`) and low-memory flags
- `startup_windows.go` — `HKCU\...\Run` startup helper
- `state.go` / `state_test.go` — Platform-independent state persistence, normalization, and work-area clamping
- `ui/index.html` — Improved translucent Stitch widget UI (also works standalone in a browser via `localStorage`)

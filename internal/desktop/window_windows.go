//go:build windows

package desktop

import (
	"fmt"
	"syscall"
	"unsafe"

	webview "github.com/webview/webview_go"
)

const (
	imageIcon     = 1
	loadDefault   = 0
	wmSetIcon     = 0x0080
	iconSmall     = 0
	iconBig       = 1
	systemCXIcon  = 11
	systemCYIcon  = 12
	systemCXSmall = 49
	systemCYSmall = 50
	appIconID     = 1
	messageBoxOK  = 0x00000000
	messageBoxErr = 0x00000010
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	loadImage        = user32.NewProc("LoadImageW")
	sendMessage      = user32.NewProc("SendMessageW")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
	getModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	messageBox       = user32.NewProc("MessageBoxW")
)

// ShowError makes startup failures visible in the windowed executable, which
// does not have a console attached.
func ShowError(title, detail string) {
	titleUTF16, _ := syscall.UTF16PtrFromString(title)
	detailUTF16, _ := syscall.UTF16PtrFromString(detail)
	_, _, _ = messageBox.Call(0, uintptr(unsafe.Pointer(detailUTF16)), uintptr(unsafe.Pointer(titleUTF16)), messageBoxOK|messageBoxErr)
}

func setWindowIcon(handle unsafe.Pointer) {
	module, _, _ := getModuleHandle.Call(0)
	load := func(widthMetric, heightMetric uintptr) uintptr {
		width, _, _ := getSystemMetrics.Call(widthMetric)
		height, _, _ := getSystemMetrics.Call(heightMetric)
		icon, _, _ := loadImage.Call(module, appIconID, imageIcon, width, height, loadDefault)
		return icon
	}
	if icon := load(systemCXIcon, systemCYIcon); icon != 0 {
		_, _, _ = sendMessage.Call(uintptr(handle), wmSetIcon, iconBig, icon)
	}
	if icon := load(systemCXSmall, systemCYSmall); icon != 0 {
		_, _, _ = sendMessage.Call(uintptr(handle), wmSetIcon, iconSmall, icon)
	}
}

// Show hosts the embedded web UI in a native Windows application window.
func Show(title, url string) error {
	window := webview.New(false)
	if window == nil {
		return fmt.Errorf("WebView2 is unavailable")
	}
	defer window.Destroy()
	window.SetTitle(title)
	window.SetSize(1280, 800, webview.HintNone)
	setWindowIcon(window.Window())
	if err := installFrame(window); err != nil {
		return err
	}
	window.Navigate(url)
	window.Run()
	return nil
}

// Keep Windows sizing and snap styles, but let WebView2 paint the frame.
func installFrame(w webview.WebView) error {
	hwnd := uintptr(w.Window())
	common := syscall.NewLazyDLL("comctl32.dll")
	def := common.NewProc("DefSubclassProc")
	zoom := user32.NewProc("IsZoomed")
	post := user32.NewProc("PostMessageW")
	const (
		wmBeginDrag     = 0x8000 + 0x5d
		wmNCLButtonDown = 0x00a1
		htCaption       = 2
	)
	releaseCapture := user32.NewProc("ReleaseCapture")
	cursorPos := user32.NewProc("GetCursorPos")
	buttonState := user32.NewProc("GetAsyncKeyState")
	proc := syscall.NewCallback(func(h, msg, wp, lp, id, data uintptr) uintptr {
		if msg == wmBeginDrag {
			// WebView bindings can run off the window thread. Only the owning
			// thread can release mouse capture and enter the native move loop.
			if state, _, _ := buttonState.Call(1); state&0x8000 == 0 {
				return 0
			}
			var point struct{ x, y int32 }
			if ok, _, _ := cursorPos.Call(uintptr(unsafe.Pointer(&point))); ok == 0 {
				return 0
			}
			pos := uintptr(uint16(point.x)) | uintptr(uint16(point.y))<<16
			releaseCapture.Call()
			sendMessage.Call(h, wmNCLButtonDown, htCaption, pos)
			return 0
		}
		if msg == 0x83 && wp != 0 { // WM_NCCALCSIZE
			if maximized, _, _ := zoom.Call(h); maximized != 0 {
				rect := (*[4]int32)(unsafe.Pointer(lp))
				left, top := rect[0], rect[1]
				def.Call(h, msg, wp, lp)
				rect[1] = top + (rect[0] - left)
			}
			return 0
		}
		result, _, _ := def.Call(h, msg, wp, lp)
		return result
	})
	if err := w.Bind("zdsWindow", func(action string) bool {
		maximized, _, _ := zoom.Call(hwnd)
		var command uintptr
		switch action {
		case "state":
			return maximized != 0
		case "close":
			post.Call(hwnd, 0x10, 0, 0)
			return false
		case "minimize":
			command = 0xf020
		case "toggle":
			command = 0xf030
			if maximized != 0 {
				command = 0xf120
			}
		case "drag":
			post.Call(hwnd, wmBeginDrag, 0, 0)
			return maximized != 0
		default:
			directions := map[string]uintptr{"w": 1, "e": 2, "n": 3, "nw": 4, "ne": 5, "s": 6, "sw": 7, "se": 8}
			direction, ok := directions[action]
			if !ok || maximized != 0 {
				return false
			}
			command = 0xf000 + direction
		}
		post.Call(hwnd, 0x112, command, 0) // WM_SYSCOMMAND
		return maximized != 0
	}); err != nil {
		return err
	}
	if ok, _, err := common.NewProc("SetWindowSubclass").Call(hwnd, proc, 1, 0); ok == 0 {
		return fmt.Errorf("window frame: %v", err)
	}
	user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, 0, 0, 0x37)
	return nil
}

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
	window.Navigate(url)
	window.Run()
	return nil
}

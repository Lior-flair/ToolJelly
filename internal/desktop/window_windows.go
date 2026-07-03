//go:build windows

package desktop

import (
	"fmt"

	webview "github.com/webview/webview_go"
)

// Show hosts the embedded web UI in a native Windows application window.
func Show(title, url string) error {
	window := webview.New(false)
	if window == nil {
		return fmt.Errorf("WebView2 is unavailable")
	}
	defer window.Destroy()
	window.SetTitle(title)
	window.SetSize(1280, 800, webview.HintNone)
	window.Navigate(url)
	window.Run()
	return nil
}

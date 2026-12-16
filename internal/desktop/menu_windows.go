//go:build windows

package desktop

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	webview "github.com/webview/webview_go"
)

// Run in a separate process. The portal has no access to the main window's bindings.
func MenuWindow(site, origin, language string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := webview.New(false)
	if w == nil {
		return fmt.Errorf("WebView2 unavailable")
	}
	defer w.Destroy()
	w.SetSize(1120, 780, webview.HintNone)
	w.SetTitle("ToolJelly · " + origin)
	setWindowIcon(w.Window())
	var once sync.Once
	if err := w.Bind("toolJellyMenu", func(raw string) {
		if len(raw) > 8<<20 {
			return
		}
		once.Do(func() {
			_, _ = os.Stdout.WriteString(raw)
			w.Terminate()
		})
	}); err != nil {
		return err
	}
	data, _ := json.Marshal([]any{origin, strings.HasPrefix(language, "en")})
	w.Init("(" + menuReader + ")(..." + string(data) + ")")
	w.Navigate(site)
	w.Run()
	return nil
}

//go:embed menu_reader.js
var menuReader string

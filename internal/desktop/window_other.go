//go:build !windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

func ShowError(title, detail string) {
	_, _ = fmt.Fprintf(os.Stderr, "%s: %s\n", title, detail)
}

// Show uses the platform browser outside Windows.
func Show(_ string, url string) error {
	var command *exec.Cmd
	if runtime.GOOS == "darwin" {
		command = exec.Command("open", url)
	} else {
		command = exec.Command("xdg-open", url)
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("open visual interface: %w", err)
	}
	return command.Wait()
}

func MenuWindow(site, origin, language string) error { return fmt.Errorf("WebView2 unavailable") }

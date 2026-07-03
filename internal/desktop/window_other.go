//go:build !windows

package desktop

import (
	"fmt"
	"os/exec"
	"runtime"
)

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

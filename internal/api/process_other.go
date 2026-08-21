//go:build !windows

package api

import (
	"errors"
	"os"
	"os/exec"
	"time"
)

func configureHiddenProcess(_ *exec.Cmd) {}

func configureProcessCancellation(command *exec.Cmd) {
	command.WaitDelay = 5 * time.Second
	command.Cancel = func() error {
		if command.Process == nil {
			return nil
		}
		if err := command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		return nil
	}
}

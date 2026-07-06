//go:build windows

package api

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// configureHiddenProcess prevents Node.js, npm.cmd and cmd.exe build helpers
// from opening a console window. Their output remains available through the
// pipes configured by exec.Cmd, so deployment progress still reaches the UI.
func configureHiddenProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

//go:build !windows

package api

import "os/exec"

func configureHiddenProcess(_ *exec.Cmd) {}

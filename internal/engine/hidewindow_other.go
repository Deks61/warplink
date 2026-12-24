//go:build !windows

package engine

import "os/exec"

func hideConsole(_ *exec.Cmd) {}

//go:build !windows

package media

import "os/exec"

func configureCmd(_ *exec.Cmd) {}

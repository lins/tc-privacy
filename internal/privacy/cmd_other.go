//go:build !windows

package privacy

import "os/exec"

func configureHiddenCommand(cmd *exec.Cmd) {}

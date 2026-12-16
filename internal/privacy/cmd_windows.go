//go:build windows

package privacy

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// configureHiddenCommand prevents helper processes such as ipconfig and
// tasklist from flashing a console window behind the GUI.
func configureHiddenCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
}

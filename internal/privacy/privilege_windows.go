//go:build windows

package privacy

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// IsElevated reports whether the current Windows process has administrator
// rights.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// ElevationSupported reports whether the UI should offer a "run as
// administrator" action.
func ElevationSupported() bool { return true }

// RelaunchElevated starts a new elevated copy of the current executable and
// returns nil on success. The caller should exit so only the elevated copy
// remains.
func RelaunchElevated(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if len(args) > 0 {
		cmdLine := windows.ComposeCommandLine(args)
		argsPtr, err = windows.UTF16PtrFromString(cmdLine)
		if err != nil {
			return err
		}
	}
	cwd, _ := os.Getwd()
	var cwdPtr *uint16
	if cwd != "" {
		cwdPtr, _ = windows.UTF16PtrFromString(cwd)
	}
	if err := windows.ShellExecute(0, verb, file, argsPtr, cwdPtr, windows.SW_SHOWNORMAL); err != nil {
		// Keep a readable error for the UI; callers only need to know that
		// elevation did not start.
		if strings.Contains(strings.ToLower(err.Error()), "cancel") {
			return ErrNeedElevation
		}
		return err
	}
	return nil
}

func platformPrivilege(env Env) (privileged bool, label string) {
	if env.Demo {
		return true, "演示模式"
	}
	if IsElevated() {
		return true, "管理员"
	}
	return false, "标准用户"
}

//go:build !windows && !darwin

package privacy

func writeHostsOS(env Env, content string) (string, error) {
	return "", writeHostsDirect(env.HostsPath, content)
}

// IsElevated is not used outside Windows and macOS.
func IsElevated() bool { return false }

// ElevationSupported reports whether the UI should offer a "run as
// administrator" action.
func ElevationSupported() bool { return false }

// RelaunchElevated is not used on this platform.
func RelaunchElevated(args []string) error { return nil }

func platformPrivilege(env Env) (privileged bool, label string) {
	if env.Demo {
		return true, "演示模式"
	}
	return false, "标准用户"
}

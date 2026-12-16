package privacy

import (
	"os"
	"path/filepath"
	"runtime"
)

// Env describes every machine-specific path the service touches. Keeping it
// explicit makes the destructive parts (hosts file, settings.xml, backups)
// testable against temporary directories.
type Env struct {
	GOOS         string
	Home         string
	AppData      string
	LocalAppData string
	HostsPath    string
	BackupDir    string

	// DirectFS makes hosts writes go straight to HostsPath without elevation.
	// Used by tests and the built-in demo mode.
	DirectFS bool

	// Demo marks the in-memory preview mode shown in the window footer.
	Demo bool
}

// DefaultEnv resolves the real user's paths for the current platform.
func DefaultEnv() Env {
	home, _ := os.UserHomeDir()
	goos := runtime.GOOS
	env := Env{
		GOOS:      goos,
		Home:      home,
		BackupDir: filepath.Join(home, ".tc_privacy"),
	}
	switch goos {
	case "windows":
		env.AppData = os.Getenv("APPDATA")
		if env.AppData == "" {
			env.AppData = filepath.Join(home, "AppData", "Roaming")
		}
		env.LocalAppData = os.Getenv("LOCALAPPDATA")
		if env.LocalAppData == "" {
			env.LocalAppData = filepath.Join(home, "AppData", "Local")
		}
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		env.HostsPath = filepath.Join(root, "System32", "drivers", "etc", "hosts")
	case "darwin":
		env.HostsPath = "/etc/hosts"
	default:
		env.HostsPath = "/etc/hosts"
	}
	return env
}

func (e Env) ensureBackupDir() error {
	return os.MkdirAll(e.BackupDir, 0o700)
}

func (e Env) backupPath(name string) string {
	return filepath.Join(e.BackupDir, name)
}

func (e Env) platformLabel() string {
	switch e.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	default:
		if e.GOOS == "" {
			return "Unknown"
		}
		return e.GOOS
	}
}

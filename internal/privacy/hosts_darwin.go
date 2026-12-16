//go:build darwin

package privacy

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func writeHostsOS(env Env, content string) (string, error) {
	if env.DirectFS || env.HostsPath != "/etc/hosts" {
		return "", writeHostsDirect(env.HostsPath, content)
	}
	if err := env.ensureBackupDir(); err != nil {
		return "", err
	}
	stage := filepath.Join(env.BackupDir, "hosts.stage")
	if err := os.WriteFile(stage, []byte(content), 0o600); err != nil {
		return "", err
	}
	defer os.Remove(stage)

	script := fmt.Sprintf(
		"/bin/cat %s > /etc/hosts && /bin/chmod 644 /etc/hosts && (dscacheutil -flushcache || true) && (killall -HUP mDNSResponder || true)",
		shellQuote(stage),
	)
	apple := fmt.Sprintf("do shell script %s with administrator privileges", appleScriptQuote(script))
	out, err := exec.Command("/usr/bin/osascript", "-e", apple).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "User canceled") || strings.Contains(msg, "(-128)") {
			return "", errors.New("已取消管理员授权")
		}
		if msg != "" {
			return "", fmt.Errorf("osascript: %v (%s)", err, msg)
		}
		return "", fmt.Errorf("osascript: %w", err)
	}
	return "已刷新 DNS 缓存", nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// IsElevated reports whether the current process has administrator rights.
// macOS host changes are performed by osascript on demand, so this is true.
func IsElevated() bool { return true }

// ElevationSupported reports whether the UI should offer a "run as
// administrator" action. macOS asks for authorization when hosts is written.
func ElevationSupported() bool { return false }

// RelaunchElevated is not used on macOS.
func RelaunchElevated(args []string) error { return nil }

func platformPrivilege(env Env) (privileged bool, label string) {
	if env.Demo {
		return true, "演示模式"
	}
	return true, "按需授权"
}

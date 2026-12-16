//go:build windows

package privacy

import (
	"os/exec"
)

func writeHostsOS(env Env, content string) (string, error) {
	if err := writeHostsDirect(env.HostsPath, content); err != nil {
		return "", err
	}
	cmd := exec.Command("ipconfig", "/flushdns")
	configureHiddenCommand(cmd)
	if err := cmd.Run(); err != nil {
		return "hosts 已写入；刷新 DNS 缓存失败（不影响屏蔽）", nil
	}
	return "已刷新 DNS 缓存", nil
}

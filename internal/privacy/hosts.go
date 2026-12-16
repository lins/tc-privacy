package privacy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// BlockedDomains are the think-cell update, telemetry, crash-reporting,
// stock-image authentication, Assist and web endpoints confirmed in
// docs/analysis.md of the original think-cell tools project.
var BlockedDomains = []string{
	"update.appcom.think-cell.com",
	"server.think-cell.com",
	"bug.appcom.think-cell.com",
	"authentication.appcom.think-cell.com",
	"usage.appcom.thinkcell.com",
	"app.prod.ai.think-cell.com",
	"freepik.appcom.think-cell.com",
	"pexels.appcom.think-cell.com",
	"unsplash.appcom.think-cell.com",
	"www.think-cell.com",
	"static.think-cell.com",
}

const (
	hostsBeginMarker = "# >>> TC Privacy BEGIN >>>"
	hostsEndMarker   = "# <<< TC Privacy END <<<"
	hostsBackupName  = "hosts.backup"
)

// ErrNeedElevation marks operations that require administrator/root rights.
var ErrNeedElevation = errors.New("需要管理员权限")

func stripManagedBlock(content string) (string, bool) {
	lines := strings.SplitAfter(content, "\n")
	var out strings.Builder
	inBlock := false
	found := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimRight(line, "\r\n"))
		if !inBlock && trimmed == hostsBeginMarker {
			inBlock = true
			found = true
			continue
		}
		if inBlock {
			if trimmed == hostsEndMarker {
				inBlock = false
			}
			continue
		}
		out.WriteString(line)
	}
	return out.String(), found
}

func detectEOL(content string) string {
	if strings.Contains(content, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// withManagedBlock returns content with exactly one managed block for domains.
func withManagedBlock(content string, domains []string) string {
	clean, _ := stripManagedBlock(content)
	eol := detectEOL(content)
	var out strings.Builder
	out.WriteString(clean)
	if clean != "" && !strings.HasSuffix(clean, "\n") {
		out.WriteString(eol)
	}
	out.WriteString(hostsBeginMarker)
	out.WriteString(eol)
	for _, d := range domains {
		out.WriteString("0.0.0.0 ")
		out.WriteString(d)
		out.WriteString(eol)
	}
	out.WriteString(hostsEndMarker)
	out.WriteString(eol)
	return out.String()
}

// blockedDomainCount counts the managed block's unique, fully blocked domains.
func blockedDomainCount(content string) (present bool, count int) {
	wanted := make(map[string]bool, len(BlockedDomains))
	for _, d := range BlockedDomains {
		wanted[strings.ToLower(d)] = true
	}
	seen := make(map[string]bool, len(BlockedDomains))
	lines := strings.Split(content, "\n")
	inBlock := false
	for _, raw := range lines {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if !inBlock && line == hostsBeginMarker {
			inBlock = true
			present = true
			continue
		}
		if !inBlock {
			continue
		}
		if line == hostsEndMarker {
			break
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[0] != "0.0.0.0" {
			continue
		}
		d := strings.ToLower(fields[1])
		if wanted[d] {
			seen[d] = true
		}
	}
	return present, len(seen)
}

func readHostsFile(path string) (content string, exists bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	return string(data), true, nil
}

func hostsStatus(env Env) (blocked bool, count int, detail string, err error) {
	content, exists, err := readHostsFile(env.HostsPath)
	if err != nil {
		return false, 0, "无法读取 hosts", err
	}
	if !exists {
		return false, 0, "hosts 文件不存在", nil
	}
	present, count := blockedDomainCount(content)
	total := len(BlockedDomains)
	switch {
	case present && count == total:
		return true, count, fmt.Sprintf("已屏蔽 %d/%d 个域名", count, total), nil
	case present && count > 0:
		return false, count, fmt.Sprintf("部分屏蔽 %d/%d 个域名", count, total), nil
	default:
		return false, 0, "未屏蔽", nil
	}
}

// writeHostsDirect writes the hosts file without any platform privilege
// helper. Tests and demo mode use it; the Windows backend uses it when the
// process is already elevated.
func writeHostsDirect(path, content string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	perm := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%w: %v", ErrNeedElevation, err)
		}
		return err
	}
	return nil
}

// writeHostsPlatform is implemented per OS. It returns an optional DNS flush
// note and an error. DirectFS bypasses OS-specific elevation helpers.
func writeHostsPlatform(env Env, content string) (string, error) {
	if env.DirectFS {
		return "", writeHostsDirect(env.HostsPath, content)
	}
	return writeHostsOS(env, content)
}

// setDomainBlock turns the managed hosts block on or off.
func setDomainBlock(env Env, on bool) OpResult {
	res := OpResult{}
	title := "域名屏蔽"
	if !on {
		title = "解除域名屏蔽"
	}
	content, exists, err := readHostsFile(env.HostsPath)
	if err != nil {
		res.Summary = "读取 hosts 失败：" + friendlyError(err)
		res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL read "+env.HostsPath+": "+err.Error())
		return res
	}

	total := len(BlockedDomains)
	if on {
		newContent := withManagedBlock(content, BlockedDomains)
		if exists && newContent == content {
			res.OK = true
			res.Summary = fmt.Sprintf("已屏蔽 %d 个域名（无变化）", total)
			res.Steps = []Step{{Status: StepOK, Title: title, Summary: res.Summary}}
			res.Details = append(res.Details, "OK   hosts already up to date: "+env.HostsPath)
			return res
		}
		if err := ensureHostsBackup(env, content); err != nil {
			res.Summary = "写入 hosts 备份失败：" + friendlyError(err)
			res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
			res.Details = append(res.Details, "FAIL backup hosts: "+err.Error())
			return res
		}
		flushNote, err := writeHostsPlatform(env, newContent)
		if err != nil {
			res.Summary = "写入 hosts 失败：" + friendlyError(err)
			res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
			res.Details = append(res.Details, "FAIL write "+env.HostsPath+": "+err.Error())
			if flushNote != "" {
				res.Details = append(res.Details, "INFO "+flushNote)
			}
			return res
		}
		res.OK = true
		res.Summary = fmt.Sprintf("已屏蔽 %d 个域名", total)
		res.Steps = []Step{{Status: StepOK, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details,
			"OK   wrote "+env.HostsPath,
			fmt.Sprintf("     %d domains -> 0.0.0.0", total),
			"     backup: "+env.backupPath(hostsBackupName),
		)
		if flushNote != "" {
			res.Details = append(res.Details, "     "+flushNote)
		}
		return res
	}

	clean, found := stripManagedBlock(content)
	if !exists || !found {
		res.OK = true
		res.Summary = "域名屏蔽未开启（无变化）"
		res.Steps = []Step{{Status: StepSkip, Title: title, Summary: "未发现托管屏蔽段"}}
		res.Details = append(res.Details, "SKIP no managed hosts block in "+env.HostsPath)
		return res
	}
	flushNote, err := writeHostsPlatform(env, clean)
	if err != nil {
		res.Summary = "更新 hosts 失败：" + friendlyError(err)
		res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL write "+env.HostsPath+": "+err.Error())
		return res
	}
	res.OK = true
	res.Summary = "已解除域名屏蔽"
	res.Steps = []Step{{Status: StepOK, Title: title, Summary: res.Summary}}
	res.Details = append(res.Details, "OK   removed managed block from "+env.HostsPath)
	if flushNote != "" {
		res.Details = append(res.Details, "     "+flushNote)
	}
	return res
}

func ensureHostsBackup(env Env, original string) error {
	backup := env.backupPath(hostsBackupName)
	if _, err := os.Stat(backup); err == nil {
		return nil
	}
	if err := env.ensureBackupDir(); err != nil {
		return err
	}
	return os.WriteFile(backup, []byte(original), 0o600)
}

func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrNeedElevation) || errors.Is(err, fs.ErrPermission) {
		return "需要管理员权限"
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	if strings.Contains(low, "access is denied") || strings.Contains(low, "permission denied") || strings.Contains(low, "operation not permitted") {
		return "需要管理员权限"
	}
	if strings.Contains(msg, "User canceled") || strings.Contains(msg, "(-128)") {
		return "已取消管理员授权"
	}
	return msg
}

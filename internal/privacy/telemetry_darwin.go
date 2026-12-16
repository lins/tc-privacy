//go:build darwin

package privacy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	macTelemetryBackupPlist = "telemetry_mac_backup.plist"
	macTelemetryBackupMeta  = "telemetry_mac_meta.json"
)

type macTelemetryMeta struct {
	DomainExisted bool   `json:"domain_existed"`
	CreatedAt     string `json:"created_at"`
}

type darwinTelemetry struct {
	env Env
}

func newPlatformTelemetry(env Env) TelemetryBackend {
	return &darwinTelemetry{env: env}
}

func (d *darwinTelemetry) backupPlist() string {
	return d.env.backupPath(macTelemetryBackupPlist)
}

func (d *darwinTelemetry) backupMeta() string {
	return d.env.backupPath(macTelemetryBackupMeta)
}

func runDefaults(args ...string) (string, error) {
	cmd := exec.Command("/usr/bin/defaults", args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// exportOfficeDomain returns the XML plist for com.microsoft.office. A
// missing domain is reported as (nil, false, nil).
func exportOfficeDomain() ([]byte, bool, error) {
	cmd := exec.Command("/usr/bin/defaults", "export", macOfficeDomain, "-")
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		all := strings.ToLower(stdout.String() + "\n" + stderr.String())
		if strings.Contains(all, "does not exist") || strings.Contains(all, "not found") || stdout.Len() == 0 {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("defaults export: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return []byte(stdout.String()), true, nil
}

func (d *darwinTelemetry) Status() TelemetryStatus {
	data, exists, err := exportOfficeDomain()
	if err != nil {
		return TelemetryStatus{Disabled: false, Detail: "读取偏好失败：" + friendlyError(err)}
	}
	if !exists {
		return TelemetryStatus{Disabled: false, Detail: "未配置（0/3 项策略）"}
	}
	m, err := parseOfficePrefs(data)
	if err != nil {
		return TelemetryStatus{Disabled: false, Detail: "解析偏好失败：" + friendlyError(err)}
	}
	disabled, count := macTelemetryStatusFromPrefs(m)
	return TelemetryStatus{Disabled: disabled, Detail: fmt.Sprintf("%d/3 项策略已关闭", count)}
}

func (d *darwinTelemetry) ensureBackup() error {
	if _, err := os.Stat(d.backupMeta()); err == nil {
		return nil
	}
	if err := d.env.ensureBackupDir(); err != nil {
		return err
	}
	data, existed, err := exportOfficeDomain()
	if err != nil {
		return err
	}
	meta := macTelemetryMeta{DomainExisted: existed, CreatedAt: time.Now().Format(time.RFC3339)}
	if existed {
		if err := writeFileAtomic(d.backupPlist(), data, 0o600); err != nil {
			return err
		}
	}
	metaData, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(d.backupMeta(), metaData, 0o600)
}

func (d *darwinTelemetry) Disable() OpResult {
	res := OpResult{}
	const title = "关闭遥测"
	if err := d.ensureBackup(); err != nil {
		res.Summary = "备份原有偏好失败：" + friendlyError(err)
		res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL backup defaults: "+err.Error())
		return res
	}
	res.Details = append(res.Details, "backup meta: "+d.backupMeta())

	cmds := [][]string{
		{"write", macOfficeDomain, macUpdatesKey, "-dict-add", "enabled", "-bool", "false"},
		{"write", macOfficeDomain, macReportsKey, "-dict-add", "enabled", "-bool", "false"},
		{"write", macOfficeDomain, macNoFirstStartKey, "-bool", "true"},
	}
	failures := 0
	for _, args := range cmds {
		out, err := runDefaults(args...)
		if err != nil {
			failures++
			res.Details = append(res.Details, fmt.Sprintf("FAIL defaults %s: %v (%s)", strings.Join(args, " "), err, out))
			continue
		}
		res.Details = append(res.Details, "OK   defaults "+strings.Join(args, " "))
	}
	st := d.Status()
	res.Details = append(res.Details, "status: "+st.Detail)
	res.OK = st.Disabled && failures == 0
	if res.OK {
		res.Summary = "已关闭（3/3 项策略）"
	} else {
		res.Summary = "关闭未完成：" + st.Detail
	}
	status := StepOK
	if !res.OK {
		status = StepFail
	}
	res.Steps = []Step{{Status: status, Title: title, Summary: res.Summary}}
	return res
}

func (d *darwinTelemetry) Enable() OpResult {
	res := OpResult{}
	const title = "恢复遥测"
	failures := 0

	metaData, merr := os.ReadFile(d.backupMeta())
	if merr == nil {
		var meta macTelemetryMeta
		if err := json.Unmarshal(metaData, &meta); err != nil {
			res.Summary = "备份元数据损坏：" + friendlyError(err)
			res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
			res.Details = append(res.Details, "FAIL parse backup meta: "+err.Error())
			return res
		}
		if meta.DomainExisted {
			out, err := runDefaults("import", macOfficeDomain, d.backupPlist())
			if err != nil {
				failures++
				res.Details = append(res.Details, fmt.Sprintf("FAIL defaults import: %v (%s)", err, out))
			} else {
				res.Details = append(res.Details, "OK   defaults import "+macOfficeDomain+" "+d.backupPlist())
			}
		} else {
			out, err := runDefaults("delete", macOfficeDomain)
			if err != nil && !isDefaultsMissing(out) {
				failures++
				res.Details = append(res.Details, fmt.Sprintf("FAIL defaults delete %s: %v (%s)", macOfficeDomain, err, out))
			} else {
				res.Details = append(res.Details, "OK   defaults delete "+macOfficeDomain)
			}
		}
		if failures == 0 {
			_ = os.Remove(d.backupPlist())
			_ = os.Remove(d.backupMeta())
			res.Details = append(res.Details, "backup consumed")
		}
	} else if errors.Is(merr, os.ErrNotExist) {
		res.Details = append(res.Details, "no backup; deleting the three policy keys")
		for _, key := range []string{macUpdatesKey, macReportsKey, macNoFirstStartKey} {
			out, err := runDefaults("delete", macOfficeDomain, key)
			if err != nil && !isDefaultsMissing(out) {
				failures++
				res.Details = append(res.Details, fmt.Sprintf("FAIL defaults delete %s %s: %v (%s)", macOfficeDomain, key, err, out))
			} else {
				res.Details = append(res.Details, "DELETE "+key)
			}
		}
	} else {
		res.Summary = "读取备份失败：" + friendlyError(merr)
		res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL read backup meta: "+merr.Error())
		return res
	}

	st := d.Status()
	res.Details = append(res.Details, "status: "+st.Detail)
	res.OK = !st.Disabled && failures == 0
	switch {
	case res.OK:
		res.Summary = "遥测策略已恢复"
	case st.Disabled && failures == 0:
		res.Summary = "已恢复备份；策略仍为关闭状态（可能为原有配置）"
	default:
		res.Summary = "恢复未完成：" + st.Detail
	}
	status := StepOK
	if !res.OK {
		status = StepWarn
		if failures > 0 {
			status = StepFail
		}
	}
	res.Steps = []Step{{Status: status, Title: title, Summary: res.Summary}}
	return res
}

func isDefaultsMissing(out string) bool {
	low := strings.ToLower(out)
	return strings.Contains(low, "does not exist") || strings.Contains(low, "not found")
}

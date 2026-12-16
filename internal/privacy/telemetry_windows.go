//go:build windows

package privacy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const winTelemetryBackupName = "telemetry_win_backup.json"

type winPolicy struct {
	Root   string
	Subkey string
	Name   string
	Value  uint32
}

// The exact policy values think-cell reads. HKCU is always written; HKLM is
// written too when the process is elevated so machine-wide policy agrees.
var winPolicies = []winPolicy{
	{"HKCU", `SOFTWARE\Policies\think-cell\updates`, "enabled", 0},
	{"HKLM", `SOFTWARE\Policies\think-cell\updates`, "enabled", 0},
	{"HKCU", `SOFTWARE\Policies\think-cell\reports`, "enabled", 0},
	{"HKLM", `SOFTWARE\Policies\think-cell\reports`, "enabled", 0},
	{"HKCU", `SOFTWARE\Policies\think-cell`, "nofirststart", 1},
	{"HKLM", `SOFTWARE\Policies\think-cell`, "nofirststart", 1},
}

type winRegValue struct {
	Root   string `json:"root"`
	Subkey string `json:"subkey"`
	Name   string `json:"name"`
	Exists bool   `json:"exists"`
	Value  uint32 `json:"value"`
	Type   uint32 `json:"type"`
}

type winRegBackup struct {
	Values []winRegValue `json:"values"`
}

type winRegStore interface {
	Read(root, subkey, name string) (exists bool, value uint32, typ uint32, err error)
	Write(root, subkey, name string, value uint32) error
	Delete(root, subkey, name string) error
}

type realWinRegStore struct{}

func winHive(root string) registry.Key {
	if root == "HKLM" {
		return registry.LOCAL_MACHINE
	}
	return registry.CURRENT_USER
}

func (realWinRegStore) Read(root, subkey, name string) (bool, uint32, uint32, error) {
	k, err := registry.OpenKey(winHive(root), subkey, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, 0, 0, nil
		}
		return false, 0, 0, err
	}
	defer k.Close()
	val, typ, err := k.GetIntegerValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, 0, 0, nil
		}
		// A value of another type still exists and conflicts with our DWORD.
		if errors.Is(err, registry.ErrUnexpectedType) {
			return true, 0xFFFFFFFF, typ, nil
		}
		return false, 0, 0, err
	}
	if typ != registry.DWORD {
		return true, 0xFFFFFFFF, typ, nil
	}
	return true, uint32(val), typ, nil
}

func (realWinRegStore) Write(root, subkey, name string, value uint32) error {
	k, _, err := registry.CreateKey(winHive(root), subkey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, value)
}

func (realWinRegStore) Delete(root, subkey, name string) error {
	k, err := registry.OpenKey(winHive(root), subkey, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

type windowsTelemetry struct {
	env      Env
	store    winRegStore
	elevated func() bool
}

func newPlatformTelemetry(env Env) TelemetryBackend {
	return &windowsTelemetry{env: env, store: realWinRegStore{}, elevated: IsElevated}
}

func (w *windowsTelemetry) backupPath() string {
	return w.env.backupPath(winTelemetryBackupName)
}

func (w *windowsTelemetry) readAll() ([]winRegValue, error) {
	out := make([]winRegValue, 0, len(winPolicies))
	for _, p := range winPolicies {
		exists, val, typ, err := w.store.Read(p.Root, p.Subkey, p.Name)
		if err != nil {
			return nil, fmt.Errorf("read %s\\%s\\%s: %w", p.Root, p.Subkey, p.Name, err)
		}
		out = append(out, winRegValue{Root: p.Root, Subkey: p.Subkey, Name: p.Name, Exists: exists, Value: val, Type: typ})
	}
	return out, nil
}

func (w *windowsTelemetry) Status() TelemetryStatus {
	vals, err := w.readAll()
	if err != nil {
		return TelemetryStatus{Disabled: false, Detail: "读取策略失败：" + friendlyError(err)}
	}
	hkcuOK, hkcuAny := 0, 0
	hklmOK, hklmAny, hklmConflict := 0, 0, 0
	for i, p := range winPolicies {
		v := vals[i]
		match := v.Exists && v.Type == registry.DWORD && v.Value == p.Value
		if p.Root == "HKCU" {
			if match {
				hkcuOK++
			}
			if v.Exists {
				hkcuAny++
			}
		} else {
			if match {
				hklmOK++
			}
			if v.Exists {
				hklmAny++
				if !match {
					hklmConflict++
				}
			}
		}
	}
	// Effective policy: a complete HKLM machine policy disables telemetry on
	// its own; otherwise HKCU must be complete and HKLM must not contradict it.
	disabled := hklmOK == 3 || (hkcuOK == 3 && hklmConflict == 0)
	var parts []string
	parts = append(parts, fmt.Sprintf("HKCU %d/3", hkcuOK))
	switch {
	case hklmOK == 3:
		parts = append(parts, "HKLM 3/3")
	case hklmConflict > 0:
		parts = append(parts, "HKLM 存在冲突")
	case hklmAny > 0:
		parts = append(parts, fmt.Sprintf("HKLM %d/3", hklmOK))
	default:
		parts = append(parts, "HKLM 未设置")
	}
	detail := strings.Join(parts, " · ")
	if !disabled && hkcuOK < 3 {
		detail += fmt.Sprintf(" · HKCU 已配置 %d/3", hkcuAny)
	}
	return TelemetryStatus{Disabled: disabled, Detail: detail}
}

func (w *windowsTelemetry) ensureBackup() error {
	path := w.backupPath()
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	vals, err := w.readAll()
	if err != nil {
		return err
	}
	if err := w.env.ensureBackupDir(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(winRegBackup{Values: vals}, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o600)
}

func (w *windowsTelemetry) Disable() OpResult {
	res := OpResult{}
	const title = "关闭遥测"
	if err := w.ensureBackup(); err != nil {
		res.Summary = "备份原有策略失败：" + friendlyError(err)
		res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL backup registry: "+err.Error())
		return res
	}
	res.Details = append(res.Details, "backup: "+w.backupPath())

	admin := w.elevated()
	failures := 0
	for _, p := range winPolicies {
		path := p.Root + `\` + p.Subkey + `\` + p.Name
		if p.Root == "HKLM" && !admin {
			exists, val, typ, err := w.store.Read(p.Root, p.Subkey, p.Name)
			if err == nil && exists && typ == registry.DWORD && val == p.Value {
				res.Details = append(res.Details, "OK   "+path+" already = "+fmt.Sprint(p.Value))
				continue
			}
			res.addWarning("HKLM 策略需要管理员权限，已仅写入 HKCU")
			res.Details = append(res.Details, "SKIP "+path+" (not elevated)")
			continue
		}
		if err := w.store.Write(p.Root, p.Subkey, p.Name, p.Value); err != nil {
			failures++
			res.Details = append(res.Details, "FAIL "+path+": "+err.Error())
			continue
		}
		res.Details = append(res.Details, fmt.Sprintf("OK   %s = %d", path, p.Value))
	}
	st := w.Status()
	res.Details = append(res.Details, "status: "+st.Detail)
	res.OK = st.Disabled && failures == 0
	switch {
	case res.OK && admin:
		res.Summary = "已关闭（HKCU + HKLM 策略）"
	case res.OK:
		res.Summary = "已关闭（HKCU 策略）"
	default:
		res.Summary = "关闭未完成：" + st.Detail
	}
	status := StepOK
	if !res.OK {
		status = StepFail
	}
	res.Steps = []Step{{Status: status, Title: title, Summary: res.Summary}}
	return res
}

func (w *windowsTelemetry) Enable() OpResult {
	res := OpResult{}
	const title = "恢复遥测"
	admin := w.elevated()
	failures := 0
	warnings := 0

	data, berr := os.ReadFile(w.backupPath())
	if berr == nil {
		var backup winRegBackup
		if err := json.Unmarshal(data, &backup); err != nil {
			res.Summary = "备份文件损坏：" + friendlyError(err)
			res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
			res.Details = append(res.Details, "FAIL parse backup: "+err.Error())
			return res
		}
		res.Details = append(res.Details, "restore from "+w.backupPath())
		for _, v := range backup.Values {
			path := v.Root + `\` + v.Subkey + `\` + v.Name
			if v.Root == "HKLM" && !admin {
				exists, val, typ, _ := w.store.Read(v.Root, v.Subkey, v.Name)
				alreadySame := exists == v.Exists && (!v.Exists || (typ == registry.DWORD && val == v.Value))
				if alreadySame {
					continue
				}
				warnings++
				res.addWarning("恢复 HKLM 策略需要管理员权限")
				res.Details = append(res.Details, "SKIP "+path+" (not elevated)")
				continue
			}
			if v.Exists {
				if err := w.store.Write(v.Root, v.Subkey, v.Name, v.Value); err != nil {
					failures++
					res.Details = append(res.Details, "FAIL restore "+path+": "+err.Error())
				} else {
					res.Details = append(res.Details, fmt.Sprintf("RESTORE %s = %d", path, v.Value))
				}
			} else {
				if err := w.store.Delete(v.Root, v.Subkey, v.Name); err != nil {
					failures++
					res.Details = append(res.Details, "FAIL delete "+path+": "+err.Error())
				} else {
					res.Details = append(res.Details, "DELETE  "+path)
				}
			}
		}
		if failures == 0 && warnings == 0 {
			_ = os.Remove(w.backupPath())
			res.Details = append(res.Details, "backup consumed: "+w.backupPath())
		}
	} else if errors.Is(berr, os.ErrNotExist) {
		res.Details = append(res.Details, "no backup; removing policy values that match this tool")
		for _, p := range winPolicies {
			path := p.Root + `\` + p.Subkey + `\` + p.Name
			exists, val, typ, err := w.store.Read(p.Root, p.Subkey, p.Name)
			if err != nil || !exists {
				continue
			}
			if typ != registry.DWORD || val != p.Value {
				res.Details = append(res.Details, fmt.Sprintf("KEEP %s = %d (not written by this tool)", path, val))
				continue
			}
			if p.Root == "HKLM" && !admin {
				warnings++
				res.addWarning("移除 HKLM 策略需要管理员权限")
				res.Details = append(res.Details, "SKIP "+path+" (not elevated)")
				continue
			}
			if err := w.store.Delete(p.Root, p.Subkey, p.Name); err != nil {
				failures++
				res.Details = append(res.Details, "FAIL delete "+path+": "+err.Error())
			} else {
				res.Details = append(res.Details, "DELETE  "+path)
			}
		}
	} else {
		res.Summary = "读取备份失败：" + friendlyError(berr)
		res.Steps = []Step{{Status: StepFail, Title: title, Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL read backup: "+berr.Error())
		return res
	}

	st := w.Status()
	res.Details = append(res.Details, "status: "+st.Detail)
	res.OK = !st.Disabled && failures == 0 && warnings == 0
	switch {
	case res.OK:
		res.Summary = "遥测策略已恢复"
	case st.Disabled && failures == 0 && warnings == 0:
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

// sortedWinPolicies is kept for stable test diagnostics.
func sortedWinPolicies() []string {
	out := make([]string, 0, len(winPolicies))
	for _, p := range winPolicies {
		out = append(out, p.Root+`\`+p.Subkey+`\`+p.Name)
	}
	sort.Strings(out)
	return out
}

package privacy

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// newSystemGUID returns the 26-character uppercase base32 systemid used by
// think-cell's settings.xml (m_strGuid).
func newSystemGUID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

var (
	reGUID       = regexp.MustCompile(`<m_strGuid>([^<]*)</m_strGuid>`)
	reGUIDEmpty  = regexp.MustCompile(`<m_strGuid\s*/>`)
	reLicenseKey = regexp.MustCompile(`<m_strLicenseKey>.*?</m_strLicenseKey>`)
	rePersistEnd = regexp.MustCompile(`</PersistentType>`)
	reCounters   = regexp.MustCompile(`<TelemetryCounters>([^<]*)</TelemetryCounters>`)
	reKeyLicInfo = regexp.MustCompile(`<m_veckeylicinfo(?:\s[^>]*)?/>|<m_veckeylicinfo(?:\s[^>]*)?>.*?</m_veckeylicinfo>`)
)

// findSettingsFiles locates think-cell settings.xml files in the roaming and
// local profile locations for the current platform.
func findSettingsFiles(env Env) []string {
	var patterns []string
	switch env.GOOS {
	case "windows":
		if env.AppData != "" {
			patterns = append(patterns, filepath.Join(env.AppData, "think-cell*", "settings.xml"))
		}
		if env.LocalAppData != "" {
			patterns = append(patterns, filepath.Join(env.LocalAppData, "think-cell*", "settings.xml"))
		}
	case "darwin":
		patterns = append(patterns, filepath.Join(env.Home, "Library", "Application Support", "think-cell*", "settings.xml"))
	default:
		patterns = append(patterns, filepath.Join(env.Home, ".config", "think-cell*", "settings.xml"))
	}
	seen := make(map[string]bool)
	var out []string
	for _, pat := range patterns {
		matches, _ := filepath.Glob(pat)
		sort.Strings(matches)
		for _, m := range matches {
			fi, err := os.Stat(m)
			if err != nil || fi.IsDir() {
				continue
			}
			key := filepath.Clean(m)
			if env.GOOS == "windows" {
				key = strings.ToLower(key)
			}
			if !seen[key] {
				seen[key] = true
				out = append(out, m)
			}
		}
	}
	return out
}

func clearChildren(xmlText, tag string) (string, bool) {
	pat := regexp.MustCompile(`<` + regexp.QuoteMeta(tag) + `(?:\s[^>]*)?>.*?</` + regexp.QuoteMeta(tag) + `>`)
	next := pat.ReplaceAllString(xmlText, "<"+tag+"/>")
	return next, next != xmlText
}

func removeTag(xmlText, tag string) (string, bool) {
	pat := regexp.MustCompile(`<` + regexp.QuoteMeta(tag) + `(?:\s[^>]*)?/>|<` + regexp.QuoteMeta(tag) + `(?:\s[^>]*)?>.*?</` + regexp.QuoteMeta(tag) + `>`)
	next := pat.ReplaceAllString(xmlText, "")
	return next, next != xmlText
}

func setGUID(xmlText, newGUID string) (string, string, bool) {
	if m := reGUID.FindStringSubmatch(xmlText); m != nil {
		old := m[1]
		return reGUID.ReplaceAllString(xmlText, "<m_strGuid>"+newGUID+"</m_strGuid>"), old, true
	}
	if reGUIDEmpty.MatchString(xmlText) {
		return reGUIDEmpty.ReplaceAllString(xmlText, "<m_strGuid>"+newGUID+"</m_strGuid>"), "", true
	}
	if loc := reLicenseKey.FindStringIndex(xmlText); loc != nil {
		return xmlText[:loc[1]] + "<m_strGuid>" + newGUID + "</m_strGuid>" + xmlText[loc[1]:], "", true
	}
	if loc := rePersistEnd.FindStringIndex(xmlText); loc != nil {
		return xmlText[:loc[0]] + "<m_strGuid>" + newGUID + "</m_strGuid>" + xmlText[loc[0]:], "", true
	}
	return xmlText, "", false
}

func resetTelemetryCounters(xmlText string) (string, bool) {
	changed := false
	next := reCounters.ReplaceAllStringFunc(xmlText, func(m string) string {
		sub := reCounters.FindStringSubmatch(m)
		raw := strings.TrimSpace(sub[1])
		rawBytes, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			next := "<TelemetryCounters>AAAA</TelemetryCounters>"
			if next != m {
				changed = true
			}
			return next
		}
		zero := base64.StdEncoding.EncodeToString(make([]byte, len(rawBytes)))
		repl := "<TelemetryCounters>" + zero + "</TelemetryCounters>"
		if repl != m {
			changed = true
		}
		return repl
	})
	return next, changed
}

func resetKeyLicInfo(xmlText string) (string, bool) {
	const cleared = `<m_veckeylicinfo length="0"/>`
	next := reKeyLicInfo.ReplaceAllString(xmlText, cleared)
	return next, next != xmlText
}

// resetSettingsXML applies the fingerprint reset to one settings.xml body.
// It returns the old GUID (when present) and a human-readable change list.
func resetSettingsXML(xmlText, newGUID string) (string, string, []string) {
	var changes []string
	next, oldGUID, ok := setGUID(xmlText, newGUID)
	if ok {
		changes = append(changes, fmt.Sprintf("m_strGuid %s -> %s", displayOld(oldGUID), newGUID))
	} else {
		changes = append(changes, "m_strGuid not found")
	}
	for _, tag := range []string{"m_setnTelemetryFeature", "m_setetelfeat", "m_setnTrainingEvent", "m_setnTrainingDismissed"} {
		if n, hit := clearChildren(next, tag); hit {
			next = n
			changes = append(changes, "cleared "+tag)
		}
	}
	if n, hit := resetTelemetryCounters(next); hit {
		next = n
		changes = append(changes, "zeroed TelemetryCounters")
	}
	if n, hit := resetKeyLicInfo(next); hit {
		next = n
		changes = append(changes, "cleared m_veckeylicinfo")
	}
	for _, tag := range []string{"m_tpLicenseKeyDialogLastOpen", "m_hashLastMessageClicked"} {
		if n, hit := removeTag(next, tag); hit {
			next = n
			changes = append(changes, "removed "+tag)
		}
	}
	return next, oldGUID, changes
}

func displayOld(guid string) string {
	if guid == "" {
		return "(none)"
	}
	return guid
}

func isWellFormedXML(xmlText string) bool {
	dec := xml.NewDecoder(strings.NewReader(xmlText))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return true
		}
		if err != nil {
			return false
		}
	}
}

func uniqueBackupPath(base, ts string) string {
	candidate := fmt.Sprintf("%s.tc-fp-%s.bak", base, ts)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	for i := 2; ; i++ {
		candidate = fmt.Sprintf("%s.tc-fp-%s-%d.bak", base, ts, i)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

// officeRunning reports PowerPoint/Excel processes that could overwrite the
// rewritten settings.xml when they exit. It is advisory only.
func officeRunning(env Env) []string {
	if env.DirectFS || env.GOOS != runtime.GOOS {
		return nil
	}
	var found []string
	switch env.GOOS {
	case "windows":
		cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
		configureHiddenCommand(cmd)
		out, err := cmd.Output()
		if err != nil {
			return nil
		}
		wanted := map[string]bool{"POWERPNT.EXE": true, "EXCEL.EXE": true}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			name := strings.Trim(strings.SplitN(line, ",", 2)[0], `"`)
			upper := strings.ToUpper(name)
			if wanted[upper] {
				found = append(found, upper)
			}
		}
	case "darwin":
		for _, name := range []string{"Microsoft PowerPoint", "Microsoft Excel"} {
			if exec.Command("pgrep", "-x", name).Run() == nil {
				found = append(found, name)
			}
		}
	}
	sort.Strings(found)
	// Deduplicate.
	out := found[:0]
	for _, n := range found {
		if len(out) == 0 || out[len(out)-1] != n {
			out = append(out, n)
		}
	}
	return out
}

// resetFingerprint implements the "重置设备指纹" step. It creates one fresh
// GUID per run, rewrites every settings.xml, syncs settings.xml.bak, scrubs
// the old GUID from logs, and keeps timestamped backups.
func resetFingerprint(env Env) OpResult {
	res := OpResult{}
	files := findSettingsFiles(env)
	if len(files) == 0 {
		res.OK = true
		res.Summary = "未找到 think-cell 配置，已跳过"
		res.Steps = []Step{{Status: StepSkip, Title: "重置设备指纹", Summary: "未找到 think-cell 配置"}}
		res.Details = append(res.Details, "SKIP no think-cell settings.xml found")
		return res
	}
	newGUID, err := newSystemGUID()
	if err != nil {
		res.Summary = "生成新 GUID 失败：" + friendlyError(err)
		res.Steps = []Step{{Status: StepFail, Title: "重置设备指纹", Summary: res.Summary}}
		res.Details = append(res.Details, "FAIL generate guid: "+err.Error())
		return res
	}

	if running := officeRunning(env); len(running) > 0 {
		res.addWarning("检测到 " + strings.Join(running, " / ") + " 正在运行，请重启 Office 使新指纹生效")
		res.Details = append(res.Details, "WARN Office running: "+strings.Join(running, ", "))
	}

	ts := time.Now().Format("20060102-150405")
	oldGUIDs := make(map[string]bool)
	var changedFiles []string
	var failures int
	var logFiles []string

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			failures++
			res.Details = append(res.Details, "FAIL read "+path+": "+err.Error())
			continue
		}
		xmlText := string(raw)
		next, oldGUID, changes := resetSettingsXML(xmlText, newGUID)
		if oldGUID != "" {
			oldGUIDs[oldGUID] = true
		}
		if !isWellFormedXML(next) {
			failures++
			res.Details = append(res.Details, "FAIL "+path+": rewritten XML is not well-formed; skipped")
			continue
		}
		bak := uniqueBackupPath(path, ts)
		if err := os.WriteFile(bak, raw, 0o600); err != nil {
			failures++
			res.Details = append(res.Details, "FAIL backup "+path+": "+err.Error())
			continue
		}
		if err := writeFilePreserve(path, []byte(next)); err != nil {
			failures++
			res.Details = append(res.Details, "FAIL write "+path+": "+err.Error())
			continue
		}
		changedFiles = append(changedFiles, path)
		res.Details = append(res.Details, "OK   "+path+": new m_strGuid="+newGUID)
		for _, c := range changes {
			res.Details = append(res.Details, "     - "+c)
		}
		res.Details = append(res.Details, "     backup: "+bak)

		// Keep settings.xml.bak in sync so the old identity cannot come back.
		bakPath := filepath.Join(filepath.Dir(path), "settings.xml.bak")
		if braw, err := os.ReadFile(bakPath); err == nil {
			bnext, bold, bchanges := resetSettingsXML(string(braw), newGUID)
			if bold != "" {
				oldGUIDs[bold] = true
			}
			if isWellFormedXML(bnext) && len(bchanges) > 0 {
				bbak := uniqueBackupPath(bakPath, ts)
				if err := os.WriteFile(bbak, braw, 0o600); err == nil {
					if err := writeFilePreserve(bakPath, []byte(bnext)); err == nil {
						res.Details = append(res.Details, "OK   "+bakPath+": reset too")
					} else {
						res.Details = append(res.Details, "WARN update "+bakPath+": "+err.Error())
					}
				} else {
					res.Details = append(res.Details, "WARN backup "+bakPath+": "+err.Error())
				}
			}
		}
	}

	// Scrub old systemids from local think-cell logs.
	if len(oldGUIDs) > 0 {
		seenDirs := make(map[string]bool)
		for _, path := range files {
			dir := filepath.Dir(path)
			if seenDirs[dir] {
				continue
			}
			seenDirs[dir] = true
			matches, _ := filepath.Glob(filepath.Join(dir, "*.log"))
			sort.Strings(matches)
			for _, lp := range matches {
				raw, err := os.ReadFile(lp)
				if err != nil {
					res.Details = append(res.Details, "WARN scrub "+lp+": "+err.Error())
					continue
				}
				text := string(raw)
				next := text
				count := 0
				for old := range oldGUIDs {
					if old == "" || old == newGUID {
						continue
					}
					if n := strings.Count(next, old); n > 0 {
						count += n
						next = strings.ReplaceAll(next, old, newGUID)
					}
				}
				if count == 0 {
					continue
				}
				if err := writeFilePreserve(lp, []byte(next)); err != nil {
					res.Details = append(res.Details, "WARN scrub "+lp+": "+err.Error())
				} else {
					logFiles = append(logFiles, lp)
					res.Details = append(res.Details, fmt.Sprintf("OK   %s: replaced %d old systemid occurrence(s)", lp, count))
				}
			}
		}
	}

	// Record the reset for the UI and for compatibility with the Python tools.
	now := time.Now()
	summary := &FingerprintSummary{
		Timestamp: now.Format(time.RFC3339),
		GUID:      newGUID,
		FileCount: len(changedFiles),
		Files:     changedFiles,
	}
	state := loadState(env)
	state.LastFingerprint = summary
	if err := saveState(env, state); err != nil {
		res.addWarning("保存指纹记录失败：" + friendlyError(err))
		res.Details = append(res.Details, "WARN save state: "+err.Error())
	}
	legacy := map[string]any{
		"timestamp": ts,
		"old_guids": sortedKeys(oldGUIDs),
		"new_guid":  newGUID,
		"files":     changedFiles,
		"log_files": logFiles,
	}
	if data, err := json.MarshalIndent(legacy, "", "  "); err == nil && env.Home != "" {
		_ = os.WriteFile(filepath.Join(env.Home, ".tc_fingerprint_backup.json"), data, 0o600)
	}

	if failures > 0 || len(changedFiles) == 0 {
		res.OK = false
		res.Summary = fmt.Sprintf("指纹重置未完成（%d/%d 个文件失败）", failures, len(files))
		res.Steps = []Step{{Status: StepFail, Title: "重置设备指纹", Summary: res.Summary}}
		return res
	}
	res.OK = true
	res.Summary = fmt.Sprintf("%d 个文件已重置", len(changedFiles))
	res.Steps = []Step{{Status: StepOK, Title: "重置设备指纹", Summary: fmt.Sprintf("%d 个文件已重置 · 新 GUID %s", len(changedFiles), shortGUID(newGUID))}}
	res.Details = append(res.Details, "new systemid: "+newGUID)
	return res
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func shortGUID(guid string) string {
	if len(guid) <= 8 {
		return guid
	}
	return guid[:8] + "…"
}

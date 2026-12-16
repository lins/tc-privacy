package privacy

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func testThinkCellDir(env Env, name string) string {
	switch env.GOOS {
	case "windows":
		return filepath.Join(env.AppData, name)
	case "darwin":
		return filepath.Join(env.Home, "Library", "Application Support", name)
	default:
		return filepath.Join(env.Home, ".config", name)
	}
}

func settingsPathForTest(svc *Service) string {
	return filepath.Join(testThinkCellDir(svc.env, "think-cell_3000"), "settings.xml")
}

func readFileForTest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestResetFingerprint(t *testing.T) {
	svc, _ := newTestService(t, true)
	path := settingsPathForTest(svc)
	res := svc.ResetFingerprint()
	if !res.OK {
		t.Fatalf("ResetFingerprint failed: %+v", res)
	}
	if len(res.Steps) != 1 || res.Steps[0].Status != StepOK {
		t.Fatalf("unexpected steps: %+v", res.Steps)
	}
	got := readFileForTest(t, path)
	if strings.Contains(got, demoOldGUID) {
		t.Fatalf("old GUID still present in settings.xml")
	}
	if !isWellFormedXML(got) {
		t.Fatalf("rewritten XML is not well-formed")
	}
	m := regexp.MustCompile(`<m_strGuid>([A-Z2-7]{26})</m_strGuid>`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("new GUID not found or malformed: %s", got)
	}
	newGUID := m[1]
	if newGUID == demoOldGUID {
		t.Fatalf("GUID did not change")
	}
	if strings.Contains(got, "m_setnTelemetryFeature>AQIDBA") || strings.Contains(got, "m_setetelfeat>BQYH") {
		t.Errorf("telemetry feature bitmaps were not cleared")
	}
	if !strings.Contains(got, "<m_setnTelemetryFeature/>") || !strings.Contains(got, "<m_setetelfeat/>") {
		t.Errorf("cleared feature tags missing: %s", got)
	}
	counters := regexp.MustCompile(`<TelemetryCounters>([^<]*)</TelemetryCounters>`).FindStringSubmatch(got)
	if counters == nil {
		t.Fatalf("TelemetryCounters missing")
	}
	raw, err := base64.StdEncoding.DecodeString(counters[1])
	if err != nil || len(raw) != 8 {
		t.Fatalf("TelemetryCounters = %q decoded=%v err=%v, want 8 zero bytes", counters[1], raw, err)
	}
	for _, b := range raw {
		if b != 0 {
			t.Fatalf("TelemetryCounters not zeroed: %v", raw)
		}
	}
	if !strings.Contains(got, `<m_veckeylicinfo length="0"/>`) {
		t.Errorf("m_veckeylicinfo not cleared")
	}
	for _, tag := range []string{"m_tpLicenseKeyDialogLastOpen", "m_hashLastMessageClicked", "m_setnTrainingEvent>AQ", "m_setnTrainingDismissed>Ag"} {
		if strings.Contains(got, tag) {
			t.Errorf("tag %q still present", tag)
		}
	}
	// settings.xml.bak is synced, and its own backup was created.
	bak := readFileForTest(t, filepath.Join(filepath.Dir(path), "settings.xml.bak"))
	if strings.Contains(bak, demoOldGUID) || !strings.Contains(bak, newGUID) {
		t.Errorf("settings.xml.bak not synced")
	}
	// Logs have old GUID scrubbed.
	logText := readFileForTest(t, filepath.Join(filepath.Dir(path), "think-cell.log"))
	if strings.Contains(logText, demoOldGUID) || !strings.Contains(logText, newGUID) {
		t.Errorf("log not scrubbed: %s", logText)
	}
	// Timestamped backups exist.
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "settings.xml.tc-fp-*.bak"))
	if len(matches) == 0 {
		t.Errorf("no timestamped settings backup")
	}
	bakMatches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "settings.xml.bak.tc-fp-*.bak"))
	if len(bakMatches) == 0 {
		t.Errorf("no timestamped settings.xml.bak backup")
	}
	// Legacy and new state records exist.
	if _, err := os.Stat(filepath.Join(svc.env.Home, ".tc_fingerprint_backup.json")); err != nil {
		t.Errorf("legacy fingerprint backup missing: %v", err)
	}
	st := loadState(svc.env)
	if st.LastFingerprint == nil || st.LastFingerprint.GUID != newGUID || st.LastFingerprint.FileCount != 1 {
		t.Errorf("state last fingerprint = %+v", st.LastFingerprint)
	}
	snap := svc.Status()
	if snap.FingerprintFiles != 1 || snap.LastFingerprintGUID != newGUID || snap.LastFingerprint == "" {
		t.Errorf("snapshot fingerprint fields = %+v", snap)
	}
}

func TestResetFingerprintMissingSettings(t *testing.T) {
	svc, _ := newTestService(t, false)
	res := svc.ResetFingerprint()
	if !res.OK {
		t.Fatalf("missing settings should be a clean skip, got %+v", res)
	}
	if len(res.Steps) != 1 || res.Steps[0].Status != StepSkip {
		t.Fatalf("steps = %+v, want skip", res.Steps)
	}
	if res.Summary == "" || !strings.Contains(res.Summary, "跳过") {
		t.Errorf("summary = %q", res.Summary)
	}
}

func TestResetFingerprintSkipsMalformedXML(t *testing.T) {
	svc, _ := newTestService(t, false)
	dir := testThinkCellDir(svc.env, "think-cell_bad")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "settings.xml")
	original := `<root><PersistentType><m_strGuid>AAAAAAAAAAAAAAAAAAAAAAAAAA</m_strGuid>`
	if err := os.WriteFile(bad, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	res := svc.ResetFingerprint()
	if res.OK {
		t.Fatalf("malformed XML should fail, got %+v", res)
	}
	if got := readFileForTest(t, bad); got != original {
		t.Errorf("malformed file was modified")
	}
}

func TestUpdateURLHostIsBlocked(t *testing.T) {
	// The update endpoint carries the license key in its query string. hosts
	// matches by hostname, so blocking update.appcom.think-cell.com covers
	// every path and query under it, including this exact URL.
	raw := "https://update.appcom.think-cell.com/?licensekey=XXXXX-XXXXX-XXXXX-XXXXX-XXXXX"
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %s: %v", raw, err)
	}
	if u.Host != "update.appcom.think-cell.com" {
		t.Fatalf("unexpected host %q", u.Host)
	}
	found := false
	for _, d := range BlockedDomains {
		if strings.EqualFold(d, u.Host) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("update host %q is not in BlockedDomains", u.Host)
	}

	svc, _ := newTestService(t, false)
	res := svc.SetDomainBlock(true)
	if !res.OK {
		t.Fatalf("SetDomainBlock(true) failed: %+v", res)
	}
	hosts := readFileForTest(t, svc.env.HostsPath)
	if !strings.Contains(hosts, "0.0.0.0 update.appcom.think-cell.com") {
		t.Errorf("hosts does not block the update host: %q", hosts)
	}
	if !svc.Status().DomainsBlocked {
		t.Errorf("status does not report domains blocked")
	}
}

func TestHostsBlockUnblock(t *testing.T) {
	svc, _ := newTestService(t, false)
	original := "127.0.0.1 localhost\r\n::1 localhost\r\n# keep me\r\n0.0.0.0 example.invalid\r\n"
	if err := os.WriteFile(svc.env.HostsPath, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	res := svc.SetDomainBlock(true)
	if !res.OK {
		t.Fatalf("block failed: %+v", res)
	}
	got := readFileForTest(t, svc.env.HostsPath)
	for _, d := range BlockedDomains {
		if !strings.Contains(got, "0.0.0.0 "+d+"\r\n") {
			t.Errorf("domain %s not blocked with CRLF: %q", d, got)
		}
	}
	for _, keep := range []string{"127.0.0.1 localhost", "::1 localhost", "# keep me", "0.0.0.0 example.invalid"} {
		if !strings.Contains(got, keep) {
			t.Errorf("unrelated hosts line lost: %q", keep)
		}
	}
	if !strings.Contains(got, hostsBeginMarker+"\r\n") || !strings.Contains(got, hostsEndMarker+"\r\n") {
		t.Errorf("managed block markers missing or wrong EOL")
	}
	backup, err := os.ReadFile(svc.env.backupPath(hostsBackupName))
	if err != nil || string(backup) != original {
		t.Errorf("hosts backup = %q err=%v, want original", string(backup), err)
	}
	snap := svc.Status()
	if !snap.DomainsBlocked || snap.BlockedDomains != len(BlockedDomains) || snap.TotalDomains != len(BlockedDomains) {
		t.Errorf("status after block = %+v", snap)
	}
	// Idempotent.
	again := svc.SetDomainBlock(true)
	if !again.OK || !strings.Contains(again.Summary, "无变化") {
		t.Errorf("second block should be a no-op: %+v", again)
	}
	// Unblock removes only our block.
	off := svc.SetDomainBlock(false)
	if !off.OK {
		t.Fatalf("unblock failed: %+v", off)
	}
	after := readFileForTest(t, svc.env.HostsPath)
	if strings.Contains(after, hostsBeginMarker) || strings.Contains(after, "think-cell.com") {
		t.Errorf("managed block still present: %q", after)
	}
	for _, keep := range []string{"127.0.0.1 localhost", "::1 localhost", "# keep me", "0.0.0.0 example.invalid"} {
		if !strings.Contains(after, keep) {
			t.Errorf("unrelated hosts line lost after unblock: %q", keep)
		}
	}
	if svc.Status().DomainsBlocked {
		t.Errorf("status still blocked after unblock")
	}
}

func TestHostsPartialBlockIsNotBlocked(t *testing.T) {
	svc, _ := newTestService(t, false)
	partial := "127.0.0.1 localhost\n" + hostsBeginMarker + "\n0.0.0.0 update.appcom.think-cell.com\n" + hostsEndMarker + "\n"
	if err := os.WriteFile(svc.env.HostsPath, []byte(partial), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := svc.Status()
	if snap.DomainsBlocked || snap.BlockedDomains != 1 {
		t.Errorf("partial block status = blocked:%v count:%d, want false/1", snap.DomainsBlocked, snap.BlockedDomains)
	}
	if !strings.Contains(snap.HostsDetail, "部分") {
		t.Errorf("detail = %q", snap.HostsDetail)
	}
	res := svc.SetDomainBlock(true)
	if !res.OK {
		t.Fatalf("repair block failed: %+v", res)
	}
	if snap := svc.Status(); !snap.DomainsBlocked || snap.BlockedDomains != len(BlockedDomains) {
		t.Errorf("repaired status = %+v", snap)
	}
}

func TestEnableAllOrderAndDisableAll(t *testing.T) {
	svc, tb := newTestService(t, true)
	path := settingsPathForTest(svc)

	var guidSeenAtTelemetry string
	var hostsAtTelemetry string
	tb.onChange = func(disabled bool) {
		if !disabled {
			return
		}
		text := readFileForTest(t, path)
		if m := regexp.MustCompile(`<m_strGuid>([^<]+)</m_strGuid>`).FindStringSubmatch(text); m != nil {
			guidSeenAtTelemetry = m[1]
		}
		hostsAtTelemetry = readFileForTest(t, svc.env.HostsPath)
	}

	if !svc.NeedsFirstRun() {
		t.Fatalf("fresh service should need first run")
	}
	res := svc.EnableAll()
	if !res.OK {
		t.Fatalf("EnableAll failed: %+v", res)
	}
	if len(res.Steps) != 3 {
		t.Fatalf("steps = %+v, want 3", res.Steps)
	}
	for i, want := range []string{"① 重置设备指纹", "② 关闭遥测", "③ 域名屏蔽"} {
		if res.Steps[i].Title != want {
			t.Errorf("step %d title = %q, want %q", i, res.Steps[i].Title, want)
		}
	}
	if guidSeenAtTelemetry == "" || guidSeenAtTelemetry == demoOldGUID {
		t.Errorf("fingerprint was not reset before telemetry disable; guid seen = %q", guidSeenAtTelemetry)
	}
	if strings.Contains(hostsAtTelemetry, hostsBeginMarker) {
		t.Errorf("hosts was already modified when telemetry was disabled; order is wrong")
	}
	snap := svc.Status()
	if !snap.TelemetryOff || !snap.DomainsBlocked || snap.BlockedDomains != len(BlockedDomains) {
		t.Errorf("status after EnableAll = %+v", snap)
	}
	if err := svc.MarkInitialized(res.Summary); err != nil {
		t.Fatalf("MarkInitialized: %v", err)
	}
	if svc.NeedsFirstRun() {
		t.Errorf("service still needs first run after MarkInitialized")
	}
	firstGUID := guidSeenAtTelemetry

	// Master OFF restores telemetry and unblocks domains, but keeps the new fingerprint.
	off := svc.DisableAll()
	if !off.OK {
		t.Fatalf("DisableAll failed: %+v", off)
	}
	if len(off.Steps) != 2 {
		t.Fatalf("disable steps = %+v, want 2", off.Steps)
	}
	snap = svc.Status()
	if snap.TelemetryOff || snap.DomainsBlocked {
		t.Errorf("status after DisableAll = %+v, want both off", snap)
	}
	text := readFileForTest(t, path)
	if !strings.Contains(text, firstGUID) {
		t.Errorf("DisableAll rolled back fingerprint; want new GUID kept")
	}

	// Master ON again resets the fingerprint again (new GUID), then reapplies.
	on := svc.EnableAll()
	if !on.OK {
		t.Fatalf("second EnableAll failed: %+v", on)
	}
	text = readFileForTest(t, path)
	if strings.Contains(text, firstGUID) {
		t.Errorf("second EnableAll did not generate a fresh GUID")
	}
	if svc.NeedsFirstRun() {
		t.Errorf("initialized state was lost after DisableAll/EnableAll")
	}
}

func TestEnableAllWithoutSettingsStillProtects(t *testing.T) {
	svc, _ := newTestService(t, false)
	res := svc.EnableAll()
	if !res.OK {
		t.Fatalf("EnableAll without think-cell config failed: %+v", res)
	}
	if res.Steps[0].Status != StepSkip {
		t.Errorf("fingerprint step = %+v, want skip", res.Steps[0])
	}
	snap := svc.Status()
	if !snap.TelemetryOff || !snap.DomainsBlocked {
		t.Errorf("telemetry/domains should still be active: %+v", snap)
	}
}

func TestIndividualTelemetryToggleDoesNotResetFingerprint(t *testing.T) {
	svc, _ := newTestService(t, true)
	before := readFileForTest(t, settingsPathForTest(svc))
	res := svc.SetTelemetry(true)
	if !res.OK {
		t.Fatalf("SetTelemetry(true) failed: %+v", res)
	}
	after := readFileForTest(t, settingsPathForTest(svc))
	if before != after {
		t.Errorf("individual telemetry toggle changed settings.xml")
	}
	if !svc.Status().TelemetryOff {
		t.Errorf("telemetry should be off")
	}
	if svc.Status().DomainsBlocked {
		t.Errorf("domains should remain unblocked")
	}
	res = svc.SetTelemetry(false)
	if !res.OK {
		t.Fatalf("SetTelemetry(false) failed: %+v", res)
	}
	if svc.Status().TelemetryOff {
		t.Errorf("telemetry should be restored")
	}
}

func TestLogLinesFormat(t *testing.T) {
	lines := LogLines(OpResult{
		Steps: []Step{
			{Status: StepOK, Title: "A", Summary: "one"},
			{Status: StepFail, Title: "B", Summary: "two"},
			{Status: StepWarn, Title: "C", Summary: "three"},
			{Status: StepSkip, Title: "D", Summary: "four"},
		},
		Warnings: []string{"careful"},
	})
	want := []string{"✓ A · one", "× B · two", "· C · three", "· D · four", "! careful"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("LogLines = %q, want %q", lines, want)
	}
}

func TestStateRoundTripAndLegacy(t *testing.T) {
	svc, _ := newTestService(t, false)
	st := State{Initialized: true, LastFingerprint: &FingerprintSummary{Timestamp: "2026-12-16T22:00:00+08:00", GUID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", FileCount: 2}}
	if err := saveState(svc.env, st); err != nil {
		t.Fatal(err)
	}
	got := loadState(svc.env)
	if !got.Initialized || got.LastFingerprint == nil || got.LastFingerprint.GUID != st.LastFingerprint.GUID {
		t.Errorf("state round trip = %+v", got)
	}
	data, _ := json.Marshal(got)
	if !strings.Contains(string(data), "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		t.Errorf("json = %s", data)
	}

	// Legacy backup from the Python tools is shown when state has no fingerprint.
	svc2, _ := newTestService(t, false)
	legacy := map[string]any{"timestamp": "20261216-220209", "new_guid": "ZOVQX5XVXZQTC2YL5DV3NHBXK4", "files": []string{"a", "b"}}
	data, _ = json.Marshal(legacy)
	if err := os.WriteFile(filepath.Join(svc2.env.Home, ".tc_fingerprint_backup.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	snap := svc2.Status()
	if snap.LastFingerprintGUID != "ZOVQX5XVXZQTC2YL5DV3NHBXK4" || snap.LastFingerprint == "" {
		t.Errorf("legacy fingerprint not shown: %+v", snap)
	}
}

// newTestService builds a minimal fixture service for package tests.
func newTestService(t *testing.T, withSettings bool) (*Service, *fakeTelemetry) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	env := Env{
		GOOS:         runtime.GOOS,
		Home:         home,
		AppData:      filepath.Join(home, "AppData", "Roaming"),
		LocalAppData: filepath.Join(home, "AppData", "Local"),
		BackupDir:    filepath.Join(root, "backup"),
		HostsPath:    filepath.Join(root, "hosts"),
		DirectFS:     true,
	}
	_ = os.MkdirAll(env.AppData, 0o700)
	_ = os.MkdirAll(env.LocalAppData, 0o700)
	_ = os.WriteFile(env.HostsPath, []byte("127.0.0.1 localhost\n"), 0o644)
	if withSettings {
		dir := testThinkCellDir(env, "think-cell_3000")
		_ = os.MkdirAll(dir, 0o700)
		_ = os.WriteFile(filepath.Join(dir, "settings.xml"), []byte(demoSettingsXML(demoOldGUID)), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "settings.xml.bak"), []byte(demoSettingsXML(demoOldGUID)), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "think-cell.log"), []byte("systemid="+demoOldGUID+"\n"), 0o600)
	}
	tb := &fakeTelemetry{}
	svc := NewServiceWithEnv(env, tb)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return svc, tb
}

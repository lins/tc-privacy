package privacy

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// fakeTelemetry is an in-memory policy store for demo mode and tests.
type fakeTelemetry struct {
	mu       sync.Mutex
	disabled bool
	onChange func(disabled bool)
}

func (f *fakeTelemetry) Status() TelemetryStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.disabled {
		return TelemetryStatus{Disabled: true, Detail: "演示：3/3 项策略已关闭"}
	}
	return TelemetryStatus{Disabled: false, Detail: "演示：0/3 项策略已关闭"}
}

func (f *fakeTelemetry) Disable() OpResult {
	f.mu.Lock()
	f.disabled = true
	cb := f.onChange
	f.mu.Unlock()
	if cb != nil {
		cb(true)
	}
	return OpResult{
		OK:      true,
		Summary: "已关闭（演示策略）",
		Steps:   []Step{{Status: StepOK, Title: "关闭遥测", Summary: "已关闭（演示策略）"}},
		Details: []string{"DEMO disable telemetry policies"},
	}
}

func (f *fakeTelemetry) Enable() OpResult {
	f.mu.Lock()
	f.disabled = false
	cb := f.onChange
	f.mu.Unlock()
	if cb != nil {
		cb(false)
	}
	return OpResult{
		OK:      true,
		Summary: "遥测策略已恢复（演示）",
		Steps:   []Step{{Status: StepOK, Title: "恢复遥测", Summary: "遥测策略已恢复（演示）"}},
		Details: []string{"DEMO enable telemetry policies"},
	}
}

const demoOldGUID = "DEMOOLDGUIDAAAAAAAAAAAAAAA"
const demoGUID2 = "DEMOOLDGUIDBBBBBBBBBBBBBBB"

func demoSettingsXML(guid string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><root reqver="32687"><version val="1020224"/><PersistentType>` +
		`<m_strLicenseKey>DEMO0-DEMO0-DEMO0-DEMO0-DEMO0</m_strLicenseKey>` +
		`<m_strGuid>` + guid + `</m_strGuid>` +
		`<m_setnTelemetryFeature>AQIDBA==</m_setnTelemetryFeature>` +
		`<m_setetelfeat>BQYH</m_setetelfeat>` +
		`<TelemetryCounters>AQIDBAUGBwg=</TelemetryCounters>` +
		`<m_veckeylicinfo length="3">AQID</m_veckeylicinfo>` +
		`<m_tpLicenseKeyDialogLastOpen val="2026-12-16T14:10:06"/>` +
		`<m_hashLastMessageClicked val="987654321"/>` +
		`<m_setnTrainingEvent>AQ==</m_setnTrainingEvent>` +
		`<m_setnTrainingDismissed>Ag==</m_setnTrainingDismissed>` +
		`</PersistentType></root>`
}

// NewDemoService creates an isolated sandbox with fixture files and an
// in-memory telemetry backend. It never touches the real registry or hosts
// file. The returned cleanup removes the temporary directory.
func NewDemoService() (*Service, func()) {
	root, err := os.MkdirTemp("", "tc-privacy-demo-*")
	if err != nil {
		root = filepath.Join(os.TempDir(), "tc-privacy-demo")
		_ = os.RemoveAll(root)
		_ = os.MkdirAll(root, 0o700)
	}
	goos := runtime.GOOS
	home := filepath.Join(root, "home")
	env := Env{
		GOOS:      goos,
		Home:      home,
		BackupDir: filepath.Join(root, "backup"),
		HostsPath: filepath.Join(root, "hosts"),
		DirectFS:  true,
		Demo:      true,
	}
	env.AppData = filepath.Join(home, "AppData", "Roaming")
	env.LocalAppData = filepath.Join(home, "AppData", "Local")

	var dirs []string
	switch goos {
	case "darwin":
		dirs = []string{filepath.Join(home, "Library", "Application Support", "think-cell_3000")}
	case "windows":
		dirs = []string{
			filepath.Join(env.AppData, "think-cell_3000"),
			filepath.Join(env.LocalAppData, "think-cell_3000"),
		}
	default:
		dirs = []string{filepath.Join(home, ".config", "think-cell_3000")}
	}
	for i, dir := range dirs {
		_ = os.MkdirAll(dir, 0o700)
		xmlText := demoSettingsXML(demoOldGUID)
		if i == 1 {
			xmlText = demoSettingsXML(demoGUID2)
		}
		_ = os.WriteFile(filepath.Join(dir, "settings.xml"), []byte(xmlText), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "settings.xml.bak"), []byte(xmlText), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "think-cell.log"),
			[]byte("2026-12-16 14:10:06 systemid="+demoOldGUID+" start\n"), 0o600)
	}
	_ = os.WriteFile(env.HostsPath, []byte("127.0.0.1 localhost\r\n::1 localhost\r\n# demo hosts file\r\n"), 0o644)

	svc := NewServiceWithEnv(env, &fakeTelemetry{})
	cleanup := func() { _ = os.RemoveAll(root) }
	return svc, cleanup
}

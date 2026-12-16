package main

import (
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"tcprivacy/internal/privacy"
)

func newDemoApp(t *testing.T, autoStart bool) (*app, *ui.Tester, func()) {
	t.Helper()
	svc, cleanup := privacy.NewDemoService()
	a := newApp(svc, appOptions{version: "1.0.0", autoStart: autoStart, syncOps: true})
	tt := ui.NewTester(a.view, 420, 580)
	return a, tt, cleanup
}

func settingsGUID(t *testing.T, a *app) string {
	t.Helper()
	env := a.svc.Env()
	var dir string
	switch env.GOOS {
	case "windows":
		dir = filepath.Join(env.AppData, "think-cell_3000")
	case "darwin":
		dir = filepath.Join(env.Home, "Library", "Application Support", "think-cell_3000")
	default:
		dir = filepath.Join(env.Home, ".config", "think-cell_3000")
	}
	files := filepath.Join(dir, "settings.xml")
	data, err := os.ReadFile(files)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	m := regexp.MustCompile(`<m_strGuid>([^<]+)</m_strGuid>`).FindStringSubmatch(string(data))
	if m == nil {
		t.Fatalf("no GUID in settings")
	}
	return m[1]
}

func checkTesterClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signal writes outside handlers: %v", w)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
}

func TestFirstRunAutoFlow(t *testing.T) {
	a, tt, cleanup := newDemoApp(t, true)
	defer cleanup()

	if a.master.Peek() || a.busy.Peek() {
		t.Fatalf("fresh app should start idle and off")
	}
	if !tt.HasText("未开启") || !tt.HasText("就绪，开启一键防护即可开始") {
		t.Errorf("unexpected initial texts: %q", tt.Texts())
	}
	oldGUID := settingsGUID(t, a)

	// The 120ms startup timer runs the default flow: fingerprint -> telemetry -> domains.
	tt.Advance(200 * time.Millisecond)

	if !a.master.Peek() || !a.telemetry.Peek() || !a.domains.Peek() {
		t.Fatalf("first-run flow did not enable everything: master=%v telemetry=%v domains=%v busy=%v",
			a.master.Peek(), a.telemetry.Peek(), a.domains.Peek(), a.busy.Peek())
	}
	snap := a.st.Peek()
	if !snap.TelemetryOff || !snap.DomainsBlocked || snap.BlockedDomains != snap.TotalDomains {
		t.Errorf("snapshot after first run = %+v", snap)
	}
	newGUID := settingsGUID(t, a)
	if newGUID == oldGUID {
		t.Errorf("fingerprint GUID was not reset")
	}
	if snap.LastFingerprintGUID != newGUID {
		t.Errorf("snapshot GUID = %q, want %q", snap.LastFingerprintGUID, newGUID)
	}
	if a.svc.NeedsFirstRun() {
		t.Errorf("first run was not marked initialized")
	}
	for _, want := range []string{"防护中", "已开启防护", "① 重置设备指纹", "② 关闭遥测", "③ 域名屏蔽"} {
		if !tt.HasText(want) {
			t.Errorf("missing text %q in %q", want, tt.Texts())
		}
	}
	logs := a.logLines.Peek()
	if len(logs) != 3 {
		t.Fatalf("logs = %q, want 3 lines", logs)
	}
	checkTesterClean(t, tt)
}

func TestMasterSwitchOffAndOn(t *testing.T) {
	a, tt, cleanup := newDemoApp(t, false)
	defer cleanup()
	oldGUID := settingsGUID(t, a)

	if err := tt.Click("一键防护开关"); err != nil {
		t.Fatalf("click master: %v", err)
	}
	if !a.master.Peek() || a.svc.NeedsFirstRun() {
		t.Fatalf("master on failed: master=%v needsFirstRun=%v", a.master.Peek(), a.svc.NeedsFirstRun())
	}
	firstGUID := settingsGUID(t, a)
	if firstGUID == oldGUID {
		t.Fatalf("master on did not reset fingerprint first")
	}
	logs := a.logLines.Peek()
	if len(logs) != 3 || !strings.Contains(logs[0], "① 重置设备指纹") || !strings.Contains(logs[1], "② 关闭遥测") || !strings.Contains(logs[2], "③ 域名屏蔽") {
		t.Errorf("logs order wrong: %q", logs)
	}
	if !tt.HasText("已开启防护") || !tt.HasText("防护中") {
		t.Errorf("texts after enable: %q", tt.Texts())
	}

	// Master OFF restores telemetry and hosts, keeping the fresh fingerprint.
	if err := tt.Click("一键防护开关"); err != nil {
		t.Fatalf("click master off: %v", err)
	}
	if a.master.Peek() || a.telemetry.Peek() || a.domains.Peek() {
		t.Fatalf("master off failed: master=%v telemetry=%v domains=%v", a.master.Peek(), a.telemetry.Peek(), a.domains.Peek())
	}
	if got := settingsGUID(t, a); got != firstGUID {
		t.Errorf("master off rolled back the fingerprint: got %q want %q", got, firstGUID)
	}
	if !tt.HasText("已关闭防护") || !tt.HasText("未开启") {
		t.Errorf("texts after disable: %q", tt.Texts())
	}
	if a.svc.NeedsFirstRun() {
		t.Errorf("turning protection off must not reset the initialized state")
	}

	// Master ON again resets the fingerprint again, then re-applies.
	if err := tt.Click("一键防护开关"); err != nil {
		t.Fatalf("click master on again: %v", err)
	}
	secondGUID := settingsGUID(t, a)
	if secondGUID == firstGUID {
		t.Errorf("second master-on did not generate a fresh fingerprint")
	}
	if !a.master.Peek() {
		t.Errorf("master should be on")
	}
	checkTesterClean(t, tt)
}

func TestIndividualTogglesAndReset(t *testing.T) {
	a, tt, cleanup := newDemoApp(t, false)
	defer cleanup()
	initialGUID := settingsGUID(t, a)

	if err := tt.Click("关闭遥测开关"); err != nil {
		t.Fatalf("click telemetry: %v", err)
	}
	if !a.telemetry.Peek() || a.domains.Peek() || a.master.Peek() {
		t.Fatalf("telemetry only: telemetry=%v domains=%v master=%v", a.telemetry.Peek(), a.domains.Peek(), a.master.Peek())
	}
	if got := settingsGUID(t, a); got != initialGUID {
		t.Errorf("individual telemetry toggle reset fingerprint")
	}
	if !tt.HasText("部分开启") {
		t.Errorf("pill should show 部分开启: %q", tt.Texts())
	}

	if err := tt.Click("域名屏蔽开关"); err != nil {
		t.Fatalf("click domains: %v", err)
	}
	if !a.master.Peek() || !a.domains.Peek() {
		t.Fatalf("both on should make master on")
	}
	if got := settingsGUID(t, a); got != initialGUID {
		t.Errorf("individual domain toggle reset fingerprint")
	}
	if a.svc.NeedsFirstRun() {
		t.Errorf("both protections active should count as initialized")
	}

	if err := tt.Click("重置设备指纹"); err != nil {
		t.Fatalf("click reset fingerprint: %v", err)
	}
	afterReset := settingsGUID(t, a)
	if afterReset == initialGUID {
		t.Errorf("manual reset did not change GUID")
	}
	if a.st.Peek().LastFingerprintGUID != afterReset {
		t.Errorf("snapshot after manual reset = %+v", a.st.Peek())
	}
	if !tt.HasText("重置设备指纹") || !tt.HasText("新 GUID") {
		t.Errorf("texts after manual reset: %q", tt.Texts())
	}

	if err := tt.Click("关闭遥测开关"); err != nil {
		t.Fatalf("click telemetry off: %v", err)
	}
	if a.telemetry.Peek() || a.master.Peek() {
		t.Errorf("telemetry off failed: telemetry=%v master=%v", a.telemetry.Peek(), a.master.Peek())
	}
	if err := tt.Click("域名屏蔽开关"); err != nil {
		t.Fatalf("click domains off: %v", err)
	}
	if a.domains.Peek() || a.master.Peek() {
		t.Errorf("domains off failed: domains=%v master=%v", a.domains.Peek(), a.master.Peek())
	}
	checkTesterClean(t, tt)
}

func TestElevateButtonLogic(t *testing.T) {
	svc, cleanup := privacy.NewDemoService()
	defer cleanup()
	a := newApp(svc, appOptions{version: "1.0.0"})
	if a.showElevate() {
		t.Errorf("demo service should not show elevate button")
	}
	snap := a.st.Peek()
	snap.Privileged = false
	snap.ElevationSupported = true
	snap.PrivilegeLabel = "标准用户"
	a.st.Set(snap)
	if !a.showElevate() {
		t.Errorf("non-elevated Windows snapshot should show elevate button")
	}
	snap.Privileged = true
	snap.ElevationSupported = false
	a.st.Set(snap)
	if a.showElevate() {
		t.Errorf("macOS-style snapshot should not show elevate button")
	}
}

func TestLayoutFitsWindow(t *testing.T) {
	a, tt, cleanup := newDemoApp(t, true)
	defer cleanup()
	tt.Advance(200 * time.Millisecond)
	if !a.master.Peek() {
		t.Fatalf("setup failed: master is not on")
	}
	names := []string{"一键防护开关", "关闭遥测开关", "域名屏蔽开关", "重置设备指纹", "v1.0.0"}
	for _, name := range names {
		r, ok := tt.Find(name)
		if !ok {
			t.Errorf("element %q not found", name)
			continue
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > 420.5 || r.Y+r.H > 580.5 {
			t.Errorf("element %q bounds %+v outside 420x580", name, r)
		}
		if r.W <= 0 || r.H <= 0 {
			t.Errorf("element %q has empty bounds %+v", name, r)
		}
	}
	// Also make sure the compact window still fits at its minimum size.
	tt.Resize(400, 560)
	tt.Frame()
	if _, ok := tt.Find("v1.0.0"); !ok {
		t.Errorf("footer fell out of the minimum-size window")
	}
	checkTesterClean(t, tt)
}

// TestRenderPreview writes screenshots when TC_PRIVACY_PREVIEW_DIR is set.
// It is used to produce docs/preview-*.png without a display.
func TestRenderPreview(t *testing.T) {
	dir := os.Getenv("TC_PRIVACY_PREVIEW_DIR")
	if dir == "" {
		t.Skip("TC_PRIVACY_PREVIEW_DIR not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a, tt, cleanup := newDemoApp(t, true)
	defer cleanup()

	save := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("nil image for %s", name)
		}
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	save("preview-off.png")
	tt.Advance(200 * time.Millisecond)
	save("preview-on.png")
	if err := tt.Click("一键防护开关"); err != nil {
		t.Fatal(err)
	}
	save("preview-disabled.png")
	if a.master.Peek() {
		t.Errorf("preview-disabled should show the off state")
	}
}

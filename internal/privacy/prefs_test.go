package privacy

import "testing"

func sampleOfficePlist(updatesEnabled, reportsEnabled, noFirstStart string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>com.think-cell.settings.updates</key><dict><key>enabled</key><` + updatesEnabled + `/></dict>
<key>com.think-cell.settings.reports</key><dict><key>enabled</key><` + reportsEnabled + `/></dict>
<key>com.think-cell.settings.nofirststart</key><` + noFirstStart + `/>
<key>unrelated</key><string>keep</string>
</dict></plist>`
}

func TestMacTelemetryStatusFromPrefs(t *testing.T) {
	cases := []struct {
		name                 string
		updates, reports, nf string
		wantDisabled         bool
		wantCount            int
	}{
		{"all off", "false", "false", "true", true, 3},
		{"updates still on", "true", "false", "true", false, 2},
		{"reports still on", "false", "true", "true", false, 2},
		{"first start not disabled", "false", "false", "false", false, 2},
		{"all on", "true", "true", "false", false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := parseOfficePrefs([]byte(sampleOfficePlist(tc.updates, tc.reports, tc.nf)))
			if err != nil {
				t.Fatalf("parseOfficePrefs: %v", err)
			}
			disabled, count := macTelemetryStatusFromPrefs(m)
			if disabled != tc.wantDisabled || count != tc.wantCount {
				t.Errorf("got disabled=%v count=%d, want %v/%d", disabled, count, tc.wantDisabled, tc.wantCount)
			}
		})
	}
}

func TestMacPrefsParsingEdgeCases(t *testing.T) {
	if m, err := parseOfficePrefs(nil); err != nil || len(m) != 0 {
		t.Errorf("empty prefs = %v, %v", m, err)
	}
	if _, err := parseOfficePrefs([]byte("not a plist")); err == nil {
		t.Errorf("invalid plist should fail")
	}
	m := map[string]any{
		"com.think-cell.settings.updates":      "not-a-dict",
		"com.think-cell.settings.reports":      map[string]any{"enabled": "false"},
		"com.think-cell.settings.nofirststart": 1,
	}
	disabled, count := macTelemetryStatusFromPrefs(m)
	if disabled || count != 0 {
		t.Errorf("wrong-typed values should not count: disabled=%v count=%d", disabled, count)
	}
}

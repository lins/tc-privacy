//go:build windows

package privacy

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

type fakeRegKey struct {
	root, subkey, name string
}

type fakeWinRegStore struct {
	vals map[fakeRegKey]winRegValue
}

func newFakeWinRegStore() *fakeWinRegStore {
	return &fakeWinRegStore{vals: make(map[fakeRegKey]winRegValue)}
}

func (f *fakeWinRegStore) set(root, subkey, name string, value uint32) {
	f.vals[fakeRegKey{root, subkey, name}] = winRegValue{Root: root, Subkey: subkey, Name: name, Exists: true, Value: value, Type: registry.DWORD}
}

func (f *fakeWinRegStore) Read(root, subkey, name string) (bool, uint32, uint32, error) {
	v, ok := f.vals[fakeRegKey{root, subkey, name}]
	if !ok {
		return false, 0, 0, nil
	}
	return true, v.Value, v.Type, nil
}

func (f *fakeWinRegStore) Write(root, subkey, name string, value uint32) error {
	f.set(root, subkey, name, value)
	return nil
}

func (f *fakeWinRegStore) Delete(root, subkey, name string) error {
	delete(f.vals, fakeRegKey{root, subkey, name})
	return nil
}

func newFakeWindowsTelemetry(t *testing.T, elevated bool) (*windowsTelemetry, *fakeWinRegStore) {
	t.Helper()
	store := newFakeWinRegStore()
	w := &windowsTelemetry{
		env:      Env{GOOS: "windows", BackupDir: t.TempDir()},
		store:    store,
		elevated: func() bool { return elevated },
	}
	return w, store
}

func TestWindowsTelemetryDisableRestore(t *testing.T) {
	w, store := newFakeWindowsTelemetry(t, true)
	if w.Status().Disabled {
		t.Fatalf("fresh registry should not be disabled")
	}
	// Pre-existing user value that must survive a disable/restore cycle.
	store.set("HKCU", `SOFTWARE\Policies\think-cell\updates`, "enabled", 1)
	// Unrelated value that must never be touched.
	store.set("HKCU", `SOFTWARE\Policies\think-cell\updates`, "other", 7)

	off := w.Disable()
	if !off.OK {
		t.Fatalf("Disable failed: %+v", off)
	}
	st := w.Status()
	if !st.Disabled {
		t.Fatalf("status not disabled: %+v", st)
	}
	for _, p := range winPolicies {
		exists, val, typ, err := store.Read(p.Root, p.Subkey, p.Name)
		if err != nil || !exists || typ != registry.DWORD || val != p.Value {
			t.Errorf("%s\\%s\\%s = exists:%v val:%d typ:%d err:%v, want %d", p.Root, p.Subkey, p.Name, exists, val, typ, err, p.Value)
		}
	}
	backupPath := w.backupPath()
	data, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	var backup winRegBackup
	if err := json.Unmarshal(data, &backup); err != nil || len(backup.Values) != len(winPolicies) {
		t.Fatalf("backup = %s err=%v", data, err)
	}
	foundPrior := false
	for _, v := range backup.Values {
		if v.Root == "HKCU" && v.Name == "enabled" && v.Subkey == `SOFTWARE\Policies\think-cell\updates` {
			foundPrior = v.Exists && v.Value == 1
		}
	}
	if !foundPrior {
		t.Errorf("backup did not capture pre-existing HKCU updates\\enabled=1: %+v", backup.Values)
	}

	on := w.Enable()
	if !on.OK {
		t.Fatalf("Enable failed: %+v", on)
	}
	if w.Status().Disabled {
		t.Fatalf("status still disabled after Enable")
	}
	if exists, val, _, _ := store.Read("HKCU", `SOFTWARE\Policies\think-cell\updates`, "enabled"); !exists || val != 1 {
		t.Errorf("pre-existing HKCU updates\\enabled not restored: exists=%v val=%d", exists, val)
	}
	if exists, val, _, _ := store.Read("HKCU", `SOFTWARE\Policies\think-cell\updates`, "other"); !exists || val != 7 {
		t.Errorf("unrelated registry value was touched: exists=%v val=%d", exists, val)
	}
	for _, p := range winPolicies {
		if p.Root == "HKCU" && p.Subkey == `SOFTWARE\Policies\think-cell\updates` && p.Name == "enabled" {
			continue
		}
		if exists, _, _, _ := store.Read(p.Root, p.Subkey, p.Name); exists {
			t.Errorf("policy %s\\%s\\%s still present after restore", p.Root, p.Subkey, p.Name)
		}
	}
	if _, err := os.Stat(backupPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("backup file should be consumed after restore, stat err=%v", err)
	}
}

func TestWindowsTelemetryFallbackWithoutBackup(t *testing.T) {
	w, store := newFakeWindowsTelemetry(t, true)
	for _, p := range winPolicies {
		store.set(p.Root, p.Subkey, p.Name, p.Value)
	}
	// A conflicting value not written by this tool must be kept.
	store.set("HKLM", `SOFTWARE\Policies\think-cell\updates`, "enabled", 1)
	on := w.Enable()
	if !on.OK {
		t.Fatalf("Enable should leave telemetry enabled with the conflicting value: %+v", on)
	}
	if w.Status().Disabled {
		t.Fatalf("status should not be disabled: %+v", w.Status())
	}
	// The conflicting value is not one of "our" expected values, so it stays.
	if exists, val, _, _ := store.Read("HKLM", `SOFTWARE\Policies\think-cell\updates`, "enabled"); !exists || val != 1 {
		t.Errorf("conflicting value was deleted: exists=%v val=%d", exists, val)
	}
	// Expected values were removed.
	if exists, _, _, _ := store.Read("HKCU", `SOFTWARE\Policies\think-cell\updates`, "enabled"); exists {
		t.Errorf("HKCU expected value should be removed in fallback")
	}
}

func TestWindowsTelemetryNonElevated(t *testing.T) {
	w, store := newFakeWindowsTelemetry(t, false)
	// Pre-existing machine-wide conflict.
	store.set("HKLM", `SOFTWARE\Policies\think-cell\updates`, "enabled", 1)
	off := w.Disable()
	if off.OK {
		t.Fatalf("Disable should fail while HKLM conflict remains: %+v", off)
	}
	if len(off.Warnings) == 0 {
		t.Errorf("expected an HKLM elevation warning, got none")
	}
	if w.Status().Disabled {
		t.Errorf("status must not claim disabled while HKLM conflict exists")
	}
	if exists, val, _, _ := store.Read("HKCU", `SOFTWARE\Policies\think-cell\updates`, "enabled"); !exists || val != 0 {
		t.Errorf("HKCU policy was not written without elevation: exists=%v val=%d", exists, val)
	}

	// Without conflicts, HKCU-only disable succeeds with a warning.
	store2 := newFakeWinRegStore()
	w2 := &windowsTelemetry{env: Env{GOOS: "windows", BackupDir: t.TempDir()}, store: store2, elevated: func() bool { return false }}
	off2 := w2.Disable()
	if !off2.OK {
		t.Fatalf("HKCU-only disable should succeed: %+v", off2)
	}
	if len(off2.Warnings) == 0 {
		t.Errorf("expected warning that HKLM was not written")
	}
	if !w2.Status().Disabled {
		t.Errorf("status should be disabled via HKCU")
	}
	on2 := w2.Enable()
	if !on2.OK {
		t.Fatalf("HKCU-only restore should succeed: %+v", on2)
	}
	if w2.Status().Disabled {
		t.Errorf("status still disabled after HKCU-only restore")
	}
}

func TestWindowsTelemetryStatusHKLMRules(t *testing.T) {
	w, store := newFakeWindowsTelemetry(t, true)
	for _, p := range winPolicies {
		if p.Root == "HKCU" {
			store.set(p.Root, p.Subkey, p.Name, p.Value)
		}
	}
	if !w.Status().Disabled {
		t.Fatalf("HKCU complete with HKLM unset should count as disabled: %+v", w.Status())
	}
	store.set("HKLM", `SOFTWARE\Policies\think-cell\reports`, "enabled", 1)
	if w.Status().Disabled {
		t.Fatalf("HKLM conflict must make status not disabled: %+v", w.Status())
	}
	store.set("HKLM", `SOFTWARE\Policies\think-cell\reports`, "enabled", 0)
	if !w.Status().Disabled {
		t.Fatalf("HKLM matching expected should be disabled: %+v", w.Status())
	}
	// A complete HKLM policy is effective even when HKCU is empty.
	store2 := newFakeWinRegStore()
	w2 := &windowsTelemetry{env: Env{GOOS: "windows", BackupDir: t.TempDir()}, store: store2, elevated: func() bool { return true }}
	for _, p := range winPolicies {
		if p.Root == "HKLM" {
			store2.set(p.Root, p.Subkey, p.Name, p.Value)
		}
	}
	if !w2.Status().Disabled {
		t.Fatalf("complete HKLM policy should count as disabled: %+v", w2.Status())
	}
	// ...unless HKLM itself conflicts.
	store2.set("HKLM", `SOFTWARE\Policies\think-cell`, "nofirststart", 0)
	if w2.Status().Disabled {
		t.Fatalf("HKLM conflict should not count as disabled: %+v", w2.Status())
	}
}

func TestRealWinRegStoreRoundTrip(t *testing.T) {
	sub := `SOFTWARE\TCPrivacyTest-` + t.Name()
	store := realWinRegStore{}
	cleanup := func() { _ = registry.DeleteKey(registry.CURRENT_USER, sub) }
	cleanup()
	t.Cleanup(cleanup)

	if exists, _, _, err := store.Read("HKCU", sub, "enabled"); err != nil || exists {
		t.Fatalf("fresh key read: exists=%v err=%v", exists, err)
	}
	if err := store.Write("HKCU", sub, "enabled", 0); err != nil {
		t.Fatalf("write: %v", err)
	}
	exists, val, typ, err := store.Read("HKCU", sub, "enabled")
	if err != nil || !exists || typ != registry.DWORD || val != 0 {
		t.Fatalf("read back: exists=%v val=%d typ=%d err=%v", exists, val, typ, err)
	}
	if err := store.Delete("HKCU", sub, "enabled"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if exists, _, _, err := store.Read("HKCU", sub, "enabled"); err != nil || exists {
		t.Fatalf("after delete: exists=%v err=%v", exists, err)
	}
	// Deleting a missing value is a no-op.
	if err := store.Delete("HKCU", sub, "enabled"); err != nil {
		t.Fatalf("delete missing: %v", err)
	}
}

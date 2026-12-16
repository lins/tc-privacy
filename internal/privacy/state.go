package privacy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// FingerprintSummary is the last fingerprint reset recorded by this app.
type FingerprintSummary struct {
	Timestamp string   `json:"timestamp"`
	GUID      string   `json:"guid"`
	FileCount int      `json:"file_count"`
	Files     []string `json:"files,omitempty"`
}

// State is persisted in ~/.tc_privacy/state.json.
type State struct {
	Initialized     bool                `json:"initialized"`
	LastFingerprint *FingerprintSummary `json:"last_fingerprint,omitempty"`
	LastRunAt       string              `json:"last_run_at,omitempty"`
	LastSummary     string              `json:"last_summary,omitempty"`
}

func statePath(env Env) string {
	return env.backupPath("state.json")
}

func loadState(env Env) State {
	var st State
	data, err := os.ReadFile(statePath(env))
	if err != nil {
		return st
	}
	_ = json.Unmarshal(data, &st)
	return st
}

func saveState(env Env, st State) error {
	if err := env.ensureBackupDir(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(statePath(env), data, 0o600)
}

// legacyFingerprintSummary reads ~/.tc_fingerprint_backup.json written by the
// earlier Python tools, so the UI can still show their last reset.
func legacyFingerprintSummary(env Env) *FingerprintSummary {
	if env.Home == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(env.Home, ".tc_fingerprint_backup.json"))
	if err != nil {
		return nil
	}
	var rec struct {
		Timestamp string   `json:"timestamp"`
		NewGUID   string   `json:"new_guid"`
		Files     []string `json:"files"`
	}
	if json.Unmarshal(data, &rec) != nil || rec.NewGUID == "" {
		return nil
	}
	ts := rec.Timestamp
	if t, err := time.ParseInLocation("20060102-150405", rec.Timestamp, time.Local); err == nil {
		ts = t.Format(time.RFC3339)
	}
	return &FingerprintSummary{
		Timestamp: ts,
		GUID:      rec.NewGUID,
		FileCount: len(rec.Files),
		Files:     rec.Files,
	}
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tc-privacy-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// writeFilePreserve replaces an existing file while keeping its permission
// bits. It falls back to a direct write if an atomic rename is refused.
func writeFilePreserve(path string, data []byte) error {
	perm := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
	}
	if err := writeFileAtomic(path, data, perm); err == nil {
		return nil
	}
	return os.WriteFile(path, data, perm)
}

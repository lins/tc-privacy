package privacy

import (
	"time"
)

// StatusSnapshot is a comparable view of everything the compact window shows.
type StatusSnapshot struct {
	TelemetryOff    bool
	TelemetryDetail string

	DomainsBlocked bool
	BlockedDomains int
	TotalDomains   int
	HostsDetail    string

	FingerprintFiles    int
	LastFingerprint     string
	LastFingerprintGUID string

	Platform           string
	PlatformLabel      string
	Privileged         bool
	PrivilegeLabel     string
	ElevationSupported bool
	Demo               bool
}

// Service orchestrates fingerprint reset, telemetry policy and hosts blocking.
type Service struct {
	env       Env
	telemetry TelemetryBackend
}

// NewRealService builds the service for the current machine.
func NewRealService() *Service {
	env := DefaultEnv()
	return &Service{env: env, telemetry: newPlatformTelemetry(env)}
}

// NewServiceWithEnv lets tests supply temporary paths and a fake telemetry
// backend.
func NewServiceWithEnv(env Env, telemetry TelemetryBackend) *Service {
	return &Service{env: env, telemetry: telemetry}
}

// Demo reports whether this service is an in-memory preview.
func (s *Service) Demo() bool { return s.env.Demo }

// Env returns a copy of the service paths.
func (s *Service) Env() Env { return s.env }

func (s *Service) Status() StatusSnapshot {
	ts := s.telemetry.Status()
	blocked, blockedCount, hostsDetail, herr := hostsStatus(s.env)
	if herr != nil {
		hostsDetail = "读取 hosts 失败：" + friendlyError(herr)
	}
	files := findSettingsFiles(s.env)
	state := loadState(s.env)
	fp := state.LastFingerprint
	if fp == nil {
		fp = legacyFingerprintSummary(s.env)
	}
	lastAt, lastGUID := "", ""
	if fp != nil {
		lastAt = formatFingerprintTime(fp.Timestamp)
		lastGUID = fp.GUID
	}
	priv, privLabel := platformPrivilege(s.env)
	return StatusSnapshot{
		TelemetryOff:        ts.Disabled,
		TelemetryDetail:     ts.Detail,
		DomainsBlocked:      blocked,
		BlockedDomains:      blockedCount,
		TotalDomains:        len(BlockedDomains),
		HostsDetail:         hostsDetail,
		FingerprintFiles:    len(files),
		LastFingerprint:     lastAt,
		LastFingerprintGUID: lastGUID,
		Platform:            s.env.GOOS,
		PlatformLabel:       s.env.platformLabel(),
		Privileged:          priv,
		PrivilegeLabel:      privLabel,
		ElevationSupported:  ElevationSupported(),
		Demo:                s.env.Demo,
	}
}

func formatFingerprintTime(raw string) string {
	if raw == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	if t, err := time.ParseInLocation("20060102-150405", raw, time.Local); err == nil {
		return t.Format("2006-01-02 15:04")
	}
	return raw
}

// NeedsFirstRun reports whether the default first-run flow has not completed.
func (s *Service) NeedsFirstRun() bool {
	return !loadState(s.env).Initialized
}

// MarkInitialized records that the default flow completed, so later launches
// leave the user's chosen switches alone.
func (s *Service) MarkInitialized(summary string) error {
	st := loadState(s.env)
	st.Initialized = true
	st.LastRunAt = time.Now().Format(time.RFC3339)
	st.LastSummary = summary
	return saveState(s.env, st)
}

// ResetFingerprint re-randomizes think-cell's systemid and clears usage data.
func (s *Service) ResetFingerprint() OpResult {
	return resetFingerprint(s.env)
}

// SetTelemetry turns the "关闭遥测" switch on (disable) or off (restore).
func (s *Service) SetTelemetry(off bool) OpResult {
	if off {
		return s.telemetry.Disable()
	}
	return s.telemetry.Enable()
}

// SetDomainBlock turns the hosts-based domain block on or off.
func (s *Service) SetDomainBlock(on bool) OpResult {
	return setDomainBlock(s.env, on)
}

// EnableAll is the default flow: reset fingerprints FIRST, then disable
// telemetry policies, then block the domains in hosts.
func (s *Service) EnableAll() OpResult {
	res := OpResult{}

	fp := s.ResetFingerprint()
	fpStep := Step{Status: StepOK, Title: "重置设备指纹", Summary: fp.Summary}
	if len(fp.Steps) > 0 {
		fpStep = fp.Steps[0]
	}
	fpStep.Title = "① " + fpStep.Title
	res.Steps = append(res.Steps, fpStep)
	res.Details = append(res.Details, "[1/3] 重置设备指纹", fp.Summary)
	res.Details = append(res.Details, fp.Details...)
	for _, w := range fp.Warnings {
		res.addWarning(w)
	}
	if !fp.OK {
		res.addWarning("指纹重置未完成：" + fp.Summary)
	}

	tele := s.telemetry.Disable()
	teleStep := Step{Status: StepOK, Title: "关闭遥测", Summary: tele.Summary}
	if len(tele.Steps) > 0 {
		teleStep = tele.Steps[0]
	}
	teleStep.Title = "② " + teleStep.Title
	res.Steps = append(res.Steps, teleStep)
	res.Details = append(res.Details, "[2/3] 关闭遥测", tele.Summary)
	res.Details = append(res.Details, tele.Details...)
	for _, w := range tele.Warnings {
		res.addWarning(w)
	}

	hosts := s.SetDomainBlock(true)
	hostsStep := Step{Status: StepOK, Title: "域名屏蔽", Summary: hosts.Summary}
	if len(hosts.Steps) > 0 {
		hostsStep = hosts.Steps[0]
	}
	hostsStep.Title = "③ " + hostsStep.Title
	res.Steps = append(res.Steps, hostsStep)
	res.Details = append(res.Details, "[3/3] 域名屏蔽", hosts.Summary)
	res.Details = append(res.Details, hosts.Details...)
	for _, w := range hosts.Warnings {
		res.addWarning(w)
	}

	res.OK = tele.OK && hosts.OK
	switch {
	case res.OK && len(res.Warnings) > 0:
		res.Summary = "已开启防护（有提醒）"
	case res.OK:
		res.Summary = "已开启防护"
	default:
		res.Summary = "部分完成，请查看提示"
	}
	return res
}

// DisableAll restores telemetry and removes the hosts block. The fingerprint
// is intentionally not rolled back to the old identity.
func (s *Service) DisableAll() OpResult {
	res := OpResult{}

	tele := s.telemetry.Enable()
	teleStep := Step{Status: StepOK, Title: "恢复遥测", Summary: tele.Summary}
	if len(tele.Steps) > 0 {
		teleStep = tele.Steps[0]
	}
	teleStep.Title = "① " + teleStep.Title
	res.Steps = append(res.Steps, teleStep)
	res.Details = append(res.Details, "[1/2] 恢复遥测", tele.Summary)
	res.Details = append(res.Details, tele.Details...)
	for _, w := range tele.Warnings {
		res.addWarning(w)
	}

	hosts := s.SetDomainBlock(false)
	hostsStep := Step{Status: StepOK, Title: "解除域名屏蔽", Summary: hosts.Summary}
	if len(hosts.Steps) > 0 {
		hostsStep = hosts.Steps[0]
	}
	hostsStep.Title = "② " + hostsStep.Title
	res.Steps = append(res.Steps, hostsStep)
	res.Details = append(res.Details, "[2/2] 解除域名屏蔽", hosts.Summary)
	res.Details = append(res.Details, hosts.Details...)
	for _, w := range hosts.Warnings {
		res.addWarning(w)
	}

	res.OK = tele.OK && hosts.OK
	if res.OK {
		res.Summary = "已关闭防护"
	} else {
		res.Summary = "部分完成，请查看提示"
	}
	return res
}

// LogLines turns a result into the compact lines shown in the log panel.
func LogLines(res OpResult) []string {
	lines := make([]string, 0, len(res.Steps)+len(res.Warnings)+1)
	for _, st := range res.Steps {
		prefix := "✓ "
		switch st.Status {
		case StepFail:
			prefix = "× "
		case StepWarn, StepSkip:
			prefix = "· "
		}
		line := prefix + st.Title
		if st.Summary != "" {
			line += " · " + st.Summary
		}
		lines = append(lines, line)
	}
	for _, w := range res.Warnings {
		lines = append(lines, "! "+w)
	}
	if len(lines) == 0 && res.Summary != "" {
		lines = append(lines, "· "+res.Summary)
	}
	return lines
}

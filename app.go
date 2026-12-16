package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"tcprivacy/internal/privacy"
)

type appOptions struct {
	version   string
	autoStart bool
	syncOps   bool
}

// app holds the window state in signals. The view reads them through
// bindings, so changing a signal updates only the affected elements.
type app struct {
	svc  *privacy.Service
	opts appOptions

	st         *ui.Signal[privacy.StatusSnapshot]
	master     *ui.Signal[bool]
	telemetry  *ui.Signal[bool]
	domains    *ui.Signal[bool]
	busy       *ui.Signal[bool]
	busyText   *ui.Signal[string]
	statusText *ui.Signal[string]
	statusTone *ui.Signal[string]
	logLines   *ui.Signal[[]string]
}

func newApp(svc *privacy.Service, opts appOptions) *app {
	snap := svc.Status()
	on := snap.TelemetryOff && snap.DomainsBlocked
	statusText, tone := initialStatus(snap)
	return &app{
		svc:        svc,
		opts:       opts,
		st:         ui.NewSignal(snap),
		master:     ui.NewSignal(on),
		telemetry:  ui.NewSignal(snap.TelemetryOff),
		domains:    ui.NewSignal(snap.DomainsBlocked),
		busy:       ui.NewSignal(false),
		busyText:   ui.NewSignal(""),
		statusText: ui.NewSignal(statusText),
		statusTone: ui.NewSignal(tone),
		logLines:   ui.NewSignalFunc(initialLogs(snap), slices.Equal),
	}
}

func initialStatus(snap privacy.StatusSnapshot) (text, tone string) {
	switch {
	case snap.TelemetryOff && snap.DomainsBlocked:
		return "防护已开启", "ok"
	case snap.TelemetryOff || snap.DomainsBlocked:
		return "部分防护已开启", "warn"
	default:
		return "就绪，开启一键防护即可开始", "idle"
	}
}

func initialLogs(snap privacy.StatusSnapshot) []string {
	switch {
	case snap.TelemetryOff && snap.DomainsBlocked:
		return []string{"✓ 遥测已关闭 · 域名已屏蔽"}
	case snap.TelemetryOff:
		return []string{"· 遥测已关闭 · 域名屏蔽未开启"}
	case snap.DomainsBlocked:
		return []string{"· 域名已屏蔽 · 遥测未关闭"}
	default:
		return []string{"· 等待操作：开启一键防护即可开始"}
	}
}

func (a *app) syncSwitches(snap privacy.StatusSnapshot) {
	a.master.Set(snap.TelemetryOff && snap.DomainsBlocked)
	a.telemetry.Set(snap.TelemetryOff)
	a.domains.Set(snap.DomainsBlocked)
}

// startup runs the default first-run flow once: reset fingerprints, disable
// telemetry, then block the domains.
func (a *app) startup(c *ui.Context) {
	if a.busy.Peek() || !a.svc.NeedsFirstRun() {
		return
	}
	a.runOp(c, "首次配置：重置指纹 → 关闭遥测 → 屏蔽域名", a.svc.EnableAll)
}

func (a *app) runOp(c *ui.Context, busyMsg string, fn func() privacy.OpResult) {
	if a.busy.Peek() {
		a.syncSwitches(a.st.Peek())
		return
	}
	a.busy.Set(true)
	a.busyText.Set(busyMsg)
	a.statusText.Set(busyMsg)
	a.statusTone.Set("idle")

	work := func() (res privacy.OpResult, snap privacy.StatusSnapshot) {
		defer func() {
			if r := recover(); r != nil {
				msg := fmt.Sprint(r)
				res = privacy.OpResult{
					OK:      false,
					Summary: "操作异常：" + msg,
					Steps:   []privacy.Step{{Status: privacy.StepFail, Title: "操作失败", Summary: msg}},
				}
				snap = a.svc.Status()
			}
		}()
		res = fn()
		snap = a.svc.Status()
		return res, snap
	}

	if a.opts.syncOps {
		res, snap := work()
		a.finish(res, snap)
		return
	}
	go func() {
		res, snap := work()
		c.Post(func() { a.finish(res, snap) })
	}()
}

func (a *app) finish(res privacy.OpResult, snap privacy.StatusSnapshot) {
	a.st.Set(snap)
	a.syncSwitches(snap)
	a.busy.Set(false)
	a.busyText.Set("")

	lines := privacy.LogLines(res)
	if len(lines) > 8 {
		lines = lines[len(lines)-8:]
	}
	a.logLines.Set(lines)
	a.statusText.Set(res.Summary)
	switch {
	case !res.OK:
		a.statusTone.Set("error")
	case len(res.Warnings) > 0:
		a.statusTone.Set("warn")
	default:
		a.statusTone.Set("ok")
	}

	// Any route that ends with both protections active counts as initialized,
	// so a later launch does not re-run the first-run flow unexpectedly.
	if snap.TelemetryOff && snap.DomainsBlocked && a.svc.NeedsFirstRun() {
		_ = a.svc.MarkInitialized(res.Summary)
	}
}

// tailLogs returns the last four compact log lines shown in the panel.
func (a *app) tailLogs() string {
	lines := a.logLines.Get()
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	return strings.Join(lines, "\n")
}

func (a *app) allLogs() string {
	return strings.Join(a.logLines.Get(), "\n")
}

func (a *app) pillText() string {
	if a.busy.Get() {
		return "处理中"
	}
	if a.master.Get() {
		return "防护中"
	}
	if a.telemetry.Get() || a.domains.Get() {
		return "部分开启"
	}
	return "未开启"
}

func (a *app) heroSubtitle() string {
	if a.busy.Get() {
		return a.busyText.Get()
	}
	if a.master.Get() {
		return fmt.Sprintf("遥测已关闭 · %d 个域名已屏蔽", a.st.Get().TotalDomains)
	}
	if a.telemetry.Get() || a.domains.Get() {
		return "部分项目已开启，打开总开关补全"
	}
	return "开启时先重置指纹，再关闭遥测并屏蔽域名"
}

func (a *app) fingerprintSubtitle() string {
	st := a.st.Get()
	if st.FingerprintFiles == 0 {
		return "未检测到 think-cell 配置"
	}
	if st.LastFingerprint != "" {
		if st.LastFingerprintGUID != "" {
			return fmt.Sprintf("上次重置 %s · 新 GUID %s", st.LastFingerprint, shortGUID(st.LastFingerprintGUID))
		}
		return "上次重置 " + st.LastFingerprint
	}
	return fmt.Sprintf("检测到 %d 个配置文件 · 尚未重置", st.FingerprintFiles)
}

func shortGUID(guid string) string {
	if len(guid) <= 8 {
		return guid
	}
	return guid[:8] + "…"
}

func (a *app) domainsSubtitle() string {
	return fmt.Sprintf("hosts 拦截 %d 个 think-cell 域名", a.st.Get().TotalDomains)
}

func (a *app) footerLeft() string {
	st := a.st.Get()
	return st.PrivilegeLabel + " · " + st.PlatformLabel
}

func (a *app) statusLineText() string {
	if a.busy.Get() {
		return a.busyText.Get()
	}
	return a.statusText.Get()
}

func (a *app) showElevate() bool {
	st := a.st.Get()
	return st.ElevationSupported && !st.Privileged
}

// onMasterChanged runs when the user flips the master switch.
func (a *app) onMasterChanged(c *ui.Context) {
	want := a.master.Peek()
	if want {
		a.runOp(c, "正在开启：重置指纹 → 关闭遥测 → 屏蔽域名", a.svc.EnableAll)
		return
	}
	a.runOp(c, "正在关闭：恢复遥测 → 解除域名屏蔽", a.svc.DisableAll)
}

func (a *app) onTelemetryChanged(c *ui.Context) {
	want := a.telemetry.Peek()
	if want {
		a.runOp(c, "正在关闭遥测…", func() privacy.OpResult { return a.svc.SetTelemetry(true) })
		return
	}
	a.runOp(c, "正在恢复遥测…", func() privacy.OpResult { return a.svc.SetTelemetry(false) })
}

func (a *app) onDomainsChanged(c *ui.Context) {
	want := a.domains.Peek()
	if want {
		a.runOp(c, "正在写入 hosts 屏蔽规则…", func() privacy.OpResult { return a.svc.SetDomainBlock(true) })
		return
	}
	a.runOp(c, "正在解除 hosts 屏蔽…", func() privacy.OpResult { return a.svc.SetDomainBlock(false) })
}

func (a *app) onResetFingerprint(c *ui.Context) {
	a.runOp(c, "正在重置设备指纹…", a.svc.ResetFingerprint)
}

// elevate relaunches this executable through Windows UAC and quits the
// current limited instance. The elevated copy continues with the first-run
// flow if it has not completed yet.
func (a *app) elevate() {
	if err := privacy.RelaunchElevated(nil); err != nil {
		a.statusText.Set("需要管理员权限，已取消提权")
		a.statusTone.Set("warn")
		return
	}
	mygo.App.Quit()
}

func scheduleStartup(c *ui.Context, a *app) {
	if !a.opts.autoStart {
		return
	}
	// Let the first frame paint before the first-run work starts.
	c.After(120*time.Millisecond, func() { a.startup(c) })
}

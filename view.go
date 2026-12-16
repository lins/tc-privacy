package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	pageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(16, 18),
		s.Gap(12),
		s.Background(s.Palette.Background),
	)

	titleStyle        = s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.LineHeight(1.1))
	subtitleStyle     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.25))
	sectionLabelStyle = s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.LetterSpacing(0.4))
	rowTitleStyle     = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.LineHeight(1.2))

	cardStyle = s.Of(
		s.Padding(14),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	heroBase   = s.Of(cardStyle, s.Padding(16))
	heroActive = s.Of(
		s.BorderColor(s.Palette.Accent),
		s.Background(s.Palette.Accent.Alpha(0.07)),
	)

	brandBoxStyle = s.Of(
		s.Width(38), s.Height(38), s.Radius(11),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Palette.Accent),
	)
	brandIconStyle = s.Of(s.Width(21), s.Height(21), s.TextColor(s.Palette.AccentText))

	iconBoxStyle = s.Of(
		s.Width(32), s.Height(32), s.Radius(9),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(0.12)),
	)
	iconGlyphStyle = s.Of(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))

	pillStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		s.Padding(4, 9), s.Radius(999), s.NoShrink(true),
	)
	pillDotStyle  = s.Of(s.Width(6), s.Height(6), s.Radius(3))
	pillTextStyle = s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))

	statusDotStyle = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true))

	logBoxStyle = s.Of(
		s.Grow(1), s.MinHeight(72), s.Padding(9, 11),
		s.Radius(10), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	logTextStyle = s.Of(
		s.Width(s.Fill), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted),
		s.LineHeight(1.45), s.BreakAll(true), s.MaxLines(5),
	)
)

func toneColor(tone string) s.Color {
	switch tone {
	case "ok":
		return s.Palette.Success
	case "warn":
		return s.Palette.Warning
	case "error":
		return s.Palette.Danger
	default:
		return s.Palette.TextMuted
	}
}

func pillBg(a *app) s.Color {
	if a.busy.Get() {
		return s.Palette.Accent.Alpha(0.14)
	}
	if a.master.Get() {
		return s.Palette.Success.Alpha(0.14)
	}
	if a.telemetry.Get() || a.domains.Get() {
		return s.Palette.Warning.Alpha(0.16)
	}
	return s.Palette.TextMuted.Alpha(0.12)
}

func pillDotColor(a *app) s.Color {
	if a.busy.Get() {
		return s.Palette.Accent
	}
	if a.master.Get() {
		return s.Palette.Success
	}
	if a.telemetry.Get() || a.domains.Get() {
		return s.Palette.Warning
	}
	return s.Palette.TextMuted
}

func (a *app) header() {
	ui.Row().Style(s.Gap(11), s.Align(s.Center)).Children(func() {
		ui.Box().Style(brandBoxStyle).Children(func() {
			ui.Icon(iconShield).Style(brandIconStyle)
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text("TC Privacy").Style(titleStyle)
			ui.Text("think-cell 遥测与域名屏蔽").Style(s.Of(subtitleStyle, s.SingleLine(true)))
		})
		ui.Row().
			Style(pillStyle, s.Dynamic(func() s.Attr { return s.Background(pillBg(a)) })).
			Children(func() {
				ui.Box().Style(pillDotStyle, s.Dynamic(func() s.Attr { return s.Background(pillDotColor(a)) }))
				ui.Text(a.pillText).Style(pillTextStyle)
			})
	})
}

func (a *app) hero(c *ui.Context) {
	ui.Column().Style(heroBase, s.When(a.master, heroActive)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(iconBoxStyle).Children(func() {
				ui.Icon(iconShield).Style(iconGlyphStyle)
			})
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("一键防护").Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.LineHeight(1.2)))
				ui.Text(a.heroSubtitle).Style(s.Of(subtitleStyle, s.SingleLine(true)))
			})
			ui.Switch(a.master, "").
				Key("master").
				Label("一键防护开关").
				Disabled(func() bool { return a.busy.Get() }).
				OnChange(func() { a.onMasterChanged(c) })
		})
	})
}

func featureRow[V ui.StringValue](a *app, c *ui.Context, ic *ui.SVG, title string, subtitle V, sig *ui.Signal[bool], key, label string, onChange func(*ui.Context)) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Box().Style(iconBoxStyle).Children(func() {
			ui.Icon(ic).Style(iconGlyphStyle)
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(rowTitleStyle)
			ui.Text(subtitle).Style(s.Of(subtitleStyle, s.SingleLine(true)))
		})
		ui.Switch(sig, "").
			Key(key).
			Label(label).
			Disabled(func() bool { return a.busy.Get() }).
			OnChange(func() { onChange(c) })
	})
}

func (a *app) features(c *ui.Context) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text("防护项目").Style(sectionLabelStyle)
		ui.Column().Style(cardStyle).Children(func() {
			featureRow(a, c, iconActivity, "关闭遥测", "更新检查 · 错误报告 · 首次启动", a.telemetry, "telemetry", "关闭遥测开关", a.onTelemetryChanged)
			ui.Divider().Style(s.Margin(11, 0))
			featureRow(a, c, iconGlobe, "域名屏蔽", a.domainsSubtitle, a.domains, "domains", "域名屏蔽开关", a.onDomainsChanged)
		})
	})
}

func (a *app) fingerprint(c *ui.Context) {
	ui.Row().Style(cardStyle, s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Box().Style(iconBoxStyle).Children(func() {
			ui.Icon(iconFingerprint).Style(iconGlyphStyle)
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text("设备指纹").Style(rowTitleStyle)
			ui.Text(a.fingerprintSubtitle).Style(s.Of(subtitleStyle, s.SingleLine(true)))
		})
		ui.Button("重置").
			Key("reset-fingerprint").
			Label("重置设备指纹").
			Tooltip("重新生成 systemid、清空使用统计并清理日志").
			Disabled(func() bool { return a.busy.Get() }).
			OnClick(func() { a.onResetFingerprint(c) })
	})
}

func (a *app) statusRow() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinHeight(20)).Children(func() {
		ui.Show(a.busy, func() {
			ui.Spinner().Style(s.Width(14), s.Height(14)).Label("处理中")
		}, func() {
			ui.Box().Style(statusDotStyle, s.Dynamic(func() s.Attr {
				return s.Background(toneColor(a.statusTone.Get()))
			}))
		})
		ui.Text(a.statusLineText).Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.FontSize(12),
			s.TextColor(s.Palette.TextMuted), s.SingleLine(true),
		))
	})
}

func (a *app) logPanel() {
	ui.Box().Style(logBoxStyle).Children(func() {
		ui.Text(a.tailLogs).Style(logTextStyle).Tooltip(a.allLogs).Selectable()
	})
}

func (a *app) footer() {
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(a.footerLeft).Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.FontSize(11),
			s.TextColor(s.Palette.TextMuted), s.SingleLine(true),
		))
		ui.Show(a.showElevate, func() {
			ui.PrimaryButton("提升权限").
				Key("elevate").
				Tooltip("以管理员身份重新启动，用于写入 hosts 和 HKLM 策略").
				OnClick(func() { a.elevate() })
		})
		ui.Text("v" + a.opts.version).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
	})
}

// view builds the compact window once. Everything that changes is a binding
// to signals owned by app.
func (a *app) view() {
	c := ui.Current()
	ui.Column().Style(pageStyle).Children(func() {
		a.header()
		a.hero(c)
		a.features(c)
		a.fingerprint(c)
		a.statusRow()
		a.logPanel()
		a.footer()
	})
	scheduleStartup(c, a)
}

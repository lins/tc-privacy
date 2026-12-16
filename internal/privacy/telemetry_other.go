//go:build !windows && !darwin

package privacy

type unsupportedTelemetry struct{}

func newPlatformTelemetry(env Env) TelemetryBackend {
	return unsupportedTelemetry{}
}

func (unsupportedTelemetry) Status() TelemetryStatus {
	return TelemetryStatus{Disabled: false, Detail: "当前系统暂不支持"}
}

func (unsupportedTelemetry) Disable() OpResult {
	msg := "当前系统暂不支持关闭遥测"
	return OpResult{
		OK:      false,
		Summary: msg,
		Steps:   []Step{{Status: StepFail, Title: "关闭遥测", Summary: msg}},
	}
}

func (unsupportedTelemetry) Enable() OpResult {
	msg := "当前系统暂不支持恢复遥测"
	return OpResult{
		OK:      false,
		Summary: msg,
		Steps:   []Step{{Status: StepFail, Title: "恢复遥测", Summary: msg}},
	}
}

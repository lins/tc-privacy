package privacy

// TelemetryStatus is the detected policy state for one platform.
type TelemetryStatus struct {
	Disabled bool
	Detail   string
}

// TelemetryBackend applies and restores think-cell's own policy switches.
type TelemetryBackend interface {
	Status() TelemetryStatus
	Disable() OpResult
	Enable() OpResult
}

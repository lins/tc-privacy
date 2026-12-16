package privacy

// Step statuses used by the UI log.
const (
	StepOK   = "ok"
	StepWarn = "warn"
	StepFail = "fail"
	StepSkip = "skip"
)

// Step is one compact, user-facing line of an operation.
type Step struct {
	Status  string `json:"status"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// OpResult is the outcome of one user action. Steps are what the compact log
// shows; Details keeps the verbose evidence for troubleshooting.
type OpResult struct {
	OK       bool     `json:"ok"`
	Summary  string   `json:"summary"`
	Steps    []Step   `json:"steps,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Details  []string `json:"details,omitempty"`
}

func (r *OpResult) addWarning(msg string) {
	if msg == "" {
		return
	}
	for _, w := range r.Warnings {
		if w == msg {
			return
		}
	}
	r.Warnings = append(r.Warnings, msg)
}

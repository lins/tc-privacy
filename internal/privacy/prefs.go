package privacy

import "howett.net/plist"

// macOS think-cell preferences live inside the Microsoft Office domain.
const (
	macOfficeDomain    = "com.microsoft.office"
	macUpdatesKey      = "com.think-cell.settings.updates"
	macReportsKey      = "com.think-cell.settings.reports"
	macNoFirstStartKey = "com.think-cell.settings.nofirststart"
)

// parseOfficePrefs decodes the XML plist returned by `defaults export`.
func parseOfficePrefs(data []byte) (map[string]any, error) {
	if len(data) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if _, err := plist.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func prefDictBool(m map[string]any, key, field string) (value bool, present bool) {
	sub, ok := m[key].(map[string]any)
	if !ok {
		return false, false
	}
	v, ok := sub[field].(bool)
	if !ok {
		return false, false
	}
	return v, true
}

func prefBool(m map[string]any, key string) (value bool, present bool) {
	v, ok := m[key].(bool)
	return v, ok
}

// macTelemetryStatusFromPrefs evaluates the three think-cell policy values.
func macTelemetryStatusFromPrefs(m map[string]any) (disabled bool, count int) {
	updates, updatesOK := prefDictBool(m, macUpdatesKey, "enabled")
	reports, reportsOK := prefDictBool(m, macReportsKey, "enabled")
	noFirst, noFirstOK := prefBool(m, macNoFirstStartKey)
	if updatesOK && !updates {
		count++
	}
	if reportsOK && !reports {
		count++
	}
	if noFirstOK && noFirst {
		count++
	}
	return count == 3, count
}

package parser

// SettingsRequestPayload represents the JSON structure for settings update requests.
type SettingsRequestPayload struct {
	UseWorkTime         int `json:"use_work_time"`
	WorkTime            int `json:"work_time"`
	TemperatureSource   int `json:"temperature_source"`
	TemperatureSetpoint int `json:"temperature_setpoint"`
	WaitMode            int `json:"wait_mode"`
	PowerLevel          int `json:"power_level"`
}

// VentilationRequestPayload represents the JSON structure for ventilation control requests.
type VentilationRequestPayload struct {
	PowerLevel int `json:"power_level"`
}

// TemperatureRequestPayload represents the JSON structure for temperature setpoint requests.
type TemperatureRequestPayload int

// DiagnosticsRequestPayload represents the JSON structure for diagnostics requests.
type DiagnosticsRequestPayload string

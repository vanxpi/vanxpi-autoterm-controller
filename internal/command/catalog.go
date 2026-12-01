package command

import fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"

// Protocol constants moved here from types.go to keep catalog helpers
// and protocol constants in the same file for easier discoverability.
const (
	// Protocol header constants
	Preamble byte = 0xAA
	// Header offsets
	HeaderOffsetSender     = 1
	HeaderOffsetPayloadLen = 2
	HeaderOffsetReserved   = 3
	HeaderOffsetMsgType    = 4

	// Sender codes (header offset 1)
	SenderDiagnostic byte = 0x02
	SenderRequest    byte = 0x03
	SenderResponse   byte = 0x04

	// Message types (header offset 4).
	MsgTypeHeating        byte = 0x01 // Heating power control
	MsgTypeSettings       byte = 0x02
	MsgTypeOff            byte = 0x03 // Generic off command (ventilation, heating, etc.)
	MsgTypeVersion        byte = 0x06 // Firmware version query
	MsgTypeDiagnostic     byte = 0x07
	MsgTypeStatus         byte = 0x0F
	MsgTypeTemperature    byte = 0x11
	MsgTypeVentilationSet byte = 0x23 // Ventilation power level control
)

// BuildFrame wraps a payload in the AA-framed header and CRC:
// AA | sender | len | 00 | msgType | payload... | CRC16. This is the
// single frame assembler used by all request builders.
func BuildFrame(sender, msgType byte, payload []byte) []byte {
	buf := make([]byte, 0, 5+len(payload)+2)
	buf = append(buf, Preamble, sender, byte(len(payload)), 0x00, msgType)
	buf = append(buf, payload...)
	return fr.AppendCRC(buf)
}

// Shared types for the `command` package.

// SettingsPayload represents the documented settings payload returned by the device.
type SettingsPayload struct {
	UseWorkTime         int `json:"use_work_time"`
	WorkTime            int `json:"work_time"`
	TemperatureSource   int `json:"temperature_source"`
	TemperatureSetpoint int `json:"temperature_setpoint"`
	WaitMode            int `json:"wait_mode"`
	PowerLevel          int `json:"power_level"`
	// Debug               *handler.DebugInfo `json:"debug,omitempty"`
}

// StatusPayload represents the documented status payload returned by the device.
// RpmSet/RpmActual/FuelPumpHz (payload bytes 11/12 ×60 and 14 ÷100) are
// not yet verified against hardware.
type StatusPayload struct {
	StatusCodeMajor   int     `json:"status_code_major"`
	StatusCodeMinor   int     `json:"status_code_minor"`
	StatusDescription string  `json:"status_description"`
	Error             int     `json:"error"`
	ErrorDescription  string  `json:"error_description"`
	InternalTemp      int     `json:"internal_sensor_temperature_c"`
	ExternalTemp      *int    `json:"external_sensor_temperature_c"` // can be nil if sensor disconnected
	FlameTemp         int     `json:"flame_temperature_c"`
	BatteryVoltage    float64 `json:"battery_voltage"`
	RpmSet            int     `json:"rpm_set"`
	RpmActual         int     `json:"rpm_actual"`
	FuelPumpHz        float64 `json:"fuel_pump_hz"`
}

// VersionPayload represents the firmware version response (msg 0x06):
// four version components plus the blackbox version.
type VersionPayload struct {
	Version         string `json:"version"`
	BlackboxVersion int    `json:"blackbox_version"`
}

// SettingsPayload represents the documented settings payload returned by the device.
type VentilationPayload struct {
	PowerLevel int `json:"power_level"`
}

// TemperaturePayload represents a single-byte temperature reading
// reported by the heater in degrees Celsius (signed int8 semantics).
type TemperaturePayload struct {
	TemperatureC int `json:"temperature_c"`
}

// HeatingPayload represents the heating control response with full settings.
type HeatingPayload struct {
	Mode        interface{} `json:"mode"` // HeatingControlMode enum (1-4)
	Temperature int         `json:"temperature_c"`
	Ventilation interface{} `json:"ventilation"` // VentilationState enum (1=On, 2=Off)
	PowerLevel  int         `json:"power_level"`
}

type DiagnosticPayload struct {
	Status            int     `json:"status_code_major"`
	StatusEnum        int     `json:"status_code_minor"`
	UptimeSeconds     int     `json:"uptime_s"`
	LastStatusChangeS int     `json:"last_status_change_s"`
	RpmSet            int     `json:"rpm_set"`
	RpmActual         int     `json:"rpm_actual"`
	ChamberTemp       int     `json:"chamber_temperature_c"`
	FlameTemp         int     `json:"flame_temperature_c"`
	InternalTemp      *int    `json:"internal_sensor_temperature_c"`
	HeaterTemp        int     `json:"heater_temperature_c"`
	Voltage           float64 `json:"voltage"`
}

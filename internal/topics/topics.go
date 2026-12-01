package topics

// Topics contains MQTT topic strings used by handlers. Use
// NewTopics(prefix) to construct with a custom prefix.
//
// The tree splits by device role, mirroring the HA device model:
// <prefix>/controller/... is the virtual panel — every command a human
// or HA issues, and the echoed .../state acks of those commands.
// <prefix>/heater/... is what the heater emits on its own (status poll,
// diagnostic stream, firmware version).
type Topics struct {
	StatusState string

	OperationSet   string
	OperationState string

	SettingsPowerLevelSet   string
	SettingsPowerLevelState string

	SettingsTemperatureSetpointSet   string
	SettingsTemperatureSetpointState string

	SettingsTemperatureSourceSet   string
	SettingsTemperatureSourceState string

	SettingsWaitModeSet   string
	SettingsWaitModeState string

	DiagnosticsSet   string
	DiagnosticsState string

	TemperatureSet   string
	TemperatureState string

	// HeaterVersion carries the heater's firmware/blackbox versions as
	// retained JSON. Read-only static data — no set/state pair.
	HeaterVersion string

	// ControllerState carries the controller's own availability as a
	// plain scalar ("online"/"offline"). Published retained on connect
	// and by the broker via MQTT last-will when the controller dies.
	ControllerState string

	// ControllerVersion carries the controller's build version as a
	// plain scalar, published retained once at startup.
	ControllerVersion string

	// Climate topics form the HA-facing interface: plain scalar payloads
	// in Home Assistant's climate vocabulary, served by the climate
	// adapter (internal/handler/climate.go). Native topics above keep
	// their own semantics.
	ClimateModeSet                 string // off | heat | fan_only
	ClimateModeState               string
	ClimateTargetTemperatureSet    string // plain number, °C
	ClimateTargetTemperatureState  string
	ClimateCurrentTemperatureState string
	ClimateActionState             string // off | heating | fan | idle
}

// DefaultPrefix is the fallback MQTT topic prefix when none is configured.
const DefaultPrefix = "autoterm2d"

// NewTopics constructs a Topics value using the provided prefix. If
// prefix is empty DefaultPrefix is used.
func NewTopics(prefix string) Topics {
	if prefix == "" {
		prefix = DefaultPrefix
	}
	controller := prefix + "/controller"
	heater := prefix + "/heater"
	return Topics{
		StatusState:                      heater + "/status/state",
		OperationSet:                     controller + "/operation/set",
		OperationState:                   controller + "/operation/state",
		SettingsPowerLevelSet:            controller + "/settings/power_level/set",
		SettingsPowerLevelState:          controller + "/settings/power_level/state",
		SettingsTemperatureSetpointSet:   controller + "/settings/temperature_setpoint/set",
		SettingsTemperatureSetpointState: controller + "/settings/temperature_setpoint/state",
		SettingsTemperatureSourceSet:     controller + "/settings/temperature_source/set",
		SettingsTemperatureSourceState:   controller + "/settings/temperature_source/state",
		SettingsWaitModeSet:              controller + "/settings/wait_mode/set",
		SettingsWaitModeState:            controller + "/settings/wait_mode/state",
		DiagnosticsSet:                   controller + "/diagnostics/set",
		DiagnosticsState:                 heater + "/diagnostics/state",
		TemperatureSet:                   controller + "/temperature/set",
		TemperatureState:                 controller + "/temperature/state",
		HeaterVersion:                    heater + "/version",
		ControllerState:                  controller + "/state",
		ControllerVersion:                controller + "/version",
		ClimateModeSet:                   controller + "/climate/mode/set",
		ClimateModeState:                 controller + "/climate/mode/state",
		ClimateTargetTemperatureSet:      controller + "/climate/target_temperature/set",
		ClimateTargetTemperatureState:    controller + "/climate/target_temperature/state",
		ClimateCurrentTemperatureState:   controller + "/climate/current_temperature/state",
		ClimateActionState:               controller + "/climate/action/state",
	}
}

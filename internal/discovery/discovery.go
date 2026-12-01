// Package discovery publishes Home Assistant MQTT device discovery so
// the heater appears in HA automatically. It uses the device-based
// discovery format (one retained payload per device on
// <discovery_prefix>/device/<object_id>/config) documented at
// https://www.home-assistant.io/integrations/mqtt/#device-discovery-payload
package discovery

import (
	"strings"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/device"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/version"
)

const originName = "vanxpi-autoterm-controller"
const originURL = "https://github.com/vanxpi/vanxpi-autoterm-controller"

var idReplacer = strings.NewReplacer("/", "_", " ", "_")

// controllerBaseID is the registry identifier of the controller
// device under the default topic prefix.
const controllerBaseID = "autoterm2mqtt"

// defaultObjectID mirrors the configured default of mqtt.topic_prefix.
const defaultObjectID = "autoterm"

// Discovery topics use the optional node_id path segment
// (<dp>/device/<node_id>/<object_id>/config) so both devices group
// under one parent folder named after the prefix.

// HeaterTopic returns the heater device discovery topic.
func HeaterTopic(cfg config.Config) string {
	return cfg.MQTT.HA.DiscoveryPrefix + "/device/" + objectID(cfg) + "/heater/config"
}

// ControllerTopic returns the controller device discovery topic.
func ControllerTopic(cfg config.Config) string {
	return cfg.MQTT.HA.DiscoveryPrefix + "/device/" + objectID(cfg) + "/controller/config"
}

// controllerID derives the controller device's registry identifier. The
// default prefix keeps the plain id; other prefixes self-namespace so two
// controller instances (two heaters, two serial ports) never collide.
func controllerID(cfg config.Config) string {
	if id := objectID(cfg); id != defaultObjectID {
		return controllerBaseID + "_" + id
	}
	return controllerBaseID
}

// objectID derives the discovery object id (and unique_id namespace)
// from the MQTT topic prefix, e.g. "autoterm".
func objectID(cfg config.Config) string {
	id := idReplacer.Replace(cfg.MQTT.TopicPrefix)
	if id == "" {
		id = topics.DefaultPrefix
	}
	return id
}

// modelLabel renders the configured heater model for the device
// registry, marking virtual devices, e.g. "Air 2D (virtual)".
func modelLabel(cfg config.Config) string {
	label := device.ModelLabel(cfg.Device.Model)
	if cfg.Device.IsVirtual() {
		label += " (virtual)"
	}
	return label
}

// sensorComponent builds one sensor component reading `field` from the
// JSON published on stateTopic. default_entity_id pins the entity id so
// it never depends on the device name at creation time.
func sensorComponent(uid func(string) string, stateTopic, name, field, devClass, unit string, diagnostic bool) map[string]interface{} {
	c := map[string]interface{}{
		"p":                 "sensor",
		"name":              name,
		"unique_id":         uid(field),
		"default_entity_id": "sensor." + uid(field),
		"state_topic":       stateTopic,
		"value_template":    "{{ value_json." + field + " }}",
	}
	if devClass != "" {
		c["device_class"] = devClass
	}
	if unit != "" {
		c["unit_of_measurement"] = unit
	}
	if diagnostic {
		c["entity_category"] = "diagnostic"
	}
	return c
}

// durationTemplate renders a seconds field as "1d 2h 36m", omitting
// leading zero units (a value under an hour reads "36m"). Used instead
// of device_class duration: HA's frontend only auto-formats durations
// in min/h/d units, and its format is "1 day 2:36:00", not this one.
func durationTemplate(field string) string {
	return "{% set s = value_json." + field + " | int %}" +
		"{% set d = s // 86400 %}{% set h = (s % 86400) // 3600 %}{% set m = (s % 3600) // 60 %}" +
		"{{ (d ~ 'd ' if d else '') ~ (h ~ 'h ' if h or d else '') ~ m ~ 'm' }}"
}

// BuildControllerPayload assembles the discovery payload for the
// controller device. The controller plays the Autoterm control panel's
// role on the serial bus, so it is the human control surface: the
// climate card and knobs live here, plus panel-role inputs (panel
// temperature) and controller diagnostics (connection, version).
func BuildControllerPayload(cfg config.Config, t topics.Topics) map[string]interface{} {
	id := objectID(cfg)
	uid := func(s string) string { return id + "_" + s }

	cmps := map[string]interface{}{
		// The climate entity is the primary control: a thermostat with
		// off/heat/fan-only, target temperature and current action. It
		// binds exclusively to the climate/ topic namespace, which
		// carries plain scalar payloads — no Jinja templates needed.
		"climate": map[string]interface{}{
			"p":                  "climate",
			"name":               "Heater",
			"unique_id":          uid("climate"),
			"default_entity_id":  "climate." + uid("heater"),
			"modes":              []string{"off", "heat", "fan_only"},
			"mode_command_topic": t.ClimateModeSet,
			"mode_state_topic":   t.ClimateModeState,

			"temperature_command_topic": t.ClimateTargetTemperatureSet,
			"temperature_state_topic":   t.ClimateTargetTemperatureState,
			"min_temp":                  5,
			"max_temp":                  30,
			"temp_step":                 1,

			"current_temperature_topic": t.ClimateCurrentTemperatureState,
			"action_topic":              t.ClimateActionState,
		},
		"operation": map[string]interface{}{
			"p":                 "select",
			"name":              "Operation",
			"unique_id":         uid("operation"),
			"default_entity_id": "select." + uid("operation"),
			"options":           []string{"off", "heating", "ventilation"},
			"command_topic":     t.OperationSet,
			"command_template":  `{"operation": "{{ value }}"}`,
			"state_topic":       t.OperationState,
			"value_template":    "{{ value_json.operation }}",
		},
		"power_level": map[string]interface{}{
			"p":                 "number",
			"name":              "Power level",
			"unique_id":         uid("power_level"),
			"default_entity_id": "number." + uid("power_level"),
			"min":               0,
			"max":               9,
			"step":              1,
			"mode":              "slider",
			"command_topic":     t.SettingsPowerLevelSet,
			"state_topic":       t.SettingsPowerLevelState,
			"value_template":    "{{ value_json.power_level }}",
		},
		"diagnostics_stream": map[string]interface{}{
			"p":                 "switch",
			"name":              "Diagnostics stream",
			"unique_id":         uid("diagnostics_stream"),
			"default_entity_id": "switch." + uid("diagnostics_stream"),
			"command_topic":     t.DiagnosticsSet,
			"payload_on":        "on",
			"payload_off":       "off",
			"optimistic":        true,
			"entity_category":   "config",
		},
		// The panel's own role on the bus: feed the temperature the
		// heater regulates by when the source is the panel sensor (the
		// protocol default). Any HA temperature sensor can be piped in.
		"panel_temperature": map[string]interface{}{
			"p":                   "number",
			"name":                "Panel temperature",
			"unique_id":           uid("panel_temperature"),
			"default_entity_id":   "number." + uid("panel_temperature"),
			"min":                 -20,
			"max":                 50,
			"step":                1,
			"mode":                "box",
			"device_class":        "temperature",
			"unit_of_measurement": "°C",
			"command_topic":       t.TemperatureSet,
			"state_topic":         t.TemperatureState,
			"value_template":      "{{ value_json.temperature_c }}",
		},
		"temperature_setpoint": sensorComponent(uid, t.SettingsPowerLevelState, "Temperature setpoint", "temperature_setpoint", "temperature", "°C", false),
		// Regulation source: options are model-scoped (the Air series is
		// not offered "internal" by the manufacturer's panels). Command
		// and state are plain words — no templates.
		"temperature_source": map[string]interface{}{
			"p":                 "select",
			"name":              "Temperature source",
			"unique_id":         uid("temperature_source"),
			"default_entity_id": "select." + uid("temperature_source"),
			"options":           device.ModelTemperatureSources(cfg.Device.Model),
			"command_topic":     t.SettingsTemperatureSourceSet,
			"state_topic":       t.SettingsTemperatureSourceState,
			"entity_category":   "config",
		},
		// The heater's native standby behavior: heat to setpoint, drop
		// to standby, resume below it. This toggles whether the blower
		// keeps running in ventilation during standby.
		"wait_mode": map[string]interface{}{
			"p":                 "switch",
			"name":              "Ventilation on standby",
			"unique_id":         uid("wait_mode"),
			"default_entity_id": "switch." + uid("wait_mode"),
			"command_topic":     t.SettingsWaitModeSet,
			"state_topic":       t.SettingsWaitModeState,
			"payload_on":        "on",
			"payload_off":       "off",
			"entity_category":   "config",
		},
		"controller_version": map[string]interface{}{
			"p":                 "sensor",
			"name":              "Controller version",
			"unique_id":         uid("controller_version"),
			"default_entity_id": "sensor." + uid("controller_version"),
			"state_topic":       t.ControllerVersion,
			"entity_category":   "diagnostic",
		},
		// Deliberately not bound to the availability topic: this sensor
		// must keep reading "offline" when the controller is down.
		"controller_connection": map[string]interface{}{
			"p":                 "binary_sensor",
			"name":              "Connection",
			"unique_id":         uid("controller_connection"),
			"default_entity_id": "binary_sensor." + uid("controller_connection"),
			"state_topic":       t.ControllerState,
			"payload_on":        "online",
			"payload_off":       "offline",
			"device_class":      "connectivity",
			"entity_category":   "diagnostic",
		},
	}
	// Component-level availability (instead of payload-level) so the
	// connection sensor above stays exempt.
	for key, raw := range cmps {
		if key == "controller_connection" {
			continue
		}
		raw.(map[string]interface{})["avty_t"] = t.ControllerState
	}

	return map[string]interface{}{
		"dev": map[string]interface{}{
			// Registry identifier is prefix-namespaced off the default,
			// so multiple controller instances get distinct devices.
			"ids":  []string{controllerID(cfg)},
			"name": "Autoterm2MQTT Controller",
			"mf":   "VanXpi",
			// The controller always simulates the Autoterm control
			// panel, even against real heater hardware — unlike the
			// heater's "(virtual)" marker this label is unconditional.
			"mdl": "Virtual panel",
			"sw":  version.Version,
			"cu":  originURL,
		},
		"o": map[string]interface{}{
			"name": originName,
			"sw":   version.Version,
			"url":  originURL,
		},
		"cmps": cmps,
		"qos":  cfg.MQTT.QoS,
	}
}

// BuildHeaterPayload assembles the discovery payload for the heater
// device itself: pure telemetry parsed from the status, settings and
// diagnostics state topics. The controls live on the controller (panel)
// payload. heaterFirmware/heaterHardware are the firmware and blackbox
// versions reported by the heater (0x06 response); pass "" while they
// are not yet known and republish once they are.
func BuildHeaterPayload(cfg config.Config, t topics.Topics, heaterFirmware, heaterHardware string) map[string]interface{} {
	id := objectID(cfg)
	uid := func(s string) string { return id + "_" + s }
	sensor := func(stateTopic, name, field, devClass, unit string, diagnostic bool) map[string]interface{} {
		return sensorComponent(uid, stateTopic, name, field, devClass, unit, diagnostic)
	}

	cmps := map[string]interface{}{
		// The HA sections mirror the topic split: everything from
		// status/state is a primary sensor; only the diagnostics stream
		// (and the firmware metadata) carries entity_category=diagnostic.
		"status": sensor(t.StatusState, "Status", "status_description", "", "", false),
		"error":  sensor(t.StatusState, "Error", "error_description", "", "", false),
		// The two temperature bytes as reported by their sensors (the
		// external one echoes the controller-fed value when we supply it).
		// No combined "Temperature" entity: the climate card's current
		// temperature already shows the selected source's reading.
		"internal_sensor_temp": sensor(t.StatusState, "Internal sensor temperature", "internal_sensor_temperature_c", "temperature", "°C", false),
		"external_sensor_temp": sensor(t.StatusState, "External sensor temperature", "external_sensor_temperature_c", "temperature", "°C", false),
		"flame_temp":           sensor(t.StatusState, "Flame temperature", "flame_temperature_c", "temperature", "°C", false),
		"battery_voltage":      sensor(t.StatusState, "Battery voltage", "battery_voltage", "voltage", "V", false),
		// RPM comes from the always-on status poll (1s), not the
		// optional diagnostics stream — bound to diagnostics/state these
		// sensors froze whenever the stream was switched off. Status
		// carries RPM at x60 granularity; diagnostics remains the
		// fine-grained source when enabled.
		"rpm_actual": sensor(t.StatusState, "Fan RPM", "rpm_actual", "", "rpm", false),
		"rpm_set":    sensor(t.StatusState, "Fan RPM setpoint", "rpm_set", "", "rpm", false),
		"fuel_pump":  sensor(t.StatusState, "Fuel pump frequency", "fuel_pump_hz", "frequency", "Hz", false),
		"error_code": sensor(t.StatusState, "Error code", "error", "", "", false),
	}

	// The raw code behind the two descriptions, completing the status
	// message: every field of status/state (bar debug) has an entity.
	// major.minor read as one code ("3.0"), so one sensor, not two.
	statusCode := sensor(t.StatusState, "Status code", "status_code", "", "", false)
	statusCode["value_template"] = "{{ value_json.status_code_major }}.{{ value_json.status_code_minor }}"
	cmps["status_code"] = statusCode

	// The diagnostics set: every decoded field of the 1 Hz diagnostic frame,
	// each as its own diag_-prefixed entity reading only the diagnostics
	// topic. Diagnostics is just diagnostics — these never substitute for
	// the status sensors above, even where the two frames carry the same
	// quantity, and nothing outside this block reads the diagnostics topic.
	// chamber/heater temperatures are omitted: the parser does not decode
	// them (hardcoded 0).
	// No "Diag" prefix in the display names — the Diagnostic section
	// header already says it; ids keep the diag_ prefix so the entities
	// stay distinct from their status-side namesakes.
	diag := func(name, field, devClass, unit string) map[string]interface{} {
		c := sensorComponent(uid, t.DiagnosticsState, name, field, devClass, unit, true)
		c["unique_id"] = uid("diag_" + field)
		c["default_entity_id"] = "sensor." + uid("diag_"+field)
		return c
	}
	// major.minor read as one code ("3.1") — same fields and shape as the
	// status message's combined status code.
	diagStatus := diag("Status code", "status_code", "", "")
	diagStatus["value_template"] = "{{ value_json.status_code_major }}.{{ value_json.status_code_minor }}"
	cmps["diag_status"] = diagStatus
	// Time fields render human-readable ("1d 2h 36m") via durationTemplate.
	diagUptime := diag("Uptime", "uptime_s", "", "")
	diagUptime["value_template"] = durationTemplate("uptime_s")
	cmps["diag_uptime"] = diagUptime
	diagInStatus := diag("Last status change", "last_status_change_s", "", "")
	diagInStatus["value_template"] = durationTemplate("last_status_change_s")
	cmps["diag_last_status_change"] = diagInStatus
	cmps["diag_rpm_set"] = diag("Fan RPM setpoint", "rpm_set", "", "rpm")
	cmps["diag_rpm_actual"] = diag("Fan RPM", "rpm_actual", "", "rpm")
	cmps["diag_flame_temp"] = diag("Flame temperature", "flame_temperature_c", "temperature", "°C")
	cmps["diag_internal_temp"] = diag("Internal sensor temperature", "internal_sensor_temperature_c", "temperature", "°C")
	cmps["diag_voltage"] = diag("Voltage", "voltage", "voltage", "V")

	// Both source streams tick at 1 Hz and are published without retain, so
	// a sensor that has heard nothing for 15 s holds a dead value: status
	// silence means the heater stopped answering (no LWT — the controller is
	// still alive), diagnostics silence means the stream is off. expire_after
	// flips such sensors to "unavailable" instead. The rule is per source
	// topic; HA only accepts expire_after per sensor, so it is expanded here.
	// One-shot topics (firmware) stay out of the map and never expire.
	expiry := map[string]int{t.StatusState: 15, t.DiagnosticsState: 15}
	for _, raw := range cmps {
		c := raw.(map[string]interface{})
		if topic, _ := c["state_topic"].(string); expiry[topic] != 0 {
			c["expire_after"] = expiry[topic]
		}
	}

	dev := map[string]interface{}{
		"ids":        []string{uid("heater")},
		"name":       device.ModelManufacturer(cfg.Device.Model) + " " + device.ModelLabel(cfg.Device.Model),
		"mf":         device.ModelManufacturer(cfg.Device.Model),
		"mdl":        modelLabel(cfg),
		"via_device": controllerID(cfg),
	}
	if heaterFirmware != "" {
		dev["sw"] = heaterFirmware
	}
	if heaterHardware != "" {
		dev["hw"] = heaterHardware
	}

	return map[string]interface{}{
		"dev": dev,
		"o": map[string]interface{}{
			"name": originName,
			"sw":   version.Version,
			"url":  originURL,
		},
		"cmps": cmps,
		// Shared availability: every heater entity goes unavailable when
		// the broker publishes the controller's "offline" last-will.
		"avty_t": t.ControllerState,
		"qos":    cfg.MQTT.QoS,
	}
}

// Publish sends the retained device discovery payloads when discovery
// is enabled. Safe to call on every startup: HA treats it as an update.
func Publish(client mqtt.MQTTClient, cfg config.Config, t topics.Topics) {
	if !enabled(cfg) {
		return
	}
	publish(client, cfg, HeaterTopic(cfg), BuildHeaterPayload(cfg, t, "", ""))
	publish(client, cfg, ControllerTopic(cfg), BuildControllerPayload(cfg, t))
}

// PublishHeater republishes the retained heater payload once the
// heater's firmware/blackbox versions are known, filling the device's
// sw and hw fields.
func PublishHeater(client mqtt.MQTTClient, cfg config.Config, t topics.Topics, heaterFirmware, heaterHardware string) {
	if !enabled(cfg) {
		return
	}
	publish(client, cfg, HeaterTopic(cfg), BuildHeaterPayload(cfg, t, heaterFirmware, heaterHardware))
}

func enabled(cfg config.Config) bool {
	if !cfg.MQTT.HA.Enabled || cfg.MQTT.HA.DiscoveryPrefix == "" {
		logging.OriginLogger(origin.Discovery).Debugw("ha_discovery_disabled")
		return false
	}
	return true
}

func publish(client mqtt.MQTTClient, cfg config.Config, topic string, payload map[string]interface{}) {
	log := logging.OriginLogger(origin.Discovery)
	if err := mqtt.PublishMessage(client, topic, byte(cfg.MQTT.QoS), true, payload, origin.Discovery); err != nil {
		log.Errorw("ha_discovery_publish_error", "topic", topic, "error", err)
		return
	}
	log.Infow("ha_discovery_published", "topic", topic)
}

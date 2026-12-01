package handler

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// RegisterClimateHandler wires the HA-facing `climate/` topic namespace:
// an MQTT<->MQTT adapter that translates Home Assistant's climate
// vocabulary (off/heat/fan_only, plain scalar payloads, no templates)
// into native device commands, and derives its state topics from the
// controller's own native state topics. The native topics keep their exact
// semantics for other clients.
func RegisterClimateHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Climate)

	publishPlain := func(topic, value string) {
		if err := mqttClient.Publish(topic, qos, true, []byte(value)); err != nil {
			log.Errorw("climate_publish_error", "topic", topic, "error", err)
		}
	}

	// Mode commands: unlike the native operation/set (which stores the
	// operation until the next power-level write), selecting a climate
	// mode acts on the device immediately — that is what a thermostat
	// user expects.
	subscribeLogged(mqttClient, tpcs.ClimateModeSet, qos, origin.Climate, func(msg mqtt.MQTTMessage) {
		if !controller.IsOpen() {
			log.Errorw("serial controller not open (device/cable disconnected)")
			return
		}
		mode := strings.ToLower(strings.TrimSpace(string(msg.Payload)))
		var req []byte
		var operation string
		switch mode {
		case "off":
			req = command.HeatingOffRequest()
			operation = "off"
		case "heat":
			req = HeatingStartFromSettings(-1)
			operation = "heating"
		case "fan_only":
			req = command.VentilationRequest(byte(storedPowerLevel()))
			operation = "ventilation"
		default:
			log.Errorw("invalid_climate_mode", "mode", mode)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ctx = logging.WithOrigin(ctx, origin.Climate)
		err := controller.Execute(ctx, req)
		cancel()
		if err != nil {
			log.Errorw("climate_mode_cmd_error", "error", err, "mode", mode)
			return
		}
		SetCurrentMode(operation)
		publishPlain(tpcs.ClimateModeState, mode)
		_ = mqtt.PublishMessage(mqttClient, tpcs.OperationState, qos, true,
			map[string]interface{}{"operation": operation}, origin.Climate)
		log.Debugw("climate_mode_set", "mode", mode)
	})

	// Target temperature: plain number, shares the read-modify-write
	// path with the native setpoint topic.
	subscribeLogged(mqttClient, tpcs.ClimateTargetTemperatureSet, qos, origin.Climate, func(msg mqtt.MQTTMessage) {
		setpoint, err := ParseSetpointPayload(msg.Payload)
		if err != nil {
			log.Errorw("climate_setpoint_parse_error", "error", err, "payload", string(msg.Payload))
			return
		}
		writeSetpoint(mqttClient, controller, tpcs, qos, setpoint)
	})

	// Regulation happens in the heater: it switches the temperature
	// source at hardware level, the controller only sends the selection.
	// The climate card therefore mirrors the selected source's reading —
	// no fallback chain. 1 = the heater's internal sensor, 2 = the
	// panel-fed reading, 3 = the external sensor; manual (4) regulates
	// nothing, so the retained value is cleared and the topic reads empty
	// (unknown in HA). Publishes are deduplicated ("latest wins" per value)
	// so the retained topic isn't rewritten every poll cycle.
	var (
		curTempMu   sync.Mutex
		curInternal *float64
		curExternal *float64
		curPanel    *float64
		curLastPub  = "\x00unset"
	)
	publishCurrentTemperature := func() {
		curTempMu.Lock()
		s, ok := GetLatestSettings()
		if !ok {
			// Source unknown until the first settings response — publishing
			// anything here would be a guess.
			curTempMu.Unlock()
			return
		}
		var v *float64
		switch s.TemperatureSource {
		case 1:
			v = curInternal
		case 2:
			v = curPanel
		case 3:
			v = curExternal
		}
		out := ""
		if v != nil {
			out = strconv.FormatFloat(*v, 'f', -1, 64)
		}
		if out == curLastPub {
			curTempMu.Unlock()
			return
		}
		curLastPub = out
		curTempMu.Unlock()
		publishPlain(tpcs.ClimateCurrentTemperatureState, out)
	}

	// State mirrors: derive plain climate values from the controller's own
	// native state topics, so the thermostat stays in sync no matter
	// which interface drove the device.
	subscribeLogged(mqttClient, tpcs.StatusState, qos, origin.Climate, func(msg mqtt.MQTTMessage) {
		var st struct {
			InternalTemp      *float64 `json:"internal_sensor_temperature_c"`
			ExternalTemp      *float64 `json:"external_sensor_temperature_c"`
			StatusDescription string   `json:"status_description"`
		}
		if err := json.Unmarshal(msg.Payload, &st); err != nil {
			return
		}
		curTempMu.Lock()
		if st.InternalTemp != nil {
			curInternal = st.InternalTemp
		}
		if st.ExternalTemp != nil {
			curExternal = st.ExternalTemp
		}
		curTempMu.Unlock()
		publishCurrentTemperature()
		if st.StatusDescription != "" {
			publishPlain(tpcs.ClimateActionState, climateAction(st.StatusDescription))
		}
	})
	// The panel-fed reading (temperature/set echo) — the regulation input
	// when the source is the panel sensor (the protocol default).
	subscribeLogged(mqttClient, tpcs.TemperatureState, qos, origin.Climate, func(msg mqtt.MQTTMessage) {
		var tp struct {
			TemperatureC *float64 `json:"temperature_c"`
		}
		if err := json.Unmarshal(msg.Payload, &tp); err != nil || tp.TemperatureC == nil {
			return
		}
		curTempMu.Lock()
		curPanel = tp.TemperatureC
		curTempMu.Unlock()
		publishCurrentTemperature()
	})
	subscribeLogged(mqttClient, tpcs.SettingsPowerLevelState, qos, origin.Climate, func(msg mqtt.MQTTMessage) {
		var s struct {
			TemperatureSetpoint *int `json:"temperature_setpoint"`
		}
		if err := json.Unmarshal(msg.Payload, &s); err != nil || s.TemperatureSetpoint == nil {
			return
		}
		publishPlain(tpcs.ClimateTargetTemperatureState, strconv.Itoa(*s.TemperatureSetpoint))
		// The settings response also carries the temperature source; a
		// source change re-selects which cached reading is current.
		publishCurrentTemperature()
	})
	subscribeLogged(mqttClient, tpcs.OperationState, qos, origin.Climate, func(msg mqtt.MQTTMessage) {
		var op struct {
			Operation string `json:"operation"`
		}
		if err := json.Unmarshal(msg.Payload, &op); err != nil {
			return
		}
		switch op.Operation {
		case "heating":
			publishPlain(tpcs.ClimateModeState, "heat")
		case "ventilation":
			publishPlain(tpcs.ClimateModeState, "fan_only")
		case "off":
			publishPlain(tpcs.ClimateModeState, "off")
		}
	})
}

// climateAction maps a status description onto HA's hvac_action values.
func climateAction(statusDescription string) string {
	switch statusDescription {
	case "off":
		return "off"
	case "ventilation":
		return "fan"
	case "cooling down", "shutting down":
		return "idle"
	default:
		return "heating"
	}
}

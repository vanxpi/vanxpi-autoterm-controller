package handler

import (
	"context"
	"encoding/json"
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

// heatingModeOverride is the heating control mode given explicitly in
// the last `operation/set` ({"operation":"heating","mode":N}); nil means
// "use the heater's temperature-source setting".
var (
	heatingModeMu       sync.RWMutex
	heatingModeOverride *command.HeatingControlMode
)

// setHeatingModeOverride stores (or clears, with nil) the explicit mode.
func setHeatingModeOverride(mode *int) {
	heatingModeMu.Lock()
	defer heatingModeMu.Unlock()
	if mode == nil {
		heatingModeOverride = nil
		return
	}
	m := command.HeatingControlMode(byte(*mode))
	heatingModeOverride = &m
}

// HeatingStartFromSettings builds the 0x01 start command. Its payload
// mirrors the settings payload, so every parameter comes from the latest
// settings the heater reported: mode = temperature source (unless
// operation/set carried an explicit mode), setpoint, ventilation =
// wait_mode ("Ventilation on standby"). A power level >= 0 overrides the
// stored one. Without settings yet: panel regulation, 20 °C, ventilation
// off, power 3.
func HeatingStartFromSettings(power int) []byte {
	mode := command.ModeByPanelSensor
	setpoint := 20
	vent := command.VentilationOff
	if s, ok := GetLatestSettings(); ok {
		if s.TemperatureSource >= 1 && s.TemperatureSource <= 4 {
			mode = command.HeatingControlMode(s.TemperatureSource)
		}
		if s.TemperatureSetpoint >= -40 && s.TemperatureSetpoint <= 127 {
			setpoint = s.TemperatureSetpoint
		}
		if s.WaitMode == 1 {
			vent = command.VentilationOn
		}
	}
	heatingModeMu.RLock()
	if heatingModeOverride != nil {
		mode = *heatingModeOverride
	}
	heatingModeMu.RUnlock()
	if power < 0 {
		power = storedPowerLevel()
	}
	return command.HeatingStartRequest(mode, byte(int8(setpoint)), vent, byte(power))
}

// storedPowerLevel is the power level from the latest settings, or 3
// before the heater has reported any.
func storedPowerLevel() int {
	if s, ok := GetLatestSettings(); ok && s.PowerLevel >= 0 && s.PowerLevel <= 9 {
		return s.PowerLevel
	}
	return 3
}

// HandleHeatingFrame processes heating command responses from the device.
// This handles frames with MsgType == MsgTypeHeating.
func HandleHeatingFrame(tpcs topics.Topics, frame []byte) (interface{}, error) {
	if len(frame) < 6 {
		return nil, nil
	}

	payload := map[string]interface{}{
		"status": "heating_command_response",
	}
	return BuildDebugPayload(payload, nil, frame, nil), nil
}

// Current operation mode state
var (
	currentModeMu sync.RWMutex
	// Starts as "off": a power level alone must never start the heater
	// after a controller restart; an operation has to be selected first.
	currentMode string = "off"
)

// RegisterModeHandler subscribes to `operation/set` and manages the
// operational modes:
// - "ventilation": Ventilation only
// - "heating": Heater only (with various heating operation modes available via mode field)
// - "off" or an empty payload / `{}`: shut the device down (generic 0x03)
// Note: Device must be shut down before switching between operations.
func RegisterModeHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Heating) // reuse heating origin for logging

	_ = mqttClient.Subscribe(tpcs.OperationSet, qos, func(msg mqtt.MQTTMessage) {
		if !controller.IsOpen() {
			log.Errorw("serial controller not open (device/cable disconnected)")
			return
		}

		// JSON expected: {"operation": "ventilation"}, {"operation":
		// "heating", "mode": 1-4}, {"operation": "off"}, or {} for off.
		var mcmd struct {
			Operation string `json:"operation"`
			Mode      *int   `json:"mode,omitempty"`
		}
		if trimmed := strings.TrimSpace(string(msg.Payload)); trimmed != "" {
			if err := json.Unmarshal([]byte(trimmed), &mcmd); err != nil {
				log.Errorw("mode_parse_error", "error", err)
				return
			}
		}

		operation := strings.ToLower(mcmd.Operation)
		if operation == "" || operation == "off" {
			// The device-level off command (0x03) applies regardless of
			// the operation in use.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			ctx = logging.WithOrigin(ctx, origin.Heating)
			err := controller.Execute(ctx, command.HeatingOffRequest())
			cancel()
			if err != nil {
				log.Errorw("off_cmd_error", "error", err)
				return
			}
			SetCurrentMode("off")
			_ = mqtt.PublishMessage(mqttClient, tpcs.OperationState, qos, true,
				map[string]interface{}{"operation": "off"}, origin.Heating)
			log.Debugw("operation_set", "operation", "off")
			return
		}
		if operation != "ventilation" && operation != "heating" {
			log.Errorw("invalid_operation", "operation", operation)
			return
		}

		// If heating mode with mode specified, validate it
		if operation == "heating" && mcmd.Mode != nil {
			if *mcmd.Mode < 1 || *mcmd.Mode > 4 {
				log.Errorw("invalid_heating_mode", "mode", *mcmd.Mode)
				return
			}
			log.Debugw("heating_mode_set", "mode", *mcmd.Mode)
		}
		// An explicit mode applies to this heating session only; without
		// one the heater's temperature-source setting decides.
		setHeatingModeOverride(mcmd.Mode)

		// Native semantics: only store the desired operation; the device
		// command goes out on the next power-level write. (The HA-facing
		// climate adapter starts the device itself — see climate.go.)
		SetCurrentMode(operation)

		// Publish current operation state; the climate adapter mirrors it
		// into climate/mode/state via its own subscription.
		modePayload := map[string]interface{}{
			"operation": operation,
		}
		if operation == "heating" && mcmd.Mode != nil {
			modePayload["mode"] = *mcmd.Mode
		}
		_ = mqtt.PublishMessage(mqttClient, tpcs.OperationState, qos, true, modePayload, origin.Heating)
		log.Debugw("operation_set", "operation", operation)
	})
}

// GetCurrentMode returns the currently set mode (heating or ventilation)
func GetCurrentMode() string {
	currentModeMu.RLock()
	defer currentModeMu.RUnlock()
	return currentMode
}

// SetCurrentMode sets the current mode
func SetCurrentMode(mode string) {
	currentModeMu.Lock()
	defer currentModeMu.Unlock()
	currentMode = strings.ToLower(mode)
}

package handler

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	parser "github.com/vanxpi/vanxpi-autoterm-controller/internal/handler/parser"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// StartSettings subscribes to an MQTT topic and responds to requests to
// read or set device settings. Incoming MQTT messages with empty payload
// will trigger a GET (read) of settings; non-empty payloads are sent as
// a SET request payload.
func RegisterSettingsHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Settings)

	handler := func(msg mqtt.MQTTMessage) {
		log.Debugw("received MQTT message", "topic", msg.Topic, "len", len(msg.Payload))

		if !controller.IsOpen() {
			log.Errorw("serial controller not open (device/cable disconnected)")
			log.Debugw("settings_request_raw", "payload_b64", base64.StdEncoding.EncodeToString(msg.Payload))
			return
		}

		req, encoded, perr := parser.ParseSettingsRequest(msg.Payload)
		if perr != nil {
			return
		}

		var reqBytes []byte
		if req == nil {
			reqBytes = command.GetSettingsRequest()
		} else {
			reqBytes = command.SetSettingsRequest(encoded)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ctx = logging.WithOrigin(ctx, origin.Settings)

		// Register a pending expectation for the settings response and send
		// without expecting a synchronous Execute response. The router will
		// deliver matching frames to HandleSettingsFrame which will confirm
		// the pending entry and avoid duplicate publishes.
		key := fmt.Sprintf("%02x:%02x", command.MsgTypeSettings, command.SenderResponse)
		var ch <-chan []byte
		if dp := DefaultPending(); dp != nil {
			ch = dp.Register(key, 3*time.Second)
		}

		err := controller.Execute(ctx, reqBytes)
		cancel()
		if err != nil {
			log.Errorw("request_failed", "error", err)
			return
		}

		var respBytes []byte
		if ch != nil {
			select {
			case b, ok := <-ch:
				if ok && b != nil {
					respBytes = b
				}
			case <-time.After(3 * time.Second):
			}
		}

		payload, perr := command.ParseSettingsResponse(respBytes)
		if perr != nil {
			log.Errorw("settings_parse_error", "error", perr)
			if respBytes != nil {
				log.Debugw("settings_raw_response", "resp_b64", base64.StdEncoding.EncodeToString(respBytes))
			}
			return
		}
		if payload == nil {
			return
		}

		// Update in-memory cache with parsed settings (if available).
		SetLatestSettings(payload)

		// Build payload; attach debug and error info only in debug mode.
		m := BuildDebugPayload(payload, reqBytes, respBytes, perr)
		// Publish individual settings to their specific topics
		_ = mqtt.PublishMessage(mqttClient, topics.SettingsPowerLevelState, qos, true, m, origin.Settings)
		_ = mqtt.PublishMessage(mqttClient, topics.SettingsTemperatureSetpointState, qos, true, m, origin.Settings)
		publishSettingsScalars(mqttClient, topics, qos, payload)
	}

	// Subscribe to settings/set only and trigger an initial GET to populate state.
	_ = mqttClient.Subscribe(topics.SettingsPowerLevelSet, qos, handler)

	// Do not perform an automatic startup GET here; orchestrator will
	// explicitly request settings once initial status polling has completed.
}

// RegisterTemperatureSetpointHandler subscribes to
// `settings/temperature_setpoint/set` and writes the setpoint via a
// read-modify-write of the full 6-byte settings payload, so the other
// settings fields keep their current values. Payload: a plain number in
// °C (Home Assistant's climate entity sends values like "21.0").
func RegisterTemperatureSetpointHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Settings)

	subscribeLogged(mqttClient, tpcs.SettingsTemperatureSetpointSet, qos, origin.Settings, func(msg mqtt.MQTTMessage) {
		setpoint, err := ParseSetpointPayload(msg.Payload)
		if err != nil {
			log.Errorw("setpoint_parse_error", "error", err, "payload", string(msg.Payload))
			return
		}
		writeSetpoint(mqttClient, controller, tpcs, qos, setpoint)
	})
}

// temperatureSourceNames maps the protocol's regulation-source values
// (settings byte 2) to their user-facing words.
var temperatureSourceNames = map[int]string{
	1: "internal",
	2: "panel",
	3: "external",
	4: "manual",
}

// TemperatureSourceName renders a regulation-source value as its word;
// unknown values pass through numerically.
func TemperatureSourceName(v int) string {
	if s, ok := temperatureSourceNames[v]; ok {
		return s
	}
	return strconv.Itoa(v)
}

// ParseTemperatureSourcePayload accepts either the word (internal, panel,
// external, manual) or the protocol value 1-4.
func ParseTemperatureSourcePayload(payload []byte) (int, error) {
	s := strings.ToLower(strings.TrimSpace(string(payload)))
	for v, name := range temperatureSourceNames {
		if s == name {
			return v, nil
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid temperature source %q", s)
	}
	if v < 1 || v > 4 {
		return 0, fmt.Errorf("temperature source out of range: %d", v)
	}
	return v, nil
}

// ParseWaitModePayload parses the "Ventilation on standby" toggle.
func ParseWaitModePayload(payload []byte) (int, error) {
	switch strings.ToLower(strings.TrimSpace(string(payload))) {
	case "on", "1", "true":
		return 1, nil
	case "off", "0", "false":
		return 0, nil
	}
	return 0, fmt.Errorf("invalid wait_mode payload %q", string(payload))
}

// publishSettingsScalars publishes the plain-scalar projections of the
// settings payload — temperature source as a word, wait_mode as on/off —
// so Home Assistant bindings stay template-free.
func publishSettingsScalars(mqttClient mqtt.MQTTClient, tpcs topics.Topics, qos byte, p *command.SettingsPayload) {
	_ = mqttClient.Publish(tpcs.SettingsTemperatureSourceState, qos, true, []byte(TemperatureSourceName(p.TemperatureSource)))
	wait := "off"
	if p.WaitMode == 1 {
		wait = "on"
	}
	_ = mqttClient.Publish(tpcs.SettingsWaitModeState, qos, true, []byte(wait))
}

// RegisterTemperatureSourceHandler subscribes to
// `settings/temperature_source/set`: the panel hands regulation to
// another sensor via a read-modify-write of the settings payload.
func RegisterTemperatureSourceHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Settings)

	subscribeLogged(mqttClient, tpcs.SettingsTemperatureSourceSet, qos, origin.Settings, func(msg mqtt.MQTTMessage) {
		source, err := ParseTemperatureSourcePayload(msg.Payload)
		if err != nil {
			log.Errorw("temperature_source_parse_error", "error", err, "payload", string(msg.Payload))
			return
		}
		writeSettings(mqttClient, controller, tpcs, qos, "temperature_source", func(s *command.SettingsPayload) {
			s.TemperatureSource = source
		})
	})
}

// RegisterWaitModeHandler subscribes to `settings/wait_mode/set` — the
// "Ventilation on standby" toggle (settings byte 4): whether the blower
// keeps running in ventilation while the heater is in standby.
func RegisterWaitModeHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Settings)

	subscribeLogged(mqttClient, tpcs.SettingsWaitModeSet, qos, origin.Settings, func(msg mqtt.MQTTMessage) {
		wait, err := ParseWaitModePayload(msg.Payload)
		if err != nil {
			log.Errorw("wait_mode_parse_error", "error", err, "payload", string(msg.Payload))
			return
		}
		writeSettings(mqttClient, controller, tpcs, qos, "wait_mode", func(s *command.SettingsPayload) {
			s.WaitMode = wait
		})
	})
}

// ParseSetpointPayload parses a plain-number °C payload (HA sends values
// like "21.0") and validates the wire range.
func ParseSetpointPayload(payload []byte) (int, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(string(payload)), 64)
	if err != nil {
		return 0, err
	}
	setpoint := int(math.Round(v))
	if setpoint < -40 || setpoint > 127 {
		return setpoint, fmt.Errorf("setpoint out of range: %d", setpoint)
	}
	return setpoint, nil
}

// writeSetpoint writes the setpoint via the shared settings
// read-modify-write; used by the native setpoint topic and the climate
// adapter.
func writeSetpoint(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte, setpoint int) {
	writeSettings(mqttClient, controller, tpcs, qos, "temperature_setpoint", func(s *command.SettingsPayload) {
		s.TemperatureSetpoint = setpoint
	})
}

// writeSettings performs a read-modify-write of the 6-byte settings
// payload: mutate is applied to a copy of the cached settings so only
// the intended field changes and every other field keeps its current
// value. On the device's ack, all settings state topics are refreshed.
func writeSettings(mqttClient mqtt.MQTTClient, controller *serial.SerialController, tpcs topics.Topics, qos byte, field string, mutate func(*command.SettingsPayload)) {
	log := logging.OriginLogger(origin.Settings)
	if !controller.IsOpen() {
		log.Errorw("serial controller not open (device/cable disconnected)")
		return
	}

	// Merge into the latest known settings; the cache is refreshed
	// every poller tick, so it is only empty right after startup.
	current, ok := GetLatestSettings()
	if !ok {
		log.Errorw("settings_write_no_cache", "field", field)
		return
	}
	mutate(current)
	encoded := []byte{
		byte(current.UseWorkTime),
		byte(current.WorkTime),
		byte(current.TemperatureSource),
		byte(current.TemperatureSetpoint),
		byte(current.WaitMode),
		byte(current.PowerLevel),
	}

	key := fmt.Sprintf("%02x:%02x", command.MsgTypeSettings, command.SenderResponse)
	var ch <-chan []byte
	if dp := DefaultPending(); dp != nil {
		ch = dp.Register(key, 3*time.Second)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	ctx = logging.WithOrigin(ctx, origin.Settings)
	err := controller.Execute(ctx, command.SetSettingsRequest(encoded))
	cancel()
	if err != nil {
		log.Errorw("settings_write_cmd_error", "error", err, "field", field)
		return
	}

	var respBytes []byte
	if ch != nil {
		select {
		case b, ok := <-ch:
			if ok && b != nil {
				respBytes = b
			}
		case <-time.After(3 * time.Second):
		}
	}
	if respBytes == nil {
		log.Debugw("settings_write_no_response", "field", field)
		return
	}
	payload, perr := command.ParseSettingsResponse(respBytes)
	if perr != nil || payload == nil {
		log.Errorw("settings_write_response_parse_error", "error", perr, "field", field)
		return
	}
	SetLatestSettings(payload)
	m := BuildDebugPayload(payload, encoded, respBytes, nil)
	_ = mqtt.PublishMessage(mqttClient, tpcs.SettingsPowerLevelState, qos, true, m, origin.Settings)
	_ = mqtt.PublishMessage(mqttClient, tpcs.SettingsTemperatureSetpointState, qos, true, m, origin.Settings)
	publishSettingsScalars(mqttClient, tpcs, qos, payload)
	log.Debugw("settings_written", "field", field)
}

// settings cache (in-memory, thread-safe)
var (
	settingsMu     sync.RWMutex
	latestSettings *command.SettingsPayload
)

// SetLatestSettings stores a copy of the provided settings payload in the
// in-memory cache. Passing nil clears the cache.
func SetLatestSettings(s *command.SettingsPayload) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if s == nil {
		latestSettings = nil
		return
	}
	payload := *s
	latestSettings = &payload
}

// GetLatestSettings returns a copy of the latest cached settings (if any)
// and a bool indicating whether a value is present.
func GetLatestSettings() (*command.SettingsPayload, bool) {
	settingsMu.RLock()
	defer settingsMu.RUnlock()
	if latestSettings == nil {
		return nil, false
	}
	payload := *latestSettings
	return &payload, true
}

// PollSettingsOnce performs a single settings GET and publishes the
// parsed settings to MQTT. It mirrors the behavior in the settings handler
// for use by orchestrator at startup or on-demand.
func PollSettingsOnce(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	publishSettings(mqttClient, controller, topics, qos)
}

// publishSettings publishes settings using provided qos.
func publishSettings(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Settings)
	ctlOpen := controller != nil && controller.IsOpen()
	log.Debugw("poll_settings_start", "controller_open", ctlOpen)

	var respBytes []byte
	if ctlOpen {
		// Register pending and send request in fire-and-forget mode. The
		// router will deliver the response frame which the pending
		// registry can confirm and provide to this goroutine.
		key := fmt.Sprintf("%02x:%02x", command.MsgTypeSettings, command.SenderResponse)
		var ch <-chan []byte
		if dp := DefaultPending(); dp != nil {
			ch = dp.Register(key, 3*time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ctx = logging.WithOrigin(ctx, origin.Settings)
		err := controller.Execute(ctx, command.GetSettingsRequest())
		cancel()
		if err != nil {
			log.Debugw("settings_exec_error", "error", err)
		} else {
			// Wait for pending confirmation (if present)
			if ch != nil {
				select {
				case b, ok := <-ch:
					if ok && b != nil {
						respBytes = b
					}
				case <-time.After(3 * time.Second):
					log.Debugw("settings_response_timeout")
				}
			}
		}
	}

	// Only publish if we got a valid response
	if len(respBytes) == 0 {
		log.Debugw("settings_no_response_received")
		return
	}

	payload, perr := command.ParseSettingsResponse(respBytes)
	if perr != nil {
		log.Errorw("settings_parse_error", "error", perr)
		log.Debugw("settings_raw_response", "resp_b64", base64.StdEncoding.EncodeToString(respBytes))
		return
	}
	if payload == nil {
		log.Debugw("settings_response_nil", "resp_len", len(respBytes), "resp_b64", base64.StdEncoding.EncodeToString(respBytes))
		return
	}
	// Update cache when parsed
	SetLatestSettings(payload)

	// Build payload; attach debug and error info only in debug mode.
	m := BuildDebugPayload(payload, command.GetSettingsRequest(), respBytes, perr)
	if err := mqtt.PublishMessage(mqttClient, topics.SettingsPowerLevelState, qos, true, m, origin.Settings); err != nil {
		log.Errorw("publish_message_error", "error", err)
	} else {
		log.Debugw("publish_message_ok", "topic", topics.SettingsPowerLevelState)
	}
	publishSettingsScalars(mqttClient, topics, qos, payload)
}

// Use `RegisterSettingsHandler` to wire the settings handler.

// HandleSettingsFrame parses a raw settings response frame and publishes the
// parsed settings to MQTT `SettingsStateTopic` if mqttClient is non-nil.
func HandleSettingsFrame(topics topics.Topics, frame []byte) (interface{}, error) {
	log := logging.OriginLogger(origin.Settings)
	log.Debugw("handle_settings_frame", "frame_len", len(frame))
	// If a waiter is expecting this frame, confirm and consume it so the
	// waiting goroutine can process/publish the result instead of the
	// router duplicating the publish.
	if len(frame) >= 5 {
		key := fmt.Sprintf("%02x:%02x", frame[4], frame[1])
		log.Debugw("checking_pending", "key", key)
		if dp := DefaultPending(); dp != nil {
			if confirmed := dp.Confirm(key, frame); confirmed {
				log.Debugw("pending_confirmed", "key", key)
				return nil, nil
			}
		}
	}

	payload, err := command.ParseSettingsResponse(frame)
	if err != nil {
		log.Errorw("settings_parse_error", "error", err)
		log.Debugw("settings_raw_response", "resp_b64", base64.StdEncoding.EncodeToString(frame))
		return nil, err
	}
	if payload == nil {
		log.Debugw("settings_payload_nil", "frame_len", len(frame))
		return nil, nil
	}
	// Build payload; attach debug and error info only in debug mode.
	m := BuildDebugPayload(payload, nil, frame, err)
	return m, nil
}

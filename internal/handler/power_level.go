package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// RegisterPowerLevelHandler subscribes to `settings/power_level/set` and handles
// heating and ventilation based on the current mode (ventilation, heater, or heater+ventilation).
func RegisterPowerLevelHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Heating)

	_ = mqttClient.Subscribe(topics.SettingsPowerLevelSet, qos, func(msg mqtt.MQTTMessage) {
		if !controller.IsOpen() {
			log.Errorw("serial controller not open (device/cable disconnected)")
			return
		}

		// Plain number expected: 0-9
		str := string(msg.Payload)
		var pl int
		if err := json.Unmarshal([]byte(str), &pl); err != nil {
			log.Errorw("power_level_parse_error", "error", err, "payload", str)
			return
		}

		if pl < 0 || pl > 9 {
			log.Errorw("invalid_power_level", "power_level", pl)
			return
		}

		// Level 0 is the lowest speed, not off — the device is shut
		// down via `operation/set` ("off" or empty payload).
		mode := GetCurrentMode()
		var frameReq []byte

		switch mode {
		case "heating":
			frameReq = HeatingStartFromSettings(pl)
		case "ventilation":
			frameReq = command.VentilationRequest(byte(pl))
		case "off":
			log.Errorw("device_is_off_set_operation_first", "power_level", pl)
			return
		default:
			log.Errorw("unknown_mode", "mode", mode)
			return
		}

		// Send the command
		key := fmt.Sprintf("%02x:%02x", frameReq[4], command.SenderResponse)
		var ch <-chan []byte
		if dp := DefaultPending(); dp != nil {
			ch = dp.Register(key, 3*time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ctx = logging.WithOrigin(ctx, origin.Heating)
		err := controller.Execute(ctx, frameReq)
		cancel()
		if err != nil {
			log.Errorw("power_level_cmd_error", "error", err, "mode", mode, "power_level", pl)
		}

		var resp []byte
		if ch != nil {
			select {
			case b, ok := <-ch:
				if ok && b != nil {
					resp = b
				}
			case <-time.After(3 * time.Second):
			}
		}

		// Only publish if we got a confirmed response from the device
		if resp == nil {
			log.Debugw("power_level_no_response", "mode", mode, "power_level", pl)
			return
		}

		// Publish state
		payload := map[string]interface{}{
			"power_level": pl,
			"mode":        mode,
		}
		m := BuildDebugPayload(payload, frameReq, resp, nil)
		_ = mqtt.PublishMessage(mqttClient, topics.SettingsPowerLevelState, qos, true, m, origin.Heating)
		log.Debugw("power_level_set", "mode", mode, "power_level", pl)
	})
}

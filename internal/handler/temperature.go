package handler

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	parser "github.com/vanxpi/vanxpi-autoterm-controller/internal/handler/parser"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// RegisterTemperatureHandler subscribes to `temperature/set` and forwards
// the requested temperature to the heater. The heater will ack by
// repeating the temperature which will be parsed and published to
// `temperature/state` by the orchestrator route.
func RegisterTemperatureHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Status)
	// mqttClient is provided by factory; use it even if it's a no-op.

	_ = mqttClient.Subscribe(topics.TemperatureSet, qos, func(msg mqtt.MQTTMessage) {
		raw := strings.TrimSpace(string(msg.Payload))
		if !controller.IsOpen() {
			log.Errorw("serial controller not open (device/cable disconnected)")
			return
		}
		reqTemp, frame, perr := parser.ParseTemperatureRequest([]byte(raw))
		if perr != nil {
			log.Errorw("temperature_parse_error", "payload", raw, "error", perr)
			return
		}
		log.Debugw("temperature_send", "temperature_c", reqTemp, "frame_hex", hex.EncodeToString(frame))
		// Register pending and send
		pk := fmt.Sprintf("%02x:%02x", command.MsgTypeTemperature, command.SenderResponse)
		var ch <-chan []byte
		if dp := DefaultPending(); dp != nil {
			ch = dp.Register(pk, 3*time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ctx = logging.WithOrigin(ctx, origin.Status)
		err := controller.Execute(ctx, frame)
		cancel()
		if err != nil {
			log.Errorw("temperature_send_error", "error", err)
			return
		}
		// wait for pending then send retry
		go func(f []byte) {
			if ch != nil {
				select {
				case <-ch:
				case <-time.After(2 * time.Second):
				}
			}
			time.Sleep(1500 * time.Millisecond)
			ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
			ctx2 = logging.WithOrigin(ctx2, origin.Status)
			_ = controller.Execute(ctx2, f)
			cancel2()
		}(frame)
	})
}

// HandleTemperatureFrame parses a raw temperature response frame and
// returns a structured payload for the orchestrator to publish.
func HandleTemperatureFrame(topics topics.Topics, frame []byte) (interface{}, error) {
	// If a waiter is expecting this frame, confirm and consume it so the
	// waiting goroutine can process/publish the result instead of the
	// router duplicating the publish.
	if len(frame) >= 5 {
		key := fmt.Sprintf("%02x:%02x", frame[4], frame[1])
		if dp := DefaultPending(); dp != nil {
			if dp.Confirm(key, frame) {
				return nil, nil
			}
		}
	}

	hp, err := command.ParseTemperatureResponse(frame)
	if err != nil {
		log := logging.OriginLogger(origin.Status)
		logging.LogErrWithRawLogger(log, "temperature_parse_error", err, frame)
		return nil, err
	}
	if hp == nil {
		return nil, nil
	}
	// Log parsed payload for debugging so we can verify publishes.
	log := logging.OriginLogger(origin.Status)
	log.Debugw("temperature_parsed", "payload", hp)
	// Return a compact map (payload/debug/error) so the orchestrator
	// publishes a consistent JSON shape for temperature state messages.
	// Build payload; attach debug and error info only in debug mode.
	m := BuildDebugPayload(hp, nil, frame, err)
	return m, nil
}

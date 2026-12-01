package handler

import (
	"context"
	"fmt"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	parser "github.com/vanxpi/vanxpi-autoterm-controller/internal/handler/parser"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// RegisterDiagnosticsHandler registers a diagnostic handler on the serial controller
// and subscribes to an MQTT `diagnostics/set` topic. Publishing to
// `diagnostics/set` with payload "on" or "off" will enable/disable
// diagnostic mode on the heater. When the heater sends diagnostic frames
// they are parsed and published as JSON to `diagnostics/state` (retained).
func RegisterDiagnosticsHandler(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Diagnostics)

	topic := topics.DiagnosticsSet
	_ = mqttClient.Subscribe(topic, qos, func(msg mqtt.MQTTMessage) {
		if !controller.IsOpen() {
			log.Errorw("serial controller not open (device/cable disconnected)")
			return
		}
		log.Infow("received MQTT message", "topic", msg.Topic, "len", len(msg.Payload))
		reqPayload, encoded, perr := parser.ParseDiagnosticsRequest(msg.Payload)
		if perr != nil {
			logging.LogErrWithRawLogger(log, "invalid_payload", perr, msg.Payload)
			return
		}
		_ = reqPayload
		req := encoded
		// Register pending for the expected diagnostic frames and send
		// the request in fire-and-forget mode. The router will confirm
		// pending entries when diagnostic frames are received.
		key := fmt.Sprintf("%02x:%02x", command.MsgTypeDiagnostic, command.SenderDiagnostic)
		var ch <-chan []byte
		if dp := DefaultPending(); dp != nil {
			ch = dp.Register(key, 3*time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ctx = logging.WithOrigin(ctx, origin.Diagnostics)
		err := controller.Execute(ctx, req)
		if err != nil {
			logging.LogErrWithRawLogger(log, "diag_cmd_error", err, nil)
			return
		}
		// If we got a pending raw response, convert to frames and publish
		if ch != nil {
			select {
			case b, ok := <-ch:
				if ok && b != nil {
					if frs, _ := fr.FramesFromBuffer(b); len(frs) > 0 {
						publishDiagnosticFrames(mqttClient, topics, qos, origin.Diagnostics, frs, req)
					}
				}
			case <-time.After(3 * time.Second):
			}
		}
	})
}

// HandleDiagnosticsFrame parses a raw diagnostic frame and returns the
// parsed payload (or nil) for the orchestrator to publish to MQTT.
func HandleDiagnosticsFrame(topics topics.Topics, frame []byte) (interface{}, error) {
	log := logging.OriginLogger(origin.Diagnostics)
	c, err := command.ParseDiagnosticFrame(frame)
	if err != nil {
		logging.LogErrWithRawLogger(log, "diagnostics_parse_error", err, frame)
		return nil, err
	}
	if c == nil {
		return nil, nil
	}
	// Build payload; attach debug and error info only in debug mode.
	m := BuildDebugPayload(c, nil, frame, err)
	return m, nil
}

// publishDiagnosticFrames publishes parsed diagnostic frames to MQTT using
// the compact HandlerPayload format and attaches a request_hex when the
// publish was produced as part of an Execute() response (callerProvidedReq)
// so consumers can correlate the response with the original request.
func publishDiagnosticFrames(mqttClient mqtt.MQTTClient, topics topics.Topics, qos byte, origin string, frames []*fr.Frame, callerProvidedReq []byte) {
	log := logging.OriginLogger(origin)
	for _, f := range frames {
		parsed, perr := command.ParseDiagnosticFrame(f.Raw)
		if perr != nil {
			log.Errorw("diagnostics_parse_error", "error", perr)
			continue
		}
		if parsed == nil {
			continue
		}
		hp := parsed
		// Build payload; attach debug and error info only in debug mode.
		m := BuildDebugPayload(hp, nil, f.Raw, perr)
		if perr2 := mqtt.PublishMessage(mqttClient, topics.DiagnosticsState, qos, false, m, origin); perr2 != nil {
			log.Errorw("diagnostics_publish_error", "error", perr2)
		} else {
			log.Debugw("diagnostics_published", "frame_len", len(f.Raw))
		}
	}
}

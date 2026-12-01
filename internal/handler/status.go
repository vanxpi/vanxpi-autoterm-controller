package handler

import (
	"context"
	"fmt"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// Status is driven entirely by the orchestrator's 1s poller (PollStatusOnce);
// there is no set topic — the state simply streams every second.

// HandleStatusFrame parses a raw status response frame and returns the
// parsed status as a map for further processing by the orchestrator.
func HandleStatusFrame(topics topics.Topics, frame []byte) (interface{}, error) {
	log := logging.OriginLogger(origin.Status)
	// If a pending waiter exists for this exact msgType:sender key, mark it
	// confirmed and avoid returning a payload to the router so the waiting
	// goroutine can process/publish the result instead (prevents duplicate
	// publishes).
	if len(frame) >= 5 {
		key := fmt.Sprintf("%02x:%02x", frame[4], frame[1])
		if dp := DefaultPending(); dp != nil {
			if dp.Confirm(key, frame) {
				// consumed by waiter — do not publish via router
				return nil, nil
			}
		}
	}

	payload, err := command.ParseStatusResponse(frame)
	if err != nil {
		logging.LogErrWithRawLogger(log, "status_parse_error", err, frame)
		return nil, err
	}
	if payload == nil {
		return nil, nil
	}

	// Request bytes are not available from an unsolicited frame.
	m := BuildDebugPayload(payload, nil, frame, nil)
	return m, nil
}

// removed: use publishStatus with qos below

// PollStatusOnce performs a single status poll and publishes the result.
// It reuses the same logic as publishStatus to query the controller and
// publish parsed status to MQTT.
func PollStatusOnce(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	publishStatus(mqttClient, controller, topics, qos)
}

// publishStatus publishes status using provided qos.
func publishStatus(mqttClient mqtt.MQTTClient, controller *serial.SerialController, topics topics.Topics, qos byte) {
	log := logging.OriginLogger(origin.Status)
	ctlOpen := controller != nil && controller.IsOpen()
	log.Debugw("poll_status_start", "controller_open", ctlOpen)

	var respBytes []byte
	if ctlOpen {
		// Register pending and send request in fire-and-forget mode. The
		// router will deliver the response frame which the pending
		// registry can confirm and provide to this goroutine.
		key := fmt.Sprintf("%02x:%02x", command.MsgTypeStatus, command.SenderResponse)
		var ch <-chan []byte
		if dp := DefaultPending(); dp != nil {
			ch = dp.Register(key, 3*time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ctx = logging.WithOrigin(ctx, origin.Status)
		err := controller.Execute(ctx, command.GetStatusRequest())
		cancel()
		if err != nil {
			logging.LogErrWithRawLogger(log, "status_exec_error", err, nil)
			log.Debugw("status_exec_no_response")
		} else {
			// Wait for pending confirmation (if present)
			if ch != nil {
				select {
				case b, ok := <-ch:
					if ok && b != nil {
						respBytes = b
					}
				case <-time.After(3 * time.Second):
				}
			}
		}
	}

	// Only publish if we got a valid response
	if len(respBytes) == 0 {
		log.Debugw("status_no_response_received")
		return
	}

	payload, perr := command.ParseStatusResponse(respBytes)
	if perr != nil {
		logging.LogErrWithRawLogger(log, "status_parse_error", perr, respBytes)
		return
	}
	if payload == nil {
		log.Debugw("status_parse_returned_nil")
		return
	}

	m := BuildDebugPayload(payload, command.GetStatusRequest(), respBytes, nil)
	if err := mqtt.PublishMessage(mqttClient, topics.StatusState, qos, false, m, origin.Status); err != nil {
		log.Errorw("publish_message_error", "error", err)
	} else {
		log.Debugw("publish_message_ok", "topic", topics.StatusState)
	}
}

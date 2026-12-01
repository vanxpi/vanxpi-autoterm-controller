package orchestrator

import (
	"encoding/hex"

	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// Router-related logic for the Orchestrator. This file contains the
// predicate-based route entry type and the helper that wires the serial
// controller callback to dispatch incoming frames to the first matching
// route entry.

// routeEntry is the unit in the static routing table. Each entry provides
// a matcher predicate that determines whether the entry should handle a
// given frame, plus metadata used for publishing/logging.
type routeEntry struct {
	matcher func(*fr.Frame) bool
	topic   func(topics.Topics) string
	qos     byte
	retain  bool
	origin  string
	handler func(topics.Topics, []byte) (interface{}, error)
}

// setupRouter registers a callback on the SerialController (if present)
// which forwards frames to the first matching route entry in
// `o.registeredRouteEntries`.
func (o *Orchestrator) setupRouter() {

	o.Controller.SetFrameHandler(func(frame *fr.Frame) {
		log := logging.OriginLogger(origin.Orchestrator)
		// ignore too-short frames
		if frame == nil || len(frame.Raw) < 2 {
			return
		}

		log.Debugw("router_frame_received", "msgtype", frame.MsgType, "sender", frame.Sender, "frame_hex", hex.EncodeToString(frame.Raw))

		// Ignore frames that are marked as part of an Execute() response
		// — those are delivered directly to the caller and should not
		// be treated as unsolicited frames by the router.
		if frame.FromExecute {
			log.Debugw("router_frame_from_execute", "msgtype", frame.MsgType)
			return
		}

		for _, re := range o.registeredRouteEntries {
			if re.matcher(frame) {
				log := logging.OriginLogger(origin.Orchestrator)
				// Log raw frame for visibility
				log.Debugw("route_dispatch", "origin", re.origin, "frame_hex", hex.EncodeToString(frame.Raw))

				parsed, err := re.handler(o.topics, frame.Raw)
				if err != nil {
					log.Errorw("handler_error", "origin", re.origin, "error", err)
					return
				}
				if parsed == nil {
					// The frame was consumed by a pending waiter (which
					// publishes the result itself) or yielded nothing —
					// publishing an empty object here would flip the
					// state topic between {} and real payloads.
					log.Debugw("route_no_payload", "origin", re.origin)
					return
				}
				// If the handler returned a command.HandlerPayload, publish a
				// compact object with `payload` and `debug` fields rather than
				// the raw HandlerPayload type.
				var publishValue interface{} = parsed
				if hp, ok := parsed.(*interface{}); ok && hp != nil {
					// expose the inner payload and debug info as a compact map
					m := map[string]interface{}{"payload": hp}
					publishValue = m
				}
				topic := re.topic(o.topics)
				if perr := mqtt.PublishMessage(o.MQTT, topic, re.qos, re.retain, publishValue, re.origin); perr != nil {
					log.Errorw("publish_error", "origin", re.origin, "topic", topic, "error", perr)
				} else {
					log.Debugw("route_published", "origin", re.origin, "topic", topic, "payload", publishValue)
				}
				return // first-match consumes the frame
			}
		}
	})
}

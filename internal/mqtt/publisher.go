package mqtt

import (
	"encoding/json"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
)

// PublishMessage marshals the payload and publishes it to the given topic.
// The `origin` parameter is used for logging so the publisher can record
// failures centrally; callers do not need to duplicate publish error logs.
// Returns an error if marshaling or publishing fails.
func PublishMessage(mclient MQTTClient, topic string, qos byte, retain bool, payload interface{}, origin string) error {
	// Centralized no-op when there's no MQTT client.
	if mclient == nil {
		logging.OriginLogger(origin).Debugf("mqtt client nil; dropping publish to %s", topic)
		return nil
	}

	// If we have the concrete client implementation, warn if it's not
	// currently connected. We still attempt the publish so callers get
	// the publish error if it fails.
	if impl, ok := mclient.(*client); ok {
		if impl.c != nil && !impl.c.IsConnected() {
			logging.OriginLogger(origin).Infow("mqtt_client_not_connected", "topic", topic)
		}
	}

	b, err := MarshalMessage(payload)
	if err != nil {
		logging.OriginLogger(origin).Errorw("marshal_error", "error", err)
		return err
	}
	if perr := mclient.Publish(topic, qos, retain, b); perr != nil {
		logging.OriginLogger(origin).Errorw("publish_error", "error", perr)
		return perr
	}
	// Publish is asynchronous; success will be logged only on error/timeout
	return nil
}

// MarshalMessage marshals a map to JSON ensuring that if the map
// contains a "debug" key, that key is serialized last in the resulting
// JSON object. This preserves the debug object at the bottom for easier
// consumption by downstream systems that prefer stable placement.
func MarshalMessage(payload interface{}) ([]byte, error) {
	if payload == nil {
		return json.Marshal(payload)
	}

	// If top-level payload is a map, we want to ensure `error` and
	// `debug` (if present) are always serialized after all other
	// keys, in that order. This keeps debug/error information at the
	// bottom of the JSON output for easier consumption.
	if m, ok := payload.(map[string]interface{}); ok {
		// Extract and remove special keys if present
		var errVal interface{}
		var hasErr bool
		if v, ok := m["error"]; ok {
			errVal = v
			hasErr = true
			delete(m, "error")
		}
		var dbgVal interface{}
		var hasDbg bool
		if v, ok := m["debug"]; ok {
			dbgVal = v
			hasDbg = true
			delete(m, "debug")
		}

		// Marshal the remaining map
		a, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}

		// If neither error nor debug were present, we're done.
		if !hasErr && !hasDbg {
			return a, nil
		}

		// Prepare bytes for error and debug values
		var errBytes []byte
		if hasErr {
			eb, err := json.Marshal(errVal)
			if err != nil {
				return nil, err
			}
			errBytes = eb
		}
		var dbgBytes []byte
		if hasDbg {
			db, err := json.Marshal(dbgVal)
			if err != nil {
				return nil, err
			}
			dbgBytes = db
		}

		// Build output: append error then debug at the end.
		// If original map was empty (a == {}), create a new object.
		if string(a) == "{}" {
			out := []byte("{")
			first := true
			if hasErr {
				out = append(out, []byte("\"error\":")...)
				out = append(out, errBytes...)
				first = false
			}
			if hasDbg {
				if !first {
					out = append(out, ',')
				}
				out = append(out, []byte("\"debug\":")...)
				out = append(out, dbgBytes...)
			}
			out = append(out, '}')
			return out, nil
		}

		// a is a JSON object like {...}. We remove the trailing '}' and
		// append additional fields then close with '}'.
		out := make([]byte, 0, len(a)+len(errBytes)+len(dbgBytes)+32)
		out = append(out, a[:len(a)-1]...)
		// append error then debug as applicable
		if hasErr {
			out = append(out, []byte(",\"error\":")...)
			out = append(out, errBytes...)
		}
		if hasDbg {
			out = append(out, []byte(",\"debug\":")...)
			out = append(out, dbgBytes...)
		}
		out = append(out, '}')
		return out, nil
	}

	// Fallback: marshal any other payload directly
	return json.Marshal(payload)
}

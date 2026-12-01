package handler

import (
	"encoding/hex"
	"encoding/json"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/app"
)

// BuildDebugInfo returns a DebugInfo value populated from provided bytes
// when global debug mode is enabled. When debug is disabled an empty
// DebugInfo (zero value) is returned.
func BuildDebugInfo(response []byte, request []byte) DebugInfo {
	if !app.IsDebug() {
		return DebugInfo{}
	}
	var dbg DebugInfo
	if response != nil {
		dbg.ResponseHex = hex.EncodeToString(response)
	}
	if request != nil {
		rh := hex.EncodeToString(request)
		dbg.RequestHex = &rh
	}
	return dbg
}

// BuildDebugPayload attaches debug and optionally an error message to a
// payload object when debug mode is enabled. When debug is disabled the
// original payload is returned unchanged.
func BuildDebugPayload(payload interface{}, request []byte, response []byte, err error) interface{} {
	if !app.IsDebug() {
		return payload
	}
	// If payload is already a JSON-like map, attach debug/error directly.
	// Otherwise wrap the original payload under the top-level "payload" key
	// so the published JSON keeps the original structure and we add debug
	// information next to it.
	// If payload is already a JSON-like map, use it directly. If the
	// payload is a struct or other JSON-serializable object, marshal/unmarshal
	// to get a map[string]interface{} so we can attach debug fields at the
	// top-level instead of nesting under a `payload` key.
	var m map[string]interface{}
	if mm, ok := payload.(map[string]interface{}); ok && mm != nil {
		m = mm
	} else {
		// Attempt to coerce arbitrary JSON-serializable payload into a map.
		// When the payload is already 'flat' JSON (struct or map), this
		// yields a top-level map we can extend. If coercion fails fall back
		// to wrapping under a `payload` field to avoid losing the value.
		if payload != nil {
			if b, err := json.Marshal(payload); err == nil {
				var inner map[string]interface{}
				if json.Unmarshal(b, &inner) == nil && inner != nil {
					m = inner
				}
			}
		}
		if m == nil {
			// fallback: use an empty object rather than nesting the original
			// payload under a `payload` key. The controller expects top-level
			// JSON fields — using an empty object preserves that contract.
			m = make(map[string]interface{})
		}
	}
	dbg := BuildDebugInfo(response, request)
	if err != nil && err.Error() != "" {
		m["error"] = err.Error()
	}
	if dbg != (DebugInfo{}) {
		m["debug"] = dbg
	}
	return m
}

// DebugInfo is the canonical debug information structure used by handlers
// when attaching debug metadata to published messages. The shape mirrors
// the historical JSON fields (`request_hex` and `response_hex`).
type DebugInfo struct {
	RequestHex  *string `json:"request_hex,omitempty"`
	ResponseHex string  `json:"response_hex,omitempty"`
}

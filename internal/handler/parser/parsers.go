package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
)

// ParseSettingsRequest interprets an incoming MQTT payload for the
// settings handler. It returns (isGet, reqBytes, error). If isGet is true
// the caller should perform a GET (no payload) request. Otherwise reqBytes
// contains the payload to pass to command.SetSettingsRequest.
// Temperature source defaults to 2 (panel/controller sensor) if not provided.
func ParseSettingsRequest(payload []byte) (req *SettingsRequestPayload, encoded []byte, err error) {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil, nil
	}
	var parsed SettingsRequestPayload
	if err := json.Unmarshal(trimmed, &parsed); err == nil {
		// If all fields are zero, treat as GET
		if parsed.UseWorkTime == 0 && parsed.WorkTime == 0 && parsed.TemperatureSource == 0 && parsed.TemperatureSetpoint == 0 && parsed.WaitMode == 0 && parsed.PowerLevel == 0 {
			return nil, nil, nil
		}
		// Default temperature source to 2 (panel/controller sensor) if not provided
		if parsed.TemperatureSource == 0 {
			parsed.TemperatureSource = 2
		}
		encoded = make([]byte, 6)
		encoded[0] = byte(parsed.UseWorkTime)
		encoded[1] = byte(parsed.WorkTime)
		encoded[2] = byte(parsed.TemperatureSource)
		encoded[3] = byte(parsed.TemperatureSetpoint)
		encoded[4] = byte(parsed.WaitMode)
		encoded[5] = byte(parsed.PowerLevel)
		return &parsed, encoded, nil
	}
	// As fallback, treat as unknown, return raw bytes
	return nil, trimmed, nil
}

// ParseTemperatureRequest interprets a simple numeric payload for
// temperature set commands. Returns the request frame bytes ready to send
// (via command.TemperatureRequest) when successful.
func ParseTemperatureRequest(payload []byte) (value int, encoded []byte, err error) {
	trimmed := bytes.TrimSpace(payload)
	strVal := string(trimmed)
	if strVal == "" {
		return 0, nil, fmt.Errorf("empty payload")
	}
	tempC, err := strconv.Atoi(strVal)
	if err != nil {
		return 0, nil, fmt.Errorf("invalid temperature payload: %w", err)
	}
	if tempC < -128 || tempC > 127 {
		return tempC, nil, fmt.Errorf("temperature out of range: %d", tempC)
	}
	// Encode as a single signed byte (°C) and wrap in a full request frame.
	b := byte(int8(tempC))
	return tempC, command.TemperatureRequest(b), nil
}

// ParseDiagnosticsRequest interprets an incoming MQTT payload for the
// diagnostics handler. Accepts textual values like "on"/"off", numeric
// 1/0, or boolean true/false. Returns a pointer to the parsed
// DiagnosticsRequestPayload and the encoded request bytes suitable for
// sending via the serial controller (command.DiagnosticOnRequest/Off).
func ParseDiagnosticsRequest(payload []byte) (req *DiagnosticsRequestPayload, encoded []byte, err error) {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 {
		return nil, nil, fmt.Errorf("empty payload")
	}
	// Accept only plain textual values: "on" or "off" (case-insensitive).
	s := strings.ToLower(strings.TrimSpace(string(trimmed)))
	switch s {
	case "on":
		p := DiagnosticsRequestPayload("on")
		return &p, command.DiagnosticOnRequest(), nil
	case "off":
		p := DiagnosticsRequestPayload("off")
		return &p, command.DiagnosticOffRequest(), nil
	default:
		return nil, nil, fmt.Errorf("invalid diagnostics payload: %s", s)
	}
}

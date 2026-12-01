package command

import (
	"fmt"

	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
)

// SettingsRequest builds a request for message type 0x02. If payload is
// nil or empty the request asks the device to return current settings.
// If payload contains bytes they are appended as the payload to set
// settings on the device. The returned slice includes checksum bytes.
func SettingsRequest(payload []byte) []byte {
	return BuildFrame(SenderRequest, MsgTypeSettings, payload)
}

// GetSettingsRequest returns the request bytes that ask the device to send
// its current settings (no payload).
func GetSettingsRequest() []byte { return SettingsRequest(nil) }

// SetSettingsRequest builds a settings write request with the provided
// payload bytes (see catalog for expected payload layout).
func SetSettingsRequest(payload []byte) []byte { return SettingsRequest(payload) }

// ParseSettingsResponse parses a response for the settings (message type 0x02).
// It validates header and checksum, returns a map with parsed fields.
func ParseSettingsResponse(resp []byte) (*SettingsPayload, error) {
	if len(resp) == 0 {
		return nil, nil
	}
	frame, raw, msgType, _, _, err := fr.FrameExtract(resp)
	if err != nil {
		return nil, err
	}
	if frame == nil {
		// No valid frame found
		return nil, nil
	}

	// Ensure this is a settings response message
	if msgType != MsgTypeSettings {
		return nil, nil
	}

	if len(raw) < 6 {
		return nil, nil
	}

	p := SettingsPayload{
		UseWorkTime:         int(raw[0]),
		WorkTime:            int(raw[1]),
		TemperatureSource:   int(raw[2]),
		TemperatureSetpoint: int(raw[3]),
		WaitMode:            int(raw[4]),
		PowerLevel:          int(raw[5]),
	}

	// Device sometimes returns 0xFF for fields that are not applicable or
	// unset. Accept 0xFF (255) as a valid sentinel value for numeric
	// fields rather than treating it as a parsing error.
	acceptFF := func(v int, allowRange func(int) bool) bool {
		if v == 0xff {
			return true
		}
		return allowRange(v)
	}

	// wait_mode is the Ventilation flag, and per docs/commands/settings.md the
	// wire values are 1 = On and 2 = Off -- not the 0/1 assumed here before.
	// Rejecting 2 therefore discarded the most common frame the heater sends,
	// taking work_time, temperature_source, setpoint and power_level with it,
	// once per second, so the settings entities never updated from the device.
	// 0 is not a documented value; it stays accepted so an unexpected byte
	// never costs the whole frame again.
	//
	// publishSettingsScalars maps 1 -> "on" and everything else -> "off",
	// which is correct for both defined values.
	if !acceptFF(p.UseWorkTime, func(v int) bool { return v == 0 || v == 1 }) || !acceptFF(p.TemperatureSource, func(v int) bool { return v >= 1 && v <= 4 }) || !acceptFF(p.WaitMode, func(v int) bool { return v >= 0 && v <= 2 }) || !acceptFF(p.PowerLevel, func(v int) bool { return v >= 0 && v <= 9 }) {
		return nil, fmt.Errorf("invalid settings payload values: use_work_time=%d temperature_source=%d wait_mode=%d power_level=%d raw=%x", p.UseWorkTime, p.TemperatureSource, p.WaitMode, p.PowerLevel, raw[:6])
	}

	return &p, nil
}

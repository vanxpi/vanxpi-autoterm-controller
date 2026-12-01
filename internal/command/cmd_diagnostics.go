package command

import (
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
)

// DiagnosticRequest builds a diagnostic mode request. Payload is a single
// byte: 0x01 to enable diagnostic mode, 0x00 to disable. Returned slice
// includes checksum bytes and is ready to send to the device.
func DiagnosticRequest(value byte) []byte {
	return BuildFrame(SenderRequest, MsgTypeDiagnostic, []byte{value})
}

// DiagnosticOnRequest returns the bytes to enable diagnostic mode.
func DiagnosticOnRequest() []byte { return DiagnosticRequest(0x01) }

// DiagnosticOffRequest returns the bytes to disable diagnostic mode.
func DiagnosticOffRequest() []byte { return DiagnosticRequest(0x00) }

// ParseDiagnosticFrame parses a full diagnostic frame (header+payload+crc)
// and returns a map with parsed fields. The returned map uses human-friendly
// keys such as "status1", "status2", "defined_rpm", "measured_rpm",
// "chamber_kelvin", "flame_kelvin", "external_c", "heater_c", "battery_v".
func ParseDiagnosticFrame(frame []byte) (*DiagnosticPayload, error) {
	// First validate the candidate diagnostic frame (including CRC).
	// DiagnosticFrameLength returns an error for an invalid CRC so tests
	// that expect a CRC error will receive one.
	l, derr := fr.DiagnosticFrameLength(frame)
	if derr != nil {
		return nil, derr
	}
	if l == 0 {
		return nil, nil
	}

	_, raw, _, payloadLen, _, err := fr.FrameExtract(frame)
	if err != nil {
		return nil, err
	}
	if raw == nil || payloadLen < 66 || len(raw) < 66 {
		return nil, nil
	}

	b := func(i int) int { return int(raw[i]) }

	// Internal sensor temperature is at offset 10 as signed byte (matches
	// the status message byte 3)
	var intTemp *int
	if raw[10] != 0x7f {
		v := toSigned8(b(10))
		intTemp = new(int)
		*intTemp = v
	}

	// Counters
	uptimeSeconds := (int(raw[6]) << 8) | int(raw[7])
	lastStatusChangeS := (int(raw[18]) << 8) | int(raw[19])

	// RPM values
	rpmSetK := (int(raw[36]) << 8) | int(raw[37])
	rpmActualK := (int(raw[30]) << 8) | int(raw[31])

	// Temperatures
	flameK := (int(raw[8]) << 8) | int(raw[9])

	p := DiagnosticPayload{
		Status:            b(0),
		StatusEnum:        b(1),
		UptimeSeconds:     uptimeSeconds,
		LastStatusChangeS: lastStatusChangeS,
		RpmSet:            rpmSetK, // Set RPM at offset [36:38]
		RpmActual:         rpmActualK,
		ChamberTemp:       0, // Not used
		FlameTemp:         kelvinToCelsius(flameK),
		InternalTemp:      intTemp,
		HeaterTemp:        0, // Not used; uptime_status_s at LastStatusChangeS
		Voltage:           float64(b(24)) / 10.0,
	}

	return &p, nil
}

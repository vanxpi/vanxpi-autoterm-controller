package command

import fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"

// VentilationRequest builds a ventilation control request to set power level.
// The device uses message type 0x23 with a 4-byte payload to control
// ventilation power level (0 = lowest speed, 9 = highest). Ventilation is
// stopped with the generic off command (VentilationOffRequest), not level 0.
//
// Frame format for power level control: AA 03 04 00 23 | FF FF [LEVEL] FF | CRC
// - AA 03 = Preamble + Sender (Request)
// - 04 00 23 = Length=4, Reserved=0x00, Type=0x23 (MsgTypeVentilationSet)
// - FF FF [LEVEL] FF = Payload (LEVEL is 0-9 as a byte)
// - CRC = CRC16-MODBUS checksum
//
// Power levels: 0 = lowest speed, 9 = highest. Level 0 is never off.
func VentilationRequest(powerLevel byte) []byte {
	// Clamp power level to valid range 0-9
	if powerLevel > 9 {
		powerLevel = 9
	}
	return BuildFrame(SenderRequest, MsgTypeVentilationSet, []byte{0xFF, 0xFF, powerLevel, 0xFF})
}

// VentilationOnRequest returns the bytes to turn ventilation on at power level 1.
func VentilationOnRequest() []byte { return VentilationRequest(1) }

// VentilationOffRequest returns the bytes to turn ventilation completely off.
// This uses a generic off command frame (message type 0x03) with no payload.
//
// Frame format: AA 03 00 00 03 | CRC
// - AA 03 = Preamble + Sender (Request)
// - 00 00 03 = Length=0, Reserved=0x00, Type=0x03 (MsgTypeOff)
// - CRC = CRC16-MODBUS checksum
func VentilationOffRequest() []byte {
	return BuildFrame(SenderRequest, MsgTypeOff, nil)
}

// ParseVentilationResponse parses a raw response for ventilation control.
// It validates the frame and returns a structured VentilationPayload when available.
//
// The device responds with a settings frame (0x23) containing the current
// or echoed ventilation power level in the format:
// AA 04 04 00 23 | [PAYLOAD] | CRC
// Where PAYLOAD is: FF FF [LEVEL] [UNKNOWN]
//
// The function extracts the power level from the response payload.
func ParseVentilationResponse(resp []byte) (*VentilationPayload, error) {
	frame, raw, _, _, _, err := fr.FrameExtract(resp)
	if err != nil {
		return nil, err
	}
	if frame == nil {
		return nil, nil
	}

	if len(raw) < 3 {
		return nil, nil
	}

	// Settings frame responses contain 4-byte payload: FF FF [LEVEL] [UNKNOWN]
	// Power level is at offset 2 in the response payload
	powerLevel := int(raw[2])

	p := VentilationPayload{
		PowerLevel: powerLevel,
	}

	return &p, nil
}

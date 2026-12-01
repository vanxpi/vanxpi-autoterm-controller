package command

import fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"

// TemperatureRequest builds a temperature command frame to set external
// sensor temperature. The frame uses a simple single-byte payload format.
//
// Frame format: AA 03 01 00 11 | [TEMP] | CRC
// - AA = Preamble
// - 03 = Sender (Request)
// - 01 = Length (1 byte payload)
// - 00 = Reserved
// - 11 = Message type (MsgTypeTemperature, 0x11)
// - [TEMP] = Temperature byte in °C (signed 8-bit, range -128..127)
// - CRC = CRC16-MODBUS checksum (2 bytes, calculated over all bytes except itself)
//
// Example: To set temperature to 25°C:
//
//	Frame: AA 03 01 00 11 19 [CRC_L] [CRC_H]
//	Where 0x19 = 25 in hex
func TemperatureRequest(temp byte) []byte {
	return BuildFrame(SenderRequest, MsgTypeTemperature, []byte{temp})
}

// ParseTemperatureResponse parses a raw response for the temperature
// message type. It validates the frame and returns a structured
// TemperaturePayload when available.
//
// Expected response format: AA 01 01 00 11 | [TEMP] | CRC
// - AA = Preamble
// - 01 = Sender (Response/Echo)
// - 01 = Length (1 byte payload)
// - 00 = Reserved
// - 11 = Message type (MsgTypeTemperature, 0x11)
// - [TEMP] = Temperature byte in °C (signed 8-bit)
// - CRC = CRC16-MODBUS checksum
//
// The function extracts the temperature value and converts it to a
// signed representation for consistent interpretation.
func ParseTemperatureResponse(resp []byte) (*TemperaturePayload, error) {
	frame, raw, _, _, _, err := fr.FrameExtract(resp)
	if err != nil {
		return nil, err
	}
	if frame == nil {
		return nil, nil
	}

	// Ensure this frame is a temperature response by checking the
	// message type in the header. Temperature responses should have
	// message type 0x11 (MsgTypeTemperature).
	if len(frame) < 5 || frame[4] != MsgTypeTemperature {
		return nil, nil
	}

	if len(raw) < 1 {
		return nil, nil
	}

	// Temperature is the first byte of the payload in simple format
	tempByte := raw[0]

	// Convert from unsigned byte to signed representation used by device
	t := toSigned8(int(tempByte))
	// Return a structured TemperaturePayload so callers receive a
	// consistent object with `temperature_c` field.
	p := TemperaturePayload{TemperatureC: t}

	return &p, nil
}

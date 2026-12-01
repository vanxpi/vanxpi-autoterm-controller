package command

import fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"

// HeatingControlMode selects how the heater regulates output. Values
// 1-3 regulate toward the temperature setpoint using the named sensor
// (mirroring the settings payload's temperature-source byte); 4 runs
// unregulated at the manually set power level.
type HeatingControlMode byte

const (
	ModeByHeaterSensor   HeatingControlMode = 0x01 // regulate to setpoint using the heater's internal sensor
	ModeByPanelSensor    HeatingControlMode = 0x02 // regulate to setpoint using the panel sensor
	ModeByExternalSensor HeatingControlMode = 0x03 // regulate to setpoint using the external air sensor
	ModeManualPower      HeatingControlMode = 0x04 // no regulation: run constantly at the set power level
)

// VentilationState defines whether ventilation is enabled
type VentilationState byte

const (
	VentilationOn  VentilationState = 0x01
	VentilationOff VentilationState = 0x02
)

// HeatingStartRequest builds a heating start request with full control parameters.
// The device uses a start frame (0x01) with a 6-byte payload to control heating.
//
// Frame format: AA 03 06 00 01 | FF FF [MODE] [TEMP] [VENT] [LEVEL] | CRC
// - AA 03 = Preamble + Sender (Request)
// - 06 00 01 = Length=6, Reserved=0x00, Type=0x01 (Start/Heater)
// - FF FF = Preamble
// - [MODE] = Control mode (0x01-0x04)
// - [TEMP] = Temperature setpoint in °C (0-127)
// - [VENT] = Ventilation state (0x01=On, 0x02=Off)
// - [LEVEL] = Power level (0-9)
// - CRC = CRC16-MODBUS checksum
func HeatingStartRequest(mode HeatingControlMode, tempSetpointC byte, ventilation VentilationState, powerLevel byte) []byte {
	// Clamp values to valid ranges
	if powerLevel > 9 {
		powerLevel = 9
	}
	if mode < ModeByHeaterSensor || mode > ModeManualPower {
		mode = ModeManualPower
	}
	if ventilation != VentilationOn && ventilation != VentilationOff {
		ventilation = VentilationOff
	}

	return BuildFrame(SenderRequest, MsgTypeHeating, []byte{0xFF, 0xFF, byte(mode), tempSetpointC, byte(ventilation), powerLevel})
}

// HeatingOffRequest returns the bytes to turn heating off.
// This uses the generic off command (message type 0x03) with no payload.
func HeatingOffRequest() []byte {
	return BuildFrame(SenderRequest, MsgTypeOff, nil)
}

// ParseHeatingResponse parses a raw response for heating control.
// It validates the frame and returns a structured HeatingPayload when available.
//
// The device responds with a start frame (0x01) containing the current
// or echoed heating settings in the format:
// AA 04 06 00 01 | [PAYLOAD] | CRC
// Where PAYLOAD is: FF FF [MODE] [TEMP] [VENT] [LEVEL]
//
// The function extracts the control mode, temperature setpoint, ventilation state,
// and power level from the response payload.
func ParseHeatingResponse(resp []byte) (*HeatingPayload, error) {
	frame, raw, _, _, _, err := fr.FrameExtract(resp)
	if err != nil {
		return nil, err
	}
	if frame == nil {
		return nil, nil
	}

	if len(raw) < 6 {
		return nil, nil
	}

	// Start frame responses contain 6-byte payload: FF FF [MODE] [TEMP] [VENT] [LEVEL]
	// Offsets in raw payload:
	// 0-1: FF FF preamble
	// 2: Mode (0x01-0x04)
	// 3: Temperature setpoint in °C
	// 4: Ventilation state (0x01=On, 0x02=Off)
	// 5: Power level (0-9)
	mode := raw[2]
	tempSetpoint := int(int8(raw[3])) // Signed byte
	ventilation := raw[4]
	powerLevel := int(raw[5])

	p := HeatingPayload{
		Mode:        mode,
		Temperature: tempSetpoint,
		Ventilation: ventilation,
		PowerLevel:  powerLevel,
	}

	return &p, nil
}

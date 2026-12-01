package command

import (
	"fmt"

	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
)

// getStatusDescription returns the human-readable description for a status code
// based on s1 (major) and s2 (minor) values
func getStatusDescription(major, minor int) string {
	switch {
	case major == 0 && minor == 1:
		return "off"
	// case major == 1 && minor == 0:
	// 	return "initializing"
	// case major == 1 && minor == 1:
	// 	return "starting"
	case major == 1:
		return "starting"
	case major == 2 && minor == 0:
		return "warming up"
	case major == 2 && minor == 1:
		return "heating glow plug"
	case major == 2 && minor == 2:
		return "ignition 1"
	case major == 2 && minor == 3:
		return "ignition 2"
	case major == 2 && minor == 4:
		return "heating combustion chamber"
	// Observed on a 2D running firmware 2.1.7.3, interleaved with ignition 1
	// and ignition 2. It is the only state in which fuel_pump_hz is non-zero
	// (1.2 Hz), so it is the phase that actually doses fuel.
	case major == 2 && minor == 6:
		return "fuel priming"
	case major == 3 && minor == 0:
		return "heating"
	case major == 3 && minor == 35:
		return "ventilation"
	case major == 3 && minor == 4:
		return "cooling down"
	case major == 4 && minor == 0:
		return "shutting down"
	default:
		return fmt.Sprintf("unknown (major=%d, minor=%d)", major, minor)
	}
}

// getErrorDescription returns the human-readable description for an error/fault code
// based on the device manual fault code table
func getErrorDescription(code int) string {
	switch code {
	case 0:
		return "no error"
	case 1:
		return "overheating of the heat exchanger (sensor shuts down heater; temp > 250°C)"
	case 2:
		return "possible overheating at intake temp sensor (control unit insufficiently cooled during purge or overheats during operation)"
	case 5:
		return "faulty temperature sensor (AIR-2D) or flame indicator (short/open circuit in sensor wiring)"
	case 6:
		return "faulty temperature sensor in control unit (sensor out of order)"
	case 7:
		return "overheat sensor – open circuit (faulty sensor or oxidized contacts)"
	case 9:
		return "faulty glow plug (short/open circuit or faulty control unit)"
	case 10:
		return "air blower motor speed insufficient (bearing friction, impeller contact, or faulty motor)"
	case 12:
		return "shut down – overvoltage (>30V/24V or >16V/12V)"
	case 13:
		return "heater fails to start (2 attempts) (no fuel, wrong fuel grade, insufficient fuel, clogged ducts, or faulty glow plug)"
	case 15:
		return "shut down – low voltage (<20V/24V or <10V/12V)"
	case 16:
		return "temperature sensor not cooled during purge (ventilation time exceeded)"
	case 17:
		return "faulty fuel pump (short/open circuit in wiring)"
	case 20:
		return "heater does not start (burnt fuses or no controller-unit communication)"
	case 27:
		return "motor does not rotate (damaged bearing/rotor or foreign objects)"
	case 28:
		return "motor rotates but speed not regulated (faulty motor control board or CU)"
	case 29:
		return "flame failure during operation (insufficient fuel, faulty pump, or faulty flame indicator)"
	case 30:
		return "heater does not start (no controller-unit communication)"
	case 78:
		return "flame failure during operation (air bubble in fuel system, faulty pump, or faulty flame indicator)"
	default:
		return fmt.Sprintf("unknown error code %d", code)
	}
}

// GetStatusRequest returns the byte sequence for the "get_status" request
// as documented in the catalog. The returned slice includes the checksum
// bytes and is ready to send to the device.
func GetStatusRequest() []byte {
	return BuildFrame(SenderRequest, MsgTypeStatus, nil)
}

// ParseStatusResponse parses a raw response from the device for the
// get_status command. It validates header and checksum and returns a map
// containing the raw payload and some basic derived fields.
func ParseStatusResponse(resp []byte) (*StatusPayload, error) {
	// Extract a framed response from the buffer and ensure it is a
	// status message. If the frame is not a status response return
	// (nil, nil) so callers know this frame isn't applicable.
	_, raw, msgType, _, _, err := fr.FrameExtract(resp)
	if err != nil {
		return nil, err
	}

	if msgType != MsgTypeStatus {
		return nil, nil
	}

	// If the frame doesn't contain the expected payload length, nothing to parse.
	// Status payload is 19 bytes total (documented part is 10 bytes):
	// s1 s2 er ht et -- bv ft ft -- -- -- -- -- -- -- -- -- --
	if len(raw) < 10 {
		return nil, nil
	}

	// helper to read a byte as int
	b := func(i int) int { return int(raw[i]) }

	major := b(0)
	minor := b(1)
	errorCode := b(2)

	p := StatusPayload{
		StatusCodeMajor:   major,
		StatusCodeMinor:   minor,
		StatusDescription: getStatusDescription(major, minor),
		Error:             errorCode,
		ErrorDescription:  getErrorDescription(errorCode),
		InternalTemp:      toSigned8(b(3)),
		ExternalTemp: func() *int {
			if raw[4] == 0x7f {
				return nil
			}
			v := toSigned8(b(4))
			temp := new(int)
			*temp = v
			return temp
		}(),
		FlameTemp: func() int {
			flameK := (int(raw[7]) << 8) | int(raw[8])
			return kelvinToCelsius(flameK)
		}(),
		BatteryVoltage: float64(b(6)) / 10.0, // offset 6: battery voltage * 10
	}

	// Extended fields (unverified against hardware): fan RPM
	// setpoint/actual at offsets 11/12 (×60), fuel pump frequency at
	// offset 14 (÷100).
	if len(raw) >= 15 {
		p.RpmSet = b(11) * 60
		p.RpmActual = b(12) * 60
		p.FuelPumpHz = float64(b(14)) / 100.0
	}

	return &p, nil
}

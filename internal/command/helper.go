package command

// toSigned8 converts an unsigned 8-bit value (0..255) to a signed int8
// representation in the range -128..127. Used for temperature decoding.
func toSigned8(b int) int {
	if b > 127 {
		return b - 256
	}
	return b
}

// kelvinToCelsius converts an integer Kelvin temperature to Celsius.
// It returns an integer Celsius value (rounded). Use this helper
// when decoding 2-byte Kelvin fields from the device.
// Uses 273.15 for conversion and rounds to nearest integer.
func kelvinToCelsius(k int) int {
	// Convert using 273.15 and round to nearest integer
	// This is equivalent to (k * 100 - 27315 + 50) / 100
	celsius := (k*100 - 27315 + 50) / 100
	return celsius
}

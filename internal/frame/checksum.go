package frame

// CRC16 computes the CRC-16 used by the device (polynomial 0xA001,
// initial value 0xFFFF) and returns the 16-bit value. This follows the
// bit-shifting algorithm compatible with the provided JS implementation.
func CRC16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if (crc & 0x0001) != 0 {
				crc >>= 1
				crc ^= 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// AppendCRC appends the checksum bytes (high then low) to the slice and
// returns the extended slice. Note: the catalog examples append high-byte
// then low-byte.
func AppendCRC(b []byte) []byte {
	crc := CRC16(b)
	hi := byte((crc >> 8) & 0xFF)
	lo := byte(crc & 0xFF)
	return append(append(b, hi), lo)
}

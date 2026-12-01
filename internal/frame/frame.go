package frame

import "fmt"

// Frame represents one fully extracted and validated AA-framed device
// message including header, payload and CRC-derived metadata. Higher
// layers use Frame to make routing decisions without re-parsing raw
// bytes.
type Frame struct {
	Raw        []byte // full frame including preamble and CRC
	Payload    []byte // payload bytes extracted from frame (raw section without header/crc)
	MsgType    byte
	Sender     byte
	PayloadLen int
	Offset     int
	CRCOk      bool
	// FromExecute is true when the frame was returned synchronously as
	// part of a caller's Execute() response buffer. This helps the
	// router avoid delivering Execute responses as unsolicited frames.
	FromExecute bool
}

// FrameFromRaw parses a single complete raw frame into a *Frame.
// Returns nil and an error if the frame is invalid or cannot be parsed.
func FrameFromRaw(raw []byte) (*Frame, error) {
	f, payload, _, payloadLen, offset, err := FrameExtract(raw)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, nil
	}
	fr := &Frame{
		Raw:        f,
		Payload:    payload,
		PayloadLen: payloadLen,
		Offset:     offset,
	}
	if len(f) >= 5 {
		fr.Sender = f[1]
		fr.MsgType = f[4]
	}
	fr.CRCOk = true
	return fr, nil
}

// FramesFromBuffer extracts all complete AA frames from buf and returns
// a slice of parsed *Frame plus any remaining trailing bytes that do not
// form a complete frame.
func FramesFromBuffer(buf []byte) ([]*Frame, []byte) {
	frames := []*Frame{}
	idx := 0
	for {
		frame, _, _, _, _, err := FrameExtract(buf[idx:])
		if err != nil || frame == nil {
			break
		}
		fr, ferr := FrameFromRaw(frame)
		if ferr == nil && fr != nil {
			frames = append(frames, fr)
		}
		idx += len(frame)
		if idx >= len(buf) {
			break
		}
	}
	return frames, buf[idx:]
}

// FrameExtract searches `resp` for the first complete, CRC-validated frame.
// It returns the framed slice (including header and CRC), the payload slice,
// the message type (header offset 4), payload length, the start offset, and
// nil error on success. If no complete frame is found it returns (nil, ... , nil)
// with err == nil. When a candidate frame appears but has an invalid CRC the
// function will skip the candidate and continue scanning so later frames in
// the buffer are still considered.
func FrameExtract(resp []byte) (frame []byte, payload []byte, msgType byte, payloadLen int, offset int, err error) {
	for i := 0; i < len(resp); i++ {
		if resp[i] != 0xAA {
			continue
		}
		if i+4 >= len(resp) {
			// need full header
			continue
		}
		payloadLen = int(resp[i+2])
		total := 5 + payloadLen + 2
		if i+total > len(resp) {
			// incomplete
			continue
		}
		crcIdx := i + total - 2
		crcVal := CRC16(resp[i:crcIdx])
		hi := byte((crcVal >> 8) & 0xFF)
		lo := byte(crcVal & 0xFF)
		// accept either hi/lo or lo/hi ordering for robustness
		if !(resp[crcIdx] == hi && resp[crcIdx+1] == lo) && !(resp[crcIdx] == lo && resp[crcIdx+1] == hi) {
			// Not a valid frame at this start index; skip and keep scanning
			continue
		}
		start := i
		frame = append([]byte(nil), resp[start:start+total]...)
		payload = frame[5 : 5+payloadLen]
		msgType = frame[4]
		offset = start
		return frame, payload, msgType, payloadLen, offset, nil
	}
	return nil, nil, 0, 0, 0, nil
}

// DiagnosticFrameLength checks whether data begins with a diagnostic frame
// and returns the total frame length (>0) if so. It validates the preamble,
// diagnostic type marker and CRC. If the data is incomplete the function
// returns (0, nil) so callers know to wait for more bytes.
func DiagnosticFrameLength(data []byte) (int, error) {
	// Need at least the 5-byte header
	if len(data) < 5 {
		return 0, nil
	}
	if data[0] != 0xAA {
		return 0, fmt.Errorf("invalid preamble: 0x%02x", data[0])
	}
	// Byte 1 == 0x02 indicates a diagnostic frame per protocol notes
	if data[1] != 0x02 {
		return 0, nil
	}
	payloadLen := int(data[2])
	total := 5 + payloadLen + 2 // header + payload + crc
	if len(data) < total {
		// not enough bytes yet
		return 0, nil
	}
	// validate CRC (last two bytes: high, low) — accept either hi/lo or lo/hi
	msg := data[:total-2]
	crc := CRC16(msg)
	hi := byte((crc >> 8) & 0xFF)
	lo := byte(crc & 0xFF)
	if !((data[total-2] == hi && data[total-1] == lo) || (data[total-2] == lo && data[total-1] == hi)) {
		return 0, fmt.Errorf("invalid diagnostic CRC: expected %02x%02x or %02x%02x got %02x%02x", hi, lo, lo, hi, data[total-2], data[total-1])
	}
	return total, nil
}

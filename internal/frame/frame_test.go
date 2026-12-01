package frame

import (
	"bytes"
	"testing"
)

func TestCRCAppendAndCRC16(t *testing.T) {
	// use protocol constants (preamble=0xAA, sender request=0x03, msg type status=0x0F)
	msg := []byte{0xAA, 0x03, 0x00, 0x00, 0x0F}
	appended := AppendCRC(msg)
	if len(appended) != len(msg)+2 {
		t.Fatalf("unexpected length: got %d want %d", len(appended), len(msg)+2)
	}
	crc := CRC16(msg)
	hi := byte((crc >> 8) & 0xFF)
	lo := byte(crc & 0xFF)
	if appended[len(appended)-2] != hi || appended[len(appended)-1] != lo {
		t.Fatalf("crc bytes mismatch: got %02x%02x want %02x%02x", appended[len(appended)-2], appended[len(appended)-1], hi, lo)
	}
}

func TestFrameExtractSkipsBadCRC(t *testing.T) {
	good := AppendCRC([]byte{0xAA, 0x03, 0x00, 0x00, 0x0F})
	bad := append([]byte(nil), good...)
	// corrupt last byte to break CRC
	bad[len(bad)-1] ^= 0xFF
	buf := append(append([]byte{}, bad...), good...)

	frame, payload, msgType, payloadLen, offset, err := FrameExtract(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if frame == nil {
		t.Fatalf("expected valid frame but got nil")
	}
	if !bytes.Equal(frame, good) {
		t.Fatalf("frame mismatch; got %x want %x", frame, good)
	}
	if offset != len(bad) {
		t.Fatalf("unexpected offset: got %d want %d", offset, len(bad))
	}
	if msgType != 0x0F {
		t.Fatalf("unexpected msgType: %02x", msgType)
	}
	if payloadLen != 0 {
		t.Fatalf("unexpected payloadLen: %d", payloadLen)
	}
	if len(payload) != 0 {
		t.Fatalf("payload should be empty; got %x", payload)
	}
}

func TestFrameExtractReturnsNilOnOnlyBadFrame(t *testing.T) {
	good := AppendCRC([]byte{0xAA, 0x03, 0x00, 0x00, 0x0F})
	bad := append([]byte(nil), good...)
	bad[len(bad)-1] ^= 0xFF

	frame, _, _, _, _, err := FrameExtract(bad)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if frame != nil {
		t.Fatalf("expected nil frame for buffer with only bad frame")
	}
}

func TestDiagnosticFrameLength_Incomplete(t *testing.T) {
	data := []byte{0xAA, 0x02, 0x48} // incomplete header
	l, err := DiagnosticFrameLength(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if l != 0 {
		t.Fatalf("expected length 0 for incomplete frame, got %d", l)
	}
}

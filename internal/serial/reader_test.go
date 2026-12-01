package serial

import (
	"bytes"
	"context"
	"encoding/hex"
	"sync"
	"testing"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
)

// fakePort implements io.ReadWriteCloser for tests. It returns chunks
// provided via the `chunks` slice and then returns zero reads to trigger
// the idle timeout logic.
type fakePort struct {
	mu     sync.Mutex
	chunks [][]byte
	idx    int
	writes bytes.Buffer
}

func (f *fakePort) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.idx < len(f.chunks) {
		chunk := f.chunks[f.idx]
		f.idx++
		n := copy(p, chunk)
		return n, nil
	}
	// No data available; return zero to allow idle timer logic to run.
	time.Sleep(10 * time.Millisecond)
	return 0, nil
}

func (f *fakePort) Write(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, _ := f.writes.Write(b)
	return n, nil
}

func (f *fakePort) Close() error { return nil }

func TestReadResponse_ForwardsDiagnosticAndReturnsStatus(t *testing.T) {
	// Build a diagnostic frame (valid payload and CRC)
	header := []byte{command.Preamble, command.SenderDiagnostic, 0x48, 0x00, 0x01}
	payloadHex := "000100000000049200000400000000000000012a012b00027f19007a00350244032803ff026201f8016b003d003403ff0000200000040f05000000000000000003ff000062000000"
	payload, err := hex.DecodeString(payloadHex)
	if err != nil {
		t.Fatalf("failed to decode diagnostic payload: %v", err)
	}
	diag := append([]byte{}, header...)
	diag = append(diag, payload...)
	diag = fr.AppendCRC(diag)

	// Build a status response frame
	statusPayloadHex := "000100167f007f012800000000000000000000652229"
	statusPayload, err := hex.DecodeString(statusPayloadHex)
	if err != nil {
		t.Fatalf("failed to decode status payload: %v", err)
	}
	status := append([]byte{command.Preamble, command.SenderResponse, byte(len(statusPayload)), 0x00, command.MsgTypeStatus}, statusPayload...)
	status = fr.AppendCRC(status)

	// Combined frame: diagnostic comes first, then status
	combined := append([]byte{}, diag...)
	combined = append(combined, status...)

	fp := &fakePort{chunks: [][]byte{combined}}

	s := &SerialController{
		cfg:   config.SerialConfig{Port: ""},
		port:  fp,
		reqCh: make(chan *serialRequest, 4),
		done:  make(chan struct{}),
	}
	s.startWorker()
	s.startReader()
	defer func() { _ = s.Close() }()

	diagCh := make(chan []byte, 1)
	statusCh := make(chan []byte, 1)
	// Register a generic frame handler and forward diagnostic frames to
	// diagCh and status frames to statusCh so we can assert both are
	// delivered via the reader.
	s.SetFrameHandler(func(f *fr.Frame) {
		if f == nil {
			return
		}
		if f.Sender == command.SenderDiagnostic {
			diagCh <- f.Raw
			return
		}
		if f.Sender == command.SenderResponse && len(f.Raw) > 4 && f.Raw[4] == command.MsgTypeStatus {
			statusCh <- f.Raw
			return
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Execute(ctx, command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}

	// Expect the status frame forwarded to statusCh
	select {
	case sf := <-statusCh:
		if !bytes.Equal(sf, status) {
			t.Fatalf("expected status frame forwarded, got: %x", sf)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected status frame to be forwarded")
	}

	// Expect diagnostic frame forwarded as well
	select {
	case d := <-diagCh:
		if !bytes.Equal(d, diag) {
			t.Fatalf("diag handler received unexpected frame: %x", d)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected diagnostic handler to be invoked")
	}
}

// Test that when Execute receives multiple diagnostic frames followed by
// a status frame, all diagnostic frames are forwarded to the frame
// handler and the status frame is returned to the caller.
func TestReadResponse_ForwardsMultipleDiagnosticsAndReturnsStatus(t *testing.T) {
	// Build two diagnostic frames (valid payloads and CRC)
	header := []byte{command.Preamble, command.SenderDiagnostic, 0x48, 0x00, 0x01}
	payloadHex := "000100000000049200000400000000000000012a012b00027f19007a00350244032803ff026201f8016b003d003403ff0000200000040f05000000000000000003ff000062000000"
	payload, err := hex.DecodeString(payloadHex)
	if err != nil {
		t.Fatalf("failed to decode diagnostic payload: %v", err)
	}
	diag1 := append([]byte{}, header...)
	diag1 = append(diag1, payload...)
	diag1 = fr.AppendCRC(diag1)

	// second diag (same payload but we'll modify a byte so it's distinct)
	payload2 := append([]byte{}, payload...)
	// flip a bit somewhere to make a different frame
	if len(payload2) > 0 {
		payload2[0] ^= 0xFF
	}
	diag2 := append([]byte{}, header...)
	diag2 = append(diag2, payload2...)
	diag2 = fr.AppendCRC(diag2)

	// Build a status response frame
	statusPayloadHex := "000100167f007f012800000000000000000000652229"
	statusPayload, err := hex.DecodeString(statusPayloadHex)
	if err != nil {
		t.Fatalf("failed to decode status payload: %v", err)
	}
	status := append([]byte{command.Preamble, command.SenderResponse, byte(len(statusPayload)), 0x00, command.MsgTypeStatus}, statusPayload...)
	status = fr.AppendCRC(status)

	// Combined frame: diag1, diag2, then status
	combined := append([]byte{}, diag1...)
	combined = append(combined, diag2...)
	combined = append(combined, status...)

	fp := &fakePort{chunks: [][]byte{combined}}

	s := &SerialController{
		cfg:   config.SerialConfig{Port: ""},
		port:  fp,
		reqCh: make(chan *serialRequest, 4),
		done:  make(chan struct{}),
	}
	s.startWorker()
	s.startReader()
	defer func() { _ = s.Close() }()

	diagCh := make(chan []byte, 2)
	statusCh := make(chan []byte, 1)
	// Register frame handler to capture diagnostics and status
	s.SetFrameHandler(func(f *fr.Frame) {
		if f == nil {
			return
		}
		if f.Sender == command.SenderDiagnostic {
			diagCh <- f.Raw
			return
		}
		if f.Sender == command.SenderResponse && len(f.Raw) > 4 && f.Raw[4] == command.MsgTypeStatus {
			statusCh <- f.Raw
			return
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Execute(ctx, command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}

	// Expect status frame forwarded
	select {
	case sf := <-statusCh:
		if !bytes.Equal(sf, status) {
			t.Fatalf("expected status frame returned, got: %x", sf)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected status frame forwarded")
	}

	// Expect two diagnostic forwards in any order; collect both and assert
	// we received the two expected frames.
	var got1, got2 []byte
	select {
	case got1 = <-diagCh:
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected first diagnostic handler invocation")
	}
	select {
	case got2 = <-diagCh:
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected second diagnostic handler invocation")
	}

	// Validate both received frames match diag1 and diag2 in some order.
	if bytes.Equal(got1, diag1) && bytes.Equal(got2, diag2) {
		// good
	} else if bytes.Equal(got1, diag2) && bytes.Equal(got2, diag1) {
		// good (order reversed)
	} else {
		t.Fatalf("unexpected diagnostic frames received: %x and %x", got1, got2)
	}
}

// Test behavior when no frame handler is set: the first non-matching frame
// seen during Execute is returned to the caller (legacy behavior). For a
// diagnostic frame appearing before a status response, this means the
// diagnostic will be returned as the Execute response when no handler is
// present.
func TestReadResponse_NoFrameHandler_DiagnosticReturnedWhenBeforeStatus(t *testing.T) {
	// Build a diagnostic frame
	header := []byte{command.Preamble, command.SenderDiagnostic, 0x48, 0x00, 0x01}
	payloadHex := "000100000000049200000400000000000000012a012b00027f19007a00350244032803ff026201f8016b003d003403ff0000200000040f05000000000000000003ff000062000000"
	payload, err := hex.DecodeString(payloadHex)
	if err != nil {
		t.Fatalf("failed to decode diagnostic payload: %v", err)
	}
	diag := append([]byte{}, header...)
	diag = append(diag, payload...)
	diag = fr.AppendCRC(diag)

	// Build a status response frame
	statusPayloadHex := "000100167f007f012800000000000000000000652229"
	statusPayload, err := hex.DecodeString(statusPayloadHex)
	if err != nil {
		t.Fatalf("failed to decode status payload: %v", err)
	}
	status := append([]byte{command.Preamble, command.SenderResponse, byte(len(statusPayload)), 0x00, command.MsgTypeStatus}, statusPayload...)
	status = fr.AppendCRC(status)

	// Combined: diag then status
	combined := append([]byte{}, diag...)
	combined = append(combined, status...)

	fp := &fakePort{chunks: [][]byte{combined}}

	s := &SerialController{
		cfg:   config.SerialConfig{Port: ""},
		port:  fp,
		reqCh: make(chan *serialRequest, 4),
		done:  make(chan struct{}),
	}
	s.startWorker()
	s.startReader()
	defer func() { _ = s.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Execute(ctx, command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
}

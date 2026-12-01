package device_test

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/device"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
)

// newSimController builds a SerialController backed by the virtual
// device and returns it plus a channel receiving all routed frames.
func newSimController(t *testing.T) (*serial.SerialController, chan *fr.Frame) {
	t.Helper()
	sc, err := serial.NewSerialController(config.SerialConfig{},
		func() (io.ReadWriteCloser, error) { return device.NewVirtualAir2D(), nil })
	if err != nil {
		t.Fatalf("NewSerialController: %v", err)
	}
	t.Cleanup(func() { _ = sc.Close() })
	frames := make(chan *fr.Frame, 64)
	sc.SetFrameHandler(func(f *fr.Frame) { frames <- f })
	return sc, frames
}

// waitForFrame waits until a frame satisfying pred arrives or times out.
func waitForFrame(t *testing.T, frames chan *fr.Frame, timeout time.Duration, pred func(*fr.Frame) bool) *fr.Frame {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case f := <-frames:
			if pred(f) {
				return f
			}
		case <-deadline:
			t.Fatalf("timed out waiting for frame")
			return nil
		}
	}
}

func TestSimulatorStatusRoundTrip(t *testing.T) {
	sc, frames := newSimController(t)
	if err := sc.Execute(context.Background(), command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	f := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeStatus
	})
	st, err := command.ParseStatusResponse(f.Raw)
	if err != nil || st == nil {
		t.Fatalf("ParseStatusResponse: st=%v err=%v", st, err)
	}
	if st.StatusDescription != "off" {
		t.Fatalf("expected initial status off, got %q", st.StatusDescription)
	}
	if st.BatteryVoltage < 11 || st.BatteryVoltage > 14 {
		t.Fatalf("implausible battery voltage %v", st.BatteryVoltage)
	}
}

func TestSimulatorSettingsRoundTrip(t *testing.T) {
	sc, frames := newSimController(t)
	if err := sc.Execute(context.Background(), command.GetSettingsRequest()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	f := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeSettings
	})
	set, err := command.ParseSettingsResponse(f.Raw)
	if err != nil || set == nil {
		t.Fatalf("ParseSettingsResponse: set=%v err=%v", set, err)
	}
	if set.TemperatureSource != 2 {
		t.Fatalf("expected default temperature source 2, got %d", set.TemperatureSource)
	}
}

func TestSimulatorVentilationEcho(t *testing.T) {
	sc, frames := newSimController(t)
	if err := sc.Execute(context.Background(), command.VentilationRequest(2)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	f := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeVentilationSet
	})
	v, err := command.ParseVentilationResponse(f.Raw)
	if err != nil || v == nil {
		t.Fatalf("ParseVentilationResponse: v=%v err=%v", v, err)
	}
	if v.PowerLevel != 2 {
		t.Fatalf("expected power level 2, got %d", v.PowerLevel)
	}
	// Status should now report ventilation (major 3, minor 35).
	if err := sc.Execute(context.Background(), command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute status: %v", err)
	}
	sf := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeStatus
	})
	st, err := command.ParseStatusResponse(sf.Raw)
	if err != nil || st == nil {
		t.Fatalf("ParseStatusResponse: %v", err)
	}
	if st.StatusDescription != "ventilation" {
		t.Fatalf("expected ventilation status, got %q", st.StatusDescription)
	}
}

func TestSimulatorDiagnosticStream(t *testing.T) {
	_, frames := newSimController(t)
	// Diagnostics stream is on by default; a frame should arrive within ~2 ticks.
	f := waitForFrame(t, frames, 3*time.Second, func(f *fr.Frame) bool {
		return f.Sender == command.SenderDiagnostic
	})
	d, err := command.ParseDiagnosticFrame(f.Raw)
	if err != nil || d == nil {
		t.Fatalf("ParseDiagnosticFrame: d=%v err=%v", d, err)
	}
	if d.Voltage < 11 || d.Voltage > 14 {
		t.Fatalf("implausible diagnostic voltage %v", d.Voltage)
	}
}

func TestSimulatorVentilationOffCommand(t *testing.T) {
	sc, frames := newSimController(t)
	if err := sc.Execute(context.Background(), command.VentilationRequest(0)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeVentilationSet
	})
	// Level 0 is the lowest speed — the device must still be ventilating.
	if err := sc.Execute(context.Background(), command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute status: %v", err)
	}
	sf := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeStatus
	})
	st, _ := command.ParseStatusResponse(sf.Raw)
	if st == nil || st.StatusDescription != "ventilation" {
		t.Fatalf("expected ventilation at level 0, got %+v", st)
	}
	// The generic off command stops it.
	if err := sc.Execute(context.Background(), command.VentilationOffRequest()); err != nil {
		t.Fatalf("Execute off: %v", err)
	}
	waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeOff
	})
	if err := sc.Execute(context.Background(), command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute status: %v", err)
	}
	sf = waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeStatus
	})
	st, _ = command.ParseStatusResponse(sf.Raw)
	if st == nil || st.StatusDescription != "off" {
		t.Fatalf("expected off after 0x03, got %+v", st)
	}
}

func TestSimulatorVersionRoundTrip(t *testing.T) {
	sc, frames := newSimController(t)
	if err := sc.Execute(context.Background(), command.VersionRequest()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	f := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeVersion
	})
	v, err := command.ParseVersionResponse(f.Raw)
	if err != nil || v == nil {
		t.Fatalf("ParseVersionResponse: v=%v err=%v", v, err)
	}
	if v.Version != "2.6.1.0" || v.BlackboxVersion != 3 {
		t.Fatalf("unexpected version payload: %+v", v)
	}
}

func TestSimulatorHeatingStartAndOff(t *testing.T) {
	sc, frames := newSimController(t)
	req := command.HeatingStartRequest(command.ModeByPanelSensor, 24, command.VentilationOff, 5)
	if err := sc.Execute(context.Background(), req); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	f := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == 0x01
	})
	h, err := command.ParseHeatingResponse(f.Raw)
	if err != nil || h == nil {
		t.Fatalf("ParseHeatingResponse: h=%v err=%v", h, err)
	}
	if h.PowerLevel != 5 || h.Temperature != 24 {
		t.Fatalf("unexpected heating echo: %+v", h)
	}
	// Status should be "starting" now.
	if err := sc.Execute(context.Background(), command.GetStatusRequest()); err != nil {
		t.Fatalf("Execute status: %v", err)
	}
	sf := waitForFrame(t, frames, 2*time.Second, func(f *fr.Frame) bool {
		return f.MsgType == command.MsgTypeStatus
	})
	st, _ := command.ParseStatusResponse(sf.Raw)
	if st == nil || st.StatusDescription != "starting" {
		t.Fatalf("expected starting status, got %+v", st)
	}
}

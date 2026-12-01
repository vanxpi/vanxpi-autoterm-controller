// Package device provides in-process virtual heater emulations used in
// place of the physical serial port during development (device.mode:
// virtual). Emulations implement io.ReadWriteCloser so the serial
// controller drives them exactly like real hardware.
package device

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
)

// models is the registry of supported virtual heater models; add new
// emulations here.
var models = map[string]struct {
	label        string
	manufacturer string
	// temperatureSources lists the regulation sources the manufacturer's
	// panels actually offer for this model. The protocol accepts 1-4 for
	// all models; the Air series is not offered "internal" (value 1) —
	// room regulation needs the panel's or the optional external sensor.
	temperatureSources []string
	build              func() io.ReadWriteCloser
}{
	"air2d": {"Air 2D", "Autoterm", []string{"panel", "external", "manual"}, func() io.ReadWriteCloser { return NewVirtualAir2D() }},
}

func normalizeModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		m = "air2d"
	}
	return m
}

// NewVirtualDevice returns the virtual device emulation for the given
// model name (as configured via device.model).
func NewVirtualDevice(model string) (io.ReadWriteCloser, error) {
	m, ok := models[normalizeModel(model)]
	if !ok {
		return nil, fmt.Errorf("unknown virtual device model %q (supported: air2d)", model)
	}
	return m.build(), nil
}

// ModelLabel renders a configured model name for display, e.g. "Air 2D".
// Unknown models pass through verbatim.
func ModelLabel(model string) string {
	if m, ok := models[normalizeModel(model)]; ok {
		return m.label
	}
	return model
}

// ModelManufacturer returns the brand behind a configured model, e.g.
// "Autoterm". Unknown models fall back to "Autoterm" — the only heater
// protocol this controller speaks today.
func ModelManufacturer(model string) string {
	if m, ok := models[normalizeModel(model)]; ok {
		return m.manufacturer
	}
	return "Autoterm"
}

// ModelTemperatureSources returns the regulation sources supported by a
// configured model. Unknown models fall back to the full protocol set.
func ModelTemperatureSources(model string) []string {
	if m, ok := models[normalizeModel(model)]; ok {
		return m.temperatureSources
	}
	return []string{"internal", "panel", "external", "manual"}
}

// simState models the heater's coarse operational state.
type simState int

const (
	simOff simState = iota
	simStarting
	simHeating
	simVentilation
	simCooling
)

// simProfile holds the per-state constants shared by the status codes,
// the diagnostic status_code_minor and the analog model targets.
type simProfile struct {
	major, minor  byte // documented status code (major, minor)
	enum          byte // diagnostic status_code_minor observed on hardware
	flameK        float64
	flamePerLevel float64
	rpm           float64
	rpmPerLevel   float64
}

var simProfiles = map[simState]simProfile{
	simOff:         {major: 0, minor: 1, enum: 0, flameK: 291},
	simStarting:    {major: 1, minor: 0, enum: 1, flameK: 460, rpm: 800},
	simHeating:     {major: 3, minor: 0, enum: 1, flameK: 570, flamePerLevel: 10, rpm: 1500, rpmPerLevel: 250},
	simVentilation: {major: 3, minor: 35, enum: 2, flameK: 291, rpm: 400, rpmPerLevel: 90},
	simCooling:     {major: 3, minor: 4, enum: 3, flameK: 350, rpm: 600},
}

// simFirmware is the emulated firmware version reported for msg 0x06:
// four version components plus the blackbox version.
var simFirmware = [5]byte{2, 6, 1, 0, 3}

const (
	simStartupDuration  = 8 * time.Second
	simCooldownDuration = 10 * time.Second
	simTickInterval     = 1 * time.Second
	simReadPollTimeout  = 100 * time.Millisecond
	simAmbientC         = 18.0
)

// VirtualAir2D is an io.ReadWriteCloser that emulates an Autoterm Air 2D
// heater on the other end of the serial line. It parses request frames
// written by the SerialController, answers with CRC-valid response
// frames, and streams diagnostic frames once per second while
// diagnostics are enabled (they are enabled by default so consumers see
// data immediately). It exists so the full controller — frame codec, router,
// handlers and MQTT publishing — can run without hardware.
type VirtualAir2D struct {
	mu     sync.Mutex
	inBuf  []byte
	outBuf []byte
	notify chan struct{}
	done   chan struct{}
	closed bool

	state      simState
	stateSince time.Time
	bootTime   time.Time

	// last heating command parameters (msg 0x01)
	mode        byte
	setpointC   int8
	ventEnabled byte // 0x01 on, 0x02 off

	// settings block (msg 0x02); powerLevel is shared with heating/ventilation
	useWorkTime byte
	workTime    byte
	tempSource  byte
	waitMode    byte
	powerLevel  byte

	// panel temperature reported by the controller (msg 0x11)
	panelTempC int8

	diagOn bool

	// simulated analog values, moved toward state-dependent targets each
	// tick. rpmTarget is the commanded fan speed (jumps instantly with
	// state/level); rpm is the measured value lagging behind it.
	roomTempC float64
	flameK    float64
	rpm       float64
	rpmTarget float64
}

// NewVirtualAir2D constructs a running emulation with plausible defaults.
func NewVirtualAir2D() *VirtualAir2D {
	now := time.Now()
	s := &VirtualAir2D{
		notify:      make(chan struct{}, 1),
		done:        make(chan struct{}),
		state:       simOff,
		stateSince:  now,
		bootTime:    now,
		mode:        byte(command.ModeManualPower),
		setpointC:   22,
		ventEnabled: byte(command.VentilationOff),
		tempSource:  2,
		panelTempC:  21,
		diagOn:      true,
		roomTempC:   simAmbientC,
		flameK:      291,
	}
	go s.run()
	return s
}

// Write receives request frames from the SerialController worker.
func (s *VirtualAir2D) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, io.ErrClosedPipe
	}
	s.inBuf = append(s.inBuf, p...)
	for {
		frame, payload, msgType, _, offset, err := fr.FrameExtract(s.inBuf)
		if err != nil || frame == nil {
			break
		}
		s.inBuf = s.inBuf[offset+len(frame):]
		s.handleRequest(msgType, payload)
	}
	if len(s.inBuf) == 0 {
		s.inBuf = nil
	}
	return len(p), nil
}

// Read behaves like a serial port with a read timeout: it returns
// buffered response bytes when available, (0, nil) when the poll times
// out, and io.EOF after Close.
func (s *VirtualAir2D) Read(p []byte) (int, error) {
	timer := time.NewTimer(simReadPollTimeout)
	defer timer.Stop()
	for {
		s.mu.Lock()
		if len(s.outBuf) > 0 {
			n := copy(p, s.outBuf)
			s.outBuf = s.outBuf[n:]
			if len(s.outBuf) == 0 {
				s.outBuf = nil
			}
			s.mu.Unlock()
			return n, nil
		}
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return 0, io.EOF
		}
		select {
		case <-s.notify:
			// Data (or Close) was signalled; loop to pick it up. The
			// timer keeps its original deadline so spurious wakeups
			// don't extend the poll window.
		case <-timer.C:
			return 0, nil
		}
	}
}

// Close stops the emulation; subsequent Reads return io.EOF.
func (s *VirtualAir2D) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.done)
	s.mu.Unlock()
	s.signal()
	return nil
}

// handleRequest dispatches one request frame. Called with s.mu held.
func (s *VirtualAir2D) handleRequest(msgType byte, payload []byte) {
	now := time.Now()
	s.advanceLocked(now)
	switch msgType {
	case command.MsgTypeStatus:
		s.respondLocked(s.statusFrameLocked())
	case command.MsgTypeSettings:
		if len(payload) >= 6 {
			s.useWorkTime = payload[0]
			s.workTime = payload[1]
			s.tempSource = payload[2]
			s.setpointC = int8(payload[3])
			s.waitMode = payload[4]
			s.powerLevel = payload[5]
		}
		s.respondLocked(s.settingsFrameLocked())
	case command.MsgTypeHeating:
		if len(payload) >= 6 {
			s.mode = payload[2]
			s.setpointC = int8(payload[3])
			s.ventEnabled = payload[4]
			s.powerLevel = payload[5]
		}
		if s.state != simHeating {
			s.setStateLocked(simStarting, now)
		}
		s.respondLocked(command.BuildFrame(command.SenderResponse, command.MsgTypeHeating,
			[]byte{0xFF, 0xFF, s.mode, byte(s.setpointC), s.ventEnabled, s.powerLevel}))
	case command.MsgTypeVentilationSet:
		// Level 0 is the lowest fan speed, not off; only 0x03 stops
		// ventilation.
		if len(payload) >= 3 {
			s.powerLevel = payload[2]
			s.setStateLocked(simVentilation, now)
		}
		s.respondLocked(command.BuildFrame(command.SenderResponse, command.MsgTypeVentilationSet,
			[]byte{0xFF, 0xFF, s.powerLevel, 0xFF}))
	case command.MsgTypeOff:
		switch s.state {
		case simHeating, simStarting:
			s.setStateLocked(simCooling, now)
		case simVentilation:
			s.setStateLocked(simOff, now)
		}
		s.respondLocked(command.BuildFrame(command.SenderResponse, command.MsgTypeOff, nil))
	case command.MsgTypeTemperature:
		if len(payload) >= 1 {
			s.panelTempC = int8(payload[0])
		}
		s.respondLocked(command.BuildFrame(command.SenderResponse, command.MsgTypeTemperature, []byte{byte(s.panelTempC)}))
	case command.MsgTypeVersion:
		s.respondLocked(command.BuildFrame(command.SenderResponse, command.MsgTypeVersion, simFirmware[:]))
	case command.MsgTypeDiagnostic:
		if len(payload) >= 1 {
			s.diagOn = payload[0] == 0x01
		}
		s.respondLocked(command.BuildFrame(command.SenderResponse, command.MsgTypeDiagnostic, payload))
	default:
		logging.C("device").Debugw("virtual_unhandled_request", "msgtype", msgType)
	}
}

// respondLocked queues response frame bytes for the reader. Called with
// s.mu held.
func (s *VirtualAir2D) respondLocked(frame []byte) {
	s.outBuf = append(s.outBuf, frame...)
	s.signal()
}

// push queues frame bytes from outside the lock (background streamer).
func (s *VirtualAir2D) push(b []byte) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.outBuf = append(s.outBuf, b...)
	s.mu.Unlock()
	s.signal()
}

func (s *VirtualAir2D) signal() {
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

// run advances the physical model once per second and streams diagnostic
// frames while diagnostics are enabled.
func (s *VirtualAir2D) run() {
	ticker := time.NewTicker(simTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			now := time.Now()
			s.advanceLocked(now)
			s.updateAnalogsLocked()
			var diag []byte
			if s.diagOn {
				diag = s.diagnosticFrameLocked(now)
			}
			s.mu.Unlock()
			if diag != nil {
				s.push(diag)
			}
		}
	}
}

func (s *VirtualAir2D) setStateLocked(st simState, now time.Time) {
	if s.state == st {
		return
	}
	s.state = st
	s.stateSince = now
}

// advanceLocked applies time-based state transitions.
func (s *VirtualAir2D) advanceLocked(now time.Time) {
	elapsed := now.Sub(s.stateSince)
	switch s.state {
	case simStarting:
		if elapsed > simStartupDuration {
			s.setStateLocked(simHeating, now)
		}
	case simCooling:
		if elapsed > simCooldownDuration {
			s.setStateLocked(simOff, now)
		}
	}
}

// updateAnalogsLocked moves room temperature, flame temperature and fan
// RPM toward the current state profile's targets.
func (s *VirtualAir2D) updateAnalogsLocked() {
	p := simProfiles[s.state]
	level := float64(s.powerLevel)
	roomTarget := simAmbientC
	switch s.state {
	case simHeating:
		if s.mode == byte(command.ModeManualPower) {
			// Unregulated: room temperature follows power, not setpoint.
			roomTarget = simAmbientC + 3*level
		} else {
			roomTarget = float64(s.setpointC)
		}
	case simStarting:
		roomTarget = s.roomTempC
	}
	s.roomTempC = approach(s.roomTempC, roomTarget, 0.15)
	s.flameK = approach(s.flameK, p.flameK+p.flamePerLevel*level, 8)
	s.rpmTarget = p.rpm + p.rpmPerLevel*level
	s.rpm = approach(s.rpm, s.rpmTarget, 150)
}

// measuredRPM returns the lagging fan speed with a small wobble so the
// actual value never sits exactly on the setpoint while running.
func (s *VirtualAir2D) measuredRPM() float64 {
	if s.rpm == 0 {
		return 0
	}
	up := time.Since(s.bootTime).Seconds()
	return s.rpm + 12*math.Sin(up/3)
}

func approach(cur, target, step float64) float64 {
	if math.Abs(target-cur) <= step {
		return target
	}
	if target > cur {
		return cur + step
	}
	return cur - step
}

// batteryDeciVolts returns battery voltage * 10 with a slow sine wobble
// so plotted values look alive without randomness.
func (s *VirtualAir2D) batteryDeciVolts() byte {
	up := time.Since(s.bootTime).Seconds()
	return byte(123 + int(2*math.Sin(up/60)))
}

// statusFrameLocked builds a 19-byte status response (msg 0x0F).
func (s *VirtualAir2D) statusFrameLocked() []byte {
	p := make([]byte, 19)
	profile := simProfiles[s.state]
	p[0] = profile.major
	p[1] = profile.minor
	p[2] = 0 // no error
	p[3] = byte(int8(math.Round(s.roomTempC)))
	p[4] = byte(s.panelTempC) // external sensor; 0x7f would mean disconnected
	p[6] = s.batteryDeciVolts()
	binary.BigEndian.PutUint16(p[7:9], uint16(math.Round(s.flameK)))
	p[11] = byte(math.Round(s.rpmTarget / 60))     // fan RPM setpoint / 60
	p[12] = byte(math.Round(s.measuredRPM() / 60)) // fan RPM actual / 60
	if s.state == simHeating {
		p[14] = byte(80 + 7*int(s.powerLevel)) // fuel pump Hz * 100
	}
	return command.BuildFrame(command.SenderResponse, command.MsgTypeStatus, p)
}

// settingsFrameLocked builds a 6-byte settings response (msg 0x02).
func (s *VirtualAir2D) settingsFrameLocked() []byte {
	p := []byte{s.useWorkTime, s.workTime, s.tempSource, byte(s.setpointC), s.waitMode, s.powerLevel}
	return command.BuildFrame(command.SenderResponse, command.MsgTypeSettings, p)
}

// diagnosticFrameLocked builds the 66-byte diagnostic frame (sender 0x02)
// with the field offsets the diagnostics parser reads.
func (s *VirtualAir2D) diagnosticFrameLocked(now time.Time) []byte {
	p := make([]byte, 66)
	profile := simProfiles[s.state]
	p[0] = profile.major
	p[1] = profile.enum
	binary.BigEndian.PutUint16(p[6:8], uint16(now.Sub(s.bootTime).Seconds()))
	binary.BigEndian.PutUint16(p[8:10], uint16(math.Round(s.flameK)))
	p[10] = byte(int8(math.Round(s.roomTempC))) // internal sensor; mirrors status byte 3
	binary.BigEndian.PutUint16(p[18:20], uint16(now.Sub(s.stateSince).Seconds()))
	p[24] = s.batteryDeciVolts()
	binary.BigEndian.PutUint16(p[30:32], uint16(math.Round(s.measuredRPM())))
	binary.BigEndian.PutUint16(p[36:38], uint16(math.Round(s.rpmTarget)))
	return command.BuildFrame(command.SenderDiagnostic, command.MsgTypeDiagnostic, p)
}

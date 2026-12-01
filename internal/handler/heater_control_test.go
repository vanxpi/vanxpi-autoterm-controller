package handler

import (
	"bytes"
	"testing"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
)

// startPayload returns the 6-byte payload of a 0x01 start frame.
func startPayload(t *testing.T, frame []byte) []byte {
	t.Helper()
	if len(frame) != 13 || frame[4] != command.MsgTypeHeating {
		t.Fatalf("not a start frame: % X", frame)
	}
	return frame[5:11]
}

func TestHeatingStartFromSettings(t *testing.T) {
	t.Cleanup(func() {
		SetLatestSettings(nil)
		setHeatingModeOverride(nil)
	})
	mode := func(m int) *int { return &m }

	tests := []struct {
		name     string
		settings *command.SettingsPayload
		override *int
		power    int
		want     []byte // FF FF mode setpoint vent power
	}{
		{
			name:  "no settings yet: panel, 20 °C, ventilation off, given power",
			power: 5,
			want:  []byte{0xFF, 0xFF, 0x02, 20, 0x02, 5},
		},
		{
			name:     "settings decide mode, setpoint and ventilation",
			settings: &command.SettingsPayload{TemperatureSource: 3, TemperatureSetpoint: 22, WaitMode: 1, PowerLevel: 7},
			power:    2,
			want:     []byte{0xFF, 0xFF, 0x03, 22, 0x01, 2},
		},
		{
			name:     "negative power uses the stored level",
			settings: &command.SettingsPayload{TemperatureSource: 2, TemperatureSetpoint: 18, WaitMode: 2, PowerLevel: 7},
			power:    -1,
			want:     []byte{0xFF, 0xFF, 0x02, 18, 0x02, 7},
		},
		{
			name:     "explicit mode from operation/set wins",
			settings: &command.SettingsPayload{TemperatureSource: 2, TemperatureSetpoint: 18, WaitMode: 2, PowerLevel: 7},
			override: mode(4),
			power:    0,
			want:     []byte{0xFF, 0xFF, 0x04, 18, 0x02, 0},
		},
		{
			name:     "negative setpoint is encoded as int8",
			settings: &command.SettingsPayload{TemperatureSource: 1, TemperatureSetpoint: -5, WaitMode: 2, PowerLevel: 1},
			power:    1,
			want:     []byte{0xFF, 0xFF, 0x01, 0xFB, 0x02, 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			SetLatestSettings(tc.settings)
			setHeatingModeOverride(tc.override)
			got := startPayload(t, HeatingStartFromSettings(tc.power))
			if !bytes.Equal(got, tc.want) {
				t.Errorf("payload = % X, want % X", got, tc.want)
			}
		})
	}
}

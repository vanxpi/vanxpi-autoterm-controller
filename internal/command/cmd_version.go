package command

import (
	"fmt"

	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
)

// VersionRequest builds the firmware version query (msg 0x06, no payload).
//
// Frame format: AA 03 00 00 06 | CRC
// The device responds with a 5-byte payload: four version components
// (e.g. 2.1.3.4) followed by the blackbox version.
func VersionRequest() []byte {
	return BuildFrame(SenderRequest, MsgTypeVersion, nil)
}

// ParseVersionResponse parses a firmware version response frame and
// returns a structured VersionPayload, or (nil, nil) when the frame is
// not a version response.
func ParseVersionResponse(resp []byte) (*VersionPayload, error) {
	frame, raw, msgType, _, _, err := fr.FrameExtract(resp)
	if err != nil {
		return nil, err
	}
	if frame == nil || msgType != MsgTypeVersion {
		return nil, nil
	}
	if len(raw) < 5 {
		return nil, nil
	}
	p := VersionPayload{
		Version:         fmt.Sprintf("%d.%d.%d.%d", raw[0], raw[1], raw[2], raw[3]),
		BlackboxVersion: int(raw[4]),
	}
	return &p, nil
}

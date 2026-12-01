package handler

import (
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// HandleVentilationFrame processes ventilation command responses from the device.
// This handles frames with MsgType == MsgTypeVentilationSet.
func HandleVentilationFrame(topics topics.Topics, frame []byte) (interface{}, error) {
	if len(frame) < 6 {
		return nil, nil
	}

	payload := map[string]interface{}{
		"status": "ventilation_command_response",
	}
	return BuildDebugPayload(payload, nil, frame, nil), nil
}

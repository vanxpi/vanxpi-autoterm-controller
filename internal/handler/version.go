package handler

import (
	"context"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// HandleVersionFrame parses a firmware version response frame; the
// router publishes the returned payload retained on the version topic.
func HandleVersionFrame(_ topics.Topics, frame []byte) (interface{}, error) {
	log := logging.OriginLogger(origin.Version)
	payload, err := command.ParseVersionResponse(frame)
	if err != nil {
		logging.LogErrWithRawLogger(log, "version_parse_error", err, frame)
		return nil, err
	}
	if payload == nil {
		return nil, nil
	}
	return payload, nil
}

// RequestVersionOnce fires a single firmware version query. The response
// is routed and published (retained) by the orchestrator's router, so
// the firmware version only needs to be requested once per startup.
func RequestVersionOnce(controller *serial.SerialController) {
	log := logging.OriginLogger(origin.Version)
	if controller == nil || !controller.IsOpen() {
		log.Debugw("version_request_skipped_controller_closed")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx = logging.WithOrigin(ctx, origin.Version)
	if err := controller.Execute(ctx, command.VersionRequest()); err != nil {
		logging.LogErrWithRawLogger(log, "version_exec_error", err, nil)
	}
}

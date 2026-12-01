package serial

import (
	"context"
	"encoding/hex"
	"fmt"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
)

// serialRequest represents a single serial transaction queued to the worker
type serialRequest struct {
	payload []byte
	respCh  chan error
	ctx     context.Context
}

func (s *SerialController) startWorker() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			select {
			case req := <-s.reqCh:
				s.handleRequest(req)
			case <-s.done:
				return
			}
		}
	}()
}

func (s *SerialController) handleRequest(req *serialRequest) {
	// Write payload and handle response path.
	origin := ""
	if req.ctx != nil {
		if h := logging.OriginFromContext(req.ctx); h != "" {
			origin = h
		}
	}
	if s.verbose {
		lg := logging.C("serial")
		if origin != "" {
			lg = lg.With("handler", origin)
		}
		lg.Debugw("serial_out", "payload", hex.EncodeToString(req.payload))
	}
	if s.verbose {
		logging.C("serial").Debugw("handle_request_start")
	}
	if _, err := s.port.Write(req.payload); err != nil {
		select {
		case req.respCh <- fmt.Errorf("write to serial port: %w", err):
		default:
		}
		return
	}

	// fire-and-forget: signal write completion and return immediately.
	select {
	case req.respCh <- nil:
	default:
	}
}

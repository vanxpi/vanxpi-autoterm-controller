package serial

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
)

const readTimeout = 500 * time.Millisecond

type SerialController struct {
	cfg     config.SerialConfig
	open    Opener
	port    io.ReadWriteCloser
	mu      sync.Mutex
	verbose bool

	// frameHandler receives parsed *command.Frame values for all framed
	// messages (diagnostic or command/status). When set, the reader
	// forwards parsed frames to this handler and higher-level Router
	// decides how to dispatch them. Frames that originate directly
	// from Execute() responses will be marked with FromExecute=true
	// and the router can decide not to deliver those as unsolicited
	// messages.
	frameHandler func(*fr.Frame)

	// request queue and worker
	reqCh chan *serialRequest
	done  chan struct{}
	wg    sync.WaitGroup
}

// NewSerialController constructs a SerialController and starts its
// worker. A nil opener means the physical serial port from cfg.
func NewSerialController(cfg config.SerialConfig, open Opener) (*SerialController, error) {
	if open == nil {
		open = hardwareOpener(cfg)
	}
	s := &SerialController{
		cfg:   cfg,
		open:  open,
		reqCh: make(chan *serialRequest, 8),
		done:  make(chan struct{}),
	}
	// Attempt to open the port early; if it fails, return the error.
	if err := s.ensurePort(); err != nil {
		return nil, err
	}
	s.startWorker()
	s.startReader()
	return s, nil
}

// SetFrameHandler registers a callback that receives parsed frames.
// When set, the reader will forward each complete parsed frame to the
// provided handler. This is the preferred API; legacy per-type setters
// were removed.
func (s *SerialController) SetFrameHandler(fn func(*fr.Frame)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frameHandler = fn
}

// The serial controller does not perform message-type routing; higher-level
// components (the orchestrator/router) are responsible for registering
// handlers and dispatching frames by message type.

func (s *SerialController) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.port == nil {
		return nil
	}
	// stop worker if running
	if s.done != nil {
		close(s.done)
		s.wg.Wait()
		s.done = nil
	}
	err := s.port.Close()
	s.port = nil
	return err
}

// IsOpen reports whether the serial port is currently open.
func (s *SerialController) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port != nil
}

// Execute sends a payload to the serial port and optionally waits for
// one or more parsed response frames. If expectResponse is true, it will
// block until a response is returned or ctx/timeout occurs. Returns a
// slice of parsed Frames when a response was observed.
// Execute sends a payload to the serial port and returns once the write
// has completed (fire-and-forget). It does not wait for any response
// frames; responses are delivered to the registered frame handler and
// higher-level router.
func (s *SerialController) Execute(ctx context.Context, payload []byte) error {
	// Ensure the controller and port are ready.
	if err := s.ensurePort(); err != nil {
		return err
	}
	// Prepare the request and enqueue it.
	req := &serialRequest{
		payload: payload,
		respCh:  make(chan error, 1),
		ctx:     ctx,
	}
	// Send to req channel. If the worker isn't running, ensure it is.
	lg := logging.C("serial")
	// Attempt non-blocking first; only log when the queue is full or the
	// enqueue is cancelled. Avoid logging on the common successful path to
	// reduce verbosity.
	select {
	case s.reqCh <- req:
		// no log here for normal enqueue
	default:
		// If the buffer is full, block until we can send or context cancels.
		lg.Debugw("request_queue_full; blocking until enqueue or ctx cancel")
		select {
		case s.reqCh <- req:
			lg.Debugw("request_enqueued_after_block")
		case <-ctx.Done():
			lg.Debugw("enqueue_cancelled", "error", ctx.Err())
			return ctx.Err()
		}
	}

	// Wait for write completion (or context cancellation).
	select {
	case err := <-req.respCh:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// startReader launches a background goroutine that continuously reads
// from the serial port and forwards parsed frames to the configured
// frameHandler. This enables a router-first model where Execute is
// write-only and all incoming frames are routed via the handler.
func (s *SerialController) startReader() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		const bufSize = 1024
		buffer := make([]byte, 0, bufSize)
		tmp := make([]byte, bufSize)
		for {
			select {
			case <-s.done:
				return
			default:
			}
			if s.port == nil {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			n, err := s.port.Read(tmp)
			if err != nil {
				// Sleep briefly and continue; Close will signal done.
				time.Sleep(10 * time.Millisecond)
				continue
			}
			if n == 0 {
				// no data available; yield
				time.Sleep(5 * time.Millisecond)
				continue
			}
			buffer = append(buffer, tmp[:n]...)
			// extract frames from buffer
			for {
				start, total, _, _, ok := findFrame(buffer)
				if !ok {
					break
				}
				frameBytes := append([]byte(nil), buffer[start:start+total]...)
				// parse and forward
				if s.frameHandler != nil {
					if frObj, ferr := fr.FrameFromRaw(frameBytes); ferr == nil && frObj != nil {
						frObj.FromExecute = false
						go s.frameHandler(frObj)
					}
				}
				// remove consumed bytes
				buffer = append(buffer[:start], buffer[start+total:]...)
			}
		}
	}()
}

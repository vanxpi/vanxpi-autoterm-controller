package serial

import (
	"fmt"
	"io"

	"github.com/tarm/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
)

// Opener supplies the underlying port. The factory injects a virtual
// device opener in device.mode=virtual; when nil, the controller opens
// the hardware serial port from its config.
type Opener func() (io.ReadWriteCloser, error)

// hardwareOpener returns the default Opener for the physical port.
func hardwareOpener(cfg config.SerialConfig) Opener {
	return func() (io.ReadWriteCloser, error) {
		port, err := serial.OpenPort(&serial.Config{
			Name:        cfg.Port,
			Baud:        9600,
			ReadTimeout: readTimeout,
		})
		if err != nil {
			return nil, fmt.Errorf("open serial port %s: %w", cfg.Port, err)
		}
		logging.C("serial").Infow("serial_port_opened", "port", cfg.Port, "baud", 9600)
		return port, nil
	}
}

// ensurePort opens the port via the configured Opener if it isn't
// already open.
func (s *SerialController) ensurePort() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.port != nil {
		return nil
	}
	port, err := s.open()
	if err != nil {
		return err
	}
	s.port = port
	return nil
}

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/app"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/orchestrator"
)

func main() {
	// Load configuration from config file and environment
	cfg, err := config.Load()
	if err != nil {
		logging.L().Fatalf("load config: %v", err)
	}
	// Configure global debug flag (can be overridden to use config later)
	if os.Getenv("DEBUG") == "1" || os.Getenv("DEBUG") == "true" {
		app.SetDebug(true)
	}
	// Initialize structured logging using config values. Fail fast on error
	if err := logging.Init(cfg.Logging.Level, cfg.Logging.Format); err != nil {
		_, err := fmt.Fprintf(os.Stderr, "init logging: %v\n", err)
		if err != nil {
			panic(err)
		}
		os.Exit(1)
	}
	// Initialize orchestrator and built-in factories
	orch := orchestrator.New(cfg)
	if err := orch.Start(); err != nil {
		logging.C("main").Fatalf("orchestrator start: %v", err)
	}
	// The orchestrator and registered handlers take care of MQTT subscriptions
	// and routing. `main` only starts the orchestrator and performs shutdown.
	_, cancel := context.WithCancel(context.Background())
	// Note: streaming reads from the serial port are not supported by the
	// SerialController. If you need streaming frames routed to MQTT, register
	// a diagnostic handler with the orchestrator via `orch.RegisterDiagnostic`
	// or register routes via `orch.RegisterRoute` so the router can dispatch
	// frames by sender/message type.

	// Handle signals to exit cleanly
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	<-sigs
	logging.C("main").Infow("shutting_down")
	cancel()
	// Ask the orchestrator to shutdown its clients and controller.
	if err := orch.Stop(context.Background()); err != nil {
		logging.C("main").Errorw("orchestrator_stop_error", "error", err)
	}
	logging.C("main").Infow("exited")
}

package orchestrator

import (
	"context"
	"fmt"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/discovery"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/factory"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/handler"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/version"
)

// Orchestrator holds initialized clients and components.
type Orchestrator struct {
	Cfg        config.Config
	MQTT       mqtt.MQTTClient
	Controller *serial.SerialController
	// registeredRouteEntries is a static list of route entries. Each entry
	// contains a matcher predicate that selects frames this entry handles.
	registeredRouteEntries []routeEntry
	// topics stores the MQTT topics used by handlers and the router.
	topics       topics.Topics
	pollerCancel context.CancelFunc
	// (no poll cancel; poller runs until process exit)
}

// New creates a new orchestrator instance with the given config.
func New(cfg config.Config) *Orchestrator {
	return &Orchestrator{Cfg: cfg}
}

// Start registers built-in factories and creates MQTT + SerialController.
func (o *Orchestrator) Start() error {
	// create a local factory with builtins and eagerly construct clients
	// build factory and clients in one call (factory centralizes wiring)
	f, err := factory.NewFactory(o.Cfg)
	if err != nil {
		return fmt.Errorf("create factory and clients: %w", err)
	}
	_ = f // keep factory available if we later need handler registration
	o.MQTT = f.MqttClient
	o.Controller = f.SerialController

	// Build a Topics value from the configured prefix and pass it to
	// handler registration functions so they don't rely on package-level
	// mutable variables.
	newTopics := topics.NewTopics(o.Cfg.MQTT.TopicPrefix)
	o.topics = newTopics

	// Built-in handler registration and route wiring is centralized in
	// `internal/orchestrator/registry.go` via RegisterRoutes.

	// Register built-in routes in one place for clarity.
	RegisterRoutes(o, newTopics)

	// Announce the device to Home Assistant (retained device discovery);
	// no-op when disabled via mqtt.ha.enabled.
	discovery.Publish(o.MQTT, o.Cfg, newTopics)

	// The controller's build version is static for the process lifetime;
	// publish it retained once for the discovery version sensor.
	if err := o.MQTT.Publish(newTopics.ControllerVersion, byte(o.Cfg.MQTT.QoS), true, []byte(version.Version)); err != nil {
		logging.OriginLogger(origin.Orchestrator).Errorw("controller_version_publish_error", "error", err)
	}

	// Diagnostic frames are an ephemeral stream and are published without
	// retain; an empty retained publish clears any frame a previous version
	// left on the broker, so a stale value can never be replayed.
	if err := o.MQTT.Publish(newTopics.DiagnosticsState, byte(o.Cfg.MQTT.QoS), true, []byte{}); err != nil {
		logging.OriginLogger(origin.Orchestrator).Errorw("diagnostics_retained_clear_error", "error", err)
	}

	// Configure the controller-level router for frames. The implementation
	// lives in `router.go` to keep routing logic separate.
	// setupRouter is called after route/diagnostic registration so the
	// router's callback observes a fully-populated routing table at startup.
	o.setupRouter()

	// Immediately perform an initial status poll so we have a fresh status
	// at startup. Then request settings once status has completed to avoid
	// queuing competing serial requests at startup.
	handler.PollStatusOnce(o.MQTT, o.Controller, newTopics, byte(o.Cfg.MQTT.QoS))
	handler.PollSettingsOnce(o.MQTT, o.Controller, newTopics, byte(o.Cfg.MQTT.QoS))
	// Firmware version is static; query once — the router publishes the
	// response retained on the version topic.
	handler.RequestVersionOnce(o.Controller)
	orchLog := logging.OriginLogger(origin.Orchestrator)
	orchLog.Debugw("start_poller", "interval", "1s")
	// Start a cancellable poller so it can be stopped during orchestrator.Stop.
	pollCtx, cancel := context.WithCancel(context.Background())
	o.pollerCancel = cancel
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-pollCtx.Done():
				orchLog.Debugw("poller_stopping")
				return
			case <-ticker.C:
				orchLog.Debugw("poller_tick")
				handler.PollStatusOnce(o.MQTT, o.Controller, newTopics, byte(o.Cfg.MQTT.QoS))
				handler.PollSettingsOnce(o.MQTT, o.Controller, newTopics, byte(o.Cfg.MQTT.QoS))
			}
		}
	}()

	// Handler registration/wiring is performed in `orchestrator` packages
	// (or explicitly by callers). The Factory only constructs core clients.

	return nil
}

// Stop shuts down clients and controller.
func (o *Orchestrator) Stop(ctx context.Context) error {
	var lastErr error
	// Cancel background poller if running
	if o.pollerCancel != nil {
		o.pollerCancel()
	}
	if o.MQTT != nil {
		// The MQTT last-will only fires on ungraceful disconnects, so a
		// clean shutdown must publish the retained "offline" itself.
		if o.topics.ControllerState != "" {
			if err := o.MQTT.PublishSync(o.topics.ControllerState, byte(o.Cfg.MQTT.QoS), true, []byte("offline")); err != nil {
				lastErr = err
			}
		}
		o.MQTT.Disconnect(250)
	}
	if o.Controller != nil {
		if err := o.Controller.Close(); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

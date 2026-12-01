package orchestrator

import (
	"strconv"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/discovery"
	fr "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/handler"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging/origin"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// RegisterRoutes registers the orchestrator's built-in diagnostic and
// message-type routes (settings, status, etc.). This centralizes
// routing wiring so the startup path is easier to read and maintain.
func RegisterRoutes(o *Orchestrator, tpcs topics.Topics) {
	// Register handler wiring (subscribe-level handlers) so all built-in
	// handler registrations are centralized in this file.
	qos := byte(o.Cfg.MQTT.QoS)
	handler.RegisterSettingsHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterTemperatureSourceHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterWaitModeHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterTemperatureSetpointHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterClimateHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterModeHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterPowerLevelHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterTemperatureHandler(o.MQTT, o.Controller, tpcs, qos)
	handler.RegisterDiagnosticsHandler(o.MQTT, o.Controller, tpcs, qos)

	// Store topics so setupRouter and handlers can use them when publishing.
	o.topics = tpcs

	// Build the unified static route table. Use matcher predicates so the
	// router can handle both message-type-based routes and sender-based
	// (diagnostic) routes uniformly.
	routes := []routeEntry{
		// Diagnostic frames: match by sender byte (header offset 1).
		// Never retained: this is an ephemeral 1 Hz stream, and a retained
		// frame would replay a stale value whenever the stream is off.
		{
			matcher: func(f *fr.Frame) bool { return f != nil && f.Sender == command.SenderDiagnostic },
			topic:   func(t topics.Topics) string { return t.DiagnosticsState },
			qos:     qos,
			retain:  false,
			origin:  origin.Diagnostics,
			handler: handler.HandleDiagnosticsFrame,
		},
		// Settings: match by message type - handler confirms pending
		{
			matcher: func(f *fr.Frame) bool { return f != nil && f.MsgType == command.MsgTypeSettings },
			topic:   func(t topics.Topics) string { return t.SettingsPowerLevelState },
			qos:     qos,
			retain:  true,
			origin:  origin.Settings,
			handler: handler.HandleSettingsFrame,
		},
		// Status: match by message type
		{
			matcher: func(f *fr.Frame) bool { return f != nil && f.MsgType == command.MsgTypeStatus },
			topic:   func(t topics.Topics) string { return t.StatusState },
			qos:     qos,
			retain:  false,
			origin:  origin.Status,
			handler: handler.HandleStatusFrame,
		},
		// Ventilation: match by message type - handler processes ventilation responses
		{
			matcher: func(f *fr.Frame) bool { return f != nil && f.MsgType == command.MsgTypeVentilationSet },
			topic:   func(t topics.Topics) string { return t.SettingsPowerLevelState },
			qos:     qos,
			retain:  true,
			origin:  origin.Ventilation,
			handler: handler.HandleVentilationFrame,
		},
		// Heating: match by message type - handler processes heating responses
		{
			matcher: func(f *fr.Frame) bool { return f != nil && f.MsgType == command.MsgTypeHeating },
			topic:   func(t topics.Topics) string { return t.SettingsPowerLevelState },
			qos:     qos,
			retain:  true,
			origin:  origin.Heating,
			handler: handler.HandleHeatingFrame,
		},

		// Version: firmware version response, published retained once
		{
			matcher: func(f *fr.Frame) bool {
				return f != nil && f.MsgType == command.MsgTypeVersion && f.Sender == command.SenderResponse
			},
			topic:  func(t topics.Topics) string { return t.HeaterVersion },
			qos:    qos,
			retain: true,
			origin: origin.Version,
			handler: func(t topics.Topics, frame []byte) (interface{}, error) {
				payload, err := handler.HandleVersionFrame(t, frame)
				// The heater's firmware/blackbox versions belong in its HA
				// device identity: republish the retained heater discovery
				// payload with the sw and hw fields filled in.
				if vp, ok := payload.(*command.VersionPayload); ok && vp != nil {
					discovery.PublishHeater(o.MQTT, o.Cfg, t, vp.Version, strconv.Itoa(vp.BlackboxVersion))
				}
				if payload == nil || err != nil {
					return payload, err
				}
				return handler.BuildDebugPayload(payload, nil, frame, nil), nil
			},
		},

		// Temperature: match by message type and require a response sender
		{
			matcher: func(f *fr.Frame) bool {
				return f != nil && f.MsgType == command.MsgTypeTemperature && f.Sender == command.SenderResponse
			},
			topic:   func(t topics.Topics) string { return t.TemperatureState },
			qos:     qos,
			retain:  true,
			origin:  origin.Status,
			handler: handler.HandleTemperatureFrame,
		},
	}

	o.registeredRouteEntries = routes
}

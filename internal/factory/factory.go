package factory

import (
	"fmt"
	"io"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/device"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/serial"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// MQTTFactory creates an MQTT client from the provided config.
// MQTTFactory creates an MQTT client from the provided config.
type MQTTFactory func(cfg config.Config) (mqtt.MQTTClient, error)

// SerialControllerFactory constructs higher-level SerialController instances.
type SerialControllerFactory func(cfg config.Config) (*serial.SerialController, error)

// Factory eagerly constructs clients at creation time. It holds ready-to-use
// instances of MQTT client and SerialController. The handler map may still
// be registered during startup.
type Factory struct {
	MqttClient       mqtt.MQTTClient
	SerialController *serial.SerialController
}

// NewFactory constructs a Factory by eagerly invoking the provided
// constructors with `cfg`. If the MQTT constructor succeeds but the serial
// constructor fails, the MQTT client will be disconnected to avoid leaking
// resources.
func NewFactory(cfg config.Config) (*Factory, error) {
	mqttClient, err := mqtt.NewClient(cfg.MQTT, topics.NewTopics(cfg.MQTT.TopicPrefix).ControllerState)
	if err != nil {
		return nil, fmt.Errorf("create mqtt client: %w", err)
	}
	// The factory is the composition root: in virtual mode the serial
	// controller is given a virtual device opener instead of the port.
	var opener serial.Opener
	if cfg.Device.IsVirtual() {
		model := cfg.Device.Model
		logging.C("factory").Infow("virtual_device_enabled", "model", model,
			"note", "device.mode=virtual; emulating heater without hardware")
		opener = func() (io.ReadWriteCloser, error) { return device.NewVirtualDevice(model) }
	}
	sc, err := serial.NewSerialController(cfg.Serial, opener)
	if err != nil {
		mqttClient.Disconnect(250)
		return nil, fmt.Errorf("create serial controller: %w", err)
	}

	return &Factory{
		MqttClient:       mqttClient,
		SerialController: sc,
	}, nil
}

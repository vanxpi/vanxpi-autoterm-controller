package mqtt

import (
	"fmt"
	"time"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// MQTTMessage is a simple transport for MQTT messages used by our handlers.
type MQTTMessage struct {
	Topic   string
	Payload []byte
}

// MQTTClient is the subset of MQTT functionality used by the controller.
type MQTTClient interface {
	Subscribe(topic string, qos byte, handler func(MQTTMessage)) error
	Publish(topic string, qos byte, retained bool, payload []byte) error
	// PublishSync blocks until the broker acknowledges the publish (or a
	// timeout elapses). Use it when a disconnect follows immediately —
	// the async Publish would race the connection teardown.
	PublishSync(topic string, qos byte, retained bool, payload []byte) error
	Unsubscribe(topics ...string) error
	Disconnect(quiesce uint)
}

type client struct {
	c paho.Client
}

// NewClient creates an MQTT client (adapter) implementing MQTTClient.
// availabilityTopic, when non-empty, carries the controller's availability:
// a retained "online" is published on every (re)connect and the broker
// publishes a retained "offline" last-will when the connection dies.
func NewClient(cfg config.MqttConfig, availabilityTopic string) (MQTTClient, error) {
	opts := paho.NewClientOptions()
	opts.AddBroker(cfg.Broker)
	opts.SetClientID(cfg.ClientID)
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	if availabilityTopic != "" {
		opts.SetWill(availabilityTopic, "offline", byte(cfg.QoS), true)
	}

	// Always log connect/disconnect events so operators can observe MQTT
	// connectivity even when not running in debug mode.
	opts.OnConnect = func(c paho.Client) {
		logging.C("mqtt").Infow("connected", "broker", cfg.Broker, "client_id", cfg.ClientID)
		if availabilityTopic != "" {
			c.Publish(availabilityTopic, byte(cfg.QoS), true, "online")
		}
	}
	opts.OnConnectionLost = func(c paho.Client, err error) {
		logging.C("mqtt").Errorw("connection_lost", "error", err)
	}

	c := paho.NewClient(opts)
	if token := c.Connect(); token.Wait() && token.Error() != nil {
		return nil, token.Error()
	}
	return &client{c: c}, nil
}

func (p *client) Subscribe(topic string, qos byte, handler func(MQTTMessage)) error {
	h := func(_ paho.Client, m paho.Message) {
		handler(MQTTMessage{Topic: m.Topic(), Payload: m.Payload()})
	}
	token := p.c.Subscribe(topic, qos, h)
	token.Wait()
	return token.Error()
}

func (p *client) Publish(topic string, qos byte, retained bool, payload []byte) error {
	// Publish asynchronously: start the publish and return immediately.
	// The underlying Paho token is waited on in a goroutine so the client
	// does not block callers; publish errors/timeouts are logged there.
	const publishTimeout = 5 * time.Second

	token := p.c.Publish(topic, qos, retained, payload)
	go func(tok paho.Token, topic string) {
		if tok.WaitTimeout(publishTimeout) {
			if err := tok.Error(); err != nil {
				logging.C("mqtt").Errorw("publish_error", "topic", topic, "error", err)
			} else {
				logging.C("mqtt").Debugw("publish_ok", "topic", topic)
			}
			return
		}
		logging.C("mqtt").Errorw("publish_timeout", "topic", topic)
	}(token, topic)
	return nil
}

func (p *client) PublishSync(topic string, qos byte, retained bool, payload []byte) error {
	const publishTimeout = 5 * time.Second
	token := p.c.Publish(topic, qos, retained, payload)
	if !token.WaitTimeout(publishTimeout) {
		return fmt.Errorf("publish to %s timed out", topic)
	}
	return token.Error()
}

func (p *client) Unsubscribe(topics ...string) error {
	token := p.c.Unsubscribe(topics...)
	token.Wait()
	return token.Error()
}

func (p *client) Disconnect(quiesce uint) { p.c.Disconnect(quiesce) }

// The controller requires a functioning MQTT client at startup; NewClient will
// return an error if the client cannot be created and the application will
// fail fast.

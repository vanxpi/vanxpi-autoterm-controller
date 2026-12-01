package handler

import (
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/logging"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
)

// subscribeLogged subscribes and logs the outcome. Subscription failures
// were previously discarded (`_ = client.Subscribe(...)`), which made a
// dead command topic indistinguishable from a working one.
func subscribeLogged(client mqtt.MQTTClient, topic string, qos byte, orig string, fn func(mqtt.MQTTMessage)) {
	if client == nil {
		return
	}
	log := logging.OriginLogger(orig)
	if err := client.Subscribe(topic, qos, fn); err != nil {
		log.Errorw("subscribe_error", "topic", topic, "error", err)
		return
	}
	log.Infow("subscribed", "topic", topic)
}

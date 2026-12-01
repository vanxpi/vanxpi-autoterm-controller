package orchestrator

import (
	"testing"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	framepkg "github.com/vanxpi/vanxpi-autoterm-controller/internal/frame"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

// fakeMQTTClient records the last Publish call for assertions.
type fakeMQTTClient struct {
	lastTopic   string
	lastPayload []byte
	lastQos     byte
	lastRetain  bool
}

func (f *fakeMQTTClient) Subscribe(topic string, qos byte, handler func(mqtt.MQTTMessage)) error {
	return nil
}
func (f *fakeMQTTClient) Publish(topic string, qos byte, retained bool, payload []byte) error {
	f.lastTopic = topic
	f.lastPayload = append([]byte(nil), payload...)
	f.lastQos = qos
	f.lastRetain = retained
	return nil
}
func (f *fakeMQTTClient) PublishSync(topic string, qos byte, retained bool, payload []byte) error {
	return f.Publish(topic, qos, retained, payload)
}
func (f *fakeMQTTClient) Unsubscribe(topics ...string) error { return nil }
func (f *fakeMQTTClient) Disconnect(quiesce uint)            {}

func TestRoutesInvokeHandlersAndPublish(t *testing.T) {
	o := &Orchestrator{}
	fake := &fakeMQTTClient{}
	o.MQTT = fake

	tpcs := topics.NewTopics("")

	// Register routes (this will populate o.registeredRouteEntries)
	RegisterRoutes(o, tpcs)

	// Find the route entries for status and settings and invoke them.
	var statusEntry, settingsEntry *routeEntry
	for i := range o.registeredRouteEntries {
		re := &o.registeredRouteEntries[i]
		probeStatus := framepkg.AppendCRC([]byte{command.Preamble, command.SenderResponse, 0x00, 0x00, command.MsgTypeStatus})
		if statusEntry == nil {
			if fr1, _ := framepkg.FrameFromRaw(probeStatus); fr1 != nil && re.matcher(fr1) {
				statusEntry = re
			}
		}
		probeSettings := framepkg.AppendCRC([]byte{command.Preamble, command.SenderResponse, 0x00, 0x00, command.MsgTypeSettings})
		if settingsEntry == nil {
			if fr2, _ := framepkg.FrameFromRaw(probeSettings); fr2 != nil && re.matcher(fr2) {
				settingsEntry = re
			}
		}
	}

	if statusEntry == nil {
		t.Fatalf("status route not registered")
	}
	// Call status handler
	frame := framepkg.AppendCRC([]byte{command.Preamble, command.SenderResponse, 0x00, 0x00, command.MsgTypeStatus})
	parsed, err := statusEntry.handler(tpcs, frame)
	if err != nil {
		t.Fatalf("status handler error: %v", err)
	}
	if parsed == nil {
		parsed = map[string]interface{}{}
	}
	// Router would publish the parsed payload; emulate that here.
	_ = mqtt.PublishMessage(o.MQTT, statusEntry.topic(tpcs), statusEntry.qos, statusEntry.retain, parsed, statusEntry.origin)
	// ensure publish happened
	if fake.lastTopic != tpcs.StatusState {
		t.Fatalf("expected publish to %s but got %s", tpcs.StatusState, fake.lastTopic)
	}

	if settingsEntry == nil {
		t.Fatalf("settings route not registered")
	}
	// Call settings handler
	frame2 := framepkg.AppendCRC([]byte{command.Preamble, command.SenderResponse, 0x00, 0x00, command.MsgTypeSettings})
	parsed2, err := settingsEntry.handler(tpcs, frame2)
	if err != nil {
		t.Fatalf("settings handler error: %v", err)
	}
	if parsed2 == nil {
		parsed2 = map[string]interface{}{}
	}
	_ = mqtt.PublishMessage(o.MQTT, settingsEntry.topic(tpcs), settingsEntry.qos, settingsEntry.retain, parsed2, settingsEntry.origin)
	if fake.lastTopic != tpcs.SettingsPowerLevelState {
		t.Fatalf("expected publish to %s but got %s", tpcs.SettingsPowerLevelState, fake.lastTopic)
	}
}

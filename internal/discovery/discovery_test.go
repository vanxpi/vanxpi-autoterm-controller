package discovery

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/vanxpi/vanxpi-autoterm-controller/internal/command"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/config"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/mqtt"
	"github.com/vanxpi/vanxpi-autoterm-controller/internal/topics"
)

func testConfig() config.Config {
	return config.Config{MQTT: config.MqttConfig{
		TopicPrefix: "autoterm",
		QoS:         2,
		HA:          config.HAConfig{Enabled: true, DiscoveryPrefix: "homeassistant"},
	}}
}

func TestTopic(t *testing.T) {
	if got := HeaterTopic(testConfig()); got != "homeassistant/device/autoterm/heater/config" {
		t.Fatalf("unexpected heater discovery topic %q", got)
	}
	if got := ControllerTopic(testConfig()); got != "homeassistant/device/autoterm/controller/config" {
		t.Fatalf("unexpected controller discovery topic %q", got)
	}
}

// checkComponents asserts the per-component invariants shared by both
// device payloads: platform present, unique unique_ids, pinned entity
// ids matching the platform, and wire marshalability.
func checkComponents(t *testing.T, payload map[string]interface{}) {
	t.Helper()
	for _, k := range []string{"dev", "o", "cmps"} {
		if _, ok := payload[k]; !ok {
			t.Fatalf("missing required root key %q", k)
		}
	}
	seen := map[string]bool{}
	for key, raw := range payload["cmps"].(map[string]interface{}) {
		c := raw.(map[string]interface{})
		if c["p"] == nil || c["p"] == "" {
			t.Errorf("component %q missing platform", key)
		}
		id, _ := c["unique_id"].(string)
		if id == "" {
			t.Errorf("component %q missing unique_id", key)
		}
		if seen[id] {
			t.Errorf("duplicate unique_id %q", id)
		}
		seen[id] = true
		// Entity ids must be pinned and match the component's platform,
		// so they never depend on the device name at creation time.
		eid, _ := c["default_entity_id"].(string)
		platform, _ := c["p"].(string)
		if !strings.HasPrefix(eid, platform+".") {
			t.Errorf("component %q default_entity_id %q does not match platform %q", key, eid, platform)
		}
	}
	if _, err := mqtt.MarshalMessage(payload); err != nil {
		t.Fatalf("marshal: %v", err)
	}
}

func TestBuildHeaterPayload(t *testing.T) {
	cfg := testConfig()
	tpcs := topics.NewTopics(cfg.MQTT.TopicPrefix)
	payload := BuildHeaterPayload(cfg, tpcs, "", "")
	checkComponents(t, payload)

	cmps := payload["cmps"].(map[string]interface{})
	if len(cmps) < 10 {
		t.Fatalf("expected at least 10 components, got %d", len(cmps))
	}
	// Controls belong to the controller (panel) payload, telemetry here.
	for _, moved := range []string{"climate", "operation", "power_level", "diagnostics_stream", "temperature_setpoint"} {
		if _, ok := cmps[moved]; ok {
			t.Errorf("component %q must live on the controller payload", moved)
		}
	}

	dev := payload["dev"].(map[string]interface{})
	if got := dev["ids"].([]string); got[0] != "autoterm_heater" {
		t.Fatalf("heater ids = %v", got)
	}
	if dev["via_device"] != "autoterm2mqtt" {
		t.Fatalf("via_device = %v", dev["via_device"])
	}
	if dev["mf"] != "Autoterm" {
		t.Fatalf("heater mf = %v", dev["mf"])
	}
	if _, ok := dev["sw"]; ok {
		t.Fatalf("heater sw must be omitted while firmware is unknown")
	}
	if payload["avty_t"] != tpcs.ControllerState {
		t.Fatalf("avty_t = %v", payload["avty_t"])
	}

	fw := BuildHeaterPayload(cfg, tpcs, "2.1.3.4", "3")["dev"].(map[string]interface{})
	if fw["sw"] != "2.1.3.4" {
		t.Fatalf("heater sw = %v", fw["sw"])
	}
	if fw["hw"] != "3" {
		t.Fatalf("heater hw = %v", fw["hw"])
	}
}

func TestBuildControllerPayload(t *testing.T) {
	cfg := testConfig()
	tpcs := topics.NewTopics(cfg.MQTT.TopicPrefix)
	payload := BuildControllerPayload(cfg, tpcs)
	checkComponents(t, payload)

	dev := payload["dev"].(map[string]interface{})
	if got := dev["ids"].([]string); got[0] != "autoterm2mqtt" {
		t.Fatalf("controller ids = %v", got)
	}
	if dev["mdl"] != "Virtual panel" {
		t.Fatalf("controller mdl = %v", dev["mdl"])
	}

	cmps := payload["cmps"].(map[string]interface{})
	// The panel holds the human controls plus panel-role inputs and
	// controller diagnostics.
	for _, key := range []string{"climate", "operation", "power_level", "diagnostics_stream", "temperature_setpoint", "temperature_source", "wait_mode", "panel_temperature", "controller_version", "controller_connection"} {
		if _, ok := cmps[key]; !ok {
			t.Errorf("controller payload missing component %q", key)
		}
	}
	conn := cmps["controller_connection"].(map[string]interface{})
	if conn["state_topic"] != tpcs.ControllerState {
		t.Fatalf("connection state_topic = %v", conn["state_topic"])
	}
	panelTemp := cmps["panel_temperature"].(map[string]interface{})
	if panelTemp["command_topic"] != tpcs.TemperatureSet {
		t.Fatalf("panel temperature command_topic = %v", panelTemp["command_topic"])
	}
	// Temperature-source options are model-scoped: the Air series is not
	// offered "internal" by the manufacturer's panels.
	src := cmps["temperature_source"].(map[string]interface{})
	if opts := src["options"].([]string); len(opts) != 3 || opts[0] != "panel" {
		t.Fatalf("air2d temperature source options = %v", opts)
	}
	// The connection sensor must stay readable while the controller is
	// offline: no payload-level availability, per-component avty_t on
	// everything except the connection sensor itself.
	if _, ok := payload["avty_t"]; ok {
		t.Fatalf("controller payload must not declare payload-level availability")
	}
	for key, raw := range cmps {
		avty, ok := raw.(map[string]interface{})["avty_t"]
		if key == "controller_connection" {
			if ok {
				t.Errorf("connection sensor must not bind availability")
			}
			continue
		}
		if avty != tpcs.ControllerState {
			t.Errorf("component %q avty_t = %v", key, avty)
		}
	}
}

// TestPrefixNamespacing guards the two-instance scenario: a second
// controller instance with its own topic prefix must produce distinct device
// identifiers and discovery topics.
func TestPrefixNamespacing(t *testing.T) {
	cfg := testConfig()
	cfg.MQTT.TopicPrefix = "autoterm2"
	tpcs := topics.NewTopics(cfg.MQTT.TopicPrefix)

	ctrl := BuildControllerPayload(cfg, tpcs)["dev"].(map[string]interface{})
	if got := ctrl["ids"].([]string); got[0] != "autoterm2mqtt_autoterm2" {
		t.Fatalf("namespaced controller ids = %v", got)
	}
	heater := BuildHeaterPayload(cfg, tpcs, "", "")["dev"].(map[string]interface{})
	if got := heater["ids"].([]string); got[0] != "autoterm2_heater" {
		t.Fatalf("namespaced heater ids = %v", got)
	}
	if heater["via_device"] != "autoterm2mqtt_autoterm2" {
		t.Fatalf("namespaced via_device = %v", heater["via_device"])
	}
	if got := ControllerTopic(cfg); got != "homeassistant/device/autoterm2/controller/config" {
		t.Fatalf("namespaced controller topic %q", got)
	}
}

// jsonKeys returns the top-level JSON keys a value marshals to.
func jsonKeys(t *testing.T, v interface{}) map[string]bool {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %T: %v", v, err)
	}
	m := map[string]interface{}{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal %T: %v", v, err)
	}
	keys := map[string]bool{}
	for k := range m {
		keys[k] = true
	}
	return keys
}

// TestValueTemplatesMatchPayloadFields guards the coupling between the
// discovery components' value_template field names and the JSON tags of
// the payload structs actually published on each state topic. A renamed
// tag would otherwise fail only inside Home Assistant.
func TestValueTemplatesMatchPayloadFields(t *testing.T) {
	cfg := testConfig()
	tpcs := topics.NewTopics(cfg.MQTT.TopicPrefix)

	fieldsByTopic := map[string]map[string]bool{
		tpcs.StatusState:             jsonKeys(t, command.StatusPayload{}),
		tpcs.DiagnosticsState:        jsonKeys(t, command.DiagnosticPayload{}),
		tpcs.SettingsPowerLevelState: jsonKeys(t, command.SettingsPayload{}),
		tpcs.HeaterVersion:           jsonKeys(t, command.VersionPayload{}),
		tpcs.TemperatureState:        jsonKeys(t, command.TemperaturePayload{}),
	}
	fieldRef := regexp.MustCompile(`value_json\.(\w+)`)

	// Check every template/topic pair on both payloads: value_template
	// reads from state_topic; any other *_template reads from the
	// matching *_topic (e.g. climate's current_temperature_template).
	for _, payload := range []map[string]interface{}{
		BuildHeaterPayload(cfg, tpcs, "", ""),
		BuildControllerPayload(cfg, tpcs),
	} {
		for key, raw := range payload["cmps"].(map[string]interface{}) {
			c := raw.(map[string]interface{})
			for field, v := range c {
				vt, ok := v.(string)
				if !ok || !strings.HasSuffix(field, "_template") {
					continue
				}
				topicField := strings.TrimSuffix(field, "_template") + "_topic"
				if field == "value_template" {
					topicField = "state_topic"
				}
				topic, _ := c[topicField].(string)
				known, guarded := fieldsByTopic[topic]
				if !guarded {
					continue
				}
				for _, m := range fieldRef.FindAllStringSubmatch(vt, -1) {
					if !known[m[1]] {
						t.Errorf("component %q %s references value_json.%s, not present in the payload published on %s", key, field, m[1], topic)
					}
				}
			}
		}
	}
}

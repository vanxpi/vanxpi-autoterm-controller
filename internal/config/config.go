package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config holds runtime configuration for the controller
type Config struct {
	// Nested MQTT configuration block.
	MQTT MqttConfig `mapstructure:"mqtt"`
	// Nested serial config (optional)
	Serial SerialConfig `mapstructure:"serial"`
	// Device selects the heater backend: real hardware or a virtual device.
	Device DeviceConfig `mapstructure:"device"`
	// Logging configuration
	Logging LoggingConfig `mapstructure:"log"`
}

// DeviceConfig selects which heater the controller talks to.
type DeviceConfig struct {
	// Mode is "hardware" (default, real serial port) or "virtual"
	// (in-process device simulator for development without HW).
	Mode string `mapstructure:"mode"`
	// Model names the heater model to emulate in virtual mode.
	// Currently supported: "air2d" (default).
	Model string `mapstructure:"model"`
}

// IsVirtual reports whether the controller should emulate the heater
// in-process instead of opening the serial port.
func (d DeviceConfig) IsVirtual() bool {
	return strings.EqualFold(d.Mode, "virtual")
}

// MqttConfig contains broker connection settings for MQTT.
type MqttConfig struct {
	Broker string `mapstructure:"broker"`
	// ClientID is always "vanxpi-autoterm-controller-<suffix>", derived
	// in Load; only the suffix is configurable so instance ids can never
	// drift from the naming convention.
	ClientID string `mapstructure:"-"`
	// ClientIDSuffix distinguishes instances (env MQTT_CLIENT_ID_SUFFIX,
	// e.g. "van", "01"). Defaults to the hostname so instances left on
	// defaults never collide on the broker.
	ClientIDSuffix string `mapstructure:"client_id_suffix"`
	TopicPrefix    string `mapstructure:"topic_prefix"`
	// QoS used for published messages (0,1,2)
	QoS int `mapstructure:"qos"`
	// HA controls Home Assistant MQTT autodiscovery.
	HA HAConfig `mapstructure:"ha"`
}

// HAConfig controls Home Assistant device discovery publishing.
type HAConfig struct {
	// Enabled toggles discovery; on by default.
	Enabled bool `mapstructure:"enabled"`
	// DiscoveryPrefix is HA's discovery prefix (default "homeassistant").
	DiscoveryPrefix string `mapstructure:"discovery_prefix"`
}

// SerialConfig represents serial-specific settings when provided as a nested block.
type SerialConfig struct {
	Port string `mapstructure:"port"`
	// Buffer size and read timeout are fixed in the serial controller
	// implementation and are not configurable.
}

// LoggingConfig controls structured logger behaviour.
type LoggingConfig struct {
	// Level is one of "debug", "info", "warn", "error".
	Level string `mapstructure:"level"`
	// Format is either "json" or "console".
	Format string `mapstructure:"format"`
}

// Load reads configuration from config.yml (if present) and environment variables.
// Env variables override file values. Supported env vars map to UPPER_SNAKE_CASE names:
// MQTT_BROKER, MQTT_CLIENT_ID_SUFFIX, SERIAL_PORT, DEVICE_MODE, DEVICE_MODEL
func Load() (Config, error) {
	v := viper.New()

	// defaults
	v.SetDefault("mqtt.broker", "tcp://localhost:1883")
	hostname, _ := os.Hostname()
	v.SetDefault("mqtt.client_id_suffix", hostname)
	v.SetDefault("mqtt.topic_prefix", "autoterm")
	v.SetDefault("mqtt.qos", 2)
	// HA autodiscovery: optional, enabled by default. Env overrides:
	// MQTT_HA_ENABLED, MQTT_HA_DISCOVERY_PREFIX.
	v.SetDefault("mqtt.ha.enabled", true)
	v.SetDefault("mqtt.ha.discovery_prefix", "homeassistant")
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "console")
	// Defaults register the keys so DEVICE_MODE / DEVICE_MODEL are
	// picked up from env.
	v.SetDefault("device.mode", "hardware")
	v.SetDefault("device.model", "air2d")
	// Registered for the same reason: without a default AutomaticEnv never
	// resolves the key and SERIAL_PORT is silently ignored, leaving the
	// port empty in hardware mode.
	v.SetDefault("serial.port", "")

	// config file (optional)
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("./config")
	v.AddConfigPath("/etc/vanxpi")

	// ENV
	// Allow environment variables like MQTT_BROKER and MQTT_CLIENT_ID
	// to map to nested keys like "mqtt.broker" by replacing dots with underscores.
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	_ = v.ReadInConfig() // ignore error if no config file

	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return Config{}, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Derive the client id from the fixed base and the instance suffix.
	c.MQTT.ClientID = "vanxpi-autoterm-controller"
	if s := strings.TrimSpace(c.MQTT.ClientIDSuffix); s != "" {
		c.MQTT.ClientID += "-" + s
	}

	// If DEBUG env var is set, override logging settings to be verbose
	// and human-friendly. Accept values "1" or "true" (case-insensitive).
	if d := os.Getenv("DEBUG"); d == "1" || strings.ToLower(d) == "true" {
		c.Logging.Level = "debug"
		c.Logging.Format = "console"
	}

	return c, nil
}

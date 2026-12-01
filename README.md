# vanxpi-autoterm-controller

Control an **Autoterm Air 2D** diesel heater over **MQTT**, with native **Home Assistant** integration.

The controller talks to the heater over its serial (UART) control line and takes over the role of the physical control panel: MQTT commands become heater protocol frames, and heater responses are published back as MQTT state. Home Assistant discovers it automatically as a thermostat plus telemetry sensors.

![Home Assistant dashboard built on the controller's entities: thermostat card, power level, heater status and telemetry](docs/images/home-assistant.jpg)

*A Home Assistant dashboard using the controller's entities — see [docs/home-assistant.md](docs/home-assistant.md) for a ready-to-paste view and automations.*

## Features

- Start/stop heating and ventilation, set power level (0–9), temperature setpoint, regulation source (panel / external sensor / manual power) and "ventilation on standby"
- Feed the panel temperature from any sensor (e.g. a Home Assistant sensor) for room regulation
- Status published every second: operating state, temperatures, battery voltage, fan RPM, fuel pump frequency, fault codes with descriptions
- Optional 1 Hz diagnostic stream; heater firmware/blackbox version
- Home Assistant MQTT discovery: a climate entity (`off` / `heat` / `fan_only`) plus controls and sensors, grouped into a controller and a heater device
- Plain MQTT topic interface for other consumers (Node-RED, scripts)
- Several heaters: one instance per heater, separated by topic prefix
- Built-in virtual heater for trying it out without hardware
- Single static binary; multi-arch container image (amd64, arm64)

## Hardware

You need a host (e.g. a Raspberry Pi) with a serial connection to the heater's control-panel line: 9600 baud, 8N1, typically via a USB-UART adapter. The controller replaces the control panel on that line — do not run it in parallel with a physical panel.

> **Status:** the protocol implementation is complete for the commands above, but several details are still being verified against real hardware. Use at your own risk; a diesel heater is a combustion appliance.

## Quick start

### Container

```bash
docker run -d --name autoterm-controller --restart unless-stopped \
  --device /dev/ttyUSB0 \
  -e MQTT_BROKER=tcp://<broker-host>:1883 \
  -e SERIAL_PORT=/dev/ttyUSB0 \
  ghcr.io/vanxpi/vanxpi-autoterm-controller:latest
```

Pin a release instead of `latest` for stable setups, e.g. `:0.1`.

### Binary

Download the binary for your platform from [Releases](https://github.com/vanxpi/vanxpi-autoterm-controller/releases), then:

```bash
MQTT_BROKER=tcp://<broker-host>:1883 SERIAL_PORT=/dev/ttyUSB0 ./vanxpi-autoterm-controller
```

### Try it without a heater

```bash
docker run --rm -e MQTT_BROKER=tcp://<broker-host>:1883 -e DEVICE_MODE=virtual \
  ghcr.io/vanxpi/vanxpi-autoterm-controller:latest
```

The virtual heater answers every command like the real device and simulates a heat-up/cool-down cycle. See [docs/development.md](docs/development.md) for a self-contained local stack with its own broker.

## Configuration

Configure with environment variables, or a `config.yml` (searched in `.`, `./config`, `/etc/vanxpi`; see [config.example.yml](config.example.yml)). Environment variables override the file.

| Variable | Default | Description |
|---|---|---|
| `MQTT_BROKER` | `tcp://localhost:1883` | Broker URL |
| `MQTT_TOPIC_PREFIX` | `autoterm` | Root of all topics; use a distinct prefix per heater |
| `MQTT_CLIENT_ID_SUFFIX` | hostname | Client id is `vanxpi-autoterm-controller-<suffix>` |
| `MQTT_QOS` | `2` | QoS for published messages |
| `MQTT_HA_ENABLED` | `true` | Publish Home Assistant discovery |
| `MQTT_HA_DISCOVERY_PREFIX` | `homeassistant` | Home Assistant discovery prefix |
| `SERIAL_PORT` | — | Serial device of the heater line (required for hardware mode) |
| `DEVICE_MODE` | `hardware` | `hardware` or `virtual` |
| `DEVICE_MODEL` | `air2d` | Heater model |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `console` | `console` or `json` |
| `DEBUG` | — | `1` = debug logging, raw frame hex in state payloads |

## Usage

### Home Assistant

With MQTT discovery enabled (the default) the controller appears in Home Assistant as two devices:

- **Autoterm2MQTT Controller** — the virtual control panel: thermostat card, operation, power level, temperature source, "Ventilation on standby", panel temperature, diagnostics toggle, connection state
- **Autoterm Air 2D** — heater telemetry: status, temperatures, voltage, fan, fuel pump, errors, firmware

To regulate on a room sensor of your choice, set the temperature source to `panel` and push that sensor's value into the "Panel temperature" entity. [docs/home-assistant.md](docs/home-assistant.md) has the entity list, a dashboard view to paste, and automations for this, including a safety stop when the sensor goes silent.

### MQTT

Full topic contract: [docs/topics.md](docs/topics.md). Example — ventilate at power level 2, then stop:

```bash
mosquitto_pub -t autoterm/controller/operation/set -m '{"operation": "ventilation"}'
mosquitto_pub -t autoterm/controller/settings/power_level/set -m '2'
mosquitto_pub -t autoterm/controller/operation/set -m '{}'
```

`operation/set` only selects the operation; the heater starts when a power level is sent. Level `0` is the lowest power, not off.

## Documentation

- [docs/home-assistant.md](docs/home-assistant.md) — entities, dashboard example, automations
- [docs/topics.md](docs/topics.md) — MQTT topics and payloads
- [docs/protocol.md](docs/protocol.md) — serial protocol: framing, message list, per-command details, fault codes
- [docs/development.md](docs/development.md) — building, testing, virtual heater, releasing
- [ROADMAP.md](ROADMAP.md) — planned features

## License

[MIT](LICENSE). Not affiliated with or endorsed by Autoterm.

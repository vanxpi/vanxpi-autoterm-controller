# Development

## Build and test

Requires Go (version in `go.mod`).

```bash
make build      # bin/vanxpi-autoterm-controller, version stamped from git describe
make run        # build + run with DEBUG=1 (default target)
make test       # go test ./...
go test ./internal/frame -run TestName   # single test
```

Tests need no hardware. For a local run, copy `config.example.yml` to `config.yml` (gitignored) or use environment variables.

## Virtual heater

`DEVICE_MODE=virtual` replaces the serial port with an in-process emulation of the heater selected by `DEVICE_MODEL` (currently `air2d`). Everything else — frame codec, routing, handlers, polling, MQTT, Home Assistant discovery — runs unchanged, so the virtual heater exercises the full controller.

It answers status, settings, heating, ventilation, temperature and version requests with CRC-valid frames, runs a small state machine (off → starting → heating → cooling, plus ventilation) with drifting temperatures and fan RPM, and streams diagnostic frames once per second.

### Local stack

`docker compose up --build` starts a Mosquitto broker and the controller with the virtual heater:

- MQTT: `localhost:1883`
- MQTT over WebSockets (browser frontends): `localhost:9001`

To run against an existing broker instead:

```bash
docker build -t vanxpi-autoterm-controller .
docker run --rm -e MQTT_BROKER=tcp://<broker-host>:1883 -e DEVICE_MODE=virtual vanxpi-autoterm-controller
```

Or without Docker:

```bash
DEVICE_MODE=virtual MQTT_BROKER=tcp://<broker-host>:1883 make run
```

Two instances with the same topic prefix both react to the same `set` topics — stop one before starting another against the same broker.

### Exercising it

```bash
mosquitto_sub -h localhost -t 'autoterm/#' -v &

mosquitto_pub -h localhost -t autoterm/controller/operation/set -m '{"operation": "heating"}'
mosquitto_pub -h localhost -t autoterm/controller/settings/power_level/set -m '3'   # starts
mosquitto_pub -h localhost -t autoterm/controller/operation/set -m '{}'             # stops
```

`operation/set` with `heating`/`ventilation` only stores the desired operation; the device command is sent on the next `settings/power_level/set`. Off is sent immediately.

## Testing on real hardware

With `DEBUG=1` every frame-backed state payload carries the raw request/response hex. Toggling ventilation is a quick check of diagnostic parsing: `status_code_minor` goes 1 → 2, `last_status_change_s` resets, `rpm_actual` shifts.

```bash
make run 2>&1 | grep -E "rpm_set|rpm_actual|status_code_minor|last_status_change_s"
```

Still to be verified against real hardware:

- Start-heater (0x01) mode byte: implemented as sensor selection — 1–3 = regulate to setpoint using the internal/panel/external sensor, 4 = manual power. The exact regulation behavior in modes 1–3 (throttling vs. on/off cycling) is unconfirmed.
- Status code `1.x`: currently described as "starting"; may instead mean 1.0 = flame sensor cooling, 1.1 = ventilation.
- Status payload bytes 11/12 (fan RPM ×60) and 14 (fuel pump Hz ÷100) are parsed but unverified.

`cmd/debug_frames.py` sends a single raw frame to the port and dumps the responses — useful for protocol experiments without the Go application.

## Architecture

```
MQTT set topic → handler (internal/handler) → frame (internal/command) → serial worker → heater
heater → serial reader → frame parser (internal/frame) → router (internal/orchestrator) → parser → MQTT state topic
```

- `internal/topics` — all topic strings
- `internal/command` — protocol constants (`catalog.go`), request builders
- `internal/handler` — MQTT subscriptions, command handling, response parsers (`parser/`), climate adapter (`climate.go`)
- `internal/orchestrator` — startup, route table and handler registration (`registry.go`), 1 s status/settings poll
- `internal/serial` — port access serialized through a single worker goroutine
- `internal/device` — virtual heater models
- `internal/discovery` — Home Assistant discovery payloads

Adding a message type usually touches `command/catalog.go`, `topics/topics.go`, a handler in `internal/handler`, and `orchestrator/registry.go`.

## Releasing

Every push to `main` runs the tests and publishes `ghcr.io/vanxpi/vanxpi-autoterm-controller:latest` (amd64 + arm64).

A release is a semver tag:

```bash
git tag v0.2.0
git push origin v0.2.0
```

The `publish` workflow then:

1. runs the tests,
2. pushes the image as `:0.2.0`, `:0.2` and `:sha-<commit>`,
3. creates a GitHub Release with generated notes and static binaries for linux amd64, arm64 and armv7 plus `SHA256SUMS`.

Tags with a pre-release suffix (`v0.2.0-rc.1`) produce a pre-release and do not move the `:X.Y` image tag.

# CLAUDE.md

Guidance for Claude Code when working in this repository.

A Go controller that connects MQTT to the serial (UART) protocol of an Autoterm Air 2D diesel heater. It replaces the physical control panel on the heater's serial line.

## Where things are documented

- `README.md` — what it does, how to run it, configuration (users)
- `docs/development.md` — build, test, virtual heater, local stack, architecture, releasing
- `docs/topics.md` — MQTT topic contract
- `docs/protocol.md` + `docs/commands/*.md` — serial protocol, per-message payloads, fault codes
- `ROADMAP.md` — planned features

Keep these current when behavior changes. Don't repeat their content here.

## Commands

```bash
make test                                # go test ./... (no hardware needed)
make build                               # bin/vanxpi-autoterm-controller
DEVICE_MODE=virtual make run             # full controller against the emulated heater
go test ./internal/frame -run TestName   # single test
```

## Gotchas

- `controller/operation/set` with `heating`/`ventilation` only stores the desired operation; the device command goes out on the next `controller/settings/power_level/set`. Off (`{}` or `{"operation":"off"}`) sends `0x03` immediately.
- Power level `0` is the lowest speed, never off. The stored operation starts as `off` at controller start, so `power_level/set` alone can never start the heater.
- The `0x01` start command is built only by `handler.HeatingStartFromSettings`, for both the native and the climate path. Its payload mirrors the settings payload: mode = temperature source (or the explicit `mode` from `operation/set`), setpoint, ventilation = `wait_mode`.
- The temperature source decides what the heater regulates by. The heater switches the source in hardware; the controller only sends the selection and mirrors that source's reading. Never invent fallback chains between sensors.
- The MQTT client id is always `vanxpi-autoterm-controller-<suffix>`; only the suffix is configurable (`MQTT_CLIENT_ID_SUFFIX`, default hostname). Duplicate ids make brokers kick both clients in a loop.
- Two MQTT interfaces on purpose: native `<prefix>/controller/...` topics (JSON, stable semantics for Node-RED and scripts) and `<prefix>/controller/climate/...` (plain scalars in Home Assistant vocabulary, served by the climate adapter). Don't merge them.
- Home Assistant discovery (`internal/discovery`): every component needs `p` (platform) and `unique_id`. Removing a component orphans its entity in HA until the retained device config is republished.
- Frame-backed state payloads carry a `debug` block (raw request/response hex) only when `DEBUG=1`; computed values (operation, climate scalars) never do.
- All serial port access goes through the single worker in `internal/serial/worker.go`; `SerialController.Execute` is fire-and-forget. Handlers wait for confirmation via `internal/handler/pending.go`.

## Conventions

- Construction of clients, controllers and handlers goes through `internal/factory`.
- Topic strings live only in `internal/topics`; protocol constants in `internal/command/catalog.go`.
- New heater models are registered in the `models` map in `internal/device/virtual_air2d.go`. Name things after the model (`VirtualAir2D`), not generically.
- Use the protocol's own terms: internal sensor, external sensor, panel. The controller is universal, so no vehicle-specific words.
- State protocol facts neutrally; mark unconfirmed ones "not yet verified against hardware". No attributions to third-party sources in code or prose; bare links in `docs/protocol.md` are fine.
- Releases: push a `vX.Y.Z` tag; CI builds images, binaries and the GitHub Release.

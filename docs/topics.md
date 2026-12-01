# MQTT topics

The topic tree splits by device role, mirroring the Home Assistant device model. The controller plays the Autoterm control panel's role on the serial bus, so `<prefix>/controller/...` carries every command a human or HA issues — and the echoed `.../state` acks of those commands. `<prefix>/heater/...` carries what the heater emits on its own.

```
<prefix>/
├── controller/                          ← the virtual panel
│   ├── state                            online|offline (retained)
│   ├── version                          controller build version (retained)
│   ├── climate/                         Home Assistant thermostat interface
│   │   ├── mode/set|state               off | heat | fan_only
│   │   ├── target_temperature/set|state °C
│   │   ├── current_temperature/state    °C
│   │   └── action/state                 off | heating | fan | idle
│   ├── operation/set|state              {"operation": ...}
│   ├── settings/
│   │   ├── power_level/set|state
│   │   ├── temperature_setpoint/set|state
│   │   ├── temperature_source/set|state
│   │   └── wait_mode/set|state
│   ├── temperature/set|state            panel temperature
│   └── diagnostics/set                  heater diagnostic stream toggle
└── heater/                              ← heater telemetry
    ├── status/state                     1 s status poll JSON
    ├── diagnostics/state                1 Hz diagnostic frame JSON
    └── version                          firmware/blackbox versions (retained)
```

The default `<prefix>` is `autoterm` (`mqtt.topic_prefix`).

## Controller

`<prefix>/controller/state` - Controller availability, plain scalar `online` | `offline` (retained). Published `online` on every (re)connect; the broker publishes `offline` via MQTT last-will when the controller dies. Home Assistant discovery binds entity availability and the controller's Connection sensor to this topic.

`<prefix>/controller/version` - Controller build version, plain scalar (retained; published once at startup).

### Operation

`<prefix>/controller/operation/set` - Select the desired operation; JSON payload:

```json
{"operation": "heating", "mode": 2}
```

- `operation`: `off` | `heating` | `ventilation`. An empty object `{}` (or `"off"`) sends the shutdown command immediately.
- `mode` (optional, heating): the heater control mode, sharing the temperature-source vocabulary — `1` = regulate to setpoint by heater internal sensor, `2` = by panel sensor, `3` = by external air sensor, `4` = manual power (runs at the set power level). Without `mode`, the heater's temperature-source setting decides. The mode applies until the next `operation/set`.

Selecting `heating`/`ventilation` only stores the desired mode; the device command is sent on the next `settings/power_level/set` (level 0 = lowest speed, not off). The stored operation starts as `off` when the controller starts, so a power level alone never starts the heater; select an operation first.

`<prefix>/controller/operation/state` - Current operation (retained, JSON `{"operation": ...}`).

### Settings

All setters perform a read-modify-write of the full settings payload, so unrelated fields keep their values.

`<prefix>/controller/settings/power_level/set` - Plain integer 0-9 (0 = minimum power, never off).
`<prefix>/controller/settings/power_level/state` - Full settings JSON (retained):

```json
{
    "use_work_time": 255,
    "work_time": 255,
    "temperature_source": 2,
    "temperature_setpoint": 16,
    "wait_mode": 1,
    "power_level": 3
}
```

`<prefix>/controller/settings/temperature_setpoint/set` - Plain integer °C. When the controlling sensor reaches the setpoint the heater switches to standby; it resumes when the temperature drops about 5 °C below the setpoint.
`<prefix>/controller/settings/temperature_setpoint/state` - Full settings JSON (retained).

`<prefix>/controller/settings/temperature_source/set` - Regulation source, word or protocol value: `internal` (1), `panel` (2, default), `external` (3), `manual` (4 — no automatic temperature control).
`<prefix>/controller/settings/temperature_source/state` - Current source as a plain word (retained). Note: manufacturer panels do not offer `internal` for the Air series.

`<prefix>/controller/settings/wait_mode/set` - "Ventilation on standby", plain `on` | `off`: whether the blower keeps running in ventilation mode while the heater is in standby.
`<prefix>/controller/settings/wait_mode/state` - Plain `on` | `off` (retained).

### Panel temperature

`<prefix>/controller/temperature/set` - Plain integer °C. The panel's own sensor role: the temperature the heater regulates by when the source is `panel`. Pipe any external reading in here.
`<prefix>/controller/temperature/state` - The heater's ack of the fed value (retained):

```json
{"temperature_c": 21}
```

### Diagnostics toggle

`<prefix>/controller/diagnostics/set` - Plain `on` | `off`; toggles the heater's 1 Hz diagnostic frame stream (on by default for the virtual device).

### Climate (Home Assistant interface)

A second, HA-oriented interface served by the climate adapter. All payloads are plain scalars (no JSON), matching Home Assistant's MQTT climate vocabulary. State topics are derived from the native state topics, so both interfaces stay in sync regardless of which one drives the device.

`<prefix>/controller/climate/mode/set` - `off` | `heat` | `fan_only`. Unlike `operation/set`, selecting a mode acts on the device immediately (start/stop), seeding mode/setpoint/power from the last known settings.
`<prefix>/controller/climate/mode/state` - Current mode (retained)
`<prefix>/controller/climate/target_temperature/set` - Target temperature in °C (plain number; shares the read-modify-write path with `settings/temperature_setpoint/set`)
`<prefix>/controller/climate/target_temperature/state` - Current target temperature (retained)
`<prefix>/controller/climate/current_temperature/state` - Current temperature: the reading of the selected temperature source (internal sensor, panel, or external sensor). The heater switches the regulation source at hardware level — the controller only sends the selection and mirrors the matching reading here. Manual mode regulates nothing, so the retained value is cleared and the topic reads empty (unknown in HA).
`<prefix>/controller/climate/action/state` - `off` | `heating` | `fan` | `idle`

## Heater

`<prefix>/heater/status/state` - Status JSON, refreshed by the 1 s poll: temperatures, RPM, battery voltage, fuel pump frequency, status/error descriptions.

`<prefix>/heater/diagnostics/state` - Diagnostic frame JSON (1 Hz while the stream is enabled; **not retained**). Diagnostics is just diagnostics: an ephemeral debug stream, distinct from `status/state` even where fields overlap, and never an input to any control logic. Not retaining it is what keeps a stale frame from being replayed after the stream is switched off; the controller additionally clears any previously retained frame at startup. Sensors reading this topic (and `status/state`) carry `expire_after` in the discovery payload, so silence turns them "unavailable" instead of freezing the last value.

`<prefix>/heater/version` - Heater firmware and blackbox versions (retained; queried once at startup):

```json
{
    "version": "2.6.1.0",
    "blackbox_version": 3
}
```

Home Assistant shows these as the heater device's firmware (`version`) and hardware (`blackbox_version`).

## Running two heaters

The Autoterm UART protocol is point-to-point, so each heater needs its own serial port and its own controller instance. Run a second instance with a distinct `MQTT_TOPIC_PREFIX` (e.g. `autoterm2`), `SERIAL_PORT`, and `MQTT_CLIENT_ID_SUFFIX`. The client id is always `vanxpi-autoterm-controller-<suffix>`; any suffix that keeps instances apart works (`01`/`02`, `first`/`second`, …), and the default suffix is the hostname, so only deliberately shared suffixes can collide (brokers disconnect duplicate client ids). Every topic, discovery topic, entity id, and HA device identifier derives from the prefix, so each instance appears in Home Assistant as its own controller + heater device pair.

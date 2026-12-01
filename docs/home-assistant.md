# Home Assistant

With MQTT discovery enabled (the default) the controller creates two devices in Home Assistant. Entity ids are pinned and derive from the topic prefix — with the default prefix `autoterm`:

| Entity | What it is |
|---|---|
| `climate.autoterm_heater` | Thermostat: `off` / `heat` / `fan_only`, target temperature |
| `select.autoterm_temperature_source` | What the heater regulates by: `panel`, `external`, `manual` (fixed power) |
| `number.autoterm_power_level` | Power level 0–9 (0 = lowest, never off) |
| `number.autoterm_panel_temperature` | The panel's temperature reading — feed your room sensor here (-20…50 °C) |
| `switch.autoterm_wait_mode` | Ventilation on standby |
| `switch.autoterm_diagnostics_stream` | 1 Hz diagnostic stream |
| `binary_sensor.autoterm_controller_connection` | Controller online |
| `sensor.autoterm_status_description` | Heater status (`off`, `starting`, `heating`, …) |
| `sensor.autoterm_error`, `sensor.autoterm_error_description` | Fault code (`0` = none) and its description |
| `sensor.autoterm_rpm_actual`, `sensor.autoterm_rpm_set` | Fan speed, actual and setpoint |
| `sensor.autoterm_fuel_pump_hz` | Fuel pump frequency |
| `sensor.autoterm_flame_temperature_c` | Flame temperature |
| `sensor.autoterm_internal_sensor_temperature_c` | Heater's built-in sensor (at the air intake) |
| `sensor.autoterm_external_sensor_temperature_c` | Optional external sensor |
| `sensor.autoterm_battery_voltage` | Supply voltage |

With a different `MQTT_TOPIC_PREFIX`, replace `autoterm` accordingly.

## Regulating on your own room sensor

The heater's built-in sensor sits at its air intake, which rarely reflects the room. Set the temperature source to `panel` and send a room temperature to `number.autoterm_panel_temperature` — the heater then regulates on that reading, exactly as with the original control panel's sensor.

The automation below forwards a sensor every 30 seconds. Replace `sensor.room_temperature` with yours. It forwards **fresh readings only**: a sensor that stops reporting (flat battery, out of range) keeps its last value in Home Assistant, and regulating on a stale low reading would keep the heater running indefinitely.

```yaml
- id: autoterm_panel_temperature
  alias: Autoterm — send the room temperature as the panel reading
  mode: single
  max_exceeded: silent
  triggers:
    - trigger: time_pattern
      seconds: "/30"
  conditions:
    - condition: template
      value_template: >-
        {% set s = states.sensor.room_temperature %}
        {{ s is not none and s.state | is_number
           and (now() - s.last_reported).total_seconds() < 120 }}
  actions:
    - action: number.set_value
      target:
        entity_id: number.autoterm_panel_temperature
      data:
        value: "{{ [[states('sensor.room_temperature') | float | round | int, -20] | max, 50] | min }}"
```

Pair it with a safety stop: when heating and the room reading has been missing for 5 minutes, switch the heater off and say why. It deliberately does not restart on its own.

```yaml
- id: autoterm_off_when_room_temperature_stale
  alias: Autoterm — off when the room temperature goes stale
  mode: single
  triggers:
    - trigger: time_pattern
      minutes: "/1"
  conditions:
    - condition: state
      entity_id: climate.autoterm_heater
      state: heat
    - condition: state
      entity_id: select.autoterm_temperature_source
      state: panel
    - condition: template
      value_template: >-
        {% set s = states.sensor.room_temperature %}
        {{ s is none or not s.state | is_number
           or (now() - s.last_reported).total_seconds() > 300 }}
  actions:
    - action: climate.set_hvac_mode
      target:
        entity_id: climate.autoterm_heater
      data:
        hvac_mode: "off"
    - action: persistent_notification.create
      data:
        notification_id: autoterm_stale_room_temperature
        title: Heater switched off
        message: >-
          No fresh room temperature for 5 minutes, so the heater was switched
          off rather than regulate on a stale reading.
```

## Other useful automations

**Thermostat follows a fault.** If a start fails, the heater stops on its own but the thermostat still shows Heat. This sets it to Off when the status drops to `off` *with* a fault code. A stop without a fault is left alone, since it may be the heater's own standby at the setpoint.

```yaml
- id: autoterm_off_on_fault
  alias: Autoterm — set the thermostat to Off when the heater stops on a fault
  mode: single
  triggers:
    - trigger: state
      entity_id: sensor.autoterm_status_description
      to: "off"
      not_from: [unknown, unavailable]
  conditions:
    - condition: state
      entity_id: climate.autoterm_heater
      state: [heat, fan_only]
  actions:
    # Status and error arrive together but update one after the other.
    - wait_template: "{{ states('sensor.autoterm_error') not in ['0', 'unknown', 'unavailable'] }}"
      timeout: "00:00:05"
      continue_on_timeout: false
    - action: climate.set_hvac_mode
      target:
        entity_id: climate.autoterm_heater
      data:
        hvac_mode: "off"
```

**Keep the diagnostics stream on across restarts.** The heater forgets the diagnostics stream whenever the controller restarts, while the switch in Home Assistant still shows on. This re-sends it when the controller comes back (see [ROADMAP.md](../ROADMAP.md)).

```yaml
- id: autoterm_diagnostics_stream_reassert
  alias: Autoterm — re-enable the diagnostics stream after a controller restart
  mode: single
  triggers:
    - trigger: state
      entity_id: binary_sensor.autoterm_controller_connection
      to: "on"
  conditions:
    - condition: state
      entity_id: switch.autoterm_diagnostics_stream
      state: "on"
  actions:
    - action: switch.turn_on
      target:
        entity_id: switch.autoterm_diagnostics_stream
```

## Dashboard example

A heater view built from Home Assistant's own cards — a thermostat dial, the regulation controls and the readings — similar to the screenshot in the README. Add it as a new view in a dashboard's raw configuration editor.

```yaml
title: Heating
path: heating
icon: mdi:heat-wave
type: sections
max_columns: 3
sections:
  - type: grid
    cards:
      - type: heading
        heading: Heater
        icon: mdi:fire
      - type: thermostat
        entity: climate.autoterm_heater
        name: Heater
        features:
          - type: climate-hvac-modes
            hvac_modes: ["off", fan_only, heat]
        grid_options:
          columns: full
          rows: 7

  - type: grid
    cards:
      - type: heading
        heading: Control
        icon: mdi:tune-variant
      # Regulate on the panel reading (your room sensor) or run at a fixed power.
      - type: tile
        entity: select.autoterm_temperature_source
        name: Regulation
        features:
          - type: select-options
        grid_options:
          columns: full
      - type: tile
        entity: number.autoterm_power_level
        name: Power level
        features:
          - type: numeric-input
            style: slider
        grid_options:
          columns: full

      - type: heading
        heading: Info
        icon: mdi:list-status
      - type: tile
        entity: sensor.autoterm_status_description
        name: Status
        icon: mdi:fire
        grid_options:
          columns: 6
      - type: tile
        entity: sensor.autoterm_rpm_actual
        name: Fan
        icon: mdi:fan
        grid_options:
          columns: 6
      - type: tile
        entity: sensor.autoterm_fuel_pump_hz
        name: Fuel pump
        icon: mdi:pump
        grid_options:
          columns: 6
      - type: tile
        entity: sensor.autoterm_flame_temperature_c
        name: Flame
        icon: mdi:fire
        grid_options:
          columns: 6
      - type: tile
        entity: sensor.autoterm_internal_sensor_temperature_c
        name: Intake
        icon: mdi:home-thermometer
        grid_options:
          columns: 6
      - type: tile
        entity: sensor.autoterm_battery_voltage
        name: Voltage
        icon: mdi:car-battery
        grid_options:
          columns: 6
      - type: tile
        entity: sensor.autoterm_error_description
        name: Error
        icon: mdi:alert-circle-outline
        grid_options:
          columns: full
```

Tips:

- Colouring tiles by state (e.g. the Status tile orange while heating, grey when off) works by repeating a tile with different `color:` values and a `visibility:` condition on `climate.autoterm_heater` for each.
- The power level never starts the heater by itself: start and stop with the thermostat. While heating or ventilating, moving the slider applies the new level immediately. In `panel` regulation the heater adjusts its own output while heating; the level matters most for ventilation and `manual`.
- After a controller restart the slider does nothing until a mode is chosen on the thermostat again, even if the heater is still running.

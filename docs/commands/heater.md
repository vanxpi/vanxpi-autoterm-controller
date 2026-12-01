# Heater Control

When in `heating` operational mode, the mode byte selects how the heater regulates output. Modes 1-3 regulate toward the temperature setpoint using the named sensor — mirroring the settings payload's temperature-source values — and mode 4 disables regulation entirely.

## Heating Operation Modes

| Mode | Code | Name | Description |
|------|------|------|-------------|
| 1 | `0x01` | By heater sensor | Regulate to setpoint using the heater's internal temperature sensor |
| 2 | `0x02` | By panel sensor | Regulate to setpoint using the panel/controller temperature sensor |
| 3 | `0x03` | By external sensor | Regulate to setpoint using the external air temperature sensor |
| 4 | `0x04` | Manual power | No temperature regulation; heater runs constantly at the set power level (setpoint unused) |

**Note (unverified on hardware):** the exact regulation behavior in modes 1-3 (power throttling vs. on/off cycling, and the role of the ventilation flag in shoulder periods) still needs confirmation against a real heater.

## Serial Protocol

### Start Heater Command

The heater start command (message type `0x01`) carries all run parameters; the heater echoes it back as confirmation. Panels have been observed sending it twice in short succession:

```
C >> H  aa 03 06 00 01 | ff ff [MD] [TS] [VT] [PL] | [CRC]
H >> C  aa 04 06 00 01 | ff ff [MD] [TS] [VT] [PL] | [CRC]
C >> H  aa 03 06 00 01 | ff ff [MD] [TS] [VT] [PL] | [CRC]
H >> C  aa 04 06 00 01 | ff ff [MD] [TS] [VT] [PL] | [CRC]
```

#### Payload Structure

| Bytes | Field | Type | Description |
|-------|-------|------|-------------|
| 0-1 | Preamble | `FF FF` | Fixed preamble |
| 2 | Mode | numeric | Control mode (1-4) |
| 3 | Temperature | `int8` | Setpoint in °C (-40 to 127) |
| 4 | Ventilation | numeric | 1=On, 2=Off |
| 5 | Power Level | numeric | 0-9 (0 = lowest) |

#### Example: Heater temperature control at 50°C, ventilation on, power level 3

```
C >> aa 03 06 00 01 | ff ff 01 32 01 03 | crc
H >> aa 04 06 00 01 | ff ff 01 32 01 03 | crc
```

- `01` = By Heater Temperature mode
- `32` = 50°C (0x32 in hex)
- `01` = Ventilation On
- `03` = Power level 3

## MQTT Interface

The start command is not exposed as a topic of its own. It is assembled from the controller's stored state and sent when a power level arrives (full contract in [topics.md](../topics.md)):

1. Select the operation:
   ```bash
   mosquitto_pub -t autoterm/controller/operation/set -m '{"operation": "heating"}'
   ```
   This only stores the desired operation; nothing is sent yet.
2. Send a power level — this sends the 0x01 start command:
   ```bash
   mosquitto_pub -t autoterm/controller/settings/power_level/set -m '3'
   ```
   Level `0` is the lowest power, never off. Mode, setpoint and ventilation come from the heater's current settings (temperature source, setpoint, "Ventilation on standby"); an explicit `"mode": 1-4` in step 1 overrides the temperature source.
3. Stop with the shutdown command (0x03), sent immediately:
   ```bash
   mosquitto_pub -t autoterm/controller/operation/set -m '{}'
   ```

The Home Assistant interface (`autoterm/controller/climate/mode/set`: `off` | `heat` | `fan_only`) starts or stops the heater immediately and builds the same start command from the current settings, using the stored power level.

## Operational Notes

- **Temperature range**: the setpoint is a signed 8-bit integer (-40 °C to 127 °C).
- **Manual power (mode 4)**: the power level is the only control; the setpoint is sent but ignored.
- **Ventilation byte**: `1` = on, `2` = off — whether the blower keeps running while the heater is in standby (exposed as `settings/wait_mode`, "Ventilation on standby").

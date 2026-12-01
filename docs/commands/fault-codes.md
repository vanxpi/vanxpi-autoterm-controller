# Fault Codes Reference

This document describes the fault codes the heater may report in byte 2 of the [status message](status.md). These codes indicate various error conditions and help diagnose issues with the heater system.

## Fault Code Table

| Fault Code | PU-5 Blinks | Description | Cause of Fault | Recommended Solutions |
|---|---|---|---|---|
| 01 | 1 | Overheating of the heat exchanger | Sensor shuts down heater; temp > 250 °C | Check intake/outlet airflow; inspect fan; check/replace sensor; inspect exchanger; clean carbon deposits |
| 02 | 12 | Possible overheating at intake temp sensor | Control unit insufficiently cooled during purge or overheats during operation | Check airflow; restart heater; replace control unit |
| 05 | 5 | Faulty temp sensor (AIR-2D) or flame indicator | Short/open circuit in sensor wiring | Check/replace sensor |
| 06 | 6 | Faulty temp sensor in control unit | Sensor out of order (non-replaceable) | Replace control unit |
| 07 | — | Overheat sensor – open circuit | Faulty sensor; oxidized contacts | Check sensor; clean connector contacts |
| 08 | — | See Fault Code 29 | — | — |
| 09 | 4 | Faulty glow plug | Short/open circuit; faulty control unit | Check/replace glow plug; check/replace control unit |
| 10 | 11 | Air blower motor speed insufficient | Bearing friction; impeller contact; faulty motor | Check motor; correct fault; replace blower |
| 11 | — | Faulty intake air temp sensor (AIR-8D only) | Mechanical fault; oxidized contacts | Check connecting wires |
| 12 | 9 | Shut down – overvoltage (>30V/24V or >16V/12V) | Faulty regulator; faulty battery | Check terminals/wiring; check/charge/replace battery |
| 13 | 2 | Heater fails to start (2 attempts) | No fuel; wrong fuel grade; insufficient fuel; clogged ducts; faulty glow plug | Fill tank; replace fuel; fix leaks; clean ducts; check glow plug/control unit; replace blower; clean glow plug housing |
| 15 | — | Shut down – low voltage (<20V/24V or <10V/12V) | — | — |
| 16 | 10 | Temp sensor not cooled during purge | Ventilation time exceeded | Check airflow; inspect fan; check/replace sensor |
| 17 | 7 | Faulty fuel pump | Short/open circuit in wiring | Check wiring; check overheat sensor wires/insulation |
| 20 | 8 | Heater does not start | Burnt fuses; no controller-unit communication | Replace fuses; check connectors/wires; clean oxidation; check/replace controller/unit |
| 27 | 11 | Motor does not rotate | Damaged bearing/rotor; foreign objects | Check connectors/wiring; eliminate fault |
| 28 | — | Motor rotates but speed not regulated | Faulty motor control board or CU | Replace blower |
| 29 | 3 | Flame failure during operation | Insufficient fuel; faulty pump; faulty flame indicator | Check fuel lines/clamps; check air intake/exhaust; check/replace pump/indicator |
| 30 | — | Heater does not start | No controller-unit communication | Check connectors/wires; clean oxidation; check/replace controller/unit |
| 78 | 3 | Flame failure during operation | Air bubble in fuel system; faulty pump; faulty flame indicator | Check fuel lines/clamps; check air intake/exhaust; check/replace pump/indicator |

Codes 08 and 11 have no built-in description; the controller publishes them as `unknown error code 8` / `11`.

## MQTT Status Message

When the heater reports an error, the MQTT status message includes:

- **`error`**: The numerical fault code (e.g., `1`, `13`, `29`)
- **`error_description`**: Human-readable description with cause and context

### Example Status Message

```json
{
  "status_code_major": 4,
  "status_code_minor": 0,
  "status_description": "shutting down",
  "error": 29,
  "error_description": "flame failure during operation (insufficient fuel, faulty pump, or faulty flame indicator)",
  "internal_sensor_temperature_c": 45,
  "external_sensor_temperature_c": 22,
  "flame_temperature_c": 180,
  "battery_voltage": 12.5,
  "debug": {
    "request_hex": "...",
    "response_hex": "..."
  }
}
```

## Common Fault Code Groups

### Fuel System Issues
- **Code 13**: Heater fails to start (no fuel, wrong fuel grade, etc.)
- **Code 17**: Faulty fuel pump
- **Code 29**: Flame failure (fuel system problems)
- **Code 78**: Flame failure (air bubble in fuel system)

### Temperature Sensor Issues
- **Code 01**: Heat exchanger overheating (sensor malfunction)
- **Code 02**: Intake temperature sensor overheating
- **Code 05**: Faulty temperature sensor (AIR-2D) or flame indicator
- **Code 06**: Faulty temperature sensor in control unit
- **Code 07**: Overheat sensor open circuit
- **Code 31**: Hot air outlet sensor overheating (AIR-8D)
- **Code 32**: Intake air temp sensor faulty (AIR-8D)

### Motor/Blower Issues
- **Code 10**: Blower motor speed insufficient
- **Code 27**: Motor does not rotate
- **Code 28**: Motor speed not regulated

### Electrical Issues
- **Code 09**: Faulty glow plug
- **Code 12**: Overvoltage (>30V/24V or >16V/12V)
- **Code 15**: Low voltage (<20V/24V or <10V/12V)
- **Code 20**: Heater does not start (burnt fuses or no CU communication)
- **Code 30**: No controller-unit communication

## Troubleshooting Steps

1. **Note the fault code** from the MQTT message or device LED blinks
2. **Identify the error category** from the table above
3. **Follow the recommended solutions** for your specific fault code
4. **Check common causes** for your error category
5. **Monitor MQTT messages** to confirm the error is resolved

## LED Blink Patterns (PU-5)

The device controller (PU-5) indicates fault codes through LED blink patterns:
- Number of blinks corresponds to the fault code
- E.g., 1 blink = Code 01, 3 blinks = Code 29
- Dashes (—) in the table indicate the fault code may not generate visible blinks

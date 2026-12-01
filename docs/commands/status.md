# Status Command

Requests the heater's current status. The controller polls it every second.

## Serial-level message examples

### Get current status

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 00 00 0F`|``|`58 7C`|
|◀|`AA 04 13 00 0F`|`00 01 00 13 7F 00 86 01 24 00 00 00 00 00 00 00 00 00 64`|`D9 49`|

#### Payload schema

Published on `<prefix>/heater/status/state` with the JSON field names below.

|Byte|Field|Type|Notes|
|-:|:-|:-|:-|
|0|`status_code_major`|uint8|Major status code (see table below)|
|1|`status_code_minor`|uint8|Minor status code|
|2|`error`|uint8|Fault code, `0` = no error; see [fault codes](fault-codes.md). Also published as `error_description`|
|3|`internal_sensor_temperature_c`|int8|Heater's built-in sensor, °C|
|4|`external_sensor_temperature_c`|int8|External air sensor, °C; `7F` = not connected (published as `null`)|
|5|—|—|Unknown|
|6|`battery_voltage`|uint8|Volts × 10 (`0x86` = 13.4 V)|
|7–8|`flame_temperature_c`|uint16 BE|Kelvin on the wire, published in °C|
|9–10|—|—|Unknown|
|11|`rpm_set`|uint8|Fan speed setpoint, RPM ÷ 60 (published as RPM) — *unverified*|
|12|`rpm_actual`|uint8|Measured fan speed, RPM ÷ 60 (published as RPM) — *unverified*|
|13|—|—|Unknown|
|14|`fuel_pump_hz`|uint8|Fuel pump frequency, Hz × 100 — *unverified*|
|15–18|—|—|Unknown|

The published JSON also carries `status_description`, derived from the two status codes.

#### Status codes

Status codes are written as `major.minor`. The `status_description` the controller publishes:

|Code|`status_description`|
|:-|:-|
|`0.1`|off|
|`1.x`|starting — *unverified; may instead be 1.0 = flame sensor cooling, 1.1 = ventilation*|
|`2.0`|warming up|
|`2.1`|heating glow plug|
|`2.2`|ignition 1|
|`2.3`|ignition 2|
|`2.4`|heating combustion chamber|
|`2.6`|fuel priming — the only phase with a non-zero fuel pump frequency during start-up|
|`3.0`|heating|
|`3.4`|cooling down|
|`3.35`|ventilation|
|`4.0`|shutting down|

Any other combination is published as `unknown (major=…, minor=…)`.

# Diagnostics Command

Diagnostic frames from the Autoterm Air 2D heater are special messages that provide detailed telemetry about the heater's operation.
This controller treats diagnostic frames from the Autoterm heater as diagnostic telemetry and routes them differently from normal command responses.

## Serial-level message example

### Enable diagnostics

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 01 00 07`|`01`|`1D 9E`|
|◀|`AA 04 01 00 07`|`01`|`DD 2B`|

### Disable diagnostics

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 01 00 07`|`00`|`DD 5F`|
|◀|`AA 04 01 00 07`|`00`|`1D EA`|

### Diagnostic frame

||Header|Payload|Checksum|
|-|:-|:-|:-|
|◀|`AA 02 48 00 01`|`000100000000049200000400000000000000012a012b00027f19007a00350244032803ff026201f8016b003d003403ff0000200000040f05000000000000000003ff000062000000`|`51 06`|
|◀|`AA 02 48 00 01`|`000100000000049300000500000000000000012a012b00027f19007a00350244032803ff026301f9016a003d003403ff0000200000040f05000000000000000003ff000062000000`|`80 e6`|
|◀|`AA 02 48 00 01`|`000100000000049400000600000000000000012a012b00027f19007a00350244032803ff026201f9016a003d003403ff0000200000040f05000000000000000003ff000062000000`|`b3 58`|
|◀|`AA 02 48 00 01`|`000200000000056700000760600000000000012a012afe007f19007500350228032803ff026301f6016c003c003403fe0000200000040f0500000000000000000074000062000000`|`56 69`|
|◀|`AA 02 48 00 01`|`000200000000056800000860610000000000012a012a00fe7f1900750035022a032a03ff026301fd016a003c003403ff0000200000040f0500000000000000000074000063000000`|`53 39`|
|◀|`AA 02 48 00 01`|`000200000000056900000960600000000000012a012afefe7f19007500350228032903ff026301f8016b003c003403fe0000200000040f0500000000000000000074000063000000`|`05 ab`|

## Payload schema

This table maps payload byte offsets to the diagnostic fields **as observed on the Autoterm Air 2D with PU-27 controller running the current firmware**. The structure may differ significantly from older references or other firmware versions.

**⚠️ Important:** The diagnostic payload structure varies between controller firmware versions. The offsets and interpretations documented here are empirically determined from device testing and may not match other references or older firmware versions. Always verify against your actual device output.

|Byte|Field|Type|Allowed / Notes|
|-:|-:|-:|:-|
|0| `status_code_major` | numeric | Status code major — raw status bits / flags (implementation-specific); shares the status message's field name |
|1| `status_code_minor` | numeric | Status code minor — heater state: `00=connected/standby`, `01=running/active`, `02=ventilation/active`, `03=error/fault` |
|6..7| `uptime_s` | `uint16` | Uptime in seconds — increments ~1/second; measures time since power-on or state change |
|8..9| `flame_temperature_c` | `uint16` | Flame temperature — big-endian Kelvin on the wire, published in °C |
|10| `internal_sensor_temperature_c` | int8 | Internal sensor in °C; matches the status message's internal reading. `7F` = not available (published as `null`) |
|18..19| `last_status_change_s` | `uint16` | Seconds since last status change — resets when the status code changes |
|24| `voltage` | uint8 | Battery voltage × 10 (`0x7F` = 12.7 V) |
|30..31| `rpm_actual` | `uint16` | Measured RPM — 2 bytes big-endian; actual fan RPM in operation |
|36..37| `rpm_set` | `uint16` | Set RPM — requested/set RPM value for the fan |

The remaining bytes are not decoded yet. The published JSON also contains `chamber_temperature_c` and `heater_temperature_c`, which are placeholders and always `0` for now.

Published on `<prefix>/heater/diagnostics/state` (not retained) once per second while the stream is on; toggle it with `<prefix>/controller/diagnostics/set` (`on` | `off`).

# Settings Command

Reads or writes the heater's settings (message type `0x02`). A request without payload returns the current settings; a request with a 6-byte payload writes them, and the heater echoes the new values. The controller polls the settings every second, and every `settings/.../set` topic performs a read-modify-write of the whole payload.

## Serial-level message examples

### Get current settings

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 00 00 02`|``|`9D BD`|
|◀|`AA 04 06 00 02`|`FF FF 01 10 01 03`|`38 2D`|

### Set settings

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 06 00 02`|`FF FF 01 10 01 03`|`E2 9C`|
|◀|`AA 04 06 00 02`|`FF FF 01 10 01 03`|`38 2D`|

#### Payload schema

Published as JSON on the `settings/.../state` topics with these field names. `FF` is accepted in any field as "not set".

|Byte|Field|Type|Notes|
|-:|:-|:-|:-|
|0|`use_work_time`|uint8|Run-time limit on/off (`0` or `1`; meaning of each value not yet confirmed)|
|1|`work_time`|uint8|Run-time limit; unit not yet confirmed|
|2|`temperature_source`|uint8|`1` = heater's internal sensor, `2` = panel (default), `3` = external sensor, `4` = manual power (no temperature control)|
|3|`temperature_setpoint`|uint8|Target temperature, °C|
|4|`wait_mode`|uint8|"Ventilation on standby": `1` = on, `2` = off|
|5|`power_level`|uint8|`0`–`9` (`0` = lowest, never off)|

The example above reads: no run-time limit, regulate by the internal sensor, 16 °C, ventilation on standby, power level 3.

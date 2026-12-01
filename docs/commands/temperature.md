# Panel temperature

Message type `0x11` carries the panel's own temperature reading. The heater regulates by it when the temperature source is `panel`, and confirms by echoing the value. The controller sends whatever arrives on `<prefix>/controller/temperature/set`, so any sensor can play the panel's role.

## Serial-level message examples

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 01 00 11`|`0A`|`BA D1`|
|◀|`AA 04 01 00 11`|`0A`|`7A 64`|

## Payload schema

| Byte | Field | Type | Notes |
|-:|:-|:-|:-|
| 0 | `temperature_c` | int8 | Temperature in °C (-128…127) |

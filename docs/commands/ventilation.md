# Ventilation power level control

Ventilation is controlled with message type `0x23` with a 4-byte payload specifying the power level (0-9).

Power level selects the fan speed (0 = lowest, 9 = highest); ventilation is stopped with the generic off command (0x03), not with level 0.

## Protocol

### Frame format

```
AA 03 04 00 23 | FF FF [LEVEL] FF | [CRC_H] [CRC_L]
```

Where:
- `AA` = Preamble
- `03` = Sender (request)
- `04` = Payload length (4 bytes)
- `00` = Reserved
- `23` = Message type (ventilation power level control)
- `FF FF` = Fixed header bytes
- `[LEVEL]` = Power level as single byte (0-9)
- `FF` = Fixed trailer byte
- `[CRC_H] [CRC_L]` = CRC-16/MODBUS checksum, high byte first

### Response

Device echoes back the frame with sender byte changed to `04` (response):
```
AA 04 04 00 23 | [PAYLOAD] | [CRC_H] [CRC_L]
```

Response payload format (4 bytes):
- Byte 0: `00` (status/reserved)
- Byte 1: Current power level (0-9)
- Byte 2: `02` (fixed)
- Byte 3: Additional status/reserved

## Examples

### Set ventilation to power level 2

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 04 00 23`|`FF FF 02 FF`|`41 0D`|
|◀|`AA 04 04 00 23`|`00 02 02 32`|`D6 2C`|

### Set ventilation to power level 0 (lowest speed)

||Header|Payload|Checksum|
|-|:-|:-|:-|
|▶|`AA 03 04 00 23`|`FF FF 00 FF`|`21 0C`|
|◀|`AA 04 04 00 23`|`00 00 02 32`|`16 8D`|

## Temperature regulation

There is none at the device level: this command carries a fan power level and
nothing else. Ventilation is stopped with the generic off command (0x03),
never regulated. On the original hardware, temperature-controlled ventilation
is a *panel* feature — the panel is the thermostat and the heater only
executes commands — which means it is this controller's to implement now
that it replaces the panel. See [ROADMAP.md](../../ROADMAP.md), "Cooling with
fresh air".

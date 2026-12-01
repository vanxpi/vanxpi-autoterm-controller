# Serial protocol

The heater and its control panel talk over a single UART line at 9600 baud, 8N1. The controller takes the panel's place on that line. This page describes the framing and lists every message; the pages under [commands/](commands/) give per-message details.

## Frame layout

Every message is a 5-byte header, a payload, and a 2-byte checksum:

|Byte|Example|Description|
|-:|:-|:-|
|0|`AA`|Preamble, always `AA`|
|1|`04`|Sender: `02` = diagnostic stream, `03` = request (panel → heater), `04` = response (heater → panel)|
|2|`13`|Payload length in bytes|
|3|`00`|Always `00`|
|4|`0F`|Message type|
|5…|…|Payload|
|last 2|`D9 49`|CRC-16/MODBUS over header + payload, high byte first|

Example frames in these docs are written as `header | payload | checksum`, with ▶ for panel → heater and ◀ for heater → panel.

## Messages

|Type|Name|Used by the controller|Details|
|:-|:-|:-|:-|
|`0x01`|Start heating|yes|[heater.md](commands/heater.md)|
|`0x02`|Get / set settings|yes, polled every second|[settings.md](commands/settings.md)|
|`0x03`|Shutdown (heating and ventilation)|yes|below|
|`0x04`|Initialization|no|below|
|`0x06`|Firmware version|yes, once at startup|below|
|`0x07`|Diagnostic stream on/off|yes|[diagnostics.md](commands/diagnostics.md)|
|`0x0F`|Status|yes, polled every second|[status.md](commands/status.md)|
|`0x11`|Panel temperature|yes|[temperature.md](commands/temperature.md)|
|`0x23`|Ventilation at a power level|yes|[ventilation.md](commands/ventilation.md)|

Diagnostic frames arrive unrequested with sender `02` and message type `01`; they are recognized by the sender byte. Fault codes reported in the status message are listed in [fault-codes.md](commands/fault-codes.md).

The original panel polls continuously (settings, panel temperature and status) and often sends commands twice in short succession. The heater echoes each request back as its response.

## 0x03: Shutdown

No payload; the same for heating and ventilation.

|| Frame |
|-|:-|
|▶|`AA 03 00 00 03 \| \| 5D 7C`|
|◀|`AA 04 00 00 03 \| \| 29 7D`|

## 0x04: Initialization

Sent by a panel once when it connects; never used during regular operation. The controller does not need it.

|| Frame |
|-|:-|
|▶|`AA 03 00 00 04 \| \| 9F 3D`|
|◀|`AA 04 05 00 04 \| 10 82 00 15 11 \| F9 82`|

## 0x06: Firmware version

Request without payload. The 5-byte response holds four firmware version components (e.g. `2.1.7.3`) and the blackbox version. Published on `<prefix>/heater/version`.

|| Frame |
|-|:-|
|▶|`AA 03 00 00 06 \| \| 5E BC`|

## References

- https://github.com/schroeder-robert/autoterm-air-2d-serial-control
- https://helloworld.schlussdienst.net/blog/hacking-autoterm-planar-2d
- https://schlussdienst.net/html/planar-2d-protocol.md
- https://grimoire314.wordpress.com/2018/08/22/planar-diesel-heater-controller-reverse-engineering/
- https://grimoire314.wordpress.com/2019/03/21/autoterm-planar-diesel-heater-controller-reverse-engineering-part-2/
- Autoterm 4D messages: [controller](https://github.com/prclm/AutotermHeaterController/blob/main/messages/messages_controller.md), [diagnostic](https://github.com/prclm/AutotermHeaterController/blob/main/messages/messages_diagnostic.md)

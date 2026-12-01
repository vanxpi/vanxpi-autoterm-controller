# Roadmap

What's planned next, roughly in order of priority.

## Test everything on a real heater

So far the controller has been developed mostly against the built-in virtual heater. The next step is to run it on a real Autoterm Air 2D and confirm that every reading and command behaves as expected — status messages, fan speed and fuel pump values, and how the heater regulates temperature in each mode.

## Smarter thermostat

Today the heater handles temperature control on its own: it heats until the room reaches the target, pauses, and starts again once the room has cooled down by about 5 °C. That gap is fixed and fairly large.

The plan is to let the controller act as the thermostat instead, like Autoterm's newer touch panels do. You would choose how far the temperature may drop before the heater starts again, and regulate on any temperature sensor you have in Home Assistant.

## Cooling with fresh air

The heater's fan can also blow in outside air without heating. When it is cooler outside than inside, that cools the space down. The controller could switch ventilation on and off automatically to reach a target temperature, giving Home Assistant a real "cool" mode instead of just a plain fan.

## Run-time limit and timers

Let you limit how long the heater runs in one go (for example 2 hours, or unlimited), and schedule start times from Home Assistant — the same options the original control panels offer.

## Heater's own temperature sensor

The heater has a built-in temperature sensor, but Autoterm's own panels don't offer it for room temperature control on the Air series. Once tested on real hardware, we'll decide whether it is useful enough to offer as an option.

## Clearer status in Home Assistant

- Show the room temperature from whichever sensor the heater is actually using.
- Show clearly when the heater is paused on standby (target reached), not just "heating" or "off".
- Make the diagnostics switch in Home Assistant always reflect reality, even after the controller restarts.

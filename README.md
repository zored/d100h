# d100h

Minimal user-space driver for the Ulanzi D100H dial (KEHWIN `Dial_Lite`, VID `0xFFF1`, PID `0x0082`): macOS first, Windows next, Linux if cheap.
Go library + `dialctl` CLI + TUI. No Ulanzi Studio, no kernel driver.

## Battery (Windows and macOS)

On Windows, pair **Ulanzi Dial** in Bluetooth settings. Wake the dial and run:

```sh
go run ./cmd/dialctl -gatt battery
```

The command prints one JSON object, for example `{"percent":100}`. It reads the
vendor GATT service without sending a keep-alive or changing dial settings.
Windows uses its built-in WinRT BLE stack. The USB HID transport requires macOS.

## TUI (macOS)

Connect the dial and close Ulanzi Studio. From a terminal:

```sh
go run ./cmd/dialctl -gatt tui
```

The monitor shows knob steps, a separate accelerated position, and button press counts. Faster turns in the same direction use ×2 or ×4 steps; changing direction resets acceleration. Press `q` or `Esc` to quit. GATT keep-alive suppresses system volume while the monitor runs; volume control returns when keep-alive stops. The monitor does not write device settings.

## Experiments

- `docs/research.md` — what is known: transports, TEA framing, keep-alive, Studio 3.4.8 teardown, command map, open questions.
- `docs/experiments.md` — observed results and physical button map.
- `experiments/` — first probes: `probe.c` (IOHID keep-alive + input dump), `send.c` (send TEA frames on report `0xFB`), `tea.py` (codec), `buzz.sh` (vibration attempt).

Safety: never send firmware upgrade, upload-image, set-SN or set-UUID commands. Persistent SETs need explicit confirmation.

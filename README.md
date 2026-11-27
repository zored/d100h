# d100h

Minimal user-space driver for the Ulanzi D100H dial (KEHWIN `Dial_Lite`, VID `0xFFF1`, PID `0x0082`): macOS first, Windows next, Linux if cheap.
Go library + `dialctl` CLI + TUI. No Ulanzi Studio, no kernel driver.

- `docs/research.md` — what is known: transports, TEA framing, keep-alive, Studio 3.4.8 teardown, command map, open questions.
- `experiments/` — first probes: `probe.c` (IOHID keep-alive + input dump), `send.c` (send TEA frames on report `0xFB`), `tea.py` (codec), `buzz.sh` (vibration attempt).

Safety: never send firmware upgrade, upload-image, set-SN or set-UUID commands. Persistent SETs need explicit confirmation.

# D100H experiments

2026-11-27, macOS, paired BLE dial `FFF1:0082`. Ulanzi Studio was not running during the probes. **Verified** means observed on this Mac; **assumed** means unverified here, including behavior reported by another project.

| # | Hypothesis | Result |
|---|---|---|
| 1 | HID keep-alive enters vendor mode | **Verified:** report `0xFB` writes succeeded; no callbacks arrived during 8 s idle, with or without the report-ID prefix in the macOS API buffer. **Assumed:** vendor-mode events and volume suppression; no one turned the knob during the test. |
| 2 | Input Monitoring, HID usage match, GATT fallback | **Verified:** Input Monitoring reported granted. Page `0xFFFC` found no output-capable device. The live descriptor puts `0xFB` input/output on page `0xFFFD`; that match opened and accepted GET writes, but no reply arrived. CoreBluetooth timed out before reporting a usable state (state 0, authorization 0); no GATT frame was sent. A separate Swift reference probe also timed out. |
| 3 | One-shots work without keep-alive | **Verified:** the battery/charging GET writes succeeded on HID without keep-alive, with no reply in 1.5 s per request. **Assumed:** battery data and physical buzz, haptic and LED effects; no such writes were sent in this run. |
| 4 | `01 07 33 02` triggers a vibration impulse | **Verified:** the earlier C probe reported a successful write with keep-alive. **Assumed:** impulse and time units; no tactile observation recorded. |
| 5 | Motor strength accepts intermediate values | **Verified:** the motor GET (`01 06 40 01`) got no reply on HID page `0xFFFD`. No SET sent. **Assumed:** intermediate strengths and any change in detent feel. |
| 6 | `01 0b 88 04` changes the status LED | **Verified:** the mode GET (`01 0b 88 01 01 00`) got no reply on HID page `0xFFFD`. No SET sent. **Assumed:** LED response and mode meanings. |
| 7 | Capability GETs report support | **Verified:** HID wrote all three GETs (`01 06 38/39/37 01`); none replied on either HID match. **Assumed:** capability values. No reply does not mean unsupported. |
| 8 | Standby 0 preserves the vendor channel past 3 minutes | **Verified:** standby GET (`01 01 2c 01`) got no HID reply on page `0xFFFD`; no timer change made. **Assumed:** [rGnng observed heartbeat replies beyond seven minutes](https://github.com/rGnng/UlanziD100HProtocol/blob/main/PROTOCOL.md#sleep-and-standby-timers) with standby 0 on another dial. |
| 9 | Hooks mode replaces keep-alive | **Verified:** hooks GET (`01 0b 89 01`) got no reply on HID page `0xFFFD`. No SET sent. **Assumed:** hooks mode can replace keep-alive; no events or volume behavior tested. |

## Next run

Build once so macOS permissions apply to the same executable across runs:

```sh
go build -o /tmp/d100h-dialctl ./cmd/dialctl
/tmp/d100h-dialctl access
```

1. With Studio closed and someone at the dial, run `/tmp/d100h-dialctl -usage-page fffd -duration 20s listen`. Turn both ways, press the knob, and watch Mac volume. Note whether vendor reports, ordinary HID reports, or both arrive.
2. If HID still yields no vendor reports, run `/tmp/d100h-dialctl -gatt info` from the logged-in Mac Terminal and check its Bluetooth permission if it stalls. If it connects, run `-gatt caps` and the read-only motor, LED, standby and hooks GETs. Compare the actual reply bytes against the documented layouts.
3. With someone holding the dial, run `buzz 10 255` without keep-alive and record whether it pulses. For `haptic 64`, `led <mode>`, and `hooks <mode>`, the CLI reads and logs the original setting before writing, reads back the temporary value, then restores and verifies the original. A missing or mismatched initial GET stops the test before any SET. Use the same transport that returned the GET.
4. On a working GATT channel, compare `-gatt -duration 200s listen` against `-gatt standby` while idle. Compare heartbeat reply timestamps past 180 s, and check the final read-back of the original timer.

No firmware, upload-image, set-SN, or set-UUID commands were sent. Raw `send` accepts only listed GETs, keep-alive, and the vibration impulse; reversible writes use the dedicated subcommands.

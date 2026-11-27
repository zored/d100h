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

## Hands-on follow-up

Same dial and Mac. Studio remained closed. The GATT connection worked on this run: service `1971`, write `FD01`, notify `FD00`. The earlier timeout did not reproduce; its cause is unknown.

| # | Follow-up result |
|---|---|
| 1 | **Verified:** the first 35 s eight-block run and the 40 s [hamdial literal-zero tail](https://github.com/ftl/hamdial/blob/master/hidraw.go#L40-L45) run got no callbacks; physical observations were missed. Turning and pressing during an eight-block retry produced five pairs of empty keyboard/consumer reports (`01 00 …` / `02 00 00`) and no vendor HID frames. The user confirmed that turning did not change Mac volume with the heartbeat running, and did change volume after it stopped. |
| 2 | **Verified:** GATT returned decrypted replies without a prior heartbeat. With a heartbeat, GATT captured both turns and press/release for the knob and all seven buttons. All event codes matched hamdial. |
| 3 | **Verified:** GATT battery/charging GETs replied without a heartbeat. Battery payload begins `8b 10 64 00` (consistent with raw voltage 4235 and battery 100%); charging payload was zero. Buzz and motor-strength writes were also acknowledged without a heartbeat. |
| 4 | **Verified:** pulse `01 07 33 02 0a 00 00 00 ff` returned `01 07 33 12 0a 00 00 00 ff`, including on three consecutive one-shot retries. The vibration GET payload was zero before and after. Without keep-alive, the dial also acknowledged time 100 (`64 00 00 00`) at intensity 255: one command in the first run, then three commands about a second apart in the retry. The user held the dial still and felt no pulse in either run (0 of 3 in the retry). The acknowledgement does not establish motor movement or the time unit. |
| 5 | **Verified:** motor strength read back as 255, then 64 after SET, then 255 after restore on both attempts. A fresh connection confirmed 255. User missed the retry at 64; change in detent feel unverified. |
| 6 | **Verified:** GATT echoed both LED GETs (with and without selector `01 00`) with type `01`, not a `11` value reply. Original mode unknown; no SET sent. |
| 7 | **Verified:** button-function, LED-effect and microphone capability GETs each returned `01`. Actual features were not exercised. |
| 8 | **Verified:** standby read 3600 s, then 0 after SET. The 200 s run got 197 heartbeat replies, the last at +200.03 s. Restored 3600 s and confirmed it on a fresh connection. This shows standby 0 stays responsive past 3 minutes; it does not show an improvement over the original 3600 s setting. Sleep read 7200 s and was not changed. |
| 9 | **Verified:** GATT echoed the hooks GET with type `01`, not a `11` value reply. Original mode unknown; no SET sent. |

### Grouped GATT follow-up

- **Buzz:** sent three pulses without keep-alive, then three with it on the same GATT session, all with time 100 and intensity 255. All six were acknowledged. The user felt one click during the keep-alive series; the other two were not felt. The user did not report a separate count for the first series in this run.
- **Detents:** the dial read back 255 → 64 → 255. It reported 48 turns while set to 64 and none during the initial 255 window. The user described 64 as stronger than “1” and did not find a fine gradient useful. The run did not set strength 1, so it does not establish a comparison between numeric settings 64 and 1.
- **LED and hooks:** the indicator and hooks GETs echoed type `01` without state; MiniLED GET returned `01 01 43 11` with a zero payload. No LED or hooks setting was written.

### Blind vibration comparison

With GATT keep-alive active, all 12 vibration requests were acknowledged: three each for time 100 or 600 and intensity 100 or 255. The no-pulse control had the same 11 keep-alive replies as each active round. The user felt no stationary vibration and felt detents only when turning; the log recorded one turn in the no-pulse control. The tested settings did not reproduce the isolated click from the earlier run. This establishes no felt response for these combinations, not that every firmware or command lacks the feature.

### Settings read sweep

Indicator and hooks echoed the GET both with and without keep-alive. MiniLED and brightness returned type `11` with a zero payload; LED effect returned `01 06 11 11 0d` followed by zeros in both modes. The user saw no LED blink, including during the active GATT listen that captured seven turns. These reads do not show which property, if any, drives the lamp above the knob.

Button-function GETs at table indices `00`, `01`, `07`, and `08` returned `2d`, `09`, `0b`, and `43` respectively. Table index `00` is not evidence of a Bluetooth-switch assignment: the event's function code and the settings table index are different fields.

The write sweep read all 13 button indices and temporarily changed index `01` from `09` to `0b`. A GET confirmed the change and a second GET confirmed restoration to `09`. No button was pressed to test the changed action.

The follow-up pressed the same top-left button in all three phases. Passive HID read Previous Track (`00b6`), then Mute (`00e2`) while the remap was active, then Previous Track again after the original assignment was restored and verified. This confirms the setting changes the actual HID action.

Brightness `01 06 20` read as 0. The dial acknowledged SET 100 (hex `64`) and SET 1 (two retries), but a separate GET still returned 0 after each SET. Restoration to 0 was verified each time, and the user saw no LED change in the LED-only retry. This property did not control the upper lamp in the tested combinations; no other LED property was written.

## GATT input map

Plaintext is `8b 10 <code> <state>`. The first seven rows follow the user's clockwise press order and use the user's position labels.

| Input | hamdial ID | Wire code | State |
|---|---|---|---|
| Left side, down | 6 | `06` | `01` press, `00` release |
| Left side, up | 4 | `04` | `01` press, `00` release |
| Top, left | 1 | `01` | `01` press, `00` release |
| Top, middle | 2 | `02` | `01` press, `00` release |
| Top, down | 3 | `03` | `01` press, `00` release |
| Right side, up | 5 | `05` | `01` press, `00` release |
| Right side, down | 7 | `08` | `01` press, `00` release |
| Knob press | 8 | `07` | `01` press, `00` release |
| Turn left / right | — | `09` / `0a` | `01` per click |

All seven buttons produced one press and one release in a fast pass. Three left clicks produced three `8b 10 09 01` frames.

### Vendor mode and movement resolution

With only the GATT keep-alive running, the final check captured two GATT turns and zero HID volume reports. Before and after keep-alive, the same dial sent HID Volume Down (`00ea`). The knob press and release arrived 1.1 ms apart during the hold check; the run did not provide separate game-style button-down timing. A fresh GATT connection answered the battery GET without re-pairing.

The resolution probe returned `WheelEnable = 0` and `WheelLevel = 1`; neither setting was changed. The first phase, intended for rocking within one detent, produced nine ordinary direction frames (five left, four right). The second phase produced exactly three right and three left frames. Neither phase showed an angle, fractional delta, or another movement report. Whether the first phase crossed a physical detent is unconfirmed, so it shows that the observed stream is discrete, not where its physical thresholds lie.

### Bluetooth host switch

**Verified:** during the retry, the user tapped the underside switch twice and saw the slot LED move from 1 to 2. GATT captured two function `00` press/release pairs before the Mac disconnected. The last pair arrived within 1 ms of each other. HID captured empty keyboard/consumer reports but no vendor switch frame. Both transports reported a disconnect.

| Switch event | Plaintext prefix | First encrypted block |
|---|---|---|
| Press | `8b 10 00 01` | `dceea96c898f6e8f` |
| Release | `8b 10 00 00` | `a33128dd47a61869` |

The event identifies the switch, not the active slot: both pairs had identical payloads. The test did not establish which tap changed the slot. No slot GET, host-switch command, or way to assign host switching to another key has been found.

The user tapped back to LED 1. The first two connection checks still found no HID device or connected CoreBluetooth peripheral. Returning to the original LED did not immediately reconnect this Mac.

After the user paired the dial again, macOS exposed it as HID `FFF1:0082` and the GATT standby GET returned 3600 s. No keep-alive or setting writes were used to verify recovery.

A 75 s GATT listen received 74 keep-alive replies and no input events; the user missed that window. In the retry, the user turned left, turned right, and pressed the knob. GATT captured `8b 10 09 01`, `8b 10 0a 01`, `8b 10 07 01`, and `8b 10 07 00`, confirming knob input after re-pairing.

## Next run

Experiment scripts write the latest run to `.experiment-logs/<script-name>.log` at the repository root. Logs stay local and are not tracked by Git. Report what you saw or felt; the log path stays the same.

Build once so macOS permissions apply to the same executable across runs:

```sh
go build -o /tmp/d100h-dialctl ./cmd/dialctl
/tmp/d100h-dialctl access
```

1. Bluetooth host switch: check for a read-only slot query or a documented way to assign host switching to another key. The captured `8b 10 00 …` messages are events from the dial, not host commands.
2. For LED and hooks, identify a read that returns the current setting before attempting a SET. The current CLI stops when it receives only an echo.
3. For knob resolution, run `experiments/knob-resolution-probe.sh`. It reads `WheelEnable` and `WheelLevel`, then records motion within one detent and six deliberate detent crossings. The known GATT turn frames contain direction only; the test checks whether any other frame reports motion between detents.

No firmware, upload-image, set-SN, or set-UUID commands were sent. Raw `send` accepts only listed GETs, keep-alive, and the vibration impulse; reversible writes use the dedicated subcommands.

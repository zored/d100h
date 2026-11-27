# Ulanzi D100H dial

Preliminary notes, moved from zored/stream on 2026-11-27. The "Design" and "Plan" sections were written for the `zored_stream` daemon; this repo now holds the driver.

A second controller next to the Razer: one big knob (turn + press, haptic detents), 7 buttons, no screen, no LEDs we can drive.
Bluetooth LE only for data (USB-C charges; a newer wired revision `FFF1:00DE` exists). **Verified** = observed on this Mac, **assumed** = read.

## Device

- HID name `Ulanzi Dial` (KEHWIN `Dial_Lite`), VID `0xFFF1`, PID `0x0082`. Paired here: `AA:BB:CC:DD:EE:FF`, firmware not read yet (verified, `hidutil list`, 2026-11-27).
- macOS shows one IOHID device: primary usage page `0x1`, max input 65, max output 65 bytes (verified).
- **Default mode** (no host software): knob = volume up/down/mute, top 3 = prev/play/next, side 4 = copy/paste/undo/redo.
  Nothing can be saved to the device; Ulanzi Studio remaps only while it runs (assumed, brendanwelsh).
- **Vendor mode**: the host sends a keep-alive every 1.02 s, the dial stops all standard HID reports and sends one opaque
  8-byte code per event (press/release per button, one code per detent each way). Keep-alive stops → default mode after ≈3 s (assumed, hamdial, rGnng).
  The knob press sends both codes at release, so no hold on the knob; dial press over BLE may need USB power on some units (assumed, brendanwelsh).
- Two transports to vendor mode, same commands:
  - HID report `0xFB` over HID-over-GATT: 64-byte frame = 8-byte code + token `38 90 c4 99 a3 60 aa ad` + zeros; codes are a fixed lookup table, no crypto (hamdial, Linux hidraw).
  - GATT vendor service `0x1971`, write `FD01`, notify `FD00`: 20-byte TEA-encrypted frames, key `CABAA5CA6D8A2ABCBA9E5ACACA8BB89B`; also GET/SET config, battery, sleep/standby timers (bitboxx, rGnng; macOS CoreBluetooth verified by them).
- Commands: keep-alive `24 56 9e f2 28 e1 45 a1`, haptic detents on `39 b0 56 af d3 6f 9a bf`, off `5f 4e 1d 13 71 b2 9a 76`.
  Standby timer defaults to 180 s and silences the vendor channel; set it to 0 over `0x1971` (rGnng).
- Event codes: `events` map in [hamdial event.go](https://github.com/ftl/hamdial/blob/main/event.go) (buttons 1–7, dial button, cw, ccw).

### macOS probe (2026-11-27)

IOHIDManager, `IOHIDDeviceSetReport(output, 0xFB, keep-alive)` every 1.02 s: returns `0x0` (verified). No `0xFB` input report
arrived in 8 s idle and `GetReport(input, 0xFB)` fails (verified). Not yet known whether the dial entered vendor mode:
needs a run while someone turns the knob (volume still moves → no vendor mode → use `0x1971`).

## Existing drivers

| Project | Lang | Transport | What it gives |
|---|---|---|---|
| [ftl/hamdial](https://github.com/ftl/hamdial) | Go, MIT | Linux hidraw, report `0xFB` | vendor mode, event table, haptics; closest to our Go daemon |
| [bitboxx/ulanzi-d100h](https://github.com/bitboxx/ulanzi-d100h) | Swift, MIT | macOS CoreBluetooth `0x1971`, TEA | full config protocol, `ulanzi-ctl`, `ulanzid` |
| [nsaasman/Orbit-D100H](https://github.com/nsaasman/Orbit-D100H) | C#, MIT | **Windows** Bluetooth HID, report `0xFB` | Windows app without Studio: vendor mode, per-app profiles, haptics toggle; proves the Windows HID route (assumed, README) |
| [kriomant/ulanzi-d100h](https://github.com/kriomant/ulanzi-d100h) | Rust | BLE `0x1971` | haptics/sleep/serial/firmware-version commands, fw 1.3.8.1 |
| [rGnng/UlanziD100HProtocol](https://github.com/rGnng/UlanziD100HProtocol) | Python, C++ | BLE `0x1971`, wired HID `0xFFFE` | codec, heartbeat, standby/battery, macOS + Linux listeners |
| [seren-a/bitf.companion-ulanzi.dial](https://github.com/seren-a/bitf.companion-ulanzi.dial) | Swift, MIT | macOS IOHIDManager, default mode | dial → Companion over UDP `51235`; keeps volume/copy side effects |
| [brendanwelsh/ulanzi-d100h-homebrew](https://github.com/brendanwelsh/ulanzi-d100h-homebrew) | JS | WebHID, Ulanzi Studio plugin | notes from Windows 11: Windows hides the keyboard-page keys from apps |
| [toml-sys/d100h-screenstudio-mac](https://github.com/toml-sys/d100h-screenstudio-mac), [10on/ulanzi-d100h-light](https://github.com/10on/ulanzi-d100h-light) | Swift | IOHIDManager | single-app remaps |

No Companion surface module for the D100H; the official Ulanzi surface ([bitfocus/companion-surface-ulanzi-stream-controller](https://github.com/bitfocus/companion-surface-ulanzi-stream-controller)) covers the D200/D200X only.
No custom firmware anywhere (searched GitHub and the web 2026-11-27); none planned.

### Ulanzi Studio 3.4.8 teardown (2026-11-27, read-only, nothing flashed)

`Mac_Apple_Ulanzi_Studio_V3.4.8_20261027.pkg` (SHA256 `482f4827…6d21c`, same as rGnng), expanded with `pkgutil --expand-full`.

- HID frames on report `0xFB` are the same TEA as `0x1971`: 64-byte plaintext, each 8-byte block encrypted alone.
  The hamdial "token" is TEA of a zero block; keep-alive = TEA(`06 01 23 00 01`) (verified, `tea.py`).
- Plaintext header `[class][page][prop][type]`, then data. Builders in `Contents/Frameworks/Ulanzi_Studio.dylib` (`+[MessageHelper …]`, KEHWIN lib):

| Command | Plaintext | Status |
|---|---|---|
| keep-alive | `06 01 23 00 01` | verified |
| motor strength | `01 06 40 04 <u16 LE>`; hamdial "haptic on/off" = `ff 00` / `00 00` | verified by decode; intermediate values untested |
| motor vibration | `01 07 33 02 <time u32 LE> <intensity u8>` | sent 2026-11-27 over HID, write `0x0`; did it buzz: ask the user |
| indicator light mode | `01 0b 88 04 01 00 <mode>`; bitboxx saw Studio send `01 0b 88 04 …` to a D100H | untested |
| indicator per-LED type/time/breathe/brightness, "DialMiniLed" mode/brightness/heartbeat (`01 01 43 04`, `01 01 44 00`) | other `setDeviceIndicatorLight*`, `setDeviceDialMiniLed*` | untested; the lib serves several KEHWIN devices, not all apply to the D100H |
| firmware upgrade | `startDeviceUpgrade`, package + checksum acks (`CheckAllSum`, `ReceivePackageNum:checkSum`), no signature seen | not touched |

- Firmware: `Resources/Ulanzi/UlanziDeck/defProfile/Dial/bin/01/dial.bin`, version `1.4.4`, 126 692 bytes. Plain ARM Thumb-2
  (vector table at `0x20`, readable strings), 32-byte header with the payload length at `0x1c`. Strings: Awinic haptic driver
  (`aw_haptic_ram`, waveform tables), three host slots (`ble_pair_address_update 1..3`), and an anti-clone check that binds the
  image to the chip (`read efuse & auth`, `flash id && efuse_data calculate`, `rf_driver_auth_mode_init failed`).
- Custom firmware is possible in principle (unencrypted, checksum-only upgrade), but it is not worth it: the BLE-only unit has
  no data USB, so an image that breaks BLE or fails the efuse check leaves only SWD. Vibration and lights come from the
  official commands above. **Never flash** without explicit confirmation in chat.

## Design

`dial` module of `zored_stream` (one daemon, zored/stream `docs/daemon.md`): holds vendor mode and forwards each event to Companion
`POST /api/location/<page>/<row>/<col>/{down,up,rotate-left,rotate-right}` on page 3 `DIAL`, generated by `gen_pages.py`.
The page has no surface; its buttons reuse the daemon routes the Razer already calls, so the dial is programmed like any page.

- Map: buttons 1–7 → `3/0/0..6`, knob → `3/1/0` (`down`/`up` from the dial-button code, turns as rotate actions).
- Variables: `dial_up` (vendor mode held), `dial_battery`. Shown on the Razer only if needed, as a warning dot.
- Keep-alive on its own goroutine; transport errors log and reconnect; no silent fallback to default mode.
- Haptics: detents on by default; a page action can switch them for knobs that scroll vs. step (`POST :47130/haptic/{on,off}`, assumed port).
- Port `127.0.0.1:47130` (`-dial`): `GET /dial` (state), `POST /haptic/*`.

Transport per OS, behind one interface `IDialTransport` (`Open`, `Send(frame)`, `Events() <-chan []byte`, `Close`):

| OS | First choice | Fallback |
|---|---|---|
| macOS | IOHIDManager, report `0xFB` (cgo, like `audio_darwin.go`); Input Monitoring for `zored_stream` | CoreBluetooth `0x1971` + TEA (Bluetooth permission) |
| Windows | `hid.dll` / `SetupDi` + `HidD_SetOutputReport` / `ReadFile` on the `0xFB` collection, no cgo (`golang.org/x/sys/windows`) | WinRT GATT `0x1971` + TEA |
| Linux | hidraw (hamdial as is) | — |

TEA codec and standby/battery commands live in shared `dial_proto.go`, so the `0x1971` fallback is the same on both OSes.

## Plan

1. **Probe** (mac): run the IOHID probe while turning/pressing; volume moves → `0x1971` route. Read firmware and standby.
2. **Protocol** (shared, pure Go): frames, event table, TEA codec, standby/battery; tests against hamdial and rGnng vectors.
3. **mac transport** + `dial` module + page 3 in `gen_pages.py` + `check_contract.py` entry; `docs/controls.md` gets a DIAL section.
4. **Bindings**: user picks what the 7 buttons and the knob do (first proposal: knob = scroll/seek, buttons = agents, mic, play).
5. **Windows**: same module, `dial_windows.go`. Checks on the PC first, cheapest first:
   - Device Manager → the dial's HID collections: is report `0xFB` in a vendor or a keyboard top-level collection? Keyboard → Windows owns it exclusively (assumed) → `0x1971` route.
   - Ulanzi Studio closed (it holds the dial).
   - `windows` profile of `gen_pages.py` keeps page 3; bindings to mac-only routes drop as in zored/stream `docs/windows.md`.
6. **Later**: wired `FFF1:00DE` revision (HID page `0xFFFE`, report 0, 64 bytes, rGnng) if the unit is ever swapped.

## Open questions

- Does macOS route `0xFB` input from a BLE HID device to user space (step 1)?
- Windows: collection layout of report `0xFB`; whether WinRT allows GATT `0x1971` on a device the HID driver holds.
- Knob press over battery only (one unit: press only on USB power).
- Host switch: only the underside switch (short = next of 3 paired hosts, hold 3 s = pairing); no command for it in any
  reversed protocol and no entry in the firmware function table (bitboxx), so none of the 7 keys can do it (assumed).
- Lights: status LED 1/2/3 (active host), red/green charge, flashing = pairing. Studio has indicator-light commands
  (see the teardown above); which of them the D100H firmware obeys is untested.

## Command map (Studio 3.4.8, `+[MessageHelper …]`)

Headers read from the builders' first `mov`/`movk` pair (read, not tested on the dial). Type `01` = GET, `04` = SET (persistent),
`00`/`02` = SET without a reply or one-shot (assumed). The lib serves several KEHWIN devices; capability GETs tell which apply.

| Header | Methods | Use for the dial |
|---|---|---|
| `06 01 23 00` | heartbeat | vendor mode |
| `01 0b 89 01/04` | get/set hooks mode | maybe vendor mode without keep-alive (bitboxx: did not stop volume; untested here) |
| `01 06 38`, `01 06 39`, `01 06 37` `01` | support button func / LED effect / microphone | capability probe |
| `01 01 02 01`, `06 08 02 01` | battery, charging status | Razer warning dot |
| `01 04 04 01`, `01 01 41 01`, `01 01 0b 01`, `01 01 fa 01` | firmware, hardware version, serial, MAC | info |
| `01 01 42 01/02`, `01 01 2c 01/02`, `01 01 0d 01/00` | sleep time, standby time, standby status | standby 0 keeps the vendor channel alive |
| `01 06 40 01/04` | motor strength (u16) | detent strength 0–255 |
| `01 07 33 01/02` | motor vibration params (time u32, intensity u8); same prop as long-press page up/down (`04`) | impulse? |
| `01 06 42 01/00`, `01 01 34 01` | get/set wheel level, get wheel enable | SDK builders verified; effect on D100H resolution unknown |
| `01 06 10`, `01 06 31`, `01 06 50` `01/04` | button func (one/all), shortcut table | offline mapping stored in the dial |
| `01 0b 88 01/04` | indicator light: mode, all-on brightness, per-LED type/time/breathe/brightness | status LED |
| `01 01 43 01/04`, `01 01 44 00` | DialMiniLed params, heartbeat | LED (another dial model?) |
| `01 06 11 01/04`, `01 06 20 01/04` | LED effect (mode, speed, bright, r, g, b), brightness | RGB keys, if any |
| `01 01 0c 00` | reboot | recovery |
| `01 01 0b 04`, `01 01 0a 04`, upgrade / upload-image families | set SN, UUID, firmware, images | **never send** |

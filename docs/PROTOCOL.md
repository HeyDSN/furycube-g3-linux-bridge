# Furycube G3 HID Protocol Notes

Low-level HID protocol used by the **Furycube G3** gaming mouse on Linux (`/dev/hidraw`).
Everything here is derived from protocol analysis and verified against G3 hardware; there is no
official vendor specification.

## USB Devices & Interface Discovery

- **2.4 GHz receiver:** `1d57:fa60` (`"G3 2.4G"`)
- **Wired cable:** `1d57:2266`

The 2.4 GHz receiver exposes four HID interfaces. All configuration uses the vendor interface
whose HID report descriptor declares feature report `0x04` (56 bytes) and `0x08` (59 bytes).

## Feature Reports (`HIDIOCSFEATURE`)

Sizes include the leading report ID byte, matching the interface's report descriptor:

| Report ID | Wireless (`1d57:fa60`) | Wired (`1d57:2266`) | Purpose |
| --- | --- | --- | --- |
| `0x04` | 56 | 52 | DPI stages, active stage, indicator colors, sensor flags (wired omits 4 trailing `0` bytes) |
| `0x05` | 15 | 13 | Lighting, sleep timer, button debounce (`keyResponse`) (wired omits 2 trailing `0` bytes) |
| `0x06` | 9 | 9 | Polling rate |
| `0x08` | 59 | 59 | 18-slot button map |
| `0x09` | 64 | 64 | Macros |
| `0x0C` | 10 | 6 | Control / profile settings |
| `0xA0` | 8 | 8 | Read-back request handshake |

> **Safety note:** Never write report `0x10` on this chipset family; it resets related OEM
> mice into bootloader mode. The application enforces an allow-list in `main.go` and refuses
> unknown IDs as well as `0x10`, `0xA0`, and `0x22`.

### DPI report (`0x04`, 56 bytes)

| Bytes | Meaning |
| --- | --- |
| 0 | `0x04` |
| 1 | `0x38` |
| 2 | Profile (`1`) |
| 3 | Ripple control in bit 0 (LOD sensitivity in high nibble) |
| 4 | Angle snapping in high nibble (`0x10`), motion sync in low nibble (`0x01`) |
| 5 | Bitmask of enabled stages (`0x3F` = 6 stages) |
| 6, 7 | Double-range flags (`0`) |
| 8..15 | Low byte of each stage's DPI |
| 16..23 | High byte of each stage's DPI (16-bit LE split across bytes `8+i` and `16+i`) |
| 24 | Active stage (1-based) |
| 25..48 | Eight RGB indicator colors (3 bytes each) |
| 49 | Indication type (`1`) |
| 50, 51 | 16-bit big-endian sum of bytes `3..49` |
| 52..55 | `0` |

### Lighting / sleep / debounce report (`0x05`, 15 bytes)

Verified on the Furycube G3 via `0xA0` read-back and hardware testing:

| Bytes | Meaning |
| --- | --- |
| 0..2 | `0x05 0x0F 0x01` |
| 3 | Light mode (high nibble) |
| 4 | Deep sleep high nibble / LED speed low nibble |
| 5 | Deep sleep low nibble / brightness low nibble (G3 default `0x04`) |
| 6..8 | RGB color |
| 9 | Sleep timer in 0.5-minute units (`sleepMin * 2`, e.g. `6` = 3 min) |
| 10 | Button debounce / key response (`debounceMs / 2`, e.g. `4` = 8 ms) |
| 11, 12 | 16-bit big-endian sum of bytes `3..10` |
| 13, 14 | `0` |

### Polling rate report (`0x06`, 9 bytes)

```
06 09 01 <code> <~code> 00 00 00 00
```

Codes: `1` = 1,000 Hz, `2` = 500 Hz, `4` = 250 Hz, `8` = 125 Hz.

### Button report (`0x08`, 59 bytes)

| Bytes | Meaning |
| --- | --- |
| 0..2 | `0x08 0x3B 0x01` |
| 3..56 | 18 slots of `[function, a, b]` |
| 57, 58 | 16-bit big-endian sum of bytes `3..56` |

Slot order on the G3: left (`0`), right (`1`), middle (`2`), back (`3`), forward (`4`), four
unused (`5..8`), DPI button (`9`), six unused (`10..15`), scroll up (`16`), scroll down (`17`).
Unused slots hold `[1, 0, 0]` (Off).

Common function codes:

| Code | Function | Code | Function |
| --- | --- | --- | --- |
| `1` | Off | `22` | Previous track |
| `2` | Left click | `23` | Next track |
| `3` | Right click | `24` | Play / pause |
| `4` | Middle click | `26` | Mute |
| `5` | Back | `27` | Volume up |
| `6` | Forward | `28` | Volume down |
| `7` | Double click | `32` | Browser forward |
| `9` | Scroll up | `33` | Browser back |
| `10` | Scroll down | `17` | Shortcut (`a` = modifier mask, `b` = HID usage) |
| `13` | DPI cycle | `18` | Macro |
| `14` | DPI up | `15` | DPI down |

## Input Reports (Receiver -> Host)

- **Heartbeat:** `03 66 41 <state> <battery %>` (sent roughly every 2 seconds)
- **Write ACK:** `03 66 50 <status> <report id>` (`status` `0` = OK, non-zero = error)

`0x66` is the Furycube G3 device ID.

## Read-back Handshake (`0xA0`) & Write Pacing

`0xA0` read-back works on the G3 for reports `0x05`, `0x06`, `0x07`, `0x08`, and `0x0C`:

1. Send feature report `[0xA0, rid, lenLo, lenHi, profile, 0, 0, 0]`.
2. Poll `GET_FEATURE(0xA0, 8)` until `byte[1] == 1`.
3. Read `GET_FEATURE(rid, length)`.

Because the 2.4 GHz receiver shares a single feature buffer and commits to the mouse's flash
asynchronously, writes must be serialized and paced with `0x50` ACK waiting plus a short
cooldown gap to prevent overwriting adjacent settings mid-transfer.

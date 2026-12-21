# Furycube G3 Linux Control Center

Standalone, offline Linux desktop app for configuring the **Furycube G3** gaming mouse.
It opens its own native window, talks directly to `/dev/hidraw`, and requests temporary
device access through a Polkit (`pkexec`) password prompt when you click **Unlock Device**.

![Furycube G3 Control Center — Button Mapping](docs/screenshots/buttons.png)

> **Only for the Furycube G3 on Linux.**
> USB IDs, report sizes, and button layouts are hard-wired for the Furycube G3 (`1d57:fa60`
> 2.4 GHz receiver and `1d57:2266` wired cable). Other Furycube mice are not supported.
> Because it relies on Linux `hidraw` and POSIX ACLs, it builds and runs on Linux only.

> **Unofficial.** Not affiliated with or endorsed by Furycube or its OEM. Configuration is
> written directly to the mouse's onboard memory and persists after closing the app.

## Screenshots

| DPI Stages & Sensor | Polling Rate, Debounce & Sleep |
| --- | --- |
| ![DPI Stages and Sensor Options](docs/screenshots/performance-dpi.png) | ![Polling Rate, Click Response and Sleep Timer](docs/screenshots/performance-polling-debounce.png) |

| Profiles & Presets |
| --- |
| ![Profiles and Built-in Presets](docs/screenshots/profiles.png) |

## Features & Status

| Feature | Status |
| --- | --- |
| Connection status & battery level (2.4 GHz) | Works |
| Interactive button remapping (8 inputs + side profile) | Works |
| 6-stage DPI (`50–22,000`), RGB indicator colors, active stage | Works |
| Sensor options (Motion Sync, Ripple Control, Angle Snapping) | Supported |
| Button debounce (`4–20 ms`) & sleep timer (`1–30 min`) | Works |
| Polling rate (`125 / 250 / 500 / 1,000 Hz`) | Supported (derived from X11 OEM layout) |
| Local profiles, built-in presets, JSON import/export | Works (stored offline in `~/.local/share/furycube-g3`) |
| Wired mode (`1d57:2266`) | Works (supports hot-switching with 2.4 GHz receiver) |
| Bluetooth mode | Not supported (no `hidraw` config interface) |
| General RGB lighting effects & macros | Not implemented |

## Requirements

- Linux with `hidraw` (`amd64` or `arm64`)
- `pkexec` (Polkit) for the **Unlock Device** password prompt, or `sudo`
- Desktop window runtime (auto-detected in order):
  1. **GTK 3 + WebKit2GTK** (`4.1` or `4.0`) loaded at runtime via `dlopen` (no `-devel` packages needed to build)
  2. **Chromium-family browser** in standalone `--app` window mode (Chromium, Chrome, Brave, Vivaldi, Edge)
  3. **Default browser** fallback (`xdg-open`)
- Go 1.22+ (only required when building from source)

## Quick Start

1. Plug in the G3's 2.4 GHz receiver and wake the mouse by moving it.
2. Run the app:

   ```sh
   ./furycube-g3-linux-bridge
   ```

3. If the receiver needs permission, click **Unlock Device** in the top banner. Polkit (`pkexec`)
   asks for your password and grants temporary POSIX ACL access to the mouse's `hidraw` node.
4. Configure buttons, sensitivity, polling rate, debounce/sleep, or profiles, then click the
   section's **Apply** button.
5. Close the window when finished. Temporary permissions are restored automatically on exit.

All assets are embedded in the binary and work completely offline. Running with
`sudo ./furycube-g3-linux-bridge` is also supported: the root parent restores your user's
Wayland/X11 environment variables and drops privileges before opening the window.

### Flags

| Flag | Meaning |
| --- | --- |
| `-web` | Serve the panel at `http://localhost:10086/` instead of opening a standalone window |
| `-v` | Log HID ACKs, write timeouts, and window fallback diagnostics |
| `-user NAME` | When started as root without `sudo`, specify which user runs the app |

## Build & Test

Standard build (includes native GTK3 + WebKit2GTK window support via runtime `dlopen`, with zero
direct GTK/WebKit link dependencies):

```sh
go build -ldflags "-s -w" -o furycube-g3-linux-bridge .
```

Static build without CGO (uses Chromium `--app` window or browser fallback):

```sh
CGO_ENABLED=0 go build -ldflags "-s -w" -o furycube-g3-linux-bridge .
```

Run tests (no hardware required):

```sh
go test ./...
```

## Security & Reliability

- **Least-privilege permissions.** `/dev/hidraw*` nodes are normally root-only. The app runs its
  UI and HTTP server unprivileged; only the minimal `-acl-helper` child runs as root via `pkexec`
  (or the parent process under `sudo`) to grant a temporary POSIX ACL for your UID, revoking it
  as soon as the app exits.
- **Loopback-only local server.** Listens exclusively on `127.0.0.1:10086` and `[::1]:10086`
  with strict `Host`/`Origin` validation and `Content-Security-Policy: default-src 'self'`.
- **Strict report allow-list.** Only forwards configuration report IDs (`0x04`, `0x05`, `0x06`,
  `0x08`, `0x09`, `0x0C`). Bootloader, calibration, and unknown reports (`0x10`, `0xA0`, `0x22`,
  etc.) are refused.
- **Serialized, ACK-paced writes.** Every HID write waits for the receiver's `0x50` ACK and
  enforces a cooldown gap so rapid multi-step updates (such as **Load & Apply**) do not
  overwrite the receiver's shared feature buffer mid-transfer.

## Limitations

- Settings read-back is not wired into the UI. The panel starts from defaults and stores your
  applied configuration and profiles locally in `~/.local/share/furycube-g3`. Changes made on
  another machine or via a hardware reset are not automatically mirrored.
- Keep at least one button mapped to **Left click** (enforced by both the UI and backend).
- Only one configurator should access the mouse's vendor `hidraw` interface at a time.

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| Banner shows **Device permission required** | Click **Unlock Device** and confirm the Polkit prompt (or run with `sudo`) |
| `pkexec not found` | Run with `sudo ./furycube-g3-linux-bridge`, or install Polkit / add a `udev` rule for `1d57:fa60` & `1d57:2266` |
| Status stays **Disconnected** or **Wake mouse** | Check the 2.4 GHz receiver (`1d57:fa60`) with `lsusb` and move the mouse to wake it |
| `could not listen on port 10086` | Another instance is already running; close it first |
| Window falls back to browser | Ensure `libwebkit2gtk-4.1.so.0` (or `4.0`) or a Chromium-family browser is installed, or run with `-v` to inspect fallback logs |

## Project Layout

| Path | Contents |
| --- | --- |
| `main.go` | CLI entry point, device monitor, serialized ACK-paced HID writer |
| `gui.go` | Local HTTP API, report encoders (`0x04`, `0x05`, `0x06`, `0x08`), embedded UI server |
| `ui/` | Control Center frontend (`index.html`, `style.css`, `app.js`) and app icons (`icon.svg`, `icon.png`) |
| `window.go`, `window_webkit*.go` | Cross-distro window launcher (GTK3 + WebKit2GTK `dlopen`, Chromium `--app`, XDG icon setup) |
| `hid.go` | `/sys/class/hidraw` discovery, report descriptor parser, `HIDIOCSFEATURE` wrapper |
| `broker.go`, `acl.go` | `pkexec -acl-helper` / `sudo` broker and temporary POSIX ACL grant/revoke |
| `docs/PROTOCOL.md` | Furycube G3 HID protocol notes |
| `*_test.go` | Unit tests (no hardware required) |

## License

MIT — see [LICENSE](LICENSE).

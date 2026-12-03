# Moonraker2MQTT

[![Go Version](https://img.shields.io/badge/Go-1.24.4-blue.svg)](https://golang.org/)
[![License: GPL-3.0](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)

A performant and robust bridge between Moonraker (Klipper) and MQTT, written in Go. This project enables seamless integration of your 3D printer with home automation systems like Home Assistant, Node-RED, or any other MQTT-compatible system.

[Français](README_FR.md)

## Supported targets

- **Hosted application:** Linux, Windows and macOS; existing runtime behavior is preserved.
- **Experimental firmware:** ESP32-S3 with TinyGo. The setup portal has been tested on the hardware listed below.

The ESP32-S3 work is currently on `feat/esp32s3-platform-structure`, not merged into `main`. Select this branch before following the source build instructions below. YAML, environment variables, file logs and systemd instructions apply to the hosted application only. See [ESP32-S3 firmware](#esp32-s3-firmware-experimental) for embedded settings and limitations.

## 🚀 Features

- **Bidirectional bridge**: Real-time communication between Moonraker and MQTT
- **Real-time monitoring**: Printer status, temperatures, print progress
- **Remote control**: Send G-code commands and control the printer via MQTT
- **Automatic reconnection**: Robust handling of network disconnections
- **Flexible configuration**: Support for environment variables and YAML files
- **Structured logging**: Advanced logging system with different levels
- **Multi-platform support**: Binaries available for Linux, Windows, and macOS (ARM64/AMD64)

## 📋 Table of Contents

- [Installation](#-installation)
- [Configuration](#-configuration)
- [Usage](#-usage)
- [MQTT Commands](#-mqtt-commands)
- [Integrations](#-integrations)
- [Development](#-development)
- [ESP32-S3 firmware](#esp32-s3-firmware-experimental)
- [Support](#-support)

## 🔧 Installation

### Pre-compiled binary

1. Download the latest binary from [GitHub releases](https://github.com/AC-CodeProd/moonraker2mqtt/releases)
2. Make it executable:
```bash
chmod +x moonraker2mqtt-*-linux-amd64
sudo mv moonraker2mqtt-*-linux-amd64 /usr/local/bin/moonraker2mqtt
```



### Build from source

```bash
git clone https://github.com/AC-CodeProd/moonraker2mqtt.git
cd moonraker2mqtt
git switch feat/esp32s3-platform-structure
go mod download
go build -o moonraker2mqtt ./cmd/moonraker2mqtt
```

## ⚙️ Configuration

### Generate default configuration

```bash
moonraker2mqtt -generate-config
```

### Configuration structure

```yaml
environment: development  # development | production | testing

moonraker:
  host: localhost                   # Moonraker IP address
  port: 7125                        # Moonraker port (default: 7125)
  api_key: ""                       # Moonraker API key (optional)
  ssl: false                        # Use HTTPS/WSS
  timeout: 30                       # Request timeout (seconds)
  auto_reconnect: true              # Automatic reconnection
  max_reconnect_attempts: 10        # Maximum number of attempts
  call_interval: 2                  # Monitoring interval (seconds)
  monitored_objects: |              # Klipper objects to monitor (JSON)
    {
      "print_stats": null,
      "toolhead": ["position"],
      "extruder": ["temperature", "target"],
      "heater_bed": ["temperature", "target"]
    }

mqtt:
  host: localhost                 # MQTT broker
  port: 1883                      # MQTT port (1883 non-TLS, 8883 TLS)
  username: ""                    # MQTT username
  password: ""                    # MQTT password  
  use_tls: false                  # Use TLS/SSL
  client_id: moonraker2mqtt       # MQTT client ID
  topic_prefix: moonraker         # Topic prefix
  qos: 0                          # Quality of service (0, 1, or 2)
  retain: false                   # Persistent messages
  auto_reconnect: true            # Automatic reconnection
  max_reconnect_attempts: 10      # Maximum number of attempts
  commands_enabled: true          # Allow MQTT commands

logging:
  level: info                     # debug | info | warn | error
  format: text                    # text | json
```

### Environment variables

All configuration options can be overridden by environment variables:

```bash
export MOONRAKER_HOST=192.168.1.100
export MQTT_HOST=192.168.1.200
export MQTT_USERNAME=homeassistant
export MQTT_PASSWORD=secretpassword
export LOG_LEVEL=debug
```

## 🎯 Usage

### Basic startup

```bash
# With default configuration
moonraker2mqtt

# With custom configuration file
moonraker2mqtt -config /path/to/config.yaml

# Show version
moonraker2mqtt -version
```

### MQTT topic structure

The bridge automatically publishes to these topics:

```
moonraker/
├── state                    # WebSocket connection state
├── server/info             # Moonraker server information
├── printer/info            # Printer information
├── klipper/state           # Klipper state (ready, error, etc.)
├── objects/
│   ├── print_stats         # Print statistics
│   ├── toolhead           # Print head position
│   ├── extruder           # Extruder temperatures
│   └── heater_bed         # Heated bed temperatures
├── notifications/          # Real-time Moonraker notifications
│   ├── print_started
│   ├── print_paused
│   └── ...
└── commands               # Topic for sending commands
```

### Examples of published data

**Printer state** (`moonraker/klipper/state`):
```
ready
```

**Print statistics** (`moonraker/objects/print_stats`):
```json
{
  "filename": "test_print.gcode",
  "total_duration": 1234.56,
  "print_duration": 1200.00,
  "filament_used": 125.45,
  "state": "printing",
  "message": "",
  "info": {
    "total_layer": 100,
    "current_layer": 45
  }
}
```

**Temperatures** (`moonraker/objects/extruder`):
```json
{
  "temperature": 210.2,
  "target": 210.0,
  "power": 0.8
}
```

## 🎮 MQTT Commands

MQTT commands use JSON payloads on `<topic_prefix>/commands` and require `mqtt.commands_enabled: true`. The examples below can change the printer state; use them only when that action is intended.

### Quick examples

```bash
# Pause print
mosquitto_pub -h localhost -t "moonraker/commands" \
  -m '{"command": "pause"}'

# Heat extruder
mosquitto_pub -h localhost -t "moonraker/commands" \
  -m '{"command": "set_temperature", "params": {"heater": "extruder", "target": 210}}'

# Custom G-code
mosquitto_pub -h localhost -t "moonraker/commands" \
  -m '{"command": "gcode", "params": {"script": "G28"}}'
```

## 🏠 Integrations

### Home Assistant

```yaml
# configuration.yaml
mqtt:
  sensor:
    - name: "Printer State"
      state_topic: "moonraker/klipper/state"
      icon: mdi:printer-3d
    
    - name: "Print Progress"
      state_topic: "moonraker/objects/print_stats"
      value_template: "{{ (value_json.print_duration / value_json.total_duration * 100) | round(1) }}"
      unit_of_measurement: "%"
    
    - name: "Extruder Temperature"
      state_topic: "moonraker/objects/extruder"
      value_template: "{{ value_json.temperature }}"
      unit_of_measurement: "°C"

  button:
    - name: "Pause Print"
      command_topic: "moonraker/commands"
      payload_press: '{"command": "pause"}'
    
    - name: "Resume Print"
      command_topic: "moonraker/commands" 
      payload_press: '{"command": "resume"}'
```

### Node-RED

Example Node-RED flow to monitor and control the printer:

```json
[
  {
    "id": "mqtt-in",
    "type": "mqtt in",
    "topic": "moonraker/objects/+",
    "qos": "0",
    "broker": "mqtt-broker"
  },
  {
    "id": "parse-json",
    "type": "json",
    "property": "payload"
  },
  {
    "id": "temperature-alert",
    "type": "switch",
    "property": "payload.temperature",
    "rules": [
      {"t": "gt", "v": "250"}
    ]
  }
]
```

## 🔄 Monitoring and Maintenance

### Logs

Logs are written to the `logs/` folder:

```bash
# Follow logs in real-time
tail -f logs/moonraker2mqtt.log

# Filter by level
grep "ERROR" logs/moonraker2mqtt.log
```

### Health metrics

The bridge exposes metrics via MQTT topics:

- `moonraker/state`: WebSocket connection state
- Structured logs with timestamps
- Automatic reconnections with exponential backoff

### systemd service

```ini
# /etc/systemd/system/moonraker2mqtt.service
[Unit]
Description=Moonraker to MQTT
After=network.target

[Service]
Type=simple
User=pi
Group=pi
WorkingDirectory=/opt/moonraker2mqtt
ExecStart=/usr/local/bin/moonraker2mqtt -config /opt/moonraker2mqtt/config.yaml
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable moonraker2mqtt
sudo systemctl start moonraker2mqtt
sudo systemctl status moonraker2mqtt
```

## 🛠 Development

### Prerequisites

- Go 1.24.4+

### Development environment setup

```bash
git clone https://github.com/AC-CodeProd/moonraker2mqtt.git
cd moonraker2mqtt
git switch feat/esp32s3-platform-structure

# Install dependencies
go mod download

# Run in development mode with Air (automatic reload)
go install github.com/air-verse/air@latest
air

# Tests
go test -v ./...

# Tests with coverage
go test -v -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### Local quality checks

Use **golangci-lint v2.4.0** with the committed `.golangci.yml`. Check the host
and hosted MCU adapters separately:

```sh
go test -count=1 ./...
go vet ./...
GOFLAGS=-buildvcs=false golangci-lint run ./...

go test -count=1 -tags=natiu,lowmem,native_storage_fixture ./...
go vet -tags=natiu,lowmem,native_storage_fixture ./...
GOFLAGS=-buildvcs=false golangci-lint run ./... --build-tags=natiu,lowmem,native_storage_fixture
```

The reusable CI lint workflow checks both profiles and gates PR automation and
hosted release builds. Adapter tags select Go-hosted tests, **not an ESP32-S3
execution or a TinyGo build**. Run `-race` on a compatible host; a runtime startup
failure such as `unsupported VMA range` does not validate the race detector.
Local results do not establish the CI status of an unpushed revision.

### Project structure

```text
cmd/moonraker2mqtt/        # Hosted CLI (Linux, Windows, macOS)
cmd/moonraker2mqtt-esp32/  # TinyGo ESP32-S3 entrypoint
bridge/                   # Shared application, topics, polling and commands
moonraker/                # Shared Moonraker JSON-RPC client
websocket/                # Shared transport; platform-specific resource limits
mqtt/interface.go         # Shared MQTT contract
mqtt/paho.go              # Hosted Paho adapter (!tinygo)
mqtt/natiu.go             # Firmware natiu adapter (tinygo or local natiu tests)
config/                   # Portable schemas/helpers; host-only YAML/env/fs loader
logger/                   # Portable contract/serial writer; host-only file logger
platform/host/            # Host assembly
platform/esp32s3/         # Link-time configuration and native Wi-Fi boot
utils/                    # Hosted application utilities
version/                  # Shared build metadata
```

### Contributing

1. Fork the project
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

### Multi-platform build

```bash
# Manual build for different architectures
GOOS=linux GOARCH=amd64 go build -o moonraker2mqtt-linux-amd64 ./cmd/moonraker2mqtt
GOOS=linux GOARCH=arm64 go build -o moonraker2mqtt-linux-arm64 ./cmd/moonraker2mqtt
GOOS=windows GOARCH=amd64 go build -o moonraker2mqtt-windows-amd64.exe ./cmd/moonraker2mqtt
GOOS=darwin GOARCH=amd64 go build -o moonraker2mqtt-darwin-amd64 ./cmd/moonraker2mqtt
GOOS=darwin GOARCH=arm64 go build -o moonraker2mqtt-darwin-arm64 ./cmd/moonraker2mqtt
```


## ESP32-S3 firmware (experimental)

### Requirements

- Waveshare ESP32-S3-Zero (ESP32-S3FH4R2) with ESP32-S3 chip revision **v0.2** and **4 MiB SPI flash**. The settings store requires JEDEC ID `0x464016` (`esptool flash-id`: `Manufacturer: 46`, `Device: 4016`). A board with a different chip revision or flash ID may display the portal but cannot save settings.
- A USB-C data cable and a trusted 2.4 GHz Wi-Fi network.
- Moonraker and a private MQTT broker reachable from the board; use their network addresses, not `localhost`.
- Python 3 with Espressif `esptool` v5 to flash the release image. Go and Docker are only needed if you build from source.

### Install from a GitHub release

Download `firmware-<version>-esp32-s3.bin` and `checksums.txt` from the same
GitHub release. The image contains no per-user configuration. Replace
`<version>` and the serial port below with the downloaded version and your port.

```sh
firmware='firmware-<version>-esp32-s3.bin'
port='/dev/ttyACM0'
awk -v file="$firmware" '$2 == file { print; found++ } END { if (found != 1) exit 1 }' checksums.txt > firmware.sha256 &&
  sha256sum -c firmware.sha256 &&
  python3 -m esptool --chip esp32s3 --port "$port" --baud 115200 --no-stub \
    --before usb-reset --after no-reset write-flash --flash-mode keep \
    --flash-freq keep --flash-size keep --no-compress 0x0 "$firmware"
```

On macOS, use `shasum -a 256 -c firmware.sha256` in place of `sha256sum -c`.
After a successful write, unplug and reconnect the board to boot normally.
When updating an existing installation, back up your settings first and do not
erase the whole flash: the settings sectors are outside the firmware image.

### Build from source

The Linux/Windows/macOS configuration, flags, Paho adapter, logs, topics and
commands are unchanged. The ESP32-S3 firmware includes an offline French setup
page and a two-slot settings store. On the supported board with both settings
sectors erased, the public image automatically opened the setup portal over
WPA2, assigned an IP address via DHCP, and served the setup form. No settings
were submitted in that test. Saving and verifying that settings persist across
a reboot were tested separately in forced setup mode.

Local builds require Go 1.24.4+, Make, Python 3 and Docker able to run the
pinned Linux/arm64 build image.

```sh
make test vet build
make test-firmware-adapter
make firmware
```

The build uses **stock TinyGo 0.45.0 / Go 1.27.4 / LLVM 22.1.4** from
`tinygo/tinygo@sha256:b1f394f58a77f2877c6085f39daf3205b978977b1e1c33ee7fbb80bbcb080d62`
(ARM64). No Go/TinyGo library, runtime or compiler sources are replaced.
Preload this exact image and populate the pinned module cache with `go mod download`;
the firmware build never pulls an image or downloads dependencies. `go.mod`
selects the official modules `github.com/soypat/lneto v0.3.2` and
`github.com/soypat/natiu-mqtt v0.7.0`, without replace directives or vendored
copies. The radio remains pinned to
`tinygo.org/x/espradio v0.0.0-20260930175736-9a37b24578da`.

`make firmware` mounts sources and modules read-only, disables networking, drops
capabilities, and runs as the invoking user with fresh writable caches in a new
private `FIRMWARE_OUTPUT` directory (default `build/stock-tinygo-0.45.0`). Choose a
new output directory for every build. It produces **`firmware.elf` and
`firmware-raw.bin`, not an installation-ready image**. Exited build containers
are removed automatically. The default `targets/esp32s3-settings.json` inherits
`esp32s3-supermini`, retaining the application linker, settings sectors, RTC
NOLOAD reservation and IRAM vectors. No usable PSRAM, second core or board LED
is assumed.

The release workflow verifies the RAM and appended XIP sections against the
ELF, sets the 4 MiB flash header, and updates the RAM digest. To format a local
build, run the same packager:

```sh
build_dir='build/stock-tinygo-0.45.0'
python3 targets/format-esp32s3.py --raw "$build_dir/firmware-raw.bin" \
  --elf "$build_dir/firmware.elf" --output "$build_dir/firmware-esp32-s3.bin"
```

Never flash `firmware-raw.bin`. Hardware capture and qualification tools are
not distributed in this repository.

### First configuration

Without saved settings or valid link-time fallback settings, join
`Moonraker-Setup` with the public initial WPA2 password `Bridge-3YMM6-J8AQV`,
then open `http://192.168.4.1`. No USB serial interaction is needed for setup.
Stay connected when prompted about missing Internet access and allow local
network access if the browser asks for it. Use `http://`, not `https://`.
Use the default password only in a trusted location: it is public and the portal
uses HTTP. The form requires a personal portal password (12–63 printable ASCII
characters, different from the default); it is saved with the settings on reboot
and used the next time the portal starts. To change it after setup, first
reopen the portal as described below, then enter a new password in the form.
It is never shown or prefilled. DHCP is enabled; automatic
captive DNS is not implemented.
The form covers Wi-Fi, Moonraker host/port/API key, MQTT host/port/authentication,
client ID, topic prefix, polling and opt-in commands. It sends secrets only in a
bounded JSON POST; there is no LAN administration server or secret readback.

**Save means stage → reboot → commit before radio initialization**, not flash
writes while Wi-Fi runs. HTTP 202 means pending, not durable. The next boot
prints `SETTINGS: durable record loaded` only after CRC validation/readback.
Stored settings override the existing optional `-X` settings (`WiFiSSID`,
`WiFiPassword`, `MoonrakerHost`, `MQTTHost`, etc.). An optional `SetupPassword`
build override can replace the public password on private images until a
personal password is saved. The AP is never open.

#### Reopen the portal after setup

**The public binary does not let you reopen the portal on demand once valid
settings have been saved.** To reopen it, build a temporary image with
`FIRMWARE_LDFLAGS='-X moonraker2mqtt/platform/esp32s3.ForceSetup=true'`, format it
as described above, and reflash the board. Preserve the two settings sectors
(`0x1fe000`–`0x1fffff`); do not erase the entire flash. Use the saved personal
portal password to connect if one has been set.

`ForceSetup` applies on every boot, including after saving. To resume normal
bridge operation, reflash the public binary or an image built without
`ForceSetup=true`, again preserving the settings sectors.

Corrupt, unsupported-version or ambiguous storage blocks normal saves (HTTP 409)
and offers a separate repair. To discard those records, fill in replacement
settings, check the explicit two-sector erase confirmation and confirm the
browser dialog. The authenticated bounded `/repair` POST stages a CRC-covered
repair operation; only the next boot erases/reinitializes the two reserved
settings slots. **Unknown versions are erased only with that confirmation.**
Back up evidence first if needed. I/O/readback failures do not authorize repair;
diagnose the storage instead. HTTP 202 is still not a durability claim, and an
interrupted repair may lose both old records; no automatic repair/retry occurs.

### Validation status and limits

The stock adaptation retains bounded MQTT subscriptions, streamed payloads,
borrowed WebSocket receive buffers, typed Klippy-state decoding with collision
fallback, reusable protocol workers and owned native TCP storage. Protocol
connections use a first-party `nativetcp` adapter over public lneto
`Conn.Configure`, `StackAsync.DialTCP` and `Conn.Abort`, not private additions
to TinyGo's `net`. Each protocol retains TX4096/RX1024/queue4 and one native
Conn. Retirement revokes admission, joins the frame-pump gate, aborts and drains
admitted calls before reopening; generation tokens reject stale streams and
setters. Invalid upstream registrations are bounded by the two TCP port slots
and compacted by public registration, not by a private detach API. Setup HTTP
still uses stock `net`; the adapter reports the configured local address.

The four exact-topic handlers are unchanged. An additional **16 SUBSCRIBE
requests per native MQTT client** budget allows four complete four-handler
rounds. Success, rejection and wrong-ID responses all consume a token. Before
request 17, the transport is closed and a recoverable error forces the ordinary
same-boot session path to join workers, create a fresh official Client, reconnect,
resubscribe and synchronize publications, even if the broker was healthy.
Unsolicited, malformed or wrong-ID SUBACK ends the receive generation before
another packet is decoded: a native append before application validation is
included in the bound. No SUBACK bytes are rewritten and no replacement MQTT
client is implemented. The session's existing 10-second grace remains unchanged.
This bounds a specific history/lifecycle resource, **not total heap or OOM risk**.
Transport diagnostics use application-clock TMW4/TMC3 events, not native clock
hooks; legacy native diagnostic/ELF bindings do not apply.

**JSON publication now always owns a standard `json.Marshal` result**, including
on the MCU. Publication remains synchronous, but the final owned JSON copy and
its allocation are restored. Private encoder leases and JSON/allocation-origin
hooks are absent; previous allocation savings and diagnostic producer bindings
must not be attributed to this firmware. This can increase allocation churn
and fragmentation pressure. No new MCU peak-heap, stack-margin or stability
claim is made.

Saved-settings Wi-Fi startup failure still requests a controlled reboot after
the existing 30-second post-error backoff. The native association call itself
is **not** made cancellable or time-bounded. MQTT/Moonraker reconnect and native
retirement remain distinct from Wi-Fi reboot recovery; no reboot-only MQTT
policy or abandoned recovery worker is substituted. Hosted behavior is unchanged.

**The stock MCU build and hardware qualification are separate gates.** Historical
one-hour observations used a modified toolchain and do not qualify this stock
firmware. Previous flash/static-RAM measurements are not current stock results.
No new installation, printer/broker traffic, settings write or physical test is
authorized or implied by host tests or successful compilation.

The two 4KiB settings sectors are `[0x1fe000, 0x200000)`, intentionally inside
the ROM's default 2MiB geometry on the actual 4MiB chip. The linker rejects image
overlap; no blind geometry patch is applied. RTC pending data is `NOLOAD` and is
excluded from image segments/BSS clearing. This is a statically checked layout,
**not yet proof of retained data across a physical reset**. The boot driver
checks chip/revision, legacy callback defaults, security state, core1 reset and
absence of PSRAM mappings; all flash access is sealed before starting radio.
Its cache-off wrapper and temporary exception vectors are IRAM/ROM-only.

Before flashing, obtain explicit authorization for the exact image and operation.
Settings erase/program qualification also requires separate authorization; no
full-chip erase or eFuse change is provided. The previously observed independent
ROM SHA warning is not claimed fixed by this stock adaptation.

Plain TCP MQTT and `ws://` only; QoS0; at most 4 exact-topic subscriptions,
4096-byte MQTT payloads, 256-byte topics, 4 queued incoming commands, 4 queued
WebSocket messages, 8 pending JSON-RPC requests and 16KiB incoming WebSocket
frames. No TLS, OTA, automatic captive discovery or watchdog qualification.
Wi-Fi initialization is attempted once per boot. **With valid saved settings,
a startup failure follows the controlled-reboot path described above**, not a
six-attempt fallback to setup. With only valid link-time fallback settings,
association/DHCP failures can be retried with 5–30 second backoff before recovery
setup after six failures; radio initialization or unsafe shutdown failures
require reset instead. Neither path erases durable settings. The local adapter
reserves two simultaneous TCP slots for MQTT and Moonraker and joins the packet
pump before replacing a failed pre-bridge stack. Association loss cancels the
bridge session and leads to a software reset, invalidating pending RTC data
while preserving durable settings. Ordinary MQTT/Moonraker service interruptions
use their reusable same-boot recovery paths, not this Wi-Fi reset policy. These
paths and two real in-memory lneto sockets are regression-tested and the adapter
compiles with the pinned driver; on-device recovery and long-running memory
behavior remain unqualified. No production printer or broker was contacted by tests.
Firmware and stored records contain plaintext secrets; keep build artifacts
private and use a trusted LAN/broker. Linux limits remain unchanged.

## 🐛 Troubleshooting

### Common issues

**WebSocket connection fails**:
```bash
# Check connectivity
curl http://moonraker-ip:7125/server/info

# Check logs
grep "WebSocket" logs/moonraker2mqtt.log
```

**MQTT connection fails**:
```bash
# Test MQTT connectivity
mosquitto_pub -h mqtt-broker -t test -m "hello"

# Check credentials
grep "MQTT" logs/moonraker2mqtt.log
```

**Performance**:
```bash
# Reduce monitoring interval
# In config.yaml: call_interval: 5  # instead of 2

# Limit monitored objects
# Modify monitored_objects to include only necessary objects
```

### Advanced debugging

```bash
# Debug mode
export LOG_LEVEL=debug
moonraker2mqtt

# Network trace
tcpdump -i any -w capture.pcap host moonraker-ip

# System metrics
htop
iotop
```

## 📄 License

This project is licensed under GPL-3.0. See the [LICENSE.txt](LICENSE.txt) file for more details.

## 🤝 Support

- 🐛 [GitHub Issues](https://github.com/AC-CodeProd/moonraker2mqtt/issues)

## 🎯 Roadmap

---

**Developed with ❤️ by [AC-CodeProd](https://github.com/AC-CodeProd)**
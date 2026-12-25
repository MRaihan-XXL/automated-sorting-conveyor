# Automated Sorting Conveyor

An ESP32-controlled sorting conveyor with a Go Fiber web dashboard. The ESP32
runs the motor, measures each item and publishes data over MQTT. The web
dashboard shows live counters, sensor values, status and serial logs.

**Course project — Group 3**

- Zaidan Nur Azhar
- Thufail Labib Asshidqi
- Muhammad Raihan Izzuddin Ismadi

## Overview

The system has three parts:

1. **ESP32 firmware** (`smart-conveyor.ino`) drives a 28BYJ-48 stepper through
   a ULN2003 driver, detects items with an IR barrier, measures height with an
   HC-SR04 sensor and reads brightness with an LDR and LED. It marks each item
   as `normal` or `reject` and beeps on a reject.
2. **Go Fiber dashboard** (`main.go`) subscribes to MQTT, keeps the latest data
   in memory, exposes a small HTTP API, and streams updates to the browser with
   Server-Sent Events (SSE).
3. **Static web UI** (`public/`) shows counters, the last result, conveyor
   status, MQTT status and a live serial monitor.

## Architecture

```
ESP32 firmware ──MQTT (public HiveMQ broker)──▶ Go Fiber server
  sensors, stepper, buzzer                      │  in-memory state
                                                ├─ GET  /api/state
                                                ├─ POST /api/control
                                                └─ GET  /events  (SSE)
                                                       │
                                                       ▼
                                                public/index.html + script.js
```

### MQTT topics and payloads

All topics use the prefix `conveyortesst` (spelling is part of the firmware
and server contract).

| Topic | Direction | Payload |
| --- | --- | --- |
| `conveyortesst/data` | ESP32 → server | `{"masuk":0,"normal":0,"reject":0,"tinggi":0.0,"ldr":0,"hasil":"-"}` |
| `conveyortesst/status` | ESP32 → server | `{"state":"on","mqtt_connected":true}` (retained) |
| `conveyortesst/serial` | ESP32 → server | Plain-text serial log line |
| `conveyortesst/control` | server → ESP32 | `{"cmd":"conveyor","state":"on"}` or `"off"` |

### HTTP API

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/login` | Login page |
| `POST` | `/api/login` | Create a dashboard session |
| `POST` | `/api/logout` | End the dashboard session |
| `GET` | `/` | Protected static web UI from `public/` |
| `GET` | `/api/state` | Current data, status and last 100 serial log lines |
| `POST` | `/api/control` | Body `{"state":"on"}` or `{"state":"off"}`. Any other value is treated as `off`. |
| `GET` | `/events` | SSE stream with `data`, `status` and `serial` events |

## Login

Open `http://localhost:3000/login`. A local `.env` file is used for database
and dashboard credentials. Copy `.env.example` to `.env`, then adjust the
values:

```dotenv
DB_HOST=127.0.0.1
DB_PORT=3306
DB_USER=root
DB_PASSWORD=
DB_NAME=smart_conveyor

CONVEYOR_USER=admin
CONVEYOR_PASSWORD=password_aman
```

The default `.env` credentials are `admin` / `admin123`. Environment variables
set directly in the shell take precedence over values in `.env`.

## Hardware

| Function | ESP32 pin | Notes |
| --- | --- | --- |
| IR barrier sensor | GPIO 27 | Input with pull-up; active LOW |
| HC-SR04 trigger | GPIO 19 | |
| HC-SR04 echo | GPIO 21 | Use a 1k/2k voltage divider |
| LDR | GPIO 34 | ADC1; safe while WiFi is active |
| LED for LDR | GPIO 4 | Lights the item during measurement |
| Buzzer | GPIO 25 | Passive buzzer, ~1 kHz |
| ULN2003 IN1–IN4 | GPIO 16, 17, 5, 18 | 28BYJ-48 stepper |

QC thresholds are compile-time constants in `smart-conveyor.ino`:
`SENSOR_HEIGHT_CM` (30 cm), `TINGGI_MIN_CM` / `TINGGI_MAX_CM` (8–12 cm) and
`LDR_MIN` / `LDR_MAX` (1500–3000). Calibrate them for your conveyor.

## Technology stack

- ESP32 Arduino framework, `PubSubClient`, `ArduinoJson` (v6.x), `AccelStepper`
- Go, Fiber v3, Eclipse Paho MQTT Go client
- MySQL and bcrypt
- Vanilla HTML/CSS/JavaScript, SSE

## Database and application modules

The server stores credentials and operational history in MySQL database
`smart_conveyor`. Database settings are in `config/database.json` and can be
overridden with `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, and `DB_NAME`.
The application attempts to create the configured database when MySQL's
configured account has permission.

The Go code is separated into modules:

- `main.go` - application startup
- `types.go` - MQTT topics and payload types
- `hub.go` - live state and SSE broadcaster
- `database.go` - MySQL schema and data access
- `auth.go` - login, logout and authentication middleware
- `mqtt.go` - MQTT subscriptions
- `server.go` - HTTP routes and server

Passwords are stored as bcrypt hashes. The default `admin` / `admin123`
credentials are inserted on first startup and can be changed with
`CONVEYOR_USER` and `CONVEYOR_PASSWORD`.

When conveyor control is set to `on`, a conveyor operating session is started.
MQTT data received while that session is active is stored in
`conveyor_readings`. Setting control to `off` closes the session. Protected
history endpoints are:

- `GET /api/sessions`
- `GET /api/sessions/:id/readings`

## Getting started

### 1. Firmware

1. Open `smart-conveyor.ino` in the Arduino IDE with the ESP32 board package.
2. Install the libraries `PubSubClient`, `ArduinoJson` (v6.x) and
   `AccelStepper`.
3. Replace `WIFI_SSID` and `WIFI_PASS` with your network credentials. Do not
   commit real credentials.
4. Select the ESP32 board and port, then upload.

### 2. Dashboard server

Requirements: Go 1.27.3 or newer (see `go.mod`).

```bash
go mod download
go run .
```

The server listens on `http://localhost:3000`. Open it in a browser and check
that the connection indicator shows the SSE stream is connected.

## Testing

There are no automated tests in this repository yet. Basic manual checks:

1. Start the server and open `http://localhost:3000`.
2. Confirm `/api/state` returns `data`, `status` and `serial`.
3. Send `POST /api/control` with `{"state":"off"}` and confirm the ESP32
   publishes `state: off` on `conveyortesst/status`.

## Security and safety limitations

This is a course prototype. Review these points before any real use:

- **Prototype session authentication.** Dashboard routes and APIs are protected
  by an in-memory session cookie. Sessions are lost when the server restarts;
  use a persistent/session store and HTTPS for production.
- **Public, unauthenticated MQTT broker.** The firmware and server use
  `broker.hivemq.com` on plain TCP port 1883 with a shared topic prefix. Any
  third party can publish to the same topics. Use a private broker with
  credentials and TLS for non-demo use.
- **No MQTT publish timeout in the server.** `POST /api/control` waits for the
  publish acknowledgement without a timeout.
- **Software control only.** There is no hardware emergency stop, interlock or
  watchdog in the code. The conveyor starts automatically at boot before WiFi
  connects. Do not treat this as a safety-rated machine.
- **No physical test evidence in this repository.** The code paths exist, but
  physical sorting accuracy, sensor calibration and motor timing were not
  verified here.
- **State is in memory only.** Restarting the server loses the cached data and
  serial logs.

## Future work

- Add authentication and a local-only control path for `/api/control`.
- Move to a private MQTT broker with TLS and per-device credentials.
- Add a hardware emergency stop and a publish timeout in the Go server.
- Add unit tests for the HTTP handlers and payload validation.
- Add a license if the team wants to publish reuse terms.

Link Laporan : <https://docs.google.com/document/d/1T7DRrPrXE0nCBPDcrX7IGKnc_rQSDms3>

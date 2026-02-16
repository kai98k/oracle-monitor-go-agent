# Oracle Monitor Go Agent

A lightweight, single-binary Oracle database monitoring agent written in Go. It collects key database metrics and exposes them in **Prometheus** format, making it easy to integrate with Grafana, Alertmanager, or any Prometheus-compatible stack.

## Features

- **Tablespace monitoring** — usage percentage, total/used/free space
- **Resource monitoring** — cursors, sessions, and processes with configurable thresholds
- **Alert Log monitoring** — real-time detection of ORA-errors, warnings, and custom patterns
- **RMAN backup checking** — tracks backup health, age, success/failure counts
- **Prometheus metrics endpoint** — standard `/metrics` output, ready to scrape
- **REST API** — JSON endpoints for status, alert log errors, and backup details
- **Built-in web dashboard** — simple overview page at `/`
- **Single binary, no CGO** — pure Go Oracle driver, easy cross-compilation
- **Graceful shutdown** — handles OS signals cleanly
- **Log rotation** — built-in log file management

## Quick Start

### Prerequisites

- Go 1.21+ (for building from source)
- An Oracle database with a monitoring user (read-only access)

### Build

```bash
# Linux
CGO_ENABLED=0 go build -o oracle-monitor -ldflags="-s -w" ./cmd/agent

# Cross-compile from Windows to Linux
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o oracle-monitor -ldflags="-s -w" ./cmd/agent
```

### Configure

```bash
cp configs/config.example.yaml config.yaml
# Edit config.yaml with your database host, port, service name, and alert log path
```

### Run

```bash
export DB_PASSWORD="<your_db_password>"
./oracle-monitor -config config.yaml
```

The agent starts an HTTP server (default `:8080`) with the following endpoints:

| Endpoint | Description |
| -------- | ----------- |
| `GET /health` | Health check (returns `OK` if database is reachable) |
| `GET /metrics` | Prometheus metrics |
| `GET /api/status` | Full status in JSON |
| `GET /api/alertlog/errors` | Recent Alert Log errors |
| `GET /api/alertlog/stats` | Alert Log statistics |
| `GET /api/backup/status` | RMAN backup status |
| `GET /api/backup/stats` | Backup statistics |
| `GET /` | Web UI dashboard |

## Configuration

See [configs/config.example.yaml](configs/config.example.yaml) for a fully commented example.

Key sections:

| Section | Description |
| ------- | ----------- |
| `server` | HTTP listen address and port |
| `database` | Oracle connection details (host, port, service_name, username) |
| `metrics` | Collection interval and alert thresholds |
| `alertlog` | Alert Log file path, check interval, custom patterns |
| `backup` | RMAN backup check interval, max age, archive log check |
| `logging` | Log file path, rotation size, retention |

> **Note:** The database password is read from the `DB_PASSWORD` environment variable — it is never stored in the config file.

## Database Permissions

Create a dedicated read-only monitoring user:

```sql
CREATE USER <monitor_user> IDENTIFIED BY "<password>";
GRANT CONNECT, CREATE SESSION TO <monitor_user>;
GRANT SELECT_CATALOG_ROLE TO <monitor_user>;
```

## Prometheus Metrics

### Basic

- `oracle_up` — Database availability (1 = up, 0 = down)
- `oracle_tablespace_usage_percent{tablespace="..."}` — Tablespace usage (%)
- `oracle_tablespace_size_mb` / `oracle_tablespace_used_mb` / `oracle_tablespace_free_mb`
- `oracle_cursor_usage_percent` / `oracle_session_usage_percent` / `oracle_process_usage_percent`

### Alert Log

- `oracle_alertlog_errors_total` — Total errors detected
- `oracle_alertlog_warnings_total` — Total warnings detected
- `oracle_alertlog_errors_by_type` — Errors grouped by type

### Backup

- `oracle_backup_healthy` — Overall backup health (1 = healthy)
- `oracle_backup_age_hours` — Hours since last successful backup
- `oracle_backup_total` / `oracle_backup_successful` / `oracle_backup_failed`
- `oracle_backup_size_gb` — Total backup size
- `oracle_backup_avg_duration_mins` — Average backup duration

## Deployment

For production deployment as a systemd service, see [DEPLOYMENT_GUIDE.md](DEPLOYMENT_GUIDE.md).

## Project Structure

```text
├── cmd/agent/main.go           # Entry point
├── internal/
│   ├── config/                 # YAML config loading
│   ├── database/               # Oracle connection management
│   ├── metrics/                # Prometheus metrics collection
│   │   ├── collector.go        # Core collector loop
│   │   ├── tablespace.go       # Tablespace metrics
│   │   ├── resource.go         # Cursor/session/process metrics
│   │   └── utils.go            # Formatting helpers
│   ├── alertlog/               # Alert Log file monitoring
│   ├── backup/                 # RMAN backup status checker
│   └── server/                 # HTTP server and REST API
├── configs/
│   └── config.example.yaml     # Example configuration
├── DEPLOYMENT_GUIDE.md         # Production deployment guide
└── PROJECT_OVERVIEW.md         # Architecture overview
```

## Tech Stack

- **Go** — compiled, single binary
- **[go-ora](https://github.com/sijms/go-ora)** — pure Go Oracle database driver (no CGO / Oracle Instant Client needed)
- **[lumberjack](https://github.com/natefinch/lumberjack)** — log file rotation
- **[yaml.v3](https://gopkg.in/yaml.v3)** — YAML config parsing

## License

MIT

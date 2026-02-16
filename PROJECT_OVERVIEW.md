# Oracle Monitor — Project Overview

## Introduction

Oracle Monitor is a lightweight Oracle database monitoring agent written in Go. It exports metrics in Prometheus format via an HTTP endpoint.

## Architecture

```text
┌─────────────────────────────────────────────────────────────┐
│                        main.go                              │
│  - CLI argument parsing                                     │
│  - Component initialization and lifecycle management        │
└─────────────────────────────────────────────────────────────┘
                              │
          ┌───────────────────┼───────────────────┐
          ▼                   ▼                   ▼
┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐
│     config      │ │    database     │ │     server      │
│  - Load config  │ │  - Connection   │ │  - HTTP server  │
│  - Setup logger │ │    management   │ │  - Health check │
└─────────────────┘ └─────────────────┘ └─────────────────┘
                              │
          ┌───────────────────┼───────────────────┐
          ▼                   ▼                   ▼
┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐
│    metrics      │ │    alertlog     │ │     backup      │
│  - Collector    │ │  - Log monitor  │ │  - RMAN checker │
│  - Tablespace   │ │  - Error detect │ │  - Status check │
│  - Resources    │ │                 │ │                 │
└─────────────────┘ └─────────────────┘ └─────────────────┘
```

## Modules

### cmd/agent/main.go

- Application entry point
- Initializes all components
- Manages component lifecycle

### internal/config

- Configuration file loading and parsing (YAML)
- Log system setup (automatic rotation via lumberjack)

### internal/database

- Oracle database connection management
- Connection pool configuration
- Connection health checks

### internal/metrics

- **collector.go** — Core metrics collector, periodic collection and storage
- **tablespace.go** — Tablespace usage and capacity monitoring
- **resource.go** — Cursor, session, and process usage monitoring
- **utils.go** — Prometheus formatting utilities

### internal/alertlog

- Oracle Alert Log monitoring
- Error and warning event detection

### internal/backup

- RMAN backup status checking
- Backup integrity verification

### internal/server

- HTTP server
- `/health` — Health check endpoint
- `/metrics` — Prometheus metrics endpoint
- `/` — Web UI dashboard

## Monitored Metrics

### Database Status

| Metric | Type | Description |
| ------ | ---- | ----------- |
| oracle_up | gauge | Database availability (1=up, 0=down) |

### Tablespace

| Metric | Type | Description |
| ------ | ---- | ----------- |
| oracle_tablespace_usage_percent | gauge | Usage percentage |
| oracle_tablespace_size_mb | gauge | Total capacity (MB) |
| oracle_tablespace_used_mb | gauge | Used space (MB) |
| oracle_tablespace_free_mb | gauge | Free space (MB) |

### Resource Usage

| Metric | Type | Description |
| ------ | ---- | ----------- |
| oracle_cursor_usage_percent | gauge | Cursor usage (%) |
| oracle_cursor_max | gauge | Max cursors |
| oracle_cursor_current | gauge | Current cursors |
| oracle_session_usage_percent | gauge | Session usage (%) |
| oracle_session_max | gauge | Max sessions |
| oracle_session_current | gauge | Current sessions |
| oracle_process_usage_percent | gauge | Process usage (%) |
| oracle_process_max | gauge | Max processes |
| oracle_process_current | gauge | Current processes |

## Tech Stack

- **Language**: Go 1.21+
- **Database Driver**: github.com/sijms/go-ora/v2 (pure Go, no CGO required)
- **Log Rotation**: gopkg.in/natefinch/lumberjack.v2
- **Config Parsing**: gopkg.in/yaml.v3

## Key Features

1. **Single binary** — No external dependencies, easy to deploy
2. **Cross-platform build** — Supports Windows-to-Linux cross-compilation
3. **Low resource footprint** — Lightweight design
4. **Prometheus compatible** — Standard metrics format
5. **Automatic log rotation** — Built-in log management
6. **Graceful shutdown** — Signal handling support

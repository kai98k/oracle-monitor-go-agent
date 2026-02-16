# Oracle Monitor Deployment Guide

## Directory Structure

```
oracle-monitor/
├── cmd/agent/main.go              # Entry point
├── internal/
│   ├── config/config.go           # Configuration management
│   ├── database/connection.go     # Database connection
│   ├── metrics/
│   │   ├── collector.go           # Metrics collector core
│   │   ├── tablespace.go          # Tablespace metrics
│   │   ├── resource.go            # Cursor/Session/Process metrics
│   │   └── utils.go               # Utility functions
│   ├── alertlog/monitor.go        # Alert Log monitoring
│   ├── backup/checker.go          # Backup status checker
│   └── server/server.go           # HTTP server + REST API
├── configs/config.example.yaml    # Example configuration
├── go.mod
├── DEPLOYMENT_GUIDE.md            # This document
└── PROJECT_OVERVIEW.md            # Project overview
```

## Build

### Cross-compile from Windows

```powershell
go mod download

$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

go build -o oracle-monitor-linux-amd64 -ldflags="-s -w" ./cmd/agent
```

### Build on Linux

```bash
CGO_ENABLED=0 go build -o oracle-monitor -ldflags="-s -w" ./cmd/agent
```

## Deployment

### 1. Prepare directories

```bash
mkdir -p /opt/oracle-monitor/logs
```

### 2. Copy files

```bash
# Copy binary
cp oracle-monitor-linux-amd64 /opt/oracle-monitor/oracle-monitor
chmod +x /opt/oracle-monitor/oracle-monitor

# Copy and customize configuration
cp configs/config.example.yaml /opt/oracle-monitor/config.yaml
# Edit config.yaml with your database connection details
```

### 3. Find the Alert Log path

Run this SQL on the Oracle server:

```sql
SELECT value FROM v$diag_info WHERE name = 'Diag Trace';
```

Then update `alertlog.path` in your `config.yaml`.

### 4. Set the database password

```bash
export DB_PASSWORD="<your_db_password>"
```

### 5. Create a systemd service

Create `/etc/systemd/system/oracle-monitor.service`:

```ini
[Unit]
Description=Oracle Database Monitor Agent
After=network.target

[Service]
Type=simple
User=<your_oracle_user>
Group=<your_oracle_group>
Environment="DB_PASSWORD=<your_db_password>"
WorkingDirectory=/opt/oracle-monitor
ExecStart=/opt/oracle-monitor/oracle-monitor -config /opt/oracle-monitor/config.yaml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

### 6. Start the service

```bash
sudo systemctl daemon-reload
sudo systemctl enable oracle-monitor
sudo systemctl start oracle-monitor
```

## Verification

```bash
# Health check
curl http://localhost:8080/health

# Prometheus metrics
curl http://localhost:8080/metrics

# Full status (JSON)
curl http://localhost:8080/api/status | jq

# Alert Log errors
curl http://localhost:8080/api/alertlog/errors | jq

# Alert Log statistics
curl http://localhost:8080/api/alertlog/stats | jq

# Backup status
curl http://localhost:8080/api/backup/status | jq

# Backup statistics
curl http://localhost:8080/api/backup/stats | jq
```

## REST API Endpoints

| Endpoint | Description |
|----------|-------------|
| GET /health | Health check |
| GET /metrics | Prometheus metrics |
| GET /api/status | Full status (JSON) |
| GET /api/alertlog/errors | Alert Log error list |
| GET /api/alertlog/stats | Alert Log statistics |
| GET /api/backup/status | Backup status |
| GET /api/backup/stats | Backup statistics |

## Configuration Reference

### Server

| Key | Description | Default |
|-----|-------------|---------|
| server.host | Listen address | 0.0.0.0 |
| server.port | HTTP port | 8080 |

### Database

| Key | Description | Default |
|-----|-------------|---------|
| database.host | Oracle host | localhost |
| database.port | Oracle listener port | 1521 |
| database.service_name | Service name | ORCL |

### Metrics

| Key | Description | Default |
|-----|-------------|---------|
| metrics.enabled | Enable metrics collection | true |
| metrics.interval | Collection interval (seconds) | 60 |
| metrics.thresholds.tablespace | Tablespace alert threshold (%) | 80 |
| metrics.thresholds.cursor | Cursor alert threshold (%) | 80 |
| metrics.thresholds.session | Session alert threshold (%) | 80 |
| metrics.thresholds.process | Process alert threshold (%) | 80 |

### Alert Log

| Key | Description | Default |
|-----|-------------|---------|
| alertlog.enabled | Enable Alert Log monitoring | true |
| alertlog.path | Alert Log file path | — |
| alertlog.interval | Check interval (seconds) | 30 |
| alertlog.max_lines | Max recent error lines | 100 |
| alertlog.patterns | Custom error patterns (regex) | Built-in |

### Backup

| Key | Description | Default |
|-----|-------------|---------|
| backup.enabled | Enable backup checking | true |
| backup.interval | Check interval (seconds) | 3600 |
| backup.max_age_hours | Max backup age (hours) | 48 |
| backup.check_archive | Check archive log backups | true |

### Logging

| Key | Description | Default |
|-----|-------------|---------|
| logging.output_path | Log file path | — |
| logging.max_size | Max log size (MB) | 100 |
| logging.max_backups | Rotated file count | 3 |
| logging.max_age | Retention days | 7 |

## Database Permissions

The monitoring user requires the following grants:

```sql
CREATE USER <monitor_user> IDENTIFIED BY "<password>";
GRANT CONNECT, CREATE SESSION TO <monitor_user>;
GRANT SELECT_CATALOG_ROLE TO <monitor_user>;
```

## Prometheus Metrics

### Basic Metrics
- `oracle_up` — Database availability (1 = up, 0 = down)
- `oracle_tablespace_usage_percent` — Tablespace usage (%)
- `oracle_tablespace_size_mb` — Tablespace total size (MB)
- `oracle_tablespace_used_mb` — Tablespace used (MB)
- `oracle_tablespace_free_mb` — Tablespace free (MB)
- `oracle_cursor_usage_percent` — Cursor usage (%)
- `oracle_session_usage_percent` — Session usage (%)
- `oracle_process_usage_percent` — Process usage (%)

### Alert Log Metrics
- `oracle_alertlog_errors_total` — Total error count
- `oracle_alertlog_warnings_total` — Total warning count
- `oracle_alertlog_errors_by_type` — Errors by type

### Backup Metrics
- `oracle_backup_healthy` — Backup health status
- `oracle_backup_age_hours` — Backup age (hours)
- `oracle_backup_total` — Total backup count
- `oracle_backup_successful` — Successful backup count
- `oracle_backup_failed` — Failed backup count
- `oracle_backup_size_gb` — Backup size (GB)
- `oracle_backup_avg_duration_mins` — Average duration (minutes)

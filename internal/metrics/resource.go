package metrics

import (
	"context"
	"fmt"
	"log"

	"oracle-monitor/internal/config"
	"oracle-monitor/internal/database"
)

// CollectCursorMetrics collects cursor usage metrics.
func CollectCursorMetrics(ctx context.Context, cfg *config.Config, timestamp int64) (string, int) {
	var metrics string
	alertCount := 0

	var maxCursors, currentCursors int
	var cursorErr error

	maxCursorQuery := `SELECT value FROM v$parameter WHERE name = 'open_cursors'`
	if err := database.GetDB().QueryRowContext(ctx, maxCursorQuery).Scan(&maxCursors); err != nil {
		log.Printf("Max cursor query failed: %v", err)
		cursorErr = err
	}

	currentCursorQuery := `
		SELECT MAX(a.value)
		FROM v$sesstat a, v$statname b
		WHERE a.statistic# = b.statistic# AND b.name = 'opened cursors current'
	`
	if err := database.GetDB().QueryRowContext(ctx, currentCursorQuery).Scan(&currentCursors); err != nil {
		log.Printf("Current cursor query failed: %v", err)
		cursorErr = err
	}

	if cursorErr == nil && maxCursors > 0 {
		usagePct := float64(currentCursors) / float64(maxCursors) * 100
		metrics += "# HELP oracle_cursor_usage_percent Cursor usage percentage (0-100)\n"
		metrics += "# TYPE oracle_cursor_usage_percent gauge\n"
		metrics += fmt.Sprintf("oracle_cursor_usage_percent{service=\"%s\"} %.2f %d\n",
			cfg.Database.ServiceName, usagePct, timestamp)

		metrics += "# HELP oracle_cursor_max Maximum number of open cursors allowed (count)\n"
		metrics += "# TYPE oracle_cursor_max gauge\n"
		metrics += fmt.Sprintf("oracle_cursor_max{service=\"%s\"} %d %d\n",
			cfg.Database.ServiceName, maxCursors, timestamp)

		metrics += "# HELP oracle_cursor_current Current number of open cursors (count)\n"
		metrics += "# TYPE oracle_cursor_current gauge\n"
		metrics += fmt.Sprintf("oracle_cursor_current{service=\"%s\"} %d %d\n\n",
			cfg.Database.ServiceName, currentCursors, timestamp)

		// Check threshold
		if int(usagePct) >= cfg.Metrics.Thresholds.Cursor {
			log.Printf("ALERT: Cursor usage %.2f%% (threshold %d%%)",
				usagePct, cfg.Metrics.Thresholds.Cursor)
			alertCount++
		}
	}

	return metrics, alertCount
}

// CollectSessionMetrics collects session usage metrics.
func CollectSessionMetrics(ctx context.Context, cfg *config.Config, timestamp int64) (string, int) {
	var metrics string
	alertCount := 0

	var maxSessions, currentSessions int
	var sessionErr error

	maxSessionQuery := `SELECT value FROM v$parameter WHERE name = 'sessions'`
	if err := database.GetDB().QueryRowContext(ctx, maxSessionQuery).Scan(&maxSessions); err != nil {
		log.Printf("Max session query failed: %v", err)
		sessionErr = err
	}

	currentSessionQuery := `SELECT COUNT(*) FROM v$session`
	if err := database.GetDB().QueryRowContext(ctx, currentSessionQuery).Scan(&currentSessions); err != nil {
		log.Printf("Current session query failed: %v", err)
		sessionErr = err
	}

	if sessionErr == nil && maxSessions > 0 {
		usagePct := float64(currentSessions) / float64(maxSessions) * 100
		metrics += "# HELP oracle_session_usage_percent Session usage percentage (0-100)\n"
		metrics += "# TYPE oracle_session_usage_percent gauge\n"
		metrics += fmt.Sprintf("oracle_session_usage_percent{service=\"%s\"} %.2f %d\n",
			cfg.Database.ServiceName, usagePct, timestamp)

		metrics += "# HELP oracle_session_max Maximum number of concurrent sessions allowed (count)\n"
		metrics += "# TYPE oracle_session_max gauge\n"
		metrics += fmt.Sprintf("oracle_session_max{service=\"%s\"} %d %d\n",
			cfg.Database.ServiceName, maxSessions, timestamp)

		metrics += "# HELP oracle_session_current Current number of active sessions (count)\n"
		metrics += "# TYPE oracle_session_current gauge\n"
		metrics += fmt.Sprintf("oracle_session_current{service=\"%s\"} %d %d\n\n",
			cfg.Database.ServiceName, currentSessions, timestamp)

		// Check threshold
		if int(usagePct) >= cfg.Metrics.Thresholds.Session {
			log.Printf("ALERT: Session usage %.2f%% (threshold %d%%)",
				usagePct, cfg.Metrics.Thresholds.Session)
			alertCount++
		}
	}

	return metrics, alertCount
}

// CollectProcessMetrics collects process usage metrics.
func CollectProcessMetrics(ctx context.Context, cfg *config.Config, timestamp int64) (string, int) {
	var metrics string
	alertCount := 0

	var maxProcesses, currentProcesses int
	var processErr error

	maxProcessQuery := `SELECT value FROM v$parameter WHERE name = 'processes'`
	if err := database.GetDB().QueryRowContext(ctx, maxProcessQuery).Scan(&maxProcesses); err != nil {
		log.Printf("Max process query failed: %v", err)
		processErr = err
	}

	currentProcessQuery := `SELECT COUNT(*) FROM v$process`
	if err := database.GetDB().QueryRowContext(ctx, currentProcessQuery).Scan(&currentProcesses); err != nil {
		log.Printf("Current process query failed: %v", err)
		processErr = err
	}

	if processErr == nil && maxProcesses > 0 {
		usagePct := float64(currentProcesses) / float64(maxProcesses) * 100
		metrics += "# HELP oracle_process_usage_percent Process usage percentage (0-100)\n"
		metrics += "# TYPE oracle_process_usage_percent gauge\n"
		metrics += fmt.Sprintf("oracle_process_usage_percent{service=\"%s\"} %.2f %d\n",
			cfg.Database.ServiceName, usagePct, timestamp)

		metrics += "# HELP oracle_process_max Maximum number of processes allowed (count)\n"
		metrics += "# TYPE oracle_process_max gauge\n"
		metrics += fmt.Sprintf("oracle_process_max{service=\"%s\"} %d %d\n",
			cfg.Database.ServiceName, maxProcesses, timestamp)

		metrics += "# HELP oracle_process_current Current number of running processes (count)\n"
		metrics += "# TYPE oracle_process_current gauge\n"
		metrics += fmt.Sprintf("oracle_process_current{service=\"%s\"} %d %d\n",
			cfg.Database.ServiceName, currentProcesses, timestamp)

		// Check threshold
		if int(usagePct) >= cfg.Metrics.Thresholds.Process {
			log.Printf("ALERT: Process usage %.2f%% (threshold %d%%)",
				usagePct, cfg.Metrics.Thresholds.Process)
			alertCount++
		}
	}

	return metrics, alertCount
}

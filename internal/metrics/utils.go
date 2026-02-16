package metrics

import (
	"fmt"

	"oracle-monitor/internal/config"
)

// FormatDatabaseStatus formats the database status metric.
func FormatDatabaseStatus(cfg *config.Config, dbUp int, timestamp int64) string {
	var metrics string

	metrics += "# HELP oracle_up Oracle database is up\n"
	metrics += "# TYPE oracle_up gauge\n"
	metrics += fmt.Sprintf("oracle_up{instance=\"%s:%d\",service=\"%s\"} %d %d\n\n",
		cfg.Database.Host, cfg.Database.Port, cfg.Database.ServiceName, dbUp, timestamp)

	return metrics
}

// FormatGauge formats a gauge-type metric.
func FormatGauge(name, help, service string, value float64, timestamp int64) string {
	var metrics string
	metrics += fmt.Sprintf("# HELP %s %s\n", name, help)
	metrics += fmt.Sprintf("# TYPE %s gauge\n", name)
	metrics += fmt.Sprintf("%s{service=\"%s\"} %.2f %d\n", name, service, value, timestamp)
	return metrics
}

// FormatGaugeWithLabels formats a gauge-type metric with custom labels.
func FormatGaugeWithLabels(name string, labels map[string]string, value float64, timestamp int64) string {
	labelStr := ""
	first := true
	for k, v := range labels {
		if !first {
			labelStr += ","
		}
		labelStr += fmt.Sprintf("%s=\"%s\"", k, v)
		first = false
	}
	return fmt.Sprintf("%s{%s} %.2f %d\n", name, labelStr, value, timestamp)
}

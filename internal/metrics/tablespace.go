package metrics

import (
	"context"
	"fmt"
	"log"

	"oracle-monitor/internal/config"
	"oracle-monitor/internal/database"
)

// CollectTablespaceMetrics collects tablespace usage metrics.
func CollectTablespaceMetrics(ctx context.Context, cfg *config.Config, timestamp int64) (string, int) {
	var metrics string
	alertCount := 0

	// Tablespace monitoring - usage and capacity
	metrics += "# HELP oracle_tablespace_usage_percent Tablespace usage percentage (0-100)\n"
	metrics += "# TYPE oracle_tablespace_usage_percent gauge\n"
	metrics += "# HELP oracle_tablespace_size_mb Total tablespace size in megabytes\n"
	metrics += "# TYPE oracle_tablespace_size_mb gauge\n"
	metrics += "# HELP oracle_tablespace_used_mb Used tablespace size in megabytes\n"
	metrics += "# TYPE oracle_tablespace_used_mb gauge\n"
	metrics += "# HELP oracle_tablespace_free_mb Free tablespace size in megabytes\n"
	metrics += "# TYPE oracle_tablespace_free_mb gauge\n"

	tsQuery := `
		SELECT
			a.tablespace_name,
			ROUND(a.bytes_alloc/1024/1024, 2) as size_mb,
			ROUND((a.bytes_alloc - NVL(b.bytes_free,0))/1024/1024, 2) as used_mb,
			ROUND(NVL(b.bytes_free,0)/1024/1024, 2) as free_mb,
			100 - ROUND((NVL(b.bytes_free,0)/a.bytes_alloc)*100,2) as usage_pct
		FROM (SELECT tablespace_name, SUM(bytes) bytes_alloc
		      FROM dba_data_files GROUP BY tablespace_name) a,
		     (SELECT tablespace_name, SUM(bytes) bytes_free
		      FROM dba_free_space GROUP BY tablespace_name) b
		WHERE a.tablespace_name=b.tablespace_name
		ORDER BY usage_pct DESC
	`

	rows, err := database.GetDB().QueryContext(ctx, tsQuery)
	if err != nil {
		log.Printf("Tablespace query failed: %v", err)
		return metrics + "\n", alertCount
	}
	defer rows.Close()

	for rows.Next() {
		var tablespace string
		var sizeMB, usedMB, freeMB, usagePct float64
		if err := rows.Scan(&tablespace, &sizeMB, &usedMB, &freeMB, &usagePct); err != nil {
			log.Printf("Tablespace row scan failed: %v", err)
			continue
		}

		// Usage percentage
		metrics += fmt.Sprintf("oracle_tablespace_usage_percent{tablespace=\"%s\",service=\"%s\"} %.2f %d\n",
			tablespace, cfg.Database.ServiceName, usagePct, timestamp)

		// Total size (MB)
		metrics += fmt.Sprintf("oracle_tablespace_size_mb{tablespace=\"%s\",service=\"%s\"} %.2f %d\n",
			tablespace, cfg.Database.ServiceName, sizeMB, timestamp)

		// Used size (MB)
		metrics += fmt.Sprintf("oracle_tablespace_used_mb{tablespace=\"%s\",service=\"%s\"} %.2f %d\n",
			tablespace, cfg.Database.ServiceName, usedMB, timestamp)

		// Free space (MB)
		metrics += fmt.Sprintf("oracle_tablespace_free_mb{tablespace=\"%s\",service=\"%s\"} %.2f %d\n",
			tablespace, cfg.Database.ServiceName, freeMB, timestamp)

		// Check threshold
		if int(usagePct) >= cfg.Metrics.Thresholds.Tablespace {
			log.Printf("ALERT: Tablespace %s usage %.2f%% (%.2f GB / %.2f GB, free %.2f MB, threshold %d%%)",
				tablespace, usagePct, usedMB/1024, sizeMB/1024, freeMB, cfg.Metrics.Thresholds.Tablespace)
			alertCount++
		}
	}

	return metrics + "\n", alertCount
}

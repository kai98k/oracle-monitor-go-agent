package backup

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"

	"oracle-monitor/internal/config"
	"oracle-monitor/internal/database"
)

// BackupJob holds information about a single backup job.
type BackupJob struct {
	SessionKey     int64     `json:"session_key"`
	InputType      string    `json:"input_type"`
	Status         string    `json:"status"`
	StartTime      time.Time `json:"start_time"`
	EndTime        time.Time `json:"end_time"`
	DurationMins   float64   `json:"duration_mins"`
	InputSizeGB    float64   `json:"input_size_gb"`
	OutputSizeGB   float64   `json:"output_size_gb"`
	CompressionPct float64   `json:"compression_pct"`
}

// BackupStatus holds the current backup health status.
type BackupStatus struct {
	LastFullBackup     *BackupJob `json:"last_full_backup,omitempty"`
	LastIncrBackup     *BackupJob `json:"last_incr_backup,omitempty"`
	LastArchiveBackup  *BackupJob `json:"last_archive_backup,omitempty"`
	FullBackupAgeHours float64    `json:"full_backup_age_hours"`
	IncrBackupAgeHours float64    `json:"incr_backup_age_hours"`
	ArchBackupAgeHours float64    `json:"arch_backup_age_hours"`
	IsHealthy          bool       `json:"is_healthy"`
	Alerts             []string   `json:"alerts,omitempty"`
}

// Stats holds backup statistics.
type Stats struct {
	TotalBackups     int         `json:"total_backups"`
	SuccessfulCount  int         `json:"successful_count"`
	FailedCount      int         `json:"failed_count"`
	TotalSizeGB      float64     `json:"total_size_gb"`
	AvgDurationMins  float64     `json:"avg_duration_mins"`
	LastCheck        time.Time   `json:"last_check"`
	RecentJobs       []BackupJob `json:"recent_jobs,omitempty"`
}

// Checker periodically checks RMAN backup status.
type Checker struct {
	config   *config.Config
	stopChan chan struct{}
	status   BackupStatus
	stats    Stats
	mu       sync.RWMutex
}

// NewChecker creates a new backup checker.
func NewChecker(cfg *config.Config) *Checker {
	return &Checker{
		config:   cfg,
		stopChan: make(chan struct{}),
		status: BackupStatus{
			IsHealthy: true,
		},
		stats: Stats{
			RecentJobs: make([]BackupJob, 0),
		},
	}
}

// Start begins periodic backup status checking.
func (c *Checker) Start() {
	if !c.config.Backup.Enabled {
		log.Printf("Backup checking is disabled")
		return
	}

	log.Printf("Backup checking started")

	interval := c.config.Backup.Interval
	if interval <= 0 {
		interval = 3600 // Default 1 hour
	}

	ticker := time.NewTicker(time.Duration(interval) * time.Second)
	defer ticker.Stop()

	// Check immediately on start
	c.checkBackupStatus()

	for {
		select {
		case <-ticker.C:
			c.checkBackupStatus()
		case <-c.stopChan:
			log.Printf("Backup checking stopped")
			return
		}
	}
}

// Stop stops backup checking.
func (c *Checker) Stop() {
	close(c.stopChan)
}

// checkBackupStatus queries and analyzes backup status.
func (c *Checker) checkBackupStatus() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c.mu.Lock()
	defer c.mu.Unlock()

	c.status.Alerts = nil
	c.status.IsHealthy = true

	// Query RMAN backup history
	jobs, err := c.queryBackupJobs(ctx)
	if err != nil {
		log.Printf("Backup status query failed: %v", err)
		c.status.Alerts = append(c.status.Alerts, fmt.Sprintf("Query failed: %v", err))
		c.status.IsHealthy = false
		return
	}

	c.stats.RecentJobs = jobs
	c.stats.LastCheck = time.Now()

	// Analyze backup status
	c.analyzeBackupStatus(jobs)

	// Check backup age
	c.checkBackupAge()

	if c.status.IsHealthy {
		log.Printf("Backup check completed: healthy")
	} else {
		log.Printf("Backup check completed: %d alert(s)", len(c.status.Alerts))
	}
}

// queryBackupJobs queries RMAN backup job history.
func (c *Checker) queryBackupJobs(ctx context.Context) ([]BackupJob, error) {
	query := `
		SELECT * FROM (
			SELECT
				SESSION_KEY,
				INPUT_TYPE,
				STATUS,
				START_TIME,
				END_TIME,
				ROUND((END_TIME - START_TIME) * 24 * 60, 2) as DURATION_MINS,
				ROUND(INPUT_BYTES / 1024 / 1024 / 1024, 2) as INPUT_SIZE_GB,
				ROUND(OUTPUT_BYTES / 1024 / 1024 / 1024, 2) as OUTPUT_SIZE_GB
			FROM V$RMAN_BACKUP_JOB_DETAILS
			WHERE START_TIME > SYSDATE - 30
			ORDER BY START_TIME DESC
		) WHERE ROWNUM <= 50
	`

	db := database.GetDB()
	if db == nil {
		return nil, fmt.Errorf("database connection not initialized")
	}

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []BackupJob
	for rows.Next() {
		var job BackupJob
		var startTime, endTime sql.NullTime
		var duration, inputSize, outputSize sql.NullFloat64

		if err := rows.Scan(
			&job.SessionKey,
			&job.InputType,
			&job.Status,
			&startTime,
			&endTime,
			&duration,
			&inputSize,
			&outputSize,
		); err != nil {
			continue
		}

		if startTime.Valid {
			job.StartTime = startTime.Time
		}
		if endTime.Valid {
			job.EndTime = endTime.Time
		}
		if duration.Valid {
			job.DurationMins = duration.Float64
		}
		if inputSize.Valid {
			job.InputSizeGB = inputSize.Float64
		}
		if outputSize.Valid {
			job.OutputSizeGB = outputSize.Float64
		}

		// Calculate compression ratio
		if job.InputSizeGB > 0 {
			job.CompressionPct = (1 - job.OutputSizeGB/job.InputSizeGB) * 100
		}

		jobs = append(jobs, job)
	}

	return jobs, nil
}

// analyzeBackupStatus analyzes backup job results.
func (c *Checker) analyzeBackupStatus(jobs []BackupJob) {
	c.stats.TotalBackups = len(jobs)
	c.stats.SuccessfulCount = 0
	c.stats.FailedCount = 0
	c.stats.TotalSizeGB = 0
	var totalDuration float64

	for _, job := range jobs {
		if job.Status == "COMPLETED" || job.Status == "COMPLETED WITH WARNINGS" {
			c.stats.SuccessfulCount++
			c.stats.TotalSizeGB += job.OutputSizeGB
			totalDuration += job.DurationMins
		} else if job.Status == "FAILED" || job.Status == "FAILED WITH ERRORS" {
			c.stats.FailedCount++
		}

		// Find the most recent backup of each type
		switch job.InputType {
		case "DB FULL":
			if c.status.LastFullBackup == nil {
				jobCopy := job
				c.status.LastFullBackup = &jobCopy
			}
		case "DB INCR":
			if c.status.LastIncrBackup == nil {
				jobCopy := job
				c.status.LastIncrBackup = &jobCopy
			}
		case "ARCHIVELOG":
			if c.status.LastArchiveBackup == nil {
				jobCopy := job
				c.status.LastArchiveBackup = &jobCopy
			}
		}
	}

	// Calculate average duration
	if c.stats.SuccessfulCount > 0 {
		c.stats.AvgDurationMins = totalDuration / float64(c.stats.SuccessfulCount)
	}

	// Check for recent failures
	for _, job := range jobs {
		if job.Status == "FAILED" || job.Status == "FAILED WITH ERRORS" {
			// Only care about failures in the last 7 days
			if time.Since(job.StartTime).Hours() < 168 {
				c.status.Alerts = append(c.status.Alerts,
					fmt.Sprintf("Backup failed: %s at %s", job.InputType, job.StartTime.Format("2006-01-02 15:04")))
				c.status.IsHealthy = false
			}
		}
	}
}

// checkBackupAge checks whether backups are overdue.
func (c *Checker) checkBackupAge() {
	maxAgeHours := c.config.Backup.MaxAgeHours
	if maxAgeHours <= 0 {
		maxAgeHours = 48 // Default 48 hours
	}

	now := time.Now()

	// Check full backup age
	if c.status.LastFullBackup != nil {
		c.status.FullBackupAgeHours = now.Sub(c.status.LastFullBackup.EndTime).Hours()
		if c.status.FullBackupAgeHours > float64(maxAgeHours)*7 { // Full backups allow longer interval
			c.status.Alerts = append(c.status.Alerts,
				fmt.Sprintf("Full backup overdue: %.1f hours ago (threshold: %d hours)", c.status.FullBackupAgeHours, maxAgeHours*7))
			c.status.IsHealthy = false
		}
	} else {
		c.status.Alerts = append(c.status.Alerts, "No full backup found")
		c.status.IsHealthy = false
	}

	// Check incremental backup age
	if c.status.LastIncrBackup != nil {
		c.status.IncrBackupAgeHours = now.Sub(c.status.LastIncrBackup.EndTime).Hours()
		if c.status.IncrBackupAgeHours > float64(maxAgeHours) {
			c.status.Alerts = append(c.status.Alerts,
				fmt.Sprintf("Incremental backup overdue: %.1f hours ago (threshold: %d hours)", c.status.IncrBackupAgeHours, maxAgeHours))
			c.status.IsHealthy = false
		}
	}

	// Check archive log backup age
	if c.config.Backup.CheckArchive && c.status.LastArchiveBackup != nil {
		c.status.ArchBackupAgeHours = now.Sub(c.status.LastArchiveBackup.EndTime).Hours()
		if c.status.ArchBackupAgeHours > float64(maxAgeHours)/2 { // Archive backups require more frequent checks
			c.status.Alerts = append(c.status.Alerts,
				fmt.Sprintf("Archive log backup overdue: %.1f hours ago (threshold: %d hours)", c.status.ArchBackupAgeHours, maxAgeHours/2))
			c.status.IsHealthy = false
		}
	}
}

// GetStatus returns the current backup status.
func (c *Checker) GetStatus() BackupStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Copy alerts
	alerts := make([]string, len(c.status.Alerts))
	copy(alerts, c.status.Alerts)

	return BackupStatus{
		LastFullBackup:     c.status.LastFullBackup,
		LastIncrBackup:     c.status.LastIncrBackup,
		LastArchiveBackup:  c.status.LastArchiveBackup,
		FullBackupAgeHours: c.status.FullBackupAgeHours,
		IncrBackupAgeHours: c.status.IncrBackupAgeHours,
		ArchBackupAgeHours: c.status.ArchBackupAgeHours,
		IsHealthy:          c.status.IsHealthy,
		Alerts:             alerts,
	}
}

// GetStats returns backup statistics.
func (c *Checker) GetStats() Stats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Copy recent jobs
	recentJobs := make([]BackupJob, len(c.stats.RecentJobs))
	copy(recentJobs, c.stats.RecentJobs)

	return Stats{
		TotalBackups:    c.stats.TotalBackups,
		SuccessfulCount: c.stats.SuccessfulCount,
		FailedCount:     c.stats.FailedCount,
		TotalSizeGB:     c.stats.TotalSizeGB,
		AvgDurationMins: c.stats.AvgDurationMins,
		LastCheck:       c.stats.LastCheck,
		RecentJobs:      recentJobs,
	}
}

// GetMetrics returns Prometheus-formatted metrics.
func (c *Checker) GetMetrics(timestamp int64) string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var metrics string
	service := c.config.Database.ServiceName

	// Backup health (1=healthy, 0=unhealthy)
	healthyVal := 0
	if c.status.IsHealthy {
		healthyVal = 1
	}
	metrics += "# HELP oracle_backup_healthy Backup health status (1=healthy, 0=unhealthy)\n"
	metrics += "# TYPE oracle_backup_healthy gauge\n"
	metrics += fmt.Sprintf("oracle_backup_healthy{service=\"%s\"} %d %d\n", service, healthyVal, timestamp)

	// Backup age
	metrics += "# HELP oracle_backup_age_hours Hours since last backup\n"
	metrics += "# TYPE oracle_backup_age_hours gauge\n"
	metrics += fmt.Sprintf("oracle_backup_age_hours{service=\"%s\",type=\"full\"} %.2f %d\n",
		service, c.status.FullBackupAgeHours, timestamp)
	metrics += fmt.Sprintf("oracle_backup_age_hours{service=\"%s\",type=\"incremental\"} %.2f %d\n",
		service, c.status.IncrBackupAgeHours, timestamp)
	metrics += fmt.Sprintf("oracle_backup_age_hours{service=\"%s\",type=\"archivelog\"} %.2f %d\n",
		service, c.status.ArchBackupAgeHours, timestamp)

	// Backup counts
	metrics += "# HELP oracle_backup_total Total number of backups in last 30 days\n"
	metrics += "# TYPE oracle_backup_total counter\n"
	metrics += fmt.Sprintf("oracle_backup_total{service=\"%s\"} %d %d\n",
		service, c.stats.TotalBackups, timestamp)

	metrics += "# HELP oracle_backup_successful Successful backups in last 30 days\n"
	metrics += "# TYPE oracle_backup_successful counter\n"
	metrics += fmt.Sprintf("oracle_backup_successful{service=\"%s\"} %d %d\n",
		service, c.stats.SuccessfulCount, timestamp)

	metrics += "# HELP oracle_backup_failed Failed backups in last 30 days\n"
	metrics += "# TYPE oracle_backup_failed counter\n"
	metrics += fmt.Sprintf("oracle_backup_failed{service=\"%s\"} %d %d\n",
		service, c.stats.FailedCount, timestamp)

	metrics += "# HELP oracle_backup_size_gb Total backup size in GB\n"
	metrics += "# TYPE oracle_backup_size_gb gauge\n"
	metrics += fmt.Sprintf("oracle_backup_size_gb{service=\"%s\"} %.2f %d\n",
		service, c.stats.TotalSizeGB, timestamp)

	metrics += "# HELP oracle_backup_avg_duration_mins Average backup duration in minutes\n"
	metrics += "# TYPE oracle_backup_avg_duration_mins gauge\n"
	metrics += fmt.Sprintf("oracle_backup_avg_duration_mins{service=\"%s\"} %.2f %d\n",
		service, c.stats.AvgDurationMins, timestamp)

	return metrics
}

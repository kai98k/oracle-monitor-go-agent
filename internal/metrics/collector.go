package metrics

import (
	"context"
	"log"
	"sync"
	"time"

	"oracle-monitor/internal/config"
	"oracle-monitor/internal/database"
)

var (
	lastMetrics string
	metricsMu   sync.RWMutex
)

// Collector periodically collects Oracle database metrics.
type Collector struct {
	config   *config.Config
	stopChan chan struct{}
}

// NewCollector creates a new metrics collector.
func NewCollector(cfg *config.Config) *Collector {
	return &Collector{
		config:   cfg,
		stopChan: make(chan struct{}),
	}
}

// Start begins periodic metrics collection.
func (c *Collector) Start() {
	ticker := time.NewTicker(time.Duration(c.config.Metrics.Interval) * time.Second)
	defer ticker.Stop()

	// Collect immediately on start
	c.generateMetrics()

	for {
		select {
		case <-ticker.C:
			c.generateMetrics()
		case <-c.stopChan:
			log.Printf("Metrics collection stopped")
			return
		}
	}
}

// Stop stops metrics collection.
func (c *Collector) Stop() {
	close(c.stopChan)
}

// GetLastMetrics returns the most recently collected metrics.
func GetLastMetrics() string {
	metricsMu.RLock()
	defer metricsMu.RUnlock()
	return lastMetrics
}

// generateMetrics collects all metrics and stores them.
func (c *Collector) generateMetrics() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var metrics string
	timestamp := time.Now().UnixMilli()
	alertCount := 0

	// Check database connection
	dbUp := 1
	if err := database.Ping(ctx); err != nil {
		dbUp = 0
		log.Printf("Database connection failed: %v", err)
	}

	// Database status
	metrics += FormatDatabaseStatus(c.config, dbUp, timestamp)

	// If database is unavailable, return early
	if dbUp == 0 {
		metricsMu.Lock()
		lastMetrics = metrics
		metricsMu.Unlock()
		return
	}

	// Tablespace metrics
	tsMetrics, tsAlerts := CollectTablespaceMetrics(ctx, c.config, timestamp)
	metrics += tsMetrics
	alertCount += tsAlerts

	// Cursor usage
	cursorMetrics, cursorAlerts := CollectCursorMetrics(ctx, c.config, timestamp)
	metrics += cursorMetrics
	alertCount += cursorAlerts

	// Session usage
	sessionMetrics, sessionAlerts := CollectSessionMetrics(ctx, c.config, timestamp)
	metrics += sessionMetrics
	alertCount += sessionAlerts

	// Process usage
	processMetrics, processAlerts := CollectProcessMetrics(ctx, c.config, timestamp)
	metrics += processMetrics
	alertCount += processAlerts

	metricsMu.Lock()
	lastMetrics = metrics
	metricsMu.Unlock()

	if alertCount > 0 {
		log.Printf("Metrics collection completed (%d alert(s))", alertCount)
	} else {
		log.Printf("Metrics collection completed")
	}
}

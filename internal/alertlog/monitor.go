package alertlog

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"oracle-monitor/internal/config"
)

// ErrorEntry represents an Alert Log error entry.
type ErrorEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	Pattern   string    `json:"pattern"`
}

// Stats holds Alert Log statistics.
type Stats struct {
	TotalErrors   int            `json:"total_errors"`
	TotalWarnings int            `json:"total_warnings"`
	ErrorsByType  map[string]int `json:"errors_by_type"`
	LastCheck     time.Time      `json:"last_check"`
	LastError     *ErrorEntry    `json:"last_error,omitempty"`
}

// Monitor watches the Oracle Alert Log for errors and warnings.
type Monitor struct {
	config       *config.Config
	stopChan     chan struct{}
	patterns     []*regexp.Regexp
	errors       []ErrorEntry
	stats        Stats
	mu           sync.RWMutex
	lastPosition int64
	lastFileSize int64
}

// Default error patterns
var defaultPatterns = []string{
	`ORA-\d{5}`,           // Oracle error codes
	`(?i)error`,           // ERROR keyword
	`(?i)fatal`,           // FATAL keyword
	`(?i)warning`,         // WARNING keyword
	`(?i)corrupt`,         // Corruption related
	`(?i)fail(ed|ure)?`,   // Failure related
	`(?i)cannot\s+\w+`,    // cannot xxx
	`(?i)unable\s+to`,     // unable to xxx
	`(?i)shutdown`,        // Shutdown related
	`(?i)terminated`,      // Termination related
}

// NewMonitor creates a new Alert Log monitor.
func NewMonitor(cfg *config.Config) *Monitor {
	m := &Monitor{
		config:   cfg,
		stopChan: make(chan struct{}),
		errors:   make([]ErrorEntry, 0),
		stats: Stats{
			ErrorsByType: make(map[string]int),
		},
	}

	// Compile regex patterns
	patterns := cfg.AlertLog.Patterns
	if len(patterns) == 0 {
		patterns = defaultPatterns
	}

	for _, p := range patterns {
		if re, err := regexp.Compile(p); err == nil {
			m.patterns = append(m.patterns, re)
		} else {
			log.Printf("Invalid regex pattern '%s': %v", p, err)
		}
	}

	return m
}

// Start begins Alert Log monitoring.
func (m *Monitor) Start() {
	if !m.config.AlertLog.Enabled {
		log.Printf("Alert Log monitoring is disabled")
		return
	}

	if m.config.AlertLog.Path == "" {
		log.Printf("Alert Log path not configured")
		return
	}

	log.Printf("Alert Log monitoring started: %s", m.config.AlertLog.Path)

	interval := m.config.AlertLog.Interval
	if interval <= 0 {
		interval = 30 // Default 30 seconds
	}

	ticker := time.NewTicker(time.Duration(interval) * time.Second)
	defer ticker.Stop()

	// Initial check, start from end of file
	m.initPosition()
	m.checkAlertLog()

	for {
		select {
		case <-ticker.C:
			m.checkAlertLog()
		case <-m.stopChan:
			log.Printf("Alert Log monitoring stopped")
			return
		}
	}
}

// Stop stops Alert Log monitoring.
func (m *Monitor) Stop() {
	close(m.stopChan)
}

// initPosition initializes the file position (start from end).
func (m *Monitor) initPosition() {
	file, err := os.Open(m.config.AlertLog.Path)
	if err != nil {
		log.Printf("Failed to open Alert Log: %v", err)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return
	}

	m.lastPosition = info.Size()
	m.lastFileSize = info.Size()
}

// checkAlertLog reads new content from the Alert Log.
func (m *Monitor) checkAlertLog() {
	file, err := os.Open(m.config.AlertLog.Path)
	if err != nil {
		log.Printf("Failed to open Alert Log: %v", err)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		log.Printf("Failed to get file info: %v", err)
		return
	}

	currentSize := info.Size()

	// File was truncated or rotated, start from beginning
	if currentSize < m.lastFileSize {
		log.Printf("Alert Log was rotated, reading from beginning")
		m.lastPosition = 0
	}

	// No new content
	if currentSize <= m.lastPosition {
		m.lastFileSize = currentSize
		return
	}

	// Read from last position
	_, err = file.Seek(m.lastPosition, io.SeekStart)
	if err != nil {
		log.Printf("Failed to seek in file: %v", err)
		return
	}

	scanner := bufio.NewScanner(file)
	var currentTimestamp time.Time
	newErrors := 0
	newWarnings := 0

	for scanner.Scan() {
		line := scanner.Text()

		// Try to parse timestamp
		if ts := m.parseTimestamp(line); !ts.IsZero() {
			currentTimestamp = ts
		}

		// Check error patterns
		for _, re := range m.patterns {
			if match := re.FindString(line); match != "" {
				entry := ErrorEntry{
					Timestamp: currentTimestamp,
					Message:   line,
					Pattern:   match,
				}

				// Determine level
				upperMatch := strings.ToUpper(match)
				if strings.HasPrefix(upperMatch, "ORA-") {
					entry.Level = "ERROR"
					newErrors++
				} else if strings.Contains(upperMatch, "WARNING") {
					entry.Level = "WARNING"
					newWarnings++
				} else if strings.Contains(upperMatch, "FATAL") {
					entry.Level = "FATAL"
					newErrors++
				} else if strings.Contains(upperMatch, "ERROR") {
					entry.Level = "ERROR"
					newErrors++
				} else {
					entry.Level = "WARNING"
					newWarnings++
				}

				m.addError(entry)
				break // Only record once per line
			}
		}
	}

	// Update position
	newPosition, _ := file.Seek(0, io.SeekCurrent)
	m.lastPosition = newPosition
	m.lastFileSize = currentSize

	// Update stats
	m.mu.Lock()
	m.stats.LastCheck = time.Now()
	m.mu.Unlock()

	if newErrors > 0 || newWarnings > 0 {
		log.Printf("Alert Log: found %d error(s), %d warning(s)", newErrors, newWarnings)
	}
}

// parseTimestamp attempts to parse a timestamp from a log line.
func (m *Monitor) parseTimestamp(line string) time.Time {
	// Common Oracle Alert Log timestamp formats
	formats := []string{
		"2006-01-02T15:04:05.000000-07:00", // ISO 8601
		"Mon Jan 02 15:04:05 2006",          // Unix format
		"2006-01-02 15:04:05",               // Simple format
	}

	for _, format := range formats {
		if t, err := time.Parse(format, strings.TrimSpace(line)); err == nil {
			return t
		}
	}

	return time.Time{}
}

// addError adds an error entry to the list.
func (m *Monitor) addError(entry ErrorEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Append to list
	m.errors = append(m.errors, entry)

	// Limit list size
	maxLines := m.config.AlertLog.MaxLines
	if maxLines <= 0 {
		maxLines = 100
	}
	if len(m.errors) > maxLines {
		m.errors = m.errors[len(m.errors)-maxLines:]
	}

	// Update stats
	if entry.Level == "ERROR" || entry.Level == "FATAL" {
		m.stats.TotalErrors++
	} else {
		m.stats.TotalWarnings++
	}

	// Count error types
	if strings.HasPrefix(entry.Pattern, "ORA-") {
		m.stats.ErrorsByType[entry.Pattern]++
	} else {
		m.stats.ErrorsByType[entry.Level]++
	}

	m.stats.LastError = &entry
}

// GetErrors returns the recent error list.
func (m *Monitor) GetErrors() []ErrorEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]ErrorEntry, len(m.errors))
	copy(result, m.errors)
	return result
}

// GetStats returns Alert Log statistics.
func (m *Monitor) GetStats() Stats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Copy map
	errorsByType := make(map[string]int)
	for k, v := range m.stats.ErrorsByType {
		errorsByType[k] = v
	}

	return Stats{
		TotalErrors:   m.stats.TotalErrors,
		TotalWarnings: m.stats.TotalWarnings,
		ErrorsByType:  errorsByType,
		LastCheck:     m.stats.LastCheck,
		LastError:     m.stats.LastError,
	}
}

// GetMetrics returns Prometheus-formatted metrics.
func (m *Monitor) GetMetrics(timestamp int64) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var metrics string

	metrics += "# HELP oracle_alertlog_errors_total Total number of errors detected in alert log\n"
	metrics += "# TYPE oracle_alertlog_errors_total counter\n"
	metrics += fmt.Sprintf("oracle_alertlog_errors_total{service=\"%s\"} %d %d\n",
		m.config.Database.ServiceName, m.stats.TotalErrors, timestamp)

	metrics += "# HELP oracle_alertlog_warnings_total Total number of warnings detected in alert log\n"
	metrics += "# TYPE oracle_alertlog_warnings_total counter\n"
	metrics += fmt.Sprintf("oracle_alertlog_warnings_total{service=\"%s\"} %d %d\n",
		m.config.Database.ServiceName, m.stats.TotalWarnings, timestamp)

	// Errors by type
	metrics += "# HELP oracle_alertlog_errors_by_type Errors by type (ORA-xxxxx)\n"
	metrics += "# TYPE oracle_alertlog_errors_by_type counter\n"
	for errType, count := range m.stats.ErrorsByType {
		metrics += fmt.Sprintf("oracle_alertlog_errors_by_type{service=\"%s\",type=\"%s\"} %d %d\n",
			m.config.Database.ServiceName, errType, count, timestamp)
	}

	return metrics
}

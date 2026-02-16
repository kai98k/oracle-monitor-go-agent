package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"oracle-monitor/internal/alertlog"
	"oracle-monitor/internal/backup"
	"oracle-monitor/internal/config"
	"oracle-monitor/internal/database"
	"oracle-monitor/internal/metrics"
)

// FullStatus holds the complete system status.
type FullStatus struct {
	Status        string               `json:"status"`
	Timestamp     time.Time            `json:"timestamp"`
	Database      DatabaseStatus       `json:"database"`
	AlertLog      *alertlog.Stats      `json:"alertlog,omitempty"`
	Backup        *backup.BackupStatus `json:"backup,omitempty"`
	MetricsStatus MetricsStatus        `json:"metrics"`
}

// DatabaseStatus holds database connection info.
type DatabaseStatus struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	ServiceName string `json:"service_name"`
	Connected   bool   `json:"connected"`
}

// MetricsStatus holds metrics collection info.
type MetricsStatus struct {
	Enabled  bool `json:"enabled"`
	Interval int  `json:"interval"`
}

// Server is the HTTP server.
type Server struct {
	config        *config.Config
	httpServer    *http.Server
	alertMonitor  *alertlog.Monitor
	backupChecker *backup.Checker
	onShutdown    func()
}

// NewServer creates a new HTTP server.
func NewServer(cfg *config.Config, alertMon *alertlog.Monitor, backupCheck *backup.Checker, onShutdown func()) *Server {
	return &Server{
		config:        cfg,
		alertMonitor:  alertMon,
		backupChecker: backupCheck,
		onShutdown:    onShutdown,
	}
}

// Start starts the HTTP server.
func (s *Server) Start() {
	// Basic endpoints
	http.HandleFunc("/health", s.handleHealth)
	http.HandleFunc("/metrics", s.handleMetrics)
	http.HandleFunc("/", s.handleRoot)

	// REST API endpoints
	http.HandleFunc("/api/status", s.handleAPIStatus)
	http.HandleFunc("/api/alertlog/errors", s.handleAlertLogErrors)
	http.HandleFunc("/api/alertlog/stats", s.handleAlertLogStats)
	http.HandleFunc("/api/backup/status", s.handleBackupStatus)
	http.HandleFunc("/api/backup/stats", s.handleBackupStats)

	addr := fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)
	s.httpServer = &http.Server{
		Addr:         addr,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// Graceful shutdown
	go func() {
		sigint := make(chan os.Signal, 1)
		signal.Notify(sigint, os.Interrupt, syscall.SIGTERM)
		<-sigint

		log.Println("Received shutdown signal, shutting down gracefully...")

		// Invoke shutdown callback
		if s.onShutdown != nil {
			s.onShutdown()
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := s.httpServer.Shutdown(ctx); err != nil {
			log.Printf("HTTP server shutdown error: %v", err)
		}
	}()

	log.Printf("HTTP server started: http://%s", addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP server error: %v", err)
	}
}

// handleHealth performs a health check.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := database.Ping(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, "Database connection failed")
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "OK")
}

// handleMetrics serves Prometheus metrics.
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")

	// Base metrics
	metricsStr := metrics.GetLastMetrics()

	// Alert Log metrics
	if s.alertMonitor != nil && s.config.AlertLog.Enabled {
		metricsStr += "\n" + s.alertMonitor.GetMetrics(time.Now().UnixMilli())
	}

	// Backup metrics
	if s.backupChecker != nil && s.config.Backup.Enabled {
		metricsStr += "\n" + s.backupChecker.GetMetrics(time.Now().UnixMilli())
	}

	fmt.Fprint(w, metricsStr)
}

// handleRoot serves the web dashboard.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	html := `<!DOCTYPE html>
<html>
<head>
    <title>Oracle Monitor</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 40px; background: #f5f5f5; }
        .container { max-width: 800px; margin: 0 auto; background: white; padding: 30px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; border-bottom: 2px solid #0066cc; padding-bottom: 10px; }
        h2 { color: #666; margin-top: 30px; }
        ul { line-height: 2; }
        li { margin: 5px 0; }
        a { color: #0066cc; text-decoration: none; }
        a:hover { text-decoration: underline; }
        .status { display: inline-block; padding: 4px 12px; border-radius: 4px; font-weight: bold; }
        .status.running { background: #d4edda; color: #155724; }
        .endpoint { font-family: monospace; background: #f8f9fa; padding: 2px 6px; border-radius: 3px; }
        .section { margin: 20px 0; padding: 15px; background: #f8f9fa; border-radius: 4px; }
        .info { color: #666; font-size: 14px; }
    </style>
</head>
<body>
    <div class="container">
        <h1>Oracle Database Monitor</h1>
        <p>Status: <span class="status running">Running</span></p>

        <h2>Basic Endpoints</h2>
        <ul>
            <li><a href="/health" class="endpoint">/health</a> - Health check</li>
            <li><a href="/metrics" class="endpoint">/metrics</a> - Prometheus metrics</li>
        </ul>

        <h2>REST API Endpoints</h2>
        <ul>
            <li><a href="/api/status" class="endpoint">/api/status</a> - Complete status (JSON)</li>
            <li><a href="/api/alertlog/errors" class="endpoint">/api/alertlog/errors</a> - Alert Log errors</li>
            <li><a href="/api/alertlog/stats" class="endpoint">/api/alertlog/stats</a> - Alert Log statistics</li>
            <li><a href="/api/backup/status" class="endpoint">/api/backup/status</a> - Backup status</li>
            <li><a href="/api/backup/stats" class="endpoint">/api/backup/stats</a> - Backup statistics</li>
        </ul>

        <div class="section">
            <h3>Database Info</h3>
            <p class="info">Host: %s:%d<br>Service: %s</p>
        </div>

        <div class="section">
            <h3>Features</h3>
            <ul>
                <li>Metrics Collection: %s (interval: %ds)</li>
                <li>Alert Log Monitoring: %s</li>
                <li>Backup Checking: %s</li>
            </ul>
        </div>
    </div>
</body>
</html>`

	metricsEnabled := "Disabled"
	if s.config.Metrics.Enabled {
		metricsEnabled = "Enabled"
	}
	alertlogEnabled := "Disabled"
	if s.config.AlertLog.Enabled {
		alertlogEnabled = "Enabled"
	}
	backupEnabled := "Disabled"
	if s.config.Backup.Enabled {
		backupEnabled = "Enabled"
	}

	fmt.Fprintf(w, html,
		s.config.Database.Host, s.config.Database.Port, s.config.Database.ServiceName,
		metricsEnabled, s.config.Metrics.Interval,
		alertlogEnabled,
		backupEnabled,
	)
}

// handleAPIStatus returns the full system status as JSON.
func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	dbConnected := database.Ping(ctx) == nil

	status := FullStatus{
		Status:    "running",
		Timestamp: time.Now(),
		Database: DatabaseStatus{
			Host:        s.config.Database.Host,
			Port:        s.config.Database.Port,
			ServiceName: s.config.Database.ServiceName,
			Connected:   dbConnected,
		},
		MetricsStatus: MetricsStatus{
			Enabled:  s.config.Metrics.Enabled,
			Interval: s.config.Metrics.Interval,
		},
	}

	// Alert Log stats
	if s.alertMonitor != nil && s.config.AlertLog.Enabled {
		stats := s.alertMonitor.GetStats()
		status.AlertLog = &stats
	}

	// Backup status
	if s.backupChecker != nil && s.config.Backup.Enabled {
		backupStatus := s.backupChecker.GetStatus()
		status.Backup = &backupStatus
	}

	s.writeJSON(w, status)
}

// handleAlertLogErrors returns recent Alert Log errors.
func (s *Server) handleAlertLogErrors(w http.ResponseWriter, r *http.Request) {
	if s.alertMonitor == nil || !s.config.AlertLog.Enabled {
		s.writeJSON(w, map[string]interface{}{
			"enabled": false,
			"message": "Alert Log monitoring is disabled",
		})
		return
	}

	errors := s.alertMonitor.GetErrors()
	s.writeJSON(w, map[string]interface{}{
		"count":  len(errors),
		"errors": errors,
	})
}

// handleAlertLogStats returns Alert Log statistics.
func (s *Server) handleAlertLogStats(w http.ResponseWriter, r *http.Request) {
	if s.alertMonitor == nil || !s.config.AlertLog.Enabled {
		s.writeJSON(w, map[string]interface{}{
			"enabled": false,
			"message": "Alert Log monitoring is disabled",
		})
		return
	}

	stats := s.alertMonitor.GetStats()
	s.writeJSON(w, stats)
}

// handleBackupStatus returns the backup status.
func (s *Server) handleBackupStatus(w http.ResponseWriter, r *http.Request) {
	if s.backupChecker == nil || !s.config.Backup.Enabled {
		s.writeJSON(w, map[string]interface{}{
			"enabled": false,
			"message": "Backup checking is disabled",
		})
		return
	}

	status := s.backupChecker.GetStatus()
	s.writeJSON(w, status)
}

// handleBackupStats returns backup statistics.
func (s *Server) handleBackupStats(w http.ResponseWriter, r *http.Request) {
	if s.backupChecker == nil || !s.config.Backup.Enabled {
		s.writeJSON(w, map[string]interface{}{
			"enabled": false,
			"message": "Backup checking is disabled",
		})
		return
	}

	stats := s.backupChecker.GetStats()
	s.writeJSON(w, stats)
}

// writeJSON writes a JSON response.
func (s *Server) writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

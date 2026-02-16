package main

import (
	"flag"
	"log"

	"oracle-monitor/internal/alertlog"
	"oracle-monitor/internal/backup"
	"oracle-monitor/internal/config"
	"oracle-monitor/internal/database"
	"oracle-monitor/internal/metrics"
	"oracle-monitor/internal/server"
)

func main() {
	// Command-line arguments
	configFile := flag.String("config", "config.yaml", "Path to configuration file")
	flag.Parse()

	// Load configuration
	cfg, err := config.Load(*configFile)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Setup logging
	if err := config.SetupLogging(&cfg.Logging); err != nil {
		log.Fatalf("Failed to setup logging: %v", err)
	}

	// Connect to database
	if err := database.Connect(&cfg.Database); err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer database.Close()

	// Startup info
	log.Printf("Oracle Monitor Agent started")
	log.Printf("Database: %s:%d/%s", cfg.Database.Host, cfg.Database.Port, cfg.Database.ServiceName)
	log.Printf("HTTP server: %s:%d", cfg.Server.Host, cfg.Server.Port)
	if cfg.Logging.OutputPath != "" {
		log.Printf("Log file: %s (MaxSize: %dMB, MaxBackups: %d, MaxAge: %d days)",
			cfg.Logging.OutputPath,
			cfg.Logging.MaxSize,
			cfg.Logging.MaxBackups,
			cfg.Logging.MaxAge)
	}

	// Create metrics collector
	var collector *metrics.Collector
	if cfg.Metrics.Enabled {
		collector = metrics.NewCollector(cfg)
		go collector.Start()
		log.Printf("Metrics collection started (interval: %ds)", cfg.Metrics.Interval)
	} else {
		log.Printf("Metrics collection is disabled")
	}

	// Create Alert Log monitor
	var alertMonitor *alertlog.Monitor
	if cfg.AlertLog.Enabled {
		alertMonitor = alertlog.NewMonitor(cfg)
		go alertMonitor.Start()
	}

	// Create backup checker
	var backupChecker *backup.Checker
	if cfg.Backup.Enabled {
		backupChecker = backup.NewChecker(cfg)
		go backupChecker.Start()
	}

	// Start HTTP server (blocking)
	srv := server.NewServer(cfg, alertMonitor, backupChecker, func() {
		// Shutdown callback: stop all components
		if collector != nil {
			collector.Stop()
		}
		if alertMonitor != nil {
			alertMonitor.Stop()
		}
		if backupChecker != nil {
			backupChecker.Stop()
		}
	})
	srv.Start()
}

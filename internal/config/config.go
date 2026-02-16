package config

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"gopkg.in/natefinch/lumberjack.v2"
	"gopkg.in/yaml.v3"
)

// Config holds the application configuration.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Metrics  MetricsConfig  `yaml:"metrics"`
	AlertLog AlertLogConfig `yaml:"alertlog"`
	Backup   BackupConfig   `yaml:"backup"`
	Logging  LoggingConfig  `yaml:"logging"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

// DatabaseConfig holds database connection settings.
type DatabaseConfig struct {
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	ServiceName string `yaml:"service_name"`
	Username    string `yaml:"username"`
	Password    string `yaml:"password"`
}

// MetricsConfig holds metrics collection settings.
type MetricsConfig struct {
	Enabled    bool             `yaml:"enabled"`
	Interval   int              `yaml:"interval"`
	Thresholds ThresholdsConfig `yaml:"thresholds"`
}

// ThresholdsConfig holds alert threshold settings.
type ThresholdsConfig struct {
	Tablespace int `yaml:"tablespace"`
	Cursor     int `yaml:"cursor"`
	Session    int `yaml:"session"`
	Process    int `yaml:"process"`
}

// LoggingConfig holds logging settings.
type LoggingConfig struct {
	Level      string `yaml:"level"`
	OutputPath string `yaml:"output_path"`
	MaxSize    int    `yaml:"max_size"`
	MaxBackups int    `yaml:"max_backups"`
	MaxAge     int    `yaml:"max_age"`
}

// AlertLogConfig holds Alert Log monitoring settings.
type AlertLogConfig struct {
	Enabled  bool     `yaml:"enabled"`
	Path     string   `yaml:"path"`      // Alert log file path
	Interval int      `yaml:"interval"`  // Check interval (seconds)
	Patterns []string `yaml:"patterns"`  // Error patterns (regex)
	MaxLines int      `yaml:"max_lines"` // Max recent error lines to retain
}

// BackupConfig holds backup check settings.
type BackupConfig struct {
	Enabled      bool `yaml:"enabled"`
	Interval     int  `yaml:"interval"`      // Check interval (seconds)
	MaxAgeHours  int  `yaml:"max_age_hours"` // Max backup age (hours)
	CheckArchive bool `yaml:"check_archive"` // Check archive log backups
}

// Load reads and parses the configuration file.
func Load(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Read password from environment variable if not set
	if cfg.Database.Password == "" {
		cfg.Database.Password = os.Getenv("DB_PASSWORD")
	}

	return cfg, nil
}

// SetupLogging configures logging with lumberjack log rotation.
func SetupLogging(cfg *LoggingConfig) error {
	// Set log format
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)

	// If a log file path is configured
	if cfg.OutputPath != "" {
		// Create log directory
		logDir := filepath.Dir(cfg.OutputPath)
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return fmt.Errorf("failed to create log directory: %w", err)
		}

		// Use lumberjack for log rotation
		logger := &lumberjack.Logger{
			Filename:   cfg.OutputPath, // Log file path
			MaxSize:    cfg.MaxSize,    // MB - max size per file
			MaxBackups: cfg.MaxBackups, // Number of old log files to retain
			MaxAge:     cfg.MaxAge,     // Days to retain old log files
			Compress:   true,           // Compress rotated logs
			LocalTime:  true,           // Use local time
		}

		// Write to both file and stdout
		multiWriter := io.MultiWriter(os.Stdout, logger)
		log.SetOutput(multiWriter)
	}

	return nil
}

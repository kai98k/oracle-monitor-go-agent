package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	_ "github.com/sijms/go-ora/v2"

	"oracle-monitor/internal/config"
)

// DB is the global database connection pool.
var DB *sql.DB

// Connect establishes a connection to the Oracle database.
func Connect(cfg *config.DatabaseConfig) error {
	connStr := fmt.Sprintf("oracle://%s:%s@%s:%d/%s",
		url.QueryEscape(cfg.Username),
		url.QueryEscape(cfg.Password),
		cfg.Host,
		cfg.Port,
		cfg.ServiceName,
	)

	var err error
	DB, err = sql.Open("oracle", connStr)
	if err != nil {
		return err
	}

	DB.SetMaxOpenConns(10)
	DB.SetMaxIdleConns(5)
	DB.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return DB.PingContext(ctx)
}

// Close closes the database connection.
func Close() error {
	if DB != nil {
		return DB.Close()
	}
	return nil
}

// Ping checks the database connection.
func Ping(ctx context.Context) error {
	if DB == nil {
		return fmt.Errorf("database connection not initialized")
	}
	return DB.PingContext(ctx)
}

// GetDB returns the database connection pool.
func GetDB() *sql.DB {
	return DB
}

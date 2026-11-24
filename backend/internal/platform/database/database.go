package database

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"time"

	"project-logistic/backend/internal/platform/config"

	mysql "github.com/go-sql-driver/mysql"
)

const (
	maxOpenConnections = 10
	maxIdleConnections = 5

	connectionMaxLifetime = 3 * time.Minute
	connectionMaxIdleTime = 1 * time.Minute

	connectionTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Second
)

func buildDriverConfig(cfg config.Config) *mysql.Config {
	return &mysql.Config{
		User:                 cfg.DBUser,
		Passwd:               cfg.DBPassword,
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(cfg.DBHost, fmt.Sprintf("%d", cfg.DBPort)),
		DBName:               cfg.DBName,
		Params:               map[string]string{"charset": "utf8mb4"},
		ParseTime:            true,
		Loc:                  time.UTC,
		Timeout:              connectionTimeout,
		ReadTimeout:          readTimeout,
		WriteTimeout:         writeTimeout,
		AllowNativePasswords: true,
	}
}

func New(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	driverConfig := buildDriverConfig(cfg)

	db, err := sql.Open("mysql", driverConfig.FormatDSN())

	if err != nil {
		return nil, fmt.Errorf("open database connection: %w", err)
	}

	db.SetMaxOpenConns(maxOpenConnections)
	db.SetMaxIdleConns(maxIdleConnections)
	db.SetConnMaxLifetime(connectionMaxLifetime)
	db.SetConnMaxIdleTime(connectionMaxIdleTime)

	pingCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil
}

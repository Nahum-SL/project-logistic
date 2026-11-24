package database

import (
	"testing"
	"time"

	"project-logistic/backend/internal/platform/config"

	mysql "github.com/go-sql-driver/mysql"
)

func TestBuildDriverConfig(t *testing.T) {
	cfg := config.Config{
		DBHost:     "mariadb",
		DBPort:     3306,
		DBName:     "project_logistic",
		DBUser:     "project_logistic_app",
		DBPassword: "test-secret",
	}

	driverConfig := buildDriverConfig(cfg)

	if !driverConfig.AllowNativePasswords {
		t.Fatal("expected AllowNativePasswords to be enabled")
	}

	if driverConfig.User != cfg.DBUser {
		t.Errorf("User = %q, want %q", driverConfig.User, cfg.DBUser)
	}

	if driverConfig.Passwd != cfg.DBPassword {
		t.Error("Passwd does not match expected value")
	}

	if driverConfig.Net != "tcp" {
		t.Errorf("Net = %q, want tcp", driverConfig.Net)
	}

	if driverConfig.Addr != "mariadb:3306" {
		t.Errorf("Addr = %q, want mariadb:3306", driverConfig.Addr)
	}

	if driverConfig.DBName != cfg.DBName {
		t.Errorf("DBName = %q, want %q", driverConfig.DBName, cfg.DBName)
	}

	if !driverConfig.ParseTime {
		t.Error("ParseTime should be enabled")
	}

	if driverConfig.Loc != time.UTC {
		t.Error("Loc should be UTC")
	}

	if driverConfig.Params["charset"] != "utf8mb4" {
		t.Error("charset should be utf8mb4")
	}

	if driverConfig.Timeout != connectionTimeout {
		t.Errorf("Timeout = %v, want %v", driverConfig.Timeout, connectionTimeout)
	}
}

func TestBuildDriverConfigFormatsDSN(t *testing.T) {
	cfg := config.Config{
		DBHost:     "mariadb",
		DBPort:     3306,
		DBName:     "project_logistic",
		DBUser:     "project_logistic_app",
		DBPassword: "secret@with/special:characters",
	}

	driverConfig := buildDriverConfig(cfg)

	dsn := driverConfig.FormatDSN()

	parsedConfig, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("ParseDSN() unexpected error: %v", err)
	}

	if parsedConfig.Passwd != cfg.DBPassword {
		t.Error("DSN did not preserve the password correctly")
	}

	if parsedConfig.DBName != cfg.DBName {
		t.Errorf("DBName = %q, want %q", parsedConfig.DBName, cfg.DBName)
	}

	if parsedConfig.Addr != "mariadb:3306" {
		t.Errorf("Addr = %q, want mariadb:3306", parsedConfig.Addr)
	}
}

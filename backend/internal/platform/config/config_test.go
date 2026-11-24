package config

import (
	"testing"
)

func setValidEnvironment(t *testing.T) {
	t.Helper()

	t.Setenv("APP_ENV", "development")
	t.Setenv("HTTP_PORT", "8080")
	t.Setenv("DB_HOST", "mariadb")
	t.Setenv("DB_PORT", "3306")
	t.Setenv("DB_NAME", "project_logistic")
	t.Setenv("DB_USER", "project_logistic_app")
	t.Setenv("DB_PASSWORD", "test-secret")
}

func TestLoadSuccess(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, "development")
	}

	if cfg.HTTPPort != 8080 {
		t.Errorf("HTTPPort = %d, want 8080", cfg.HTTPPort)
	}

	if cfg.DBHost != "mariadb" {
		t.Errorf("DBHost = %q, want %q", cfg.DBHost, "mariadb")
	}

	if cfg.DBPort != 3306 {
		t.Errorf("DBPort = %d, want 3306", cfg.DBPort)
	}

	if cfg.DBName != "project_logistic" {
		t.Errorf("DBName = %q, want %q", cfg.DBName, "project_logistic")
	}

	if cfg.DBUser != "project_logistic_app" {
		t.Errorf("DBUser = %q, want %q", cfg.DBUser, "project_logistic_app")
	}

	if cfg.DBPassword != "test-secret" {
		t.Error("DBPassword does not match expected value")
	}
}

func TestLoadDefaults(t *testing.T) {
	setValidEnvironment(t)

	t.Setenv("APP_ENV", "")
	t.Setenv("HTTP_PORT", "")
	t.Setenv("DB_PORT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want development", cfg.AppEnv)
	}

	if cfg.HTTPPort != 8080 {
		t.Errorf("HTTPPort = %d, want 8080", cfg.HTTPPort)
	}

	if cfg.DBPort != 3306 {
		t.Errorf("DBPort = %d, want 3306", cfg.DBPort)
	}
}

func TestLoadInvalidAppEnv(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("APP_ENV", "staging")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() expected error for invalid APP_ENV")
	}
}

func TestLoadInvalidPorts(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "non numeric HTTP port", key: "HTTP_PORT", value: "abc"},
		{name: "zero HTTP port", key: "HTTP_PORT", value: "0"},
		{name: "out of range HTTP port", key: "HTTP_PORT", value: "65536"},
		{name: "negative DB port", key: "DB_PORT", value: "-1"},
		{name: "non numeric DB port", key: "DB_PORT", value: "mysql"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatalf("Load() expected error for %s=%q", tt.key, tt.value)
			}
		})
	}
}

func TestLoadMissingRequiredEnvironment(t *testing.T) {
	tests := []string{
		"DB_HOST",
		"DB_NAME",
		"DB_USER",
		"DB_PASSWORD",
	}

	for _, key := range tests {
		t.Run(key, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(key, "")

			_, err := Load()
			if err == nil {
				t.Fatalf("Load() expected error for missing %s", key)
			}
		})
	}
}

func TestLoadPreservesPasswordWhitespace(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("DB_PASSWORD", " secret ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.DBPassword != " secret " {
		t.Error("DBPassword whitespace was unexpectedly modified")
	}
}

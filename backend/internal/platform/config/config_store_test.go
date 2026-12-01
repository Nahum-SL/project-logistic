package config

import (
	"strings"
	"testing"
	"time"
)

// setStorageBaseEnv sets the variables Load always requires and clears every
// storage variable, so each case starts from a known state.
func setStorageBaseEnv(t *testing.T, appEnv string) {
	t.Helper()

	t.Setenv("APP_ENV", appEnv)
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_NAME", "app")
	t.Setenv("DB_USER", "user")
	t.Setenv("DB_PASSWORD", "secret")

	for _, key := range []string{
		"S3_BUCKET", "S3_REGION", "S3_ENDPOINT", "S3_PUBLIC_ENDPOINT",
		"S3_USE_PATH_STYLE", "S3_PRESIGN_TTL",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadStorageDisabledOutsideProduction(t *testing.T) {
	setStorageBaseEnv(t, "development")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Storage.Enabled() {
		t.Fatalf("storage should be disabled without S3_BUCKET: %+v", cfg.Storage)
	}
}

func TestLoadStorageRequiredInProduction(t *testing.T) {
	setStorageBaseEnv(t, "production")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "S3_BUCKET") {
		t.Fatalf("error = %v, want a missing S3_BUCKET error", err)
	}
}

func TestLoadStorageDefaults(t *testing.T) {
	setStorageBaseEnv(t, "development")
	t.Setenv("S3_BUCKET", "documents-local")
	t.Setenv("S3_REGION", "us-east-1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := Storage{
		Bucket:     "documents-local",
		Region:     "us-east-1",
		PresignTTL: 15 * time.Minute,
	}
	if cfg.Storage != want {
		t.Fatalf("storage = %+v, want %+v", cfg.Storage, want)
	}
}

func TestLoadStorageEmulatorSettings(t *testing.T) {
	setStorageBaseEnv(t, "development")
	t.Setenv("S3_BUCKET", "documents-local")
	t.Setenv("S3_REGION", "us-east-1")
	t.Setenv("S3_ENDPOINT", "http://floci:4566/")
	t.Setenv("S3_PUBLIC_ENDPOINT", "http://localhost:4566")
	t.Setenv("S3_USE_PATH_STYLE", "true")
	t.Setenv("S3_PRESIGN_TTL", "5m")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := Storage{
		Bucket:         "documents-local",
		Region:         "us-east-1",
		Endpoint:       "http://floci:4566",
		PublicEndpoint: "http://localhost:4566",
		UsePathStyle:   true,
		PresignTTL:     5 * time.Minute,
	}
	if cfg.Storage != want {
		t.Fatalf("storage = %+v, want %+v", cfg.Storage, want)
	}
}

func TestLoadStoragePublicEndpointDefaultsToEndpoint(t *testing.T) {
	setStorageBaseEnv(t, "development")
	t.Setenv("S3_BUCKET", "documents-local")
	t.Setenv("S3_REGION", "us-east-1")
	t.Setenv("S3_ENDPOINT", "http://localhost:4566")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Storage.PublicEndpoint != "http://localhost:4566" {
		t.Fatalf("PublicEndpoint = %q", cfg.Storage.PublicEndpoint)
	}
}

func TestLoadStorageRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name    string
		appEnv  string
		env     map[string]string
		wantKey string
	}{
		{"missing region", "development", map[string]string{"S3_BUCKET": "documents-local"}, "S3_REGION"},
		{"uppercase bucket", "development", map[string]string{"S3_BUCKET": "Documents", "S3_REGION": "us-east-1"}, "S3_BUCKET"},
		{"short bucket", "development", map[string]string{"S3_BUCKET": "ab", "S3_REGION": "us-east-1"}, "S3_BUCKET"},
		{"endpoint without scheme", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_ENDPOINT": "floci:4566"}, "S3_ENDPOINT"},
		{"endpoint with unsupported scheme", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_ENDPOINT": "ftp://floci"}, "S3_ENDPOINT"},
		{"endpoint with credentials", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_ENDPOINT": "http://user:pass@floci:4566"}, "S3_ENDPOINT"},
		{"endpoint with path", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_ENDPOINT": "http://floci:4566/s3"}, "S3_ENDPOINT"},
		{"public endpoint invalid", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_PUBLIC_ENDPOINT": "nope"}, "S3_PUBLIC_ENDPOINT"},
		{"http endpoint in production", "production", map[string]string{"S3_BUCKET": "documents-prod", "S3_REGION": "r", "S3_ENDPOINT": "http://s3.internal"}, "S3_ENDPOINT"},
		{"invalid path style", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_USE_PATH_STYLE": "maybe"}, "S3_USE_PATH_STYLE"},
		{"ttl not a duration", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_PRESIGN_TTL": "soon"}, "S3_PRESIGN_TTL"},
		{"ttl too short", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_PRESIGN_TTL": "5s"}, "S3_PRESIGN_TTL"},
		{"ttl too long", "development", map[string]string{"S3_BUCKET": "documents-local", "S3_REGION": "r", "S3_PRESIGN_TTL": "24h"}, "S3_PRESIGN_TTL"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setStorageBaseEnv(t, test.appEnv)

			for key, value := range test.env {
				t.Setenv(key, value)
			}

			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), test.wantKey) {
				t.Fatalf("error = %v, want one mentioning %s", err, test.wantKey)
			}
		})
	}
}

func TestLoadStorageErrorsDoNotLeakEndpointValue(t *testing.T) {
	setStorageBaseEnv(t, "development")
	t.Setenv("S3_BUCKET", "documents-local")
	t.Setenv("S3_REGION", "us-east-1")
	t.Setenv("S3_ENDPOINT", "http://user:hunter2@floci:4566")

	_, err := Load()
	if err == nil {
		t.Fatal("expected an error")
	}

	if strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("error leaks the credential: %v", err)
	}
}

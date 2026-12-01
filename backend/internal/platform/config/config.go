package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPresignTTL = 15 * time.Minute
	minPresignTTL     = time.Minute
	maxPresignTTL     = time.Hour
)

// bucketNamePattern follows the S3 naming rules: 3 to 63 characters, lowercase
// letters, digits, dots and hyphens, starting and ending with a letter or digit.
var bucketNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

type Config struct {
	AppEnv   string
	HTTPPort int

	DBHost     string
	DBPort     int
	DBName     string
	DBUser     string
	DBPassword string

	Storage Storage
}

// Storage describes the S3-compatible object store used for document files.
// Credentials are intentionally absent: the AWS SDK resolves them from its
// standard chain (task role, environment variables, ...).
type Storage struct {
	Bucket string
	Region string

	// Endpoint overrides the S3 endpoint the API itself talks to. Leave it
	// empty for AWS; set it for an emulator such as Floci.
	Endpoint string

	// PublicEndpoint is the endpoint written into presigned URLs, because it
	// must be reachable by the client, which may not be able to resolve the
	// internal one. It defaults to Endpoint.
	PublicEndpoint string

	UsePathStyle bool
	PresignTTL   time.Duration
}

// Enabled reports whether object storage is configured.
func (s Storage) Enabled() bool {
	return s.Bucket != ""
}

func Load() (Config, error) {
	appEnv := strings.ToLower(strings.TrimSpace(getEnv("APP_ENV", "development")))

	switch appEnv {
	case "development", "test", "production":
	default:
		return Config{}, fmt.Errorf(
			"invalid APP_ENV %q: expected development, test or production",
			appEnv,
		)
	}

	httpPort, err := loadPort("HTTP_PORT", "8080")
	if err != nil {
		return Config{}, err
	}

	dbPort, err := loadPort("DB_PORT", "3307")
	if err != nil {
		return Config{}, err
	}

	dbHost, err := requiredEnv("DB_HOST")
	if err != nil {
		return Config{}, err
	}

	dbName, err := requiredEnv("DB_NAME")
	if err != nil {
		return Config{}, err
	}

	dbUser, err := requiredEnv("DB_USER")
	if err != nil {
		return Config{}, err
	}

	dbPassword, err := requiredSecret("DB_PASSWORD")
	if err != nil {
		return Config{}, err
	}

	storage, err := loadStorage(appEnv)
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppEnv:     appEnv,
		HTTPPort:   httpPort,
		DBHost:     dbHost,
		DBPort:     dbPort,
		DBName:     dbName,
		DBUser:     dbUser,
		DBPassword: dbPassword,
		Storage:    storage,
	}, nil
}

// loadStorage returns a disabled Storage when S3_BUCKET is unset, except in
// production, where object storage is mandatory.
func loadStorage(appEnv string) (Storage, error) {
	bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	production := appEnv == "production"

	if bucket == "" {
		if production {
			return Storage{}, errors.New("required environment variable S3_BUCKET is missing")
		}

		return Storage{}, nil
	}

	if !bucketNamePattern.MatchString(bucket) {
		return Storage{}, errors.New("S3_BUCKET is not a valid S3 bucket name")
	}

	region, err := requiredEnv("S3_REGION")
	if err != nil {
		return Storage{}, err
	}

	endpoint, err := loadOptionalEndpoint("S3_ENDPOINT", production)
	if err != nil {
		return Storage{}, err
	}

	publicEndpoint, err := loadOptionalEndpoint("S3_PUBLIC_ENDPOINT", production)
	if err != nil {
		return Storage{}, err
	}

	if publicEndpoint == "" {
		publicEndpoint = endpoint
	}

	usePathStyle, err := loadBool("S3_USE_PATH_STYLE", false)
	if err != nil {
		return Storage{}, err
	}

	ttl, err := loadDuration("S3_PRESIGN_TTL", defaultPresignTTL, minPresignTTL, maxPresignTTL)
	if err != nil {
		return Storage{}, err
	}

	return Storage{
		Bucket:         bucket,
		Region:         region,
		Endpoint:       endpoint,
		PublicEndpoint: publicEndpoint,
		UsePathStyle:   usePathStyle,
		PresignTTL:     ttl,
	}, nil
}

func getEnv(key, fallback string) string {
	value, exists := os.LookupEnv(key)
	if !exists || strings.TrimSpace(value) == "" {
		return fallback
	}

	return value
}

func requiredEnv(key string) (string, error) {
	value, exists := os.LookupEnv(key)
	if !exists || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("required environment variable %s is missing", key)
	}

	return strings.TrimSpace(value), nil
}

func requiredSecret(key string) (string, error) {
	value, exists := os.LookupEnv(key)
	if !exists || value == "" {
		return "", fmt.Errorf("required environment variable %s is missing", key)
	}

	return value, nil
}

func loadPort(key, fallback string) (int, error) {
	rawPort := getEnv(key, fallback)

	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("%s must be a valid TCP port between 1 and 65535", key)
	}

	return port, nil
}

// loadOptionalEndpoint returns "" when the variable is unset. A set value must
// be an absolute http(s) URL with a host, no credentials, path or query, and
// https in production. The value is never echoed back in errors, in case a
// credential was pasted into it by mistake.
func loadOptionalEndpoint(key string, requireHTTPS bool) (string, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return "", nil
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("%s must be an absolute http or https URL", key)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("%s must use the http or https scheme", key)
	}

	if requireHTTPS && parsed.Scheme != "https" {
		return "", fmt.Errorf("%s must use https in production", key)
	}

	if parsed.User != nil {
		return "", fmt.Errorf("%s must not contain credentials", key)
	}

	if (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s must not contain a path, query or fragment", key)
	}

	return parsed.Scheme + "://" + parsed.Host, nil
}

func loadBool(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean (true or false)", key)
	}

	return value, nil
}

func loadDuration(key string, fallback, minimum, maximum time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration such as 15m", key)
	}

	if value < minimum || value > maximum {
		return 0, fmt.Errorf("%s must be between %s and %s", key, minimum, maximum)
	}

	return value, nil
}

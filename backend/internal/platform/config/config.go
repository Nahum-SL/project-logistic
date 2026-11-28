package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv   string
	HTTPPort int

	DBHost     string
	DBPort     int
	DBName     string
	DBUser     string
	DBPassword string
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

	return Config{
		AppEnv:     appEnv,
		HTTPPort:   httpPort,
		DBHost:     dbHost,
		DBPort:     dbPort,
		DBName:     dbName,
		DBUser:     dbUser,
		DBPassword: dbPassword,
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

package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

func readSecret(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read secret: %w", err)
	}
	value := strings.TrimSpace(string(data))
	if value == "" {
		return "", fmt.Errorf("empty secret file %s", path)
	}
	return value, nil
}

func DatabaseURL() (string, error) {
	dsn := os.Getenv("DATABASE_URL")
	path := os.Getenv("DB_PASSWORD_FILE")
	if dsn != "" || path == "" {
		return dsn, nil
	}
	password, err := readSecret(path)
	if err != nil {
		return "", err
	}
	db := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("orders", password),
		Host:     "db:5432",
		Path:     "/orders",
		RawQuery: "sslmode=disable",
	}
	return db.String(), nil
}

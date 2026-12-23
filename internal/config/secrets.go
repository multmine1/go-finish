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

func secret(name string) (string, error) {
	if value := os.Getenv(name); value != "" {
		return value, nil
	}
	if path := os.Getenv(name + "_FILE"); path != "" {
		return readSecret(path)
	}
	return "", fmt.Errorf("%s or %s_FILE is required", name, name)
}

func DatabaseURL() (string, error) {
	dsn := os.Getenv("DATABASE_URL")
	path := os.Getenv("DB_PASSWORD_FILE")
	if dsn != "" {
		return dsn, nil
	}
	if path == "" {
		return "", fmt.Errorf("DATABASE_URL or DB_PASSWORD_FILE is required")
	}
	user, addr, name := os.Getenv("DB_USER"), os.Getenv("DB_ADDR"), os.Getenv("DB_NAME")
	if user == "" || addr == "" || name == "" {
		return "", fmt.Errorf("DB_USER, DB_ADDR and DB_NAME are required")
	}
	password, err := readSecret(path)
	if err != nil {
		return "", err
	}
	db := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     addr,
		Path:     "/" + name,
		RawQuery: "sslmode=disable",
	}
	return db.String(), nil
}

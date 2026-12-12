// Package config loads settings from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// Config is the server configuration.
type Config struct {
	DatabaseURL   string
	Addr          string
	SecretKey     string
	AdminEmail    string
	AdminPassword string
	FilesDir      string
	PolicyFile    string
	HostType      string
	InstanceHost  string
	MaxInstances  int
	PlayerName    string
	PlayerPass    string
}

// Load reads the configuration from the environment, applying defaults for optional
// variables. It returns an error if DATABASE_URL or SECRET_KEY is unset.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		Addr:          env("ADDR", ":8000"),
		SecretKey:     os.Getenv("SECRET_KEY"),
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		PolicyFile:    env("POLICY_FILE", "internal/policies/default.json"),
		FilesDir:      env("FILES_DIR", "./data/files"),
		HostType:      env("HOST_TYPE", "docker"),
		InstanceHost:  env("INSTANCE_HOST", "localhost"),
		PlayerName:    os.Getenv("OCTF_USER"),
		PlayerPass:    os.Getenv("OCTF_PASS"),
	}
	maxInstances, err := envInt("MAX_INSTANCES", 3)
	if err != nil {
		return cfg, err
	}
	cfg.MaxInstances = maxInstances
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("DATABASE_URL must be set")
	}
	if cfg.SecretKey == "" {
		return cfg, errors.New("SECRET_KEY must be set")
	}
	if cfg.AdminEmail == "" {
		return cfg, errors.New("ADMIN_EMAIL must be set")
	}
	if cfg.AdminPassword == "" {
		return cfg, errors.New("ADMIN_PASSWORD must be set")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// envInt reads key as a positive integer, or returns fallback when it is unset.
// A value that is set but invalid is an error, so a typo can't silently change a limit.
func envInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, v)
	}
	return n, nil
}

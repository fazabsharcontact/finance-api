package config

import (
	"fmt"
	"os"
)

type Config struct {
	AppPort     string
	DatabaseUrl string
	JWTSecret   string
}

func Load() (Config, error) {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL WAJIB DIATUR!")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET WAJIB DIATUR!")
	}

	return Config{
		AppPort:     port,
		DatabaseUrl: dbURL,
		JWTSecret:   jwtSecret,
	}, nil
}

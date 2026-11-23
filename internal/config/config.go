package config

import (
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	ServerAddress string
	DatabaseURL   string
	JWTSecret     string
	CookieSecure  bool

	// optional: creates the first admin account when no admin exists yet
	AdminName     string
	AdminEmail    string
	AdminPassword string
}

func LoadConfig() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Note: No .env file found. Falling back to system environment variables.")
	}

	cfg := &Config{
		ServerAddress: os.Getenv("SERVER_ADDRESS"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		CookieSecure:  strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true"),
		AdminName:     os.Getenv("ADMIN_NAME"),
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}

	if cfg.ServerAddress == "" {
		log.Fatalf("SERVER_ADDRESS is not set in environment or .env file, terminating the application.")
	}
	if cfg.DatabaseURL == "" {
		log.Fatalf("DATABASE_URL is not set in environment or .env file, terminating the application.")
	}
	if cfg.JWTSecret == "" {
		log.Fatalf("JWT_SECRET is not set in environment or .env file, terminating the application.")
	}
	if len(cfg.JWTSecret) < 32 {
		log.Println("Warning: JWT_SECRET is shorter than 32 characters. Use a long random value in production.")
	}
	return cfg
}

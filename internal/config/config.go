package config

import "os"

type Config struct {
	Port               string
	DatabaseURL        string
	ExpensesAPIURL     string
	PaperlessPublicURL string
}

func Load() Config {
	return Config{
		Port:               getEnv("PORT", "3010"),
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/garage_db?sslmode=disable"),
		ExpensesAPIURL:     getEnv("EXPENSES_API_URL", "http://nest-expenses-api:3000/api"),
		PaperlessPublicURL: getEnv("PAPERLESS_PUBLIC_URL", "https://docs.triptisoft.com"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

package config

import (
	"os"
	"strings"
)

type Config struct {
	Port            string
	GinMode         string
	DBDriver        string // auto | postgres | sqlite | memory
	DatabaseURL     string
	SQLitePath      string
	ValkeyMode      string // auto | valkey | embedded
	ValkeyAddr      string
	ValkeyPassword  string
	JWTSecret       string
	SeedDir         string
	UploadDir       string
	FrontendDistDir string
	QuestionBankDir string
	AIBaseURL       string
	AIModel         string
	AIAPIKey        string
}

func Load() Config {
	return Config{
		Port:            getEnv("PORT", "8080"),
		GinMode:         getEnv("GIN_MODE", "release"),
		DBDriver:        strings.ToLower(getEnv("DB_DRIVER", "auto")),
		DatabaseURL:     getEnv("DATABASE_URL", "host=127.0.0.1 user=studyflow password=studyflow_pass dbname=studyflow port=5432 sslmode=disable TimeZone=Asia/Shanghai"),
		SQLitePath:      getEnv("SQLITE_PATH", "./data/runtime/studyflow.db"),
		ValkeyMode:      strings.ToLower(getEnv("VALKEY_MODE", "auto")),
		ValkeyAddr:      getEnv("VALKEY_ADDR", "127.0.0.1:6379"),
		ValkeyPassword:  getEnv("VALKEY_PASSWORD", ""),
		JWTSecret:       getEnv("JWT_SECRET", "studyflow-cognitive-memory-secret-2026"),
		SeedDir:         getEnv("SEED_DIR", ""),
		UploadDir:       getEnv("UPLOAD_DIR", "./uploads"),
		FrontendDistDir: getEnv("FRONTEND_DIST_DIR", "../frontend/dist"),
		QuestionBankDir: getEnv("QUESTION_BANK_DIR", `C:\Users\16790\Downloads\Downloads`),
		AIBaseURL:       getEnv("AI_BASE_URL", "https://api.openai.com/v1"),
		AIModel:         getEnv("AI_MODEL", "gpt-4o-mini"),
		AIAPIKey:        getEnv("AI_API_KEY", ""),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port               string
	GinMode            string
	DBDriver           string // auto | postgres | sqlite | memory
	DatabaseURL        string
	SQLitePath         string
	ValkeyMode         string // auto | valkey | embedded
	ValkeyAddr         string
	ValkeyPassword     string
	JWTSecret          string
	SeedDir            string
	UploadDir          string
	FrontendDistDir    string
	QuestionBankDir    string
	AIProvider         string // openai | anthropic
	AIBaseURL          string
	AIModel            string
	AIAPIKey           string
	AIAnthropicVersion      string
	AIAuthMode              string // auto | x-api-key | bearer
	AIMaxToolSteps          int
	AITemperature           float64
	AdminInitPassword       string
	XiaohangInitPassword    string
	PeerStudentInitPassword string
	PublicDemoMode          bool
}

func Load() Config {
	loadDotEnvFiles("./.env", "../.env")
	maxSteps, err := strconv.Atoi(getEnv("AI_MAX_TOOL_STEPS", "6"))
	if err != nil || maxSteps < 1 || maxSteps > 12 {
		maxSteps = 6
	}
	temp, err := strconv.ParseFloat(getEnv("AI_TEMPERATURE", "0.3"), 64)
	if err != nil || temp < 0 || temp > 2 {
		temp = 0.3
	}
	adminPwd := getEnv("ADMIN_INIT_PASSWORD", "admin123")
	xhPwd := getEnv("XIAOHANG_INIT_PASSWORD", "student123")
	peerPwd := getEnv("PEER_STUDENT_INIT_PASSWORD", xhPwd)

	publicDemo := adminPwd == "admin123" && xhPwd == "student123"
	if rawDemo := strings.ToLower(strings.TrimSpace(os.Getenv("PUBLIC_DEMO_MODE"))); rawDemo != "" {
		publicDemo = rawDemo == "true" || rawDemo == "1" || rawDemo == "yes"
	}

	return Config{
		Port:                    getEnv("PORT", "8080"),
		GinMode:                 getEnv("GIN_MODE", "release"),
		DBDriver:                strings.ToLower(getEnv("DB_DRIVER", "auto")),
		DatabaseURL:             getEnv("DATABASE_URL", "host=127.0.0.1 user=studyflow password=studyflow_pass dbname=studyflow port=5432 sslmode=disable TimeZone=Asia/Shanghai"),
		SQLitePath:              getEnv("SQLITE_PATH", "./data/runtime/studyflow.db"),
		ValkeyMode:              strings.ToLower(getEnv("VALKEY_MODE", "auto")),
		ValkeyAddr:              getEnv("VALKEY_ADDR", "127.0.0.1:6379"),
		ValkeyPassword:          getEnv("VALKEY_PASSWORD", ""),
		JWTSecret:               getEnv("JWT_SECRET", "studyflow-cognitive-memory-secret-2026"),
		SeedDir:                 getEnv("SEED_DIR", ""),
		UploadDir:               getEnv("UPLOAD_DIR", "./uploads"),
		FrontendDistDir:         getEnv("FRONTEND_DIST_DIR", "../frontend/dist"),
		QuestionBankDir:         getEnv("QUESTION_BANK_DIR", `C:\Users\16790\Downloads\Downloads`),
		AIProvider:              strings.ToLower(getEnv("AI_PROVIDER", "openai")),
		AIBaseURL:               getEnv("AI_BASE_URL", "https://api.openai.com/v1"),
		AIModel:                 getEnv("AI_MODEL", "gpt-4o-mini"),
		AIAPIKey:                getEnv("AI_API_KEY", ""),
		AIAnthropicVersion:      getEnv("AI_ANTHROPIC_VERSION", "2023-06-01"),
		AIAuthMode:              strings.ToLower(getEnv("AI_AUTH_MODE", "auto")),
		AIMaxToolSteps:          maxSteps,
		AITemperature:           temp,
		AdminInitPassword:       adminPwd,
		XiaohangInitPassword:    xhPwd,
		PeerStudentInitPassword: peerPwd,
		PublicDemoMode:          publicDemo,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadDotEnvFiles(paths ...string) {
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			idx := strings.IndexByte(line, '=')
			if idx <= 0 {
				continue
			}
			k := strings.TrimSpace(line[:idx])
			v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
			if k != "" && strings.TrimSpace(os.Getenv(k)) == "" {
				_ = os.Setenv(k, v)
			}
		}
		_ = f.Close()
	}
}

package infra

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/touwaeriol/StudyFlow/backend/internal/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type DBContext struct {
	DB           *gorm.DB
	DriverName   string // "postgres" | "sqlite"
	DriverDetail string
}

func InitDatabase(cfg config.Config) (*DBContext, error) {
	gormCfg := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	}

	switch cfg.DBDriver {
	case "postgres":
		db, err := openPostgres(cfg.DatabaseURL, gormCfg, 5*time.Second)
		if err != nil {
			return nil, fmt.Errorf("connect postgres failed: %w", err)
		}
		if err := autoMigrateAll(db); err != nil {
			return nil, err
		}
		return &DBContext{
			DB:           db,
			DriverName:   "postgres",
			DriverDetail: "postgres (PostgreSQL Primary)",
		}, nil

	case "memory":
		dsn := "file:studyflow_mem?mode=memory&cache=shared&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
		db, err := gorm.Open(sqlite.Open(dsn), gormCfg)
		if err != nil {
			return nil, fmt.Errorf("open in-memory sqlite failed: %w", err)
		}
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.SetMaxOpenConns(1)
		}
		if err := autoMigrateAll(db); err != nil {
			return nil, err
		}
		return &DBContext{
			DB:           db,
			DriverName:   "sqlite",
			DriverDetail: "sqlite (In-Memory Test Engine)",
		}, nil

	case "sqlite":
		return openSQLiteFile(cfg.SQLitePath, gormCfg, "sqlite (Pure-Go glebarez/sqlite)")

	default: // "auto"
		if pgAddr := extractPostgresAddr(cfg.DatabaseURL); pgAddr != "" {
			conn, dialErr := net.DialTimeout("tcp", pgAddr, 1200*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				if db, err := openPostgres(cfg.DatabaseURL, gormCfg, 1500*time.Millisecond); err == nil {
					if err := autoMigrateAll(db); err != nil {
						return nil, err
					}
					log.Printf("[DB] Connected to primary PostgreSQL at %s", pgAddr)
					return &DBContext{
						DB:           db,
						DriverName:   "postgres",
						DriverDetail: "postgres (PostgreSQL Primary)",
					}, nil
				}
			}
		}
		log.Printf("[DB] Local PostgreSQL offline; auto-falling back to pure-Go SQLite at %s", cfg.SQLitePath)
		return openSQLiteFile(cfg.SQLitePath, gormCfg, "sqlite (Auto-Fallback Pure-Go SQLite)")
	}
}

func openPostgres(dsn string, gormCfg *gorm.Config, timeout time.Duration) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), gormCfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

func openSQLiteFile(sqlitePath string, gormCfg *gorm.Config, detail string) (*DBContext, error) {
	if sqlitePath == "" {
		sqlitePath = "./data/runtime/studyflow.db"
	}
	if dir := filepath.Dir(sqlitePath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite runtime dir failed: %w", err)
		}
	}
	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", filepath.ToSlash(sqlitePath))
	db, err := gorm.Open(sqlite.Open(dsn), gormCfg)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s failed: %w", sqlitePath, err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(4)
	}
	if err := autoMigrateAll(db); err != nil {
		if sqlDB, sErr := db.DB(); sErr == nil {
			_ = sqlDB.Close()
		}
		return nil, err
	}
	return &DBContext{
		DB:           db,
		DriverName:   "sqlite",
		DriverDetail: detail,
	}, nil
}

func autoMigrateAll(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.User{},
		&model.KnowledgePoint{},
		&model.ErrorTag{},
		&model.ExamPaper{},
		&model.Question{},
		&model.Mistake{},
		&model.PracticeSession{},
		&model.PracticeAttempt{},
		&model.SystemSetting{},
		&model.AgentConversation{},
		&model.AgentMessage{},
	)
}

func extractPostgresAddr(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return ""
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		if u, err := url.Parse(dsn); err == nil {
			host := u.Hostname()
			port := u.Port()
			if port == "" {
				port = "5432"
			}
			if host != "" {
				return net.JoinHostPort(host, port)
			}
		}
	}
	host := "127.0.0.1"
	port := "5432"
	for _, part := range strings.Fields(dsn) {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.ToLower(kv[0]) {
		case "host":
			host = strings.Trim(kv[1], "'\"")
		case "port":
			port = strings.Trim(kv[1], "'\"")
		}
	}
	return net.JoinHostPort(host, port)
}

func (c *DBContext) PingStatus() string {
	if c == nil || c.DB == nil {
		return "disconnected"
	}
	sqlDB, err := c.DB.DB()
	if err != nil {
		return "error"
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return "degraded"
	}
	return "connected"
}

func (c *DBContext) Close() error {
	if c == nil || c.DB == nil {
		return nil
	}
	sqlDB, err := c.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"taskservice/internal/config"

	_ "github.com/go-sql-driver/mysql"
)

// NewMySQL открывает пул соединений с MySQL и настраивает connection pooling.
func NewMySQL(cfg config.MySQLConfig) (*sql.DB, error) {
	conn, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}

	conn.SetMaxOpenConns(cfg.MaxOpenConns)
	conn.SetMaxIdleConns(cfg.MaxIdleConns)
	conn.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	// Ретрай ping: при старте через docker compose MySQL может пройти healthcheck
	// чуть раньше, чем начнёт принимать TCP-соединения.
	var lastErr error
	for attempt := 1; attempt <= 10; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err = conn.PingContext(ctx)
		cancel()
		if err == nil {
			return conn, nil
		}
		lastErr = err
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("ping mysql after retries: %w", lastErr)
}

// RunMigrations применяет все *.up.sql из директории migrations по порядку имён.
func RunMigrations(conn *sql.DB, dir string) error {
	pattern := filepath.Join(dir, "*.up.sql")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("glob migrations: %w", err)
	}
	sort.Strings(files)

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", f, err)
		}
		// multiStatements=true в DSN позволяет выполнить весь файл одним Exec.
		if _, err := conn.Exec(string(data)); err != nil {
			return fmt.Errorf("apply migration %s: %w", filepath.Base(f), err)
		}
	}
	return nil
}

// ExecStatements выполняет SQL-скрипт по одному стейтменту (для тестов без multiStatements).
func ExecStatements(ctx context.Context, conn *sql.DB, script string) error {
	for _, stmt := range strings.Split(script, ";") {
		s := strings.TrimSpace(stmt)
		if s == "" {
			continue
		}
		if _, err := conn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("exec stmt: %w", err)
		}
	}
	return nil
}

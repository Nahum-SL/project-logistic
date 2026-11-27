//go:build integration

// Package mariadbtest runs integration tests against a throwaway MariaDB
// container with the project's real migrations applied.
//
// Call Main from TestMain once per test package, then call DB at the start of
// each test to get a pool over an emptied database:
//
//	func TestMain(m *testing.M) {
//		os.Exit(mariadbtest.Main(m))
//	}
//
// The image defaults to mariadb:11.8, a series supported by Amazon RDS. Set
// MARIADB_TEST_IMAGE to run the same tests against another version.
package mariadbtest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mariadb"
)

const (
	defaultImage = "mariadb:11.8"
	imageEnvVar  = "MARIADB_TEST_IMAGE"

	startupTimeout = 3 * time.Minute
	resetTimeout   = 30 * time.Second

	// Large enough for the concurrency tests, which run up to ten
	// simultaneous transactions like the production pool does.
	maxOpenConnections = 10
)

// shared is the pool opened by Main. Each test binary has its own copy, so
// test packages never share state even when `go test` runs them in parallel.
var shared *sql.DB

// Main starts MariaDB, applies every *.up.sql migration, runs the tests and
// terminates the container. It returns the process exit code.
func Main(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	scripts, err := migrationScripts()
	if err != nil {
		return fail("locate migrations", err)
	}

	image := os.Getenv(imageEnvVar)
	if image == "" {
		image = defaultImage
	}

	// Scripts are copied into /docker-entrypoint-initdb.d and run in name
	// order, which is why migration files are numbered.
	container, err := mariadb.Run(ctx, image, mariadb.WithScripts(scripts...))
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintf(os.Stderr, "mariadbtest: terminate container: %v\n", err)
		}
	}()
	if err != nil {
		return fail("start MariaDB container", err)
	}

	// Same driver settings as production: parseTime and a UTC location.
	dsn, err := container.ConnectionString(ctx, "parseTime=true", "loc=UTC", "charset=utf8mb4")
	if err != nil {
		return fail("build connection string", err)
	}

	pool, err := sql.Open("mysql", dsn)
	if err != nil {
		return fail("open database", err)
	}
	defer pool.Close()

	pool.SetMaxOpenConns(maxOpenConnections)
	pool.SetMaxIdleConns(maxOpenConnections)

	if err := pool.PingContext(ctx); err != nil {
		return fail("ping database", err)
	}

	shared = pool

	return m.Run()
}

// DB returns the shared pool after deleting every row left by earlier tests
// and resetting AUTO_INCREMENT counters. Tests must not use t.Parallel.
func DB(t testing.TB) *sql.DB {
	t.Helper()

	if shared == nil {
		t.Fatal("mariadbtest: Main was not called from TestMain")
	}

	ctx, cancel := context.WithTimeout(context.Background(), resetTimeout)
	defer cancel()

	if err := truncateAll(ctx, shared); err != nil {
		t.Fatalf("mariadbtest: reset database: %v", err)
	}

	return shared
}

func truncateAll(ctx context.Context, db *sql.DB) (err error) {
	// FOREIGN_KEY_CHECKS is per session, so every statement must use the same
	// connection, and the setting must be restored before it returns to the pool.
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0"); err != nil {
		return fmt.Errorf("disable foreign key checks: %w", err)
	}
	defer func() {
		if _, restoreErr := conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 1"); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore foreign key checks: %w", restoreErr))
		}
	}()

	rows, err := conn.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'
	`)
	if err != nil {
		return fmt.Errorf("list tables: %w", err)
	}

	var tables []string

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan table name: %w", err)
		}

		tables = append(tables, name)
	}

	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate tables: %w", err)
	}

	if err := rows.Close(); err != nil {
		return fmt.Errorf("close table list: %w", err)
	}

	for _, table := range tables {
		quoted := "`" + strings.ReplaceAll(table, "`", "``") + "`"

		if _, err := conn.ExecContext(ctx, "TRUNCATE TABLE "+quoted); err != nil {
			return fmt.Errorf("truncate %s: %w", table, err)
		}
	}

	return nil
}

// migrationScripts returns the *.up.sql files of <module root>/migrations in
// name order. The module root is the nearest parent directory with a go.mod.
func migrationScripts() ([]string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, errors.New("go.mod not found in any parent directory")
		}

		dir = parent
	}

	scripts, err := filepath.Glob(filepath.Join(dir, "migrations", "*.up.sql"))
	if err != nil {
		return nil, err
	}

	if len(scripts) == 0 {
		return nil, fmt.Errorf("no *.up.sql files in %s", filepath.Join(dir, "migrations"))
	}

	sort.Strings(scripts)

	return scripts, nil
}

func fail(step string, err error) int {
	fmt.Fprintf(os.Stderr, "mariadbtest: %s: %v\n", step, err)

	return 1
}

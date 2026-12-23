package tests

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	pgdriver "go.laravel.com/db/postgres"

	"app/bootstrap"
)

const (
	postgresImage    = "postgres:17-alpine"
	templateName     = "gitaway_template"
	adminDatabase    = "postgres"
	maxConnections   = "400"
	adminPoolSize    = 4
	templatePoolSize = 2
)

var (
	startOnce sync.Once
	errStart  error
	serverURL string
	admin     *db.DB
	dbSeq     atomic.Uint64
)

// DatabaseURL creates a private migrated PostgreSQL database for tb and
// returns its URL. The database is dropped when the test ends. This helper
// was added as part of PLAN-0004 for tests that boot Laravel without New.
func DatabaseURL(tb testing.TB) string {
	tb.Helper()

	return privateDatabase(tb)
}

func privateDatabase(tb testing.TB) string {
	tb.Helper()

	startOnce.Do(func() {
		errStart = startServer()
	})

	if errStart != nil {
		tb.Fatal(errStart)
	}

	name := fmt.Sprintf("gitaway_test_%d", dbSeq.Add(1))

	err := createFromTemplate(name)
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		dropErr := dropDatabase(name)
		if dropErr != nil {
			tb.Errorf("drop test database %s: %v", name, dropErr)
		}
	})

	databaseURL, err := urlWithDatabase(serverURL, name)
	if err != nil {
		tb.Fatal(err)
	}

	return databaseURL
}

func startServer() error {
	ctx := context.Background()

	ctr, err := postgres.Run(ctx, postgresImage,
		postgres.BasicWaitStrategies(),
		testcontainers.WithCmdArgs("-c", "max_connections="+maxConnections),
	)
	if err != nil {
		if ctr != nil {
			_ = testcontainers.TerminateContainer(ctr)
		}

		return fmt.Errorf("start postgres container: %w", err)
	}

	serverURL, err = ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return fmt.Errorf("postgres connection string: %w", err)
	}

	adminURL, err := urlWithDatabase(serverURL, adminDatabase)
	if err != nil {
		return err
	}

	admin, err = db.Open(db.Config{URL: adminURL, MaxConnections: adminPoolSize}, pgdriver.Driver)
	if err != nil {
		return fmt.Errorf("open postgres admin connection: %w", err)
	}

	err = createDatabase(templateName)
	if err != nil {
		return err
	}

	templateURL, err := urlWithDatabase(serverURL, templateName)
	if err != nil {
		return err
	}

	return migrateTemplate(templateURL)
}

func migrateTemplate(templateURL string) error {
	options := bootstrap.Options()

	migrations, err := laravel.Migrations(options)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}

	conn, err := db.Open(db.Config{URL: templateURL, MaxConnections: templatePoolSize}, options.Drivers...)
	if err != nil {
		return fmt.Errorf("open template database: %w", err)
	}

	_, migrateErr := (db.Migrator{DB: conn, Migrations: migrations}).Migrate(context.Background())
	closeErr := conn.Close()

	if migrateErr != nil {
		return fmt.Errorf("migrate template database: %w", migrateErr)
	}

	if closeErr != nil {
		return fmt.Errorf("close template database: %w", closeErr)
	}

	return nil
}

func createFromTemplate(name string) error {
	_, err := admin.ExecContext(
		context.Background(),
		"CREATE DATABASE "+quoteIdent(name)+" TEMPLATE "+quoteIdent(templateName),
	)
	if err != nil {
		return fmt.Errorf("create test database %s: %w", name, err)
	}

	return nil
}

func createDatabase(name string) error {
	_, err := admin.ExecContext(context.Background(), "CREATE DATABASE "+quoteIdent(name))
	if err != nil {
		return fmt.Errorf("create database %s: %w", name, err)
	}

	return nil
}

func dropDatabase(name string) error {
	_, err := admin.ExecContext(
		context.Background(),
		"DROP DATABASE IF EXISTS "+quoteIdent(name)+" WITH (FORCE)",
	)
	if err != nil {
		return fmt.Errorf("drop database %s: %w", name, err)
	}

	return nil
}

func urlWithDatabase(raw, name string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}

	parsed.Path = "/" + name

	return parsed.String(), nil
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

//go:build integration

package main

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// 빈 PostgreSQL에 migrations/를 V1부터 모두 적용한 뒤 서비스가 준비되는지 확인한다.
func TestMigrationsAndReadiness(t *testing.T) {
	ctx := t.Context()
	net, err := network.New(ctx)
	testcontainers.CleanupNetwork(t, net)
	if err != nil {
		t.Fatal(err)
	}

	pg, err := postgres.Run(ctx, "postgres:18.7-alpine",
		postgres.WithDatabase("app"),
		postgres.WithUsername("app"),
		postgres.WithPassword("app"),
		postgres.BasicWaitStrategies(),
		network.WithNetwork([]string{"db"}, net),
	)
	testcontainers.CleanupContainer(t, pg)
	if err != nil {
		t.Fatal(err)
	}

	migrations, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	flyway, err := testcontainers.Run(ctx, "flyway/flyway:13.15.0-alpine",
		network.WithNetwork(nil, net),
		testcontainers.WithFiles(testcontainers.ContainerFile{
			HostFilePath:      migrations,
			ContainerFilePath: "/flyway",
			FileMode:          0o755,
		}),
		testcontainers.WithEnv(map[string]string{
			"FLYWAY_URL":                       "jdbc:postgresql://db:5432/app",
			"FLYWAY_USER":                      "app",
			"FLYWAY_PASSWORD":                  "app",
			"FLYWAY_LOCATIONS":                 "filesystem:/flyway/migrations",
			"FLYWAY_VALIDATE_MIGRATION_NAMING": "true",
			"FLYWAY_CLEAN_DISABLED":            "true",
		}),
		testcontainers.WithCmd("migrate"),
		testcontainers.WithWaitStrategy(wait.ForExit().WithExitTimeout(time.Minute)),
	)
	testcontainers.CleanupContainer(t, flyway)
	if err != nil {
		t.Fatal(err)
	}
	state, err := flyway.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.ExitCode != 0 {
		t.Fatalf("flyway migrate exited with %d", state.ExitCode)
	}

	url, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := status(routes(db.Ping), "/readyz"); got != http.StatusOK {
		t.Errorf("GET /readyz = %d, want 200", got)
	}
}

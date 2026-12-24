//go:build integration

package main

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// 모든 검사가 PostgreSQL 하나를 같이 쓰고, 검사마다 migrations/를 적용한 DB를 복사해 쓴다.
func TestIntegration(t *testing.T) {
	template := startDatabase(t)
	tests := map[string]func(*testing.T, *pgxpool.Pool){
		"관리자 예산":        testAdminBudget,
		"준비 확인":         testReadiness,
		"관계 판정":         testLookup,
		"받는 중인 시계열":     testWaiting,
		"근거 보기":         testEvidence,
		"토큰 확인":         testTokens,
		"이벤트로 다시 계산":    testChanges,
		"RabbitMQ에서 받기": testMessaging,
		"키워드 찾기":        testKeywordDiscovery,
		"국내 종목 찾기":      testKoreanDiscovery,
		"해외 종목 찾기":      testAmericanDiscovery,
		"찾기의 한도":        testDiscoveryQuota,
		"찾기의 실패":        testDiscoveryFailure,
		"찾기를 동시에 시작":    testDiscoveryRace,
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, copyDatabase(t, template))
		})
	}
}

func testReadiness(t *testing.T, db *pgxpool.Pool) {
	if got := status(routes(db.Ping), "/readyz"); got != http.StatusOK {
		t.Errorf("GET /readyz = %d, want 200", got)
	}
}

// startDatabase는 빈 PostgreSQL에 migrations/를 V1부터 모두 적용하고 주소를 돌려준다.
func startDatabase(t *testing.T) string {
	t.Helper()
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
			ContainerFilePath: "/flyway/migrations",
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

	logs, err := flyway.Logs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(logs)
	if err != nil {
		t.Fatal(err)
	}
	// 파일을 찾지 못해도 flyway는 0으로 끝난다.
	if !strings.Contains(string(output), "Successfully applied") {
		t.Fatalf("적용한 파일이 없다\n%s", output)
	}

	url, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	return url
}

var (
	databases atomic.Int32
	copying   sync.Mutex // 같은 DB를 동시에 복사할 수 없다
)

func copyDatabase(t *testing.T, template string) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(template)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Database = "postgres"
	admin, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	copying.Lock()
	defer copying.Unlock()
	name := fmt.Sprintf("test_%d", databases.Add(1))
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name+" TEMPLATE app"); err != nil {
		t.Fatal(err)
	}
	config = config.Copy()
	config.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

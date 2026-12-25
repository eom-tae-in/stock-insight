// trend-data 서비스. 검색 관심도를 무료 한도 안에서 받아 저장하고 지표와 함께 주며, 바뀌면 이벤트로 알린다.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // 이미지에 시간대 파일이 없다

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/analysis"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/api"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/messaging"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/naver"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/serpapi"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/tracing"
)

func main() {
	slog.SetDefault(slog.New(tracing.LogHandler{Handler: slog.NewJSONHandler(os.Stdout, nil)}).With("service", "trend-data"))
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	settings := map[string]string{}
	for _, name := range []string{"DATABASE_URL", "OIDC_ISSUER", "OIDC_JWKS_URI", "RABBITMQ_URL"} {
		if settings[name] = os.Getenv(name); settings[name] == "" {
			return errors.New(name + " is required")
		}
	}
	stopTracing, err := tracing.Start(ctx, "trend-data")
	if err != nil {
		return err
	}
	defer stopTracing()
	db, err := tracing.NewPool(ctx, settings["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer db.Close()

	plans, err := newPlans()
	if err != nil {
		return err
	}
	data := &store.Store{DB: db, Plans: plans}
	collector := newCollector(data)
	if address := os.Getenv("ANALYSIS_URL"); address != "" {
		tokenURL, secret := os.Getenv("OIDC_TOKEN_URI"), os.Getenv("OIDC_CLIENT_SECRET")
		if tokenURL == "" || secret == "" {
			return errors.New("OIDC_TOKEN_URI and OIDC_CLIENT_SECRET are required with ANALYSIS_URL")
		}
		collector.Reconcile = (&analysis.Reconciler{
			BaseURL:    address,
			HTTP:       analysis.NewHTTPClient(ctx, interest.NewHTTPClient(), tokenURL, secret),
			Store:      data,
			Now:        time.Now,
			Subscribed: collector.Wake,
		}).Reconcile
	}
	messenger := &messaging.Messenger{
		URL:          settings["RABBITMQ_URL"],
		Store:        data,
		Now:          time.Now,
		Subscribed:   collector.Wake,
		PollInterval: time.Second,
		RetryWait:    5 * time.Second,
	}
	mux := routes(db.Ping)
	(&api.API{
		Store:     data,
		Auth:      api.NewAuth(ctx, settings["OIDC_ISSUER"], settings["OIDC_JWKS_URI"]),
		Now:       time.Now,
		Wake:      collector.Wake,
		Collector: collector,
	}).Routes(mux)

	var background sync.WaitGroup
	background.Go(func() { collector.Run(ctx) })
	background.Go(func() { messenger.Run(ctx) })
	defer background.Wait()
	defer stop()

	server := &http.Server{
		Addr:              ":8080",
		Handler:           tracing.Handler(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("started", "addr", server.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}

// newCollector는 인증키가 있는 공급원만 켠다. 자동 검사와 로컬에서 실제 공급원을 부르지 않게 기본은 모두 꺼져 있다.
func newCollector(data *store.Store) *collect.Collector {
	collector := collect.New(data)
	client := interest.NewHTTPClient()
	if id, key := os.Getenv("NAVER_API_KEY_ID"), os.Getenv("NAVER_API_KEY"); id != "" && key != "" {
		collector.Naver = &naver.Client{BaseURL: envOr("NAVER_BASE_URL", naver.DefaultBaseURL), KeyID: id, Key: key, HTTP: client}
	}
	if key := os.Getenv("SERPAPI_KEY"); key != "" {
		collector.Google = &serpapi.Client{BaseURL: envOr("SERPAPI_BASE_URL", serpapi.DefaultBaseURL), Key: key, HTTP: client, Now: time.Now}
	}
	return collector
}

// newPlans는 무료 한도를 나눈다(ADR-0010).
func newPlans() (map[string]quota.Plan, error) {
	limits := map[string]int{
		"NAVER_GENERAL_LIMIT":   40_000, // 새 수집과 갱신
		"NAVER_DISCOVERY_LIMIT": 10_000,
		"GOOGLE_NEW_LIMIT":      50,
		"GOOGLE_REFRESH_LIMIT":  190,
		"GOOGLE_RESERVE":        10,
	}
	for name := range limits {
		if text := os.Getenv(name); text != "" {
			value, err := strconv.Atoi(text)
			if err != nil || value < 0 {
				return nil, errors.New(name + " must be a number")
			}
			limits[name] = value
		}
	}
	return map[string]quota.Plan{
		interest.Naver: {Shares: []quota.Share{
			{Limit: limits["NAVER_GENERAL_LIMIT"], Pools: []string{quota.User, quota.Refresh, quota.Check}},
			{Limit: limits["NAVER_DISCOVERY_LIMIT"], Pools: []string{quota.Discovery}},
		}},
		interest.Google: {Reserve: limits["GOOGLE_RESERVE"], Shares: []quota.Share{
			{Limit: limits["GOOGLE_NEW_LIMIT"], Pools: []string{quota.User, quota.Discovery}},
			{Limit: limits["GOOGLE_REFRESH_LIMIT"], Pools: []string{quota.Refresh}},
		}},
	}, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// routes는 ping으로 DB에 닿는지 확인한다. DB가 멈춰도 살아 있다는 신호(livez)는 유지한다.
func routes(ping func(context.Context) error) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			slog.Warn("database is not reachable", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

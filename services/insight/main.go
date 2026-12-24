// insight 서비스. 관심도와 주가가 같이 움직였는지 계산하고, 데이터가 바뀌면 다시 계산한다.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // 이미지에 시간대 파일이 없다

	"github.com/eom-tae-in/stock-insight/services/insight/internal/api"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/calculate"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/messaging"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "insight"))
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	settings := map[string]string{}
	for _, name := range []string{
		"DATABASE_URL", "OIDC_ISSUER", "OIDC_JWKS_URI", "OIDC_TOKEN_URI", "OIDC_CLIENT_SECRET",
		"RABBITMQ_URL", "MARKET_DATA_URL", "TREND_DATA_URL",
	} {
		if settings[name] = os.Getenv(name); settings[name] == "" {
			return errors.New(name + " is required")
		}
	}
	db, err := pgxpool.New(ctx, settings["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer db.Close()

	data := &store.Store{DB: db}
	client := &source.Client{
		MarketData: settings["MARKET_DATA_URL"],
		TrendData:  settings["TREND_DATA_URL"],
		HTTP:       source.NewHTTPClient(ctx, settings["OIDC_TOKEN_URI"], settings["OIDC_CLIENT_SECRET"]),
	}
	worker := calculate.NewWorker(data, client, time.Now)
	messenger := &messaging.Messenger{
		URL:       settings["RABBITMQ_URL"],
		Store:     data,
		Now:       time.Now,
		Changed:   worker.Wake,
		RetryWait: 5 * time.Second,
	}
	mux := routes(db.Ping)
	(&api.API{
		Store:  data,
		Source: client,
		Auth:   api.NewAuth(ctx, settings["OIDC_ISSUER"], settings["OIDC_JWKS_URI"]),
		Now:    time.Now,
		Wake:   worker.Wake,
	}).Routes(mux)

	var background sync.WaitGroup
	background.Go(func() { worker.Run(ctx) })
	background.Go(func() { messenger.Run(ctx) })
	defer background.Wait()
	defer stop()

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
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

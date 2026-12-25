// Package api는 contracts/insight/api/openapi.yaml의 주소를 제공한다.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/discover"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
)

// API는 요청을 받아 저장한 결과를 주거나 그 자리에서 계산한다.
type API struct {
	Store  *store.Store
	Source *source.Client
	Auth   *Auth
	Now    func() time.Time
	// Wake는 계산할 것이 생겼을 때 부른다.
	Wake        func()
	Discoveries *discover.Worker
}

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// Routes는 주소를 등록한다.
func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/relations/lookup", a.Auth.allow(a.lookupRelations, scopeUser))
	mux.HandleFunc("GET /api/v1/relations/evidence", a.Auth.allow(a.getRelationEvidence, scopeUser))
	mux.HandleFunc("GET /api/v1/discoveries", a.Auth.allow(a.findDiscoveries, scopeUser, scopeInternal))
	mux.HandleFunc("GET /api/v1/discoveries/{discovery_id}", a.Auth.allow(a.getDiscovery, scopeUser))
	mux.HandleFunc("GET /api/v1/discoveries/{discovery_id}/results", a.Auth.allow(a.listDiscoveryResults, scopeUser))
	mux.HandleFunc("POST /api/v1/internal/discoveries", a.Auth.allow(a.startDiscovery, scopeInternal))
	mux.HandleFunc("GET /api/v1/admin/discoveries/budget", a.Auth.allow(a.getDiscoveryBudget, scopeAdmin))
}

// problem은 RFC 9457 오류다. 그 밖의 오류는 기록만 하고 500으로 답한다.
type problem struct {
	status      int
	code        string
	detail      string
	retryAfter  time.Duration
	minimumDays int
}

func (p *problem) Error() string { return p.code + ": " + p.detail }

func invalid(detail string) error {
	return &problem{status: http.StatusBadRequest, code: "INVALID_REQUEST", detail: detail}
}

// upstream은 다른 서비스에서 받지 못한 까닭을 약속서의 오류로 바꾼다.
func upstream(ctx context.Context, err error) error {
	if errors.Is(err, source.ErrNotFound) {
		return &problem{status: http.StatusNotFound, code: "SERIES_NOT_FOUND", detail: "시계열을 찾지 못했다"}
	}
	slog.ErrorContext(ctx, "upstream failed", "error", err)
	return &problem{status: http.StatusServiceUnavailable, code: "UPSTREAM_UNAVAILABLE", retryAfter: 5 * time.Second}
}

type handler func(http.ResponseWriter, *http.Request) error

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var p *problem
	if !errors.As(err, &p) {
		if r.Context().Err() == nil {
			slog.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
		}
		p = &problem{status: http.StatusInternalServerError, code: "INTERNAL_ERROR"}
	}
	if p.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(p.retryAfter.Seconds())+1))
	}
	if p.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	body := map[string]any{"type": "about:blank", "title": http.StatusText(p.status), "status": p.status, "code": p.code}
	if p.detail != "" {
		body["detail"] = p.detail
	}
	if p.minimumDays > 0 {
		body["minimum_period_days"] = p.minimumDays
	}
	write(w, "application/problem+json", p.status, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) error {
	write(w, "application/json", status, body)
	return nil
}

func write(w http.ResponseWriter, contentType string, status int, body any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("response was not written", "error", err)
	}
}

func parseQuery(r *http.Request) (url.Values, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, invalid("주소를 읽지 못했다")
	}
	return query, nil
}

func validKey(key string) bool {
	return key != "" && utf8.RuneCountInString(key) <= 300 && !strings.ContainsRune(key, 0) && utf8.ValidString(key)
}

func (a *API) getDiscoveryBudget(w http.ResponseWriter, r *http.Request) error {
	month, used, limit, err := a.Discoveries.Spending(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"month": month.Format(time.DateOnly), "used_usd": float64(used) / 1e9, "limit_usd": float64(limit) / 1e9,
	})
}

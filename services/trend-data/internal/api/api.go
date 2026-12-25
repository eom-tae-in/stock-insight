// Package api는 contracts/trend-data/api/openapi.yaml의 주소를 제공한다.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
)

const notCollected = "NOT_COLLECTED"

// API는 요청을 받아 저장소에서 읽는다.
type API struct {
	Store *store.Store
	Auth  *Auth
	Now   func() time.Time
	// Wake는 새 수집을 줄에 넣었을 때 부른다.
	Wake func()
	// Collector는 관리자 화면이 상태를 보고 다시 받게 할 때만 쓴다.
	Collector *collect.Collector
}

// Routes는 주소를 등록한다.
func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/interest-keys", a.Auth.allow(a.resolveInterestKey, scopeUser, scopeInternal))
	mux.HandleFunc("GET /api/v1/interest-series", a.Auth.allow(a.getInterestSeries, scopeUser, scopeInternal))
	mux.HandleFunc("POST /api/v1/internal/collections", a.Auth.allow(a.startCollection, scopeInternal))
	mux.HandleFunc("GET /api/v1/internal/interest-keys", a.Auth.allow(a.listInterestKeys, scopeInternal))
	mux.HandleFunc("GET /api/v1/admin/interest/status", a.Auth.allow(a.getCollectionStatus, scopeAdmin))
	mux.HandleFunc("GET /api/v1/admin/interest/failures", a.Auth.allow(a.listFailures, scopeAdmin))
	mux.HandleFunc("POST /api/v1/admin/interest/recollections", a.Auth.allow(a.recollect, scopeAdmin))
}

// problem은 RFC 9457 오류다. 그 밖의 오류는 기록만 하고 500으로 답한다.
type problem struct {
	status     int
	code       string
	detail     string
	retryAfter time.Duration
}

func (p *problem) Error() string { return p.code + ": " + p.detail }

func invalid(detail string) error {
	return &problem{status: http.StatusBadRequest, code: "INVALID_REQUEST", detail: detail}
}

func notFound(key string) error {
	return &problem{status: http.StatusNotFound, code: "SERIES_NOT_FOUND", detail: key + "을 찾지 못했다"}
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

type interestKey struct {
	SeriesKey string `json:"series_key"`
	Provider  string `json:"provider"`
	Keyword   string `json:"keyword"`
	State     string `json:"state"`
}

func toInterestKey(key interest.Key, states map[string]string) interestKey {
	state := states[key.String()]
	if state == "" {
		state = notCollected
	}
	return interestKey{key.String(), key.Provider, key.Keyword, state}
}

func (a *API) resolveInterestKey(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	var key interest.Key
	switch keyword := query.Get("keyword"); query.Get("provider") {
	case interest.Naver:
		key, err = interest.NewNaver(keyword, valueOr(query, "device", "all"), valueOr(query, "gender", "all"), query["ages"])
	case interest.Google:
		key, err = interest.NewGoogle(keyword, query.Get("geo"))
	default:
		err = interest.ErrKey
	}
	if err != nil {
		return invalid("검색어나 조건이 잘못됐다")
	}
	states, err := a.Store.States(r.Context(), []string{key.String()})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, toInterestKey(key, states))
}

func (a *API) listInterestKeys(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	texts, err := seriesKeys(query["keys"], 100)
	if err != nil {
		return err
	}
	states, err := a.Store.States(r.Context(), texts)
	if err != nil {
		return err
	}
	items := []interestKey{}
	for _, text := range texts {
		if key, err := interest.Parse(text); err == nil {
			items = append(items, toInterestKey(key, states))
		}
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) startCollection(w http.ResponseWriter, r *http.Request) error {
	var request struct {
		SeriesKeys []string `json:"series_keys"`
		Purpose    string   `json:"purpose"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&request); err != nil {
		return invalid("JSON이 아니다")
	}
	if request.Purpose != "USER_REQUEST" && request.Purpose != "DISCOVERY" {
		return invalid("purpose는 USER_REQUEST나 DISCOVERY다")
	}
	keys, err := seriesKeys(request.SeriesKeys, 30)
	if err != nil {
		return err
	}
	parsed, err := parseKeys(keys)
	if err != nil {
		return err
	}
	now := a.Now()
	if err := a.refuseWhileResting(r, parsed, now); err != nil {
		return err
	}
	pool := quota.User
	if request.Purpose == "DISCOVERY" {
		pool = quota.Discovery
	}
	type item struct {
		SeriesKey string `json:"series_key"`
		State     string `json:"state"`
		Created   bool   `json:"created"`
	}
	items := []item{}
	woke := false
	for _, key := range parsed {
		state, created, err := a.Store.Request(r.Context(), key, pool, now)
		if err != nil {
			return err
		}
		woke = woke || created
		items = append(items, item{key.String(), state, created})
	}
	if woke {
		a.Wake()
	}
	return writeJSON(w, http.StatusAccepted, map[string]any{"items": items})
}

// refuseWhileResting은 공급원이 멈춘 동안 새 수집을 받지 않는다. 받으면 언제 끝날지 알 수 없는데 사용자의 횟수만 쓴다.
func (a *API) refuseWhileResting(r *http.Request, keys []interest.Key, now time.Time) error {
	texts := make([]string, len(keys))
	for i, key := range keys {
		texts[i] = key.String()
	}
	states, err := a.Store.States(r.Context(), texts)
	if err != nil {
		return err
	}
	for _, provider := range []string{interest.Naver, interest.Google} {
		if !slices.ContainsFunc(keys, func(key interest.Key) bool {
			state := states[key.String()]
			return key.Provider == provider && (state == "" || state == notCollected || state == "FAILED")
		}) {
			continue
		}
		until, err := a.Store.BlockedUntil(r.Context(), provider)
		if err != nil {
			return err
		}
		if now.Before(until) {
			return &problem{
				status: http.StatusServiceUnavailable, code: "UPSTREAM_UNAVAILABLE",
				detail: "공급원이 멈춰 있다", retryAfter: until.Sub(now),
			}
		}
	}
	return nil
}

// parseKeys는 부탁한 순서대로 준다. 이 서비스가 만들 수 없는 키가 하나라도 있으면 404다.
func parseKeys(texts []string) ([]interest.Key, error) {
	keys := make([]interest.Key, len(texts))
	for i, text := range texts {
		key, err := interest.Parse(text)
		if err != nil {
			return nil, notFound(text)
		}
		keys[i] = key
	}
	return keys, nil
}

func parseQuery(r *http.Request) (url.Values, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, invalid("주소를 읽지 못했다")
	}
	return query, nil
}

func valueOr(query url.Values, name, fallback string) string {
	if !query.Has(name) {
		return fallback
	}
	return query.Get(name)
}

func seriesKeys(keys []string, most int) ([]string, error) {
	if len(keys) < 1 || len(keys) > most {
		return nil, invalid("키는 1개에서 " + strconv.Itoa(most) + "개까지다")
	}
	for _, key := range keys {
		if length := utf8.RuneCountInString(key); length < 1 || length > 300 || strings.ContainsRune(key, 0) {
			return nil, invalid("키가 잘못됐다")
		}
	}
	return keys, nil
}

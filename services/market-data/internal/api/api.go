// Package api는 contracts/market-data/api/openapi.yaml의 주소를 제공한다.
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

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
)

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
	mux.HandleFunc("GET /api/v1/stocks", a.Auth.allow(a.searchStocks, scopeUser))
	mux.HandleFunc("GET /api/v1/price-series", a.Auth.allow(a.getPriceSeries, scopeUser, scopeInternal))
	mux.HandleFunc("POST /api/v1/internal/collections", a.Auth.allow(a.startCollection, scopeInternal))
	mux.HandleFunc("GET /api/v1/internal/stocks", a.Auth.allow(a.listStocks, scopeInternal))
	mux.HandleFunc("GET /api/v1/internal/closing-prices", a.Auth.allow(a.listClosingPrices, scopeInternal))
	mux.HandleFunc("GET /api/v1/admin/prices/status", a.Auth.allow(a.getCollectionStatus, scopeAdmin))
	mux.HandleFunc("GET /api/v1/admin/prices/failures", a.Auth.allow(a.listFailures, scopeAdmin))
	mux.HandleFunc("POST /api/v1/admin/prices/recollections", a.Auth.allow(a.recollect, scopeAdmin))
	mux.HandleFunc("GET /api/v1/admin/prices/splits", a.Auth.allow(a.listSplits, scopeAdmin))
	mux.HandleFunc("PUT /api/v1/admin/prices/splits", a.Auth.allow(a.putSplit, scopeAdmin))
	mux.HandleFunc("PATCH /api/v1/admin/prices/splits/{split_id}", a.Auth.allow(a.decideSplit, scopeAdmin))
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

type stock struct {
	SeriesKey           string   `json:"series_key"`
	Ticker              string   `json:"ticker"`
	Name                string   `json:"name"`
	Country             string   `json:"country"`
	Market              string   `json:"market"`
	ProductType         string   `json:"product_type"`
	Leveraged           bool     `json:"leveraged"`
	MarketCap           *float64 `json:"market_cap"`
	AverageTradingValue *float64 `json:"average_trading_value"`
}

func toStocks(listings []store.Listing) []stock {
	stocks := []stock{}
	for _, l := range listings {
		if l.Kind != market.Index {
			stocks = append(stocks, stock{
				l.SeriesKey, l.Ticker, l.Name, l.Calendar, *l.Market, l.Kind, l.Leveraged, l.MarketCap, l.AverageTradingValue,
			})
		}
	}
	return stocks
}

func (a *API) searchStocks(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	q := query.Get("q")
	if length := utf8.RuneCountInString(q); length < 1 || length > 100 {
		return invalid("q는 1자에서 100자까지다")
	}
	limit, err := number(query, "limit", 10, 1, 50)
	if err != nil {
		return err
	}
	found, err := a.Store.Search(r.Context(), q, int(limit))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": toStocks(found)})
}

func (a *API) listStocks(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	if query.Has("keys") == query.Has("country") {
		return invalid("keys와 country 중 하나만 보낸다")
	}
	if query.Has("keys") {
		keys, err := seriesKeys(query["keys"], 100)
		if err != nil {
			return err
		}
		found, err := a.Store.ByKeys(r.Context(), keys)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, map[string]any{"items": toStocks(found), "next_cursor": nil})
	}
	country := query.Get("country")
	if country != market.KR && country != market.US {
		return invalid("country는 KR이나 US다")
	}
	limit, err := number(query, "limit", 500, 1, 1000)
	if err != nil {
		return err
	}
	after, err := number(query, "cursor", 0, 1, 1<<31-1)
	if err != nil {
		return err
	}
	found, err := a.Store.ListCountry(r.Context(), country, int(after), int(limit))
	if err != nil {
		return err
	}
	var next *string
	if len(found) == int(limit) {
		next = cursor(found[len(found)-1].ID)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": toStocks(found), "next_cursor": next})
}

func (a *API) listClosingPrices(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	if query.Get("country") != market.KR {
		return invalid("country는 KR이다")
	}
	limit, err := number(query, "limit", 100, 1, 200)
	if err != nil {
		return err
	}
	after, err := number(query, "cursor", 0, 1, 1<<31-1)
	if err != nil {
		return err
	}
	revision, err := number(query, "revision", 0, 1, 1<<62)
	if err != nil {
		return err
	}
	current, found, err := a.Store.ClosingPrices(r.Context(), fiveYearsAgo(a.Now()), revision, int(after), int(limit))
	if errors.Is(err, store.ErrRevisionChanged) {
		return &problem{status: http.StatusConflict, code: "REVISION_CHANGED", detail: "처음부터 다시 받는다"}
	}
	if err != nil {
		return err
	}
	type item struct {
		SeriesKey string    `json:"series_key"`
		Dates     []string  `json:"dates"`
		Closes    []float64 `json:"closes"`
	}
	items := []item{}
	for _, closes := range found {
		dates := make([]string, len(closes.Dates))
		for i, date := range closes.Dates {
			dates[i] = date.Format(time.DateOnly)
		}
		items = append(items, item{closes.SeriesKey, dates, closes.Values})
	}
	var next *string
	if len(found) == int(limit) {
		next = cursor(found[len(found)-1].ID)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"revision": current, "items": items, "next_cursor": next})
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
	listings, err := a.find(r, keys)
	if err != nil {
		return err
	}
	now := a.Now()
	if err := a.refuseWhileBlocked(r, listings, now); err != nil {
		return err
	}
	type item struct {
		SeriesKey string `json:"series_key"`
		State     string `json:"state"`
		Created   bool   `json:"created"`
	}
	calendars := a.calendars(now)
	items := []item{}
	woke := false
	for _, listing := range listings {
		// 국내 종목과 지수는 늘 받고 있다.
		if listing.Calendar == market.KR || listing.Kind == market.Index {
			series, err := a.series(r, listing, calendars, "day", now)
			if err != nil {
				return err
			}
			items = append(items, item{listing.SeriesKey, series.State, false})
			continue
		}
		state, created, err := a.Store.Request(r.Context(), listing.ID, now)
		if err != nil {
			return err
		}
		woke = woke || created
		items = append(items, item{listing.SeriesKey, state, created})
	}
	if woke {
		a.Wake()
	}
	return writeJSON(w, http.StatusAccepted, map[string]any{"items": items})
}

// refuseWhileBlocked는 Yahoo가 막은 동안 새 수집을 받지 않는다. 받으면 언제 끝날지 알 수 없는데 사용자의 횟수만 쓴다.
func (a *API) refuseWhileBlocked(r *http.Request, listings []store.Listing, now time.Time) error {
	until, err := a.Store.BlockedUntil(r.Context(), collect.ProviderYahoo)
	if err != nil || !now.Before(until) {
		return err
	}
	for _, listing := range listings {
		if listing.Calendar == market.KR || listing.Kind == market.Index {
			continue
		}
		exists, err := a.Store.HasCollection(r.Context(), listing.ID)
		if err != nil {
			return err
		}
		if !exists {
			return &problem{
				status: http.StatusServiceUnavailable, code: "UPSTREAM_UNAVAILABLE",
				detail: "공급원이 요청을 막고 있다", retryAfter: until.Sub(now),
			}
		}
	}
	return nil
}

// find는 부탁한 순서대로 준다. 하나라도 없으면 404다.
func (a *API) find(r *http.Request, keys []string) ([]store.Listing, error) {
	found, err := a.Store.ByKeys(r.Context(), keys)
	if err != nil {
		return nil, err
	}
	ordered := make([]store.Listing, 0, len(keys))
	for _, key := range keys {
		i := slices.IndexFunc(found, func(l store.Listing) bool { return l.SeriesKey == key })
		if i < 0 {
			return nil, notFound(key)
		}
		ordered = append(ordered, found[i])
	}
	return ordered, nil
}

func parseQuery(r *http.Request) (url.Values, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, invalid("주소를 읽지 못했다")
	}
	return query, nil
}

func number(query url.Values, name string, fallback, low, high int64) (int64, error) {
	if !query.Has(name) {
		return fallback, nil
	}
	value, err := strconv.ParseInt(query.Get(name), 10, 64)
	if err != nil || value < low || value > high {
		return 0, invalid(name + "이 잘못됐다")
	}
	return value, nil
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

func cursor(id int) *string {
	text := strconv.Itoa(id)
	return &text
}

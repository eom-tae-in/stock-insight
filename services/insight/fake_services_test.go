//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

const (
	chip    = "naver|반도체|device=all|gender=all|age=all"
	google  = "google|nvidia|geo=US|type=web"
	nvidia  = "US|NVDA"
	samsung = "KR|005930"
)

// day는 하루의 값이다. 주말의 주가는 없다.
type day struct {
	date  time.Time
	value float64
}

// world는 auth, market-data, trend-data를 흉내 낸다. 요청과 응답을 모두 약속서와 비교한다.
type world struct {
	t *testing.T

	mu     sync.Mutex
	last   time.Time        // 데이터가 들어온 마지막 날
	series map[string][]day // 시계열의 일 값
	states map[string]string
	stocks map[string]source.Stock
	broken bool // market-data가 멈췄다
	asked  map[string]int

	collected []string // 수집을 부탁받은 키
	arriving  []string // 부탁받으면 이 상태를 차례로 거친다. 비어 있으면 바로 READY다
	revision  int64    // 국내 종가의 판
}

const daysKept = 5 * 365

// newWorld의 삼성전자는 반도체 검색이 는 만큼 2주 뒤에 시장보다 오르고, 엔비디아는 관계없이 움직인다.
func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		t: t, last: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		series: map[string][]day{}, states: map[string]string{}, asked: map[string]int{}, revision: 1,
		stocks: map[string]source.Stock{
			nvidia:  stock(nvidia, "엔비디아", "NASDAQ", "STOCK", 4e12, 2e10),
			samsung: stock(samsung, "삼성전자", "KOSPI", "STOCK", 5e14, 1e12),
		},
	}
	interest := w.search(1)
	w.series[chip], w.series[google] = interest, w.search(2)
	for i, key := range []string{"INDEX|KOSPI", "INDEX|KOSDAQ", "INDEX|SP500", "INDEX|NASDAQ"} {
		w.series[key] = w.walk(uint64(10+i), 0.008, nil, 0)
	}
	w.series[samsung] = w.walk(20, 0.004, interest, 2)
	w.series[nvidia] = w.walk(21, 0.02, nil, 0)
	return w
}

func stock(key, name, market, product string, marketCap, value float64) source.Stock {
	country, ticker, _ := strings.Cut(key, "|")
	return source.Stock{
		SeriesKey: key, Ticker: ticker, Name: name, Country: country, Market: market, ProductType: product,
		MarketCap: &marketCap, AverageTradingValue: &value,
	}
}

// search는 천천히 변하면서 가끔 뛰는 검색량을 만든다. 최고점은 100이다.
func (w *world) search(seed uint64) []day {
	random := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // 검사용 난수
	days := make([]day, daysKept)
	level, most := 0.0, 0.0
	for i := range days {
		level = 0.95*level + 0.15*random.NormFloat64()
		days[i] = day{w.last.AddDate(0, 0, i-daysKept+1), math.Exp(level)}
		most = max(most, days[i].value)
	}
	for i := range days {
		days[i].value = math.Round(days[i].value/most*1e4) / 100
	}
	return days
}

// walk는 평일의 주가를 만든다. leader가 있으면 그 값의 변화를 weeks주 뒤에 따라간다.
func (w *world) walk(seed uint64, volatility float64, leader []day, weeks int) []day {
	random := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // 검사용 난수
	days := []day{}
	price := 100.0
	for i := range daysKept {
		date := w.last.AddDate(0, 0, i-daysKept+1)
		if from := i - 7*weeks; leader != nil && from > 0 {
			price *= math.Exp(0.02 * (leader[from].value - leader[from-1].value))
		}
		if date.Weekday()%6 != 0 {
			price *= math.Exp(volatility * random.NormFloat64())
			days = append(days, day{date, math.Round(price*100) / 100})
		}
	}
	return days
}

// set은 검사 도중에 데이터를 바꾼다.
func (w *world) set(change func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	change()
}

func (w *world) count(path string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.asked[path]
}

// client는 이 세계를 부르는 클라이언트다.
func (w *world) client() *source.Client {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/token", func(rw http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		if id != "insight" || secret != "secret" || r.FormValue("grant_type") != "client_credentials" || r.FormValue("scope") != "internal" {
			w.t.Errorf("토큰 요청이 다르다: %s %v", id, r.Form)
		}
		rw.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(rw, `{"access_token":"service-token","token_type":"Bearer","expires_in":600}`)
	})
	auth := serve(w.t, mux)
	return &source.Client{
		MarketData: serve(w.t, w.checked("market-data", w.marketData())),
		TrendData:  serve(w.t, w.checked("trend-data", w.trendData())),
		HTTP:       source.NewHTTPClient(w.t.Context(), auth+"/oauth2/token", "secret"),
	}
}

func (w *world) marketData() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/price-series", func(rw http.ResponseWriter, r *http.Request) {
		w.writeSeries(rw, r, func(key string) map[string]any {
			body := map[string]any{"name": key, "currency": nil, "splits": []any{}}
			if stock, ok := w.stocks[key]; ok {
				body["name"], body["currency"] = stock.Name, map[string]string{"KR": "KRW", "US": "USD"}[stock.Country]
			}
			return body
		}, func(p point) map[string]any {
			return map[string]any{
				"open": p.value, "high": p.value, "low": p.value, "close": p.value, "volume": 1, "traded_close": p.value,
				"gap_percent": nil,
			}
		})
	})
	mux.HandleFunc("GET /api/v1/internal/stocks", func(rw http.ResponseWriter, r *http.Request) {
		items := []source.Stock{}
		for _, key := range r.URL.Query()["keys"] {
			if stock, ok := w.stocks[key]; ok {
				items = append(items, stock)
			}
		}
		if country := r.URL.Query().Get("country"); country != "" {
			page, next := w.page(r, country, 1000)
			for _, key := range page {
				items = append(items, w.stocks[key])
			}
			reply(rw, 200, map[string]any{"items": items, "next_cursor": next})
			return
		}
		reply(rw, 200, map[string]any{"items": items, "next_cursor": nil})
	})
	mux.HandleFunc("GET /api/v1/internal/closing-prices", func(rw http.ResponseWriter, r *http.Request) {
		if asked := r.URL.Query().Get("revision"); asked != "" && asked != strconv.FormatInt(w.revision, 10) {
			reply(rw, 409, map[string]any{"type": "about:blank", "title": "Conflict", "status": 409, "code": "REVISION_CHANGED"})
			return
		}
		page, next := w.page(r, "KR", 2)
		items := []any{}
		for _, key := range page {
			dates, closes := []string{}, []float64{}
			for _, d := range w.series[key] {
				dates, closes = append(dates, text(d.date)), append(closes, d.value)
			}
			items = append(items, map[string]any{"series_key": key, "dates": dates, "closes": closes})
		}
		reply(rw, 200, map[string]any{"revision": w.revision, "items": items, "next_cursor": next})
	})
	mux.HandleFunc("POST /api/v1/internal/collections", w.startCollection)
	return mux
}

func (w *world) trendData() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/interest-series", func(rw http.ResponseWriter, r *http.Request) {
		w.writeSeries(rw, r, func(key string) map[string]any {
			parts := strings.Split(key, "|")
			resolution := r.URL.Query().Get("interval")
			if parts[0] == "google" {
				resolution = "week"
			}
			return map[string]any{
				"provider": strings.ToUpper(parts[0]), "keyword": parts[1], "resolution": resolution, "revision": 1,
			}
		}, func(p point) map[string]any {
			return map[string]any{"value": p.value, "covers": map[string]any{"start": text(p.date), "end": text(p.date)}}
		})
	})
	mux.HandleFunc("GET /api/v1/interest-keys", func(rw http.ResponseWriter, r *http.Request) {
		keyword := strings.ToLower(r.URL.Query().Get("keyword"))
		if strings.Contains(keyword, "|") {
			reply(rw, 400, map[string]any{"type": "about:blank", "title": "Bad Request", "status": 400, "code": "INVALID_REQUEST"})
			return
		}
		reply(rw, 200, w.interestKey("naver|"+keyword+"|device=all|gender=all|age=all"))
	})
	mux.HandleFunc("GET /api/v1/internal/interest-keys", func(rw http.ResponseWriter, r *http.Request) {
		items := []any{}
		for _, key := range r.URL.Query()["keys"] {
			if strings.Count(key, "|") > 1 {
				items = append(items, w.interestKey(key))
			}
		}
		reply(rw, 200, map[string]any{"items": items})
	})
	mux.HandleFunc("POST /api/v1/internal/collections", w.startCollection)
	return mux
}

// page는 한 나라의 종목을 키 순서로 많아야 most개씩 준다. 여러 쪽으로 나눠 받는지 보려고 작게 자른다.
func (w *world) page(r *http.Request, country string, most int) (keys []string, next *string) {
	for key := range w.stocks {
		if strings.HasPrefix(key, country+"|") {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	from, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	keys = keys[min(from, len(keys)):]
	if limit = min(limit, most); len(keys) > limit {
		text := strconv.Itoa(from + limit)
		keys, next = keys[:limit], &text
	}
	return keys, next
}

// startCollection은 부탁받은 시계열을 arriving의 첫 상태로 둔다.
func (w *world) startCollection(rw http.ResponseWriter, r *http.Request) {
	var request struct {
		Keys    []string `json:"series_keys"`
		Purpose string   `json:"purpose"`
	}
	_ = json.NewDecoder(r.Body).Decode(&request)
	if request.Purpose != "DISCOVERY" {
		w.t.Errorf("purpose = %q", request.Purpose)
	}
	items := []any{}
	for _, key := range request.Keys {
		created := w.state(key) == "NOT_COLLECTED"
		if created {
			w.collected = append(w.collected, key)
			w.states[key] = "READY"
			if len(w.arriving) > 0 {
				w.states[key] = w.arriving[0]
			}
		}
		items = append(items, map[string]any{"series_key": key, "state": w.state(key), "created": created})
	}
	reply(rw, 202, map[string]any{"items": items})
}

func (w *world) state(key string) string {
	if state := w.states[key]; state != "" {
		return state
	}
	if len(w.series[key]) == 0 {
		return "NOT_COLLECTED"
	}
	return "READY"
}

func (w *world) interestKey(key string) map[string]any {
	parts := strings.Split(key, "|")
	return map[string]any{
		"series_key": key, "provider": strings.ToUpper(parts[0]), "keyword": parts[1], "state": w.state(key),
	}
}

type point struct {
	day
	average, yoy *float64
}

// points는 day면 그대로, week면 끝난 주의 값(주가는 마지막, 관심도는 평균)과 13주 평균, 전년 대비를 준다.
func points(key string, days []day, weekly bool) []point {
	result := []point{}
	if !weekly {
		for _, d := range days {
			result = append(result, point{day: d})
		}
		return result
	}
	for start := 0; start < len(days); {
		monday := days[start].date.AddDate(0, 0, -(int(days[start].date.Weekday())+6)%7)
		end, sum := start, 0.0
		for end < len(days) && days[end].date.Before(monday.AddDate(0, 0, 7)) {
			sum += days[end].value
			end++
		}
		value := days[end-1].value
		if source.IsInterest(key) {
			value = sum / float64(end-start)
		}
		if days[end-1].date.Weekday() == time.Friday || days[end-1].date.Weekday() == time.Sunday {
			result = append(result, point{day: day{monday, value}})
		}
		start = end
	}
	for i := range result {
		if i >= 12 {
			sum := 0.0
			for _, p := range result[i-12 : i+1] {
				sum += p.value
			}
			average := sum / 13
			result[i].average = &average
		}
		if i >= 64 {
			yoy := (*result[i].average/(*result[i-52].average) - 1) * 100
			result[i].yoy = &yoy
		}
	}
	return result
}

func (w *world) writeSeries(rw http.ResponseWriter, r *http.Request, head func(string) map[string]any, body func(point) map[string]any) {
	interval := r.URL.Query().Get("interval")
	series := []any{}
	for _, key := range r.URL.Query()["keys"] {
		days, known := w.series[key]
		state := w.states[key]
		if _, stock := w.stocks[key]; !known && stock && state == "" {
			state = "NOT_COLLECTED"
		}
		if !known && state == "" {
			reply(rw, 404, map[string]any{"type": "about:blank", "title": "Not Found", "status": 404, "code": "SERIES_NOT_FOUND"})
			return
		}
		if state == "" {
			state = "READY"
		}
		if state != "READY" && state != "DELAYED" {
			days = nil // 아직 오지 않은 값은 보이지 않는다
		}
		one := head(key)
		one["series_key"], one["interval"], one["state"], one["missing"] = key, interval, state, []any{}
		one["updated_at"], one["range"] = nil, map[string]any{"start": nil, "end": nil}
		items := []any{}
		for _, p := range points(key, days, interval != "day" || strings.HasPrefix(key, "google|")) {
			item := body(p)
			item["date"], item["average"], item["yoy_percent"] = text(p.date), p.average, p.yoy
			items = append(items, item)
		}
		one["points"] = items
		series = append(series, one)
	}
	reply(rw, 200, map[string]any{"series": series})
}

func text(date time.Time) string { return date.Format(time.DateOnly) }

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	if status >= 400 {
		w.Header().Set("Content-Type", "application/problem+json")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func contract(t *testing.T, service string) routers.Router {
	t.Helper()
	document, err := openapi3.NewLoader().LoadFromFile("../../contracts/" + service + "/api/openapi.yaml")
	must(t, err)
	document.Servers = nil
	router, err := gorillamux.NewRouter(document)
	must(t, err)
	return router
}

// checked는 이 서비스가 보낸 요청과 가짜의 답을 약속서와 비교한다.
func (w *world) checked(service string, next http.Handler) http.Handler {
	router := contract(w.t, service)
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.asked[r.URL.Path]++
		if w.broken && service == "market-data" {
			rw.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.Header.Get("Authorization") != "Bearer service-token" {
			w.t.Errorf("토큰 = %q", r.Header.Get("Authorization"))
		}
		route, params, err := router.FindRoute(r)
		if err != nil {
			w.t.Errorf("%s %s: %v", r.Method, r.URL, err)
			return
		}
		request := &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route, Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		if err := openapi3filter.ValidateRequest(r.Context(), request); err != nil {
			w.t.Errorf("요청이 약속서와 다르다: %v", err)
		}
		recorder := httptest.NewRecorder()
		next.ServeHTTP(recorder, r)
		response := &openapi3filter.ResponseValidationInput{RequestValidationInput: request, Status: recorder.Code, Header: recorder.Header(), Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		// 긴 응답을 다 확인하면 느리므로 앞의 것은 한 번만 본다.
		if w.asked[r.URL.Path] <= 3 {
			response.SetBodyBytes(recorder.Body.Bytes())
			if err := openapi3filter.ValidateResponse(r.Context(), response); err != nil {
				w.t.Errorf("가짜의 답이 약속서와 다르다: %v", err)
			}
		}
		rw.Header().Set("Content-Type", recorder.Header().Get("Content-Type"))
		rw.WriteHeader(recorder.Code)
		_, _ = bytes.NewReader(recorder.Body.Bytes()).WriteTo(rw)
	})
}

func serve(t *testing.T, handler http.Handler) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

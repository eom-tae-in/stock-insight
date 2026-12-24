//go:build integration

package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/api"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/jackc/pgx/v5/pgxpool"
)

const issuer = "http://auth.test"

// client는 모든 응답을 약속서와 비교한다.
type client struct {
	t      *testing.T
	base   string
	router routers.Router
	key    *rsa.PrivateKey
	now    time.Time
	woken  int
	// 관리자 API가 쓰는 수집기. 공급원은 검사가 켠다.
	collector *collect.Collector
}

func newClient(t *testing.T, db *pgxpool.Pool, now time.Time) *client {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	jwks := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "1", Algorithm: "RS256", Use: "sig"}}})
	}))
	c := &client{t: t, key: key, now: now}
	c.start(db, jwks)
	document, err := openapi3.NewLoader().LoadFromFile("../../contracts/market-data/api/openapi.yaml")
	must(t, err)
	document.Servers = nil
	c.router, err = gorillamux.NewRouter(document)
	must(t, err)
	return c
}

func (c *client) start(db *pgxpool.Pool, jwks string) {
	data := &store.Store{DB: db}
	c.collector = collect.New(data)
	c.collector.Now = func() time.Time { return c.now }
	mux := http.NewServeMux()
	(&api.API{
		Store:     data,
		Auth:      api.NewAuth(c.t.Context(), issuer, jwks),
		Now:       func() time.Time { return c.now },
		Wake:      func() { c.woken++ },
		Collector: c.collector,
	}).Routes(mux)
	c.base = serve(c.t, mux)
}

// admin은 관리자 토큰이다.
func (c *client) admin() string {
	return c.signed(map[string]any{
		"iss": issuer, "aud": "stock-insight-api", "sub": "1", "scope": []string{"openid"}, "admin": true,
		"exp": time.Now().Add(time.Minute).Unix(),
	})
}

func (c *client) token(scope, tokenIssuer, audience string, expires time.Time) string {
	return c.signed(map[string]any{
		"iss": tokenIssuer, "aud": audience, "sub": "1", "scope": []string{scope}, "exp": expires.Unix(),
	})
}

func (c *client) signed(claims map[string]any) string {
	c.t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: c.key}, (&jose.SignerOptions{}).WithHeader("kid", "1"))
	must(c.t, err)
	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	must(c.t, err)
	return token
}

func (c *client) valid(scope string) string {
	return c.token(scope, issuer, "stock-insight-api", time.Now().Add(time.Minute))
}

// call은 상태와 본문을 돌려준다. 약속서에 없는 상태나 모양이면 실패한다.
func (c *client) call(token, method, path, body string, want int) map[string]any {
	c.t.Helper()
	request, err := http.NewRequestWithContext(c.t.Context(), method, c.base+path, strings.NewReader(body))
	must(c.t, err)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(request)
	must(c.t, err)
	defer response.Body.Close() //nolint:errcheck // 검사 코드
	content, err := io.ReadAll(response.Body)
	must(c.t, err)
	if response.StatusCode != want {
		c.t.Fatalf("%s %s = %d, want %d\n%s", method, path, response.StatusCode, want, content)
	}
	route, parameters, err := c.router.FindRoute(request)
	must(c.t, err)
	err = openapi3filter.ValidateResponse(c.t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: parameters, Route: route},
		Status:                 response.StatusCode,
		Header:                 response.Header,
		Body:                   io.NopCloser(bytes.NewReader(content)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		c.t.Fatalf("%s %s 응답이 약속서와 다르다: %v\n%s", method, path, err, content)
	}
	var parsed map[string]any
	must(c.t, json.Unmarshal(content, &parsed))
	return parsed
}

func (c *client) series(interval string, keys ...string) []any {
	c.t.Helper()
	query := url.Values{"keys": keys, "interval": {interval}}
	return c.call(c.valid("openid"), "GET", "/api/v1/price-series?"+query.Encode(), "", 200)["series"].([]any)
}

func compact(t *testing.T, value any) string {
	t.Helper()
	content, err := json.Marshal(value)
	must(t, err)
	return string(content)
}

func same(t *testing.T, got any, want string) {
	t.Helper()
	if text := compact(t, got); text != want {
		t.Errorf("결과 %s\n기대 %s", text, want)
	}
}

func testQueries(t *testing.T, db *pgxpool.Pool) {
	fake := krMarket()
	collector := krCollector(t, db, fake)
	must(t, collector.CollectKR(t.Context()))
	addNVDA(t, collector.Store)
	c := newClient(t, db, krNow)
	user, service := c.valid("openid"), c.valid("internal")

	tickers := func(q string) string {
		names := []string{}
		for _, item := range c.call(user, "GET", "/api/v1/stocks?q="+url.QueryEscape(q), "", 200)["items"].([]any) {
			names = append(names, item.(map[string]any)["ticker"].(string))
		}
		return strings.Join(names, " ")
	}
	for q, want := range map[string]string{
		"카카오": "035720", "nvda": "NVDA", "nvidia corp": "NVDA", "0357": "035720", "kodex200": "069500", "분할": "000002",
		"상장폐지": "", "코스피": "", "%": "", "_": "", " ": "", "없는 이름": "",
	} {
		if got := tickers(q); got != want {
			t.Errorf("검색 %q = %q, want %q", q, got, want)
		}
	}
	kakao := c.call(user, "GET", "/api/v1/stocks?q=035720", "", 200)["items"].([]any)[0]
	same(t, kakao, `{"average_trading_value":52345454.54545455,"country":"KR","leveraged":false,"market":"KOSPI","market_cap":53479021252500,"name":"카카오","product_type":"STOCK","series_key":"KR|035720","ticker":"035720"}`)

	day := c.series("day", "KR|035720", "INDEX|KOSPI", "US|NVDA")
	first := day[0].(map[string]any)
	points := first["points"].([]any)
	if len(points) != 10 {
		t.Errorf("거래가 멈춘 날과 쉰 날은 없어야 한다: %d칸", len(points))
	}
	same(t, points[5], `{"average":null,"close":111600,"date":"2020-01-10","gap_percent":null,"high":111600,"low":111600,"open":111600,"traded_close":558000,"volume":500,"yoy_percent":null}`)
	same(t, first["splits"], `[{"date":"2020-01-14","from":1,"to":5}]`)
	same(t, first["missing"], `[]`)
	same(t, []any{first["range"], first["state"], first["currency"]}, `[{"end":"2020-01-17","start":"2020-01-02"},"READY","KRW"]`)
	index := day[1].(map[string]any)
	same(t, []any{index["currency"], index["state"], index["splits"]}, `[null,"READY",[]]`)
	same(t, day[2].(map[string]any)["state"], `"NOT_COLLECTED"`)

	week := c.series("week", "KR|035720", "KR|000001", "KR|000004")
	same(t, dates(week[0]), `["2019-12-30","2020-01-06","2020-01-13"]`)
	same(t, week[1].(map[string]any)["splits"], `[]`) // 권리락은 가격에만 반영한다
	same(t, week[1].(map[string]any)["points"].([]any)[0].(map[string]any)["close"], `8000`)
	same(t, dates(week[2]), `["2019-12-30","2020-01-06"]`) // 상장 폐지된 주도 끝난 주다
	same(t, dates(c.series("month", "KR|035720")[0]), `[]`)

	// 받지 못한 날은 missing에 남고, 늦어지면 상태로 알린다.
	c.now = krNow.AddDate(0, 0, 3)
	same(t, c.series("day", "KR|035720")[0].(map[string]any)["state"], `"DELAYED"`)
	c.now = krNow

	stocks := c.call(service, "GET", "/api/v1/internal/stocks?keys="+url.QueryEscape("US|NVDA")+"&keys=INDEX%7CKOSPI&keys=none", "", 200)
	if len(stocks["items"].([]any)) != 1 || stocks["next_cursor"] != nil {
		t.Errorf("%v", stocks)
	}
	count, path := 0, "/api/v1/internal/stocks?country=KR&limit=3"
	for next := path; next != ""; {
		page := c.call(service, "GET", next, "", 200)
		count += len(page["items"].([]any))
		next = ""
		if page["next_cursor"] != nil {
			next = path + "&cursor=" + page["next_cursor"].(string)
		}
	}
	if count != 7 {
		t.Errorf("상장된 국내 종목이 %d개", count)
	}

	page := c.call(service, "GET", "/api/v1/internal/closing-prices?country=KR&limit=1", "", 200)
	same(t, len(page["items"].([]any)[0].(map[string]any)["dates"].([]any)), `10`)
	next := "/api/v1/internal/closing-prices?country=KR&limit=1&cursor=" + page["next_cursor"].(string) + "&revision=" + compact(t, page["revision"])
	c.call(service, "GET", next, "", 200)
	cancelSplit(t, collector.Store, "KR|035720", market.Date(2020, 1, 14))
	same(t, c.call(service, "GET", next, "", 409)["code"], `"REVISION_CHANGED"`)

	start := func(want int, keys ...string) map[string]any {
		body := compact(t, map[string]any{"series_keys": keys, "purpose": "USER_REQUEST"})
		return c.call(service, "POST", "/api/v1/internal/collections", body, want)
	}
	same(t, start(202, "US|NVDA", "KR|035720", "INDEX|SP500")["items"],
		`[{"created":true,"series_key":"US|NVDA","state":"QUEUED"},{"created":false,"series_key":"KR|035720","state":"READY"},{"created":false,"series_key":"INDEX|SP500","state":"QUEUED"}]`)
	same(t, start(202, "US|NVDA")["items"], `[{"created":false,"series_key":"US|NVDA","state":"QUEUED"}]`)
	if c.woken != 1 {
		t.Errorf("새로 넣었을 때만 깨워야 한다: %d번", c.woken)
	}
	start(404, "US|NVDA", "naver|반도체|device=all|gender=all|age=all")
	start(400)

	// 공급원이 막은 동안은 새 것만 거절한다.
	_, err := db.Exec(t.Context(), "DELETE FROM collections WHERE instrument_id = (SELECT id FROM instruments WHERE ticker = 'NVDA')")
	must(t, err)
	_, err = collector.Store.Block(t.Context(), collect.ProviderYahoo, krNow, []time.Duration{time.Hour})
	must(t, err)
	same(t, start(503, "US|NVDA")["code"], `"UPSTREAM_UNAVAILABLE"`)
	start(202, "KR|035720", "INDEX|SP500")

	for _, path := range []string{
		"/api/v1/stocks", "/api/v1/stocks?q=a&limit=0", "/api/v1/stocks?q=a&limit=51", "/api/v1/stocks?q=" + strings.Repeat("a", 101),
		"/api/v1/price-series?interval=day", "/api/v1/price-series?keys=a&interval=year",
		"/api/v1/price-series?interval=day" + strings.Repeat("&keys=a", 21),
	} {
		c.call(user, "GET", path, "", 400)
	}
	for _, path := range []string{
		"/api/v1/internal/stocks", "/api/v1/internal/stocks?country=JP", "/api/v1/internal/stocks?country=KR&keys=a",
		"/api/v1/internal/stocks?country=KR&cursor=x", "/api/v1/internal/closing-prices?country=US",
		"/api/v1/internal/closing-prices?country=KR&revision=0",
	} {
		c.call(service, "GET", path, "", 400)
	}
	c.call(service, "POST", "/api/v1/internal/collections", "{", 400)
	c.call(service, "POST", "/api/v1/internal/collections", `{"series_keys":["US|NVDA"],"purpose":"OTHER"}`, 400)
	c.call(user, "GET", "/api/v1/price-series?keys=US%7CNONE&interval=day", "", 404)
}

func dates(series any) []string {
	labels := []string{}
	for _, point := range series.(map[string]any)["points"].([]any) {
		labels = append(labels, point.(map[string]any)["date"].(string))
	}
	return labels
}

func testTokens(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db, krNow)
	const search, prices, internal = "/api/v1/stocks?q=a", "/api/v1/price-series?keys=INDEX%7CKOSPI&interval=week", "/api/v1/internal/stocks?country=KR"
	later := time.Now().Add(time.Minute)
	for name, token := range map[string]string{
		"없음":      "",
		"아무 글자":   "abc",
		"만료":      c.token("openid", issuer, "stock-insight-api", time.Now().Add(-time.Minute)),
		"다른 발급자":  c.token("openid", "http://evil.test", "stock-insight-api", later),
		"다른 받는 곳": c.token("openid", issuer, "web", later),
	} {
		t.Log(name)
		for _, path := range []string{search, prices, internal} {
			c.call(token, "GET", path, "", 401)
		}
	}
	signed := c.valid("openid")
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	c.key = other
	c.call(c.valid("openid"), "GET", search, "", 401)

	service := func() string { c.t.Helper(); return c.valid("internal") }
	c.call(signed, "GET", search, "", 200)
	c.call(signed, "GET", prices, "", 200)
	c.call(signed, "GET", internal, "", 403)
	c.call(service(), "GET", internal, "", 401)

	// auth에 닿지 못하면 로그인이 끊긴 것으로 보이지 않게 401 대신 503이다. 약속서의 공통 오류 밖이라 모양만 본다.
	c.start(db, "http://127.0.0.1:1")
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.base+search, nil)
	must(t, err)
	request.Header.Set("Authorization", "Bearer "+signed)
	response, err := http.DefaultClient.Do(request)
	must(t, err)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("열쇠를 받지 못했을 때 %d", response.StatusCode)
	}
}

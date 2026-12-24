//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/api"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/calculate"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/discover"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/llm"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/jackc/pgx/v5/pgxpool"
)

const issuer = "http://auth.test"

// client는 이 서비스를 띄우고, 모든 응답을 약속서와 비교한다.
type client struct {
	t      *testing.T
	base   string
	router routers.Router
	key    *rsa.PrivateKey
	now    time.Time
	world  *world
	store  *store.Store
	worker *calculate.Worker
	woken  int

	discoveries *discover.Worker
	selector    *selector
}

// selector는 Claude를 흉내 낸다. 받은 이름을 남기고 정해 둔 후보를 준다.
type selector struct {
	names []string
	cost  int64
	err   error
	asked []string
}

func (s *selector) Select(_ context.Context, kind llm.Kind, subject string) ([]string, int64, error) {
	s.asked = append(s.asked, fmt.Sprint(map[llm.Kind]string{llm.Keywords: "검색어", llm.Tickers: "종목"}[kind], " ", subject))
	return s.names, s.cost, s.err
}

func newClient(t *testing.T, db *pgxpool.Pool) *client {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	jwks := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "1", Algorithm: "RS256", Use: "sig"}}})
	}))
	c := &client{
		t: t, key: key, now: time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC),
		world: newWorld(t), store: &store.Store{DB: db}, router: contract(t, "insight"),
	}
	now := func() time.Time { return c.now }
	upstream := c.world.client()
	c.worker = calculate.NewWorker(c.store, upstream, now)
	c.selector = &selector{cost: 200_000}
	c.discoveries = discover.NewWorker(c.store, upstream, c.selector, 10*llm.MaxCost, now)
	mux := http.NewServeMux()
	(&api.API{
		Store: c.store, Source: upstream, Now: now,
		Auth: api.NewAuth(t.Context(), issuer, jwks),
		Wake: func() { c.woken++ },

		Discoveries: c.discoveries,
	}).Routes(mux)
	c.base = serve(t, mux)
	return c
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

// call은 본문을 돌려준다. 약속서에 없는 상태나 모양이면 실패한다.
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

// work는 줄이 빌 때까지 계산한다.
func (c *client) work() {
	c.t.Helper()
	for {
		worked, err := c.worker.Step(c.t.Context())
		must(c.t, err)
		if !worked {
			return
		}
	}
}

func (c *client) lookup(pairs ...[2]string) string {
	c.t.Helper()
	list := []any{}
	for _, pair := range pairs {
		list = append(list, map[string]string{"interest_series_key": pair[0], "stock_series_key": pair[1]})
	}
	lines := []string{}
	for _, item := range c.call(c.valid("openid"), "POST", "/api/v1/relations/lookup", compact(c.t, map[string]any{"pairs": list}), 200)["items"].([]any) {
		item := item.(map[string]any)
		line := fmt.Sprint(item["state"])
		if relation, ok := item["relation"].(map[string]any); ok {
			period := relation["period"].(map[string]any)
			line = fmt.Sprint(relation["verdict"], " ", relation["direction"], " ", relation["lag_weeks"], " ", period["from"], "~", period["to"])
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func compact(t *testing.T, value any) string {
	t.Helper()
	content, err := json.Marshal(value)
	must(t, err)
	return string(content)
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("결과\n%s\n기대\n%s", got, want)
	}
}

func expect(t *testing.T, db *pgxpool.Pool, sql, want string) {
	t.Helper()
	same(t, query(t, db, sql), want)
}

func query(t *testing.T, db *pgxpool.Pool, sql string) (text string) {
	t.Helper()
	must(t, db.QueryRow(t.Context(), "SELECT coalesce(("+sql+")::text, '')").Scan(&text))
	return text
}

func testLookup(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	pairs := [][2]string{{chip, samsung}, {chip, nvidia}, {google, samsung}, {chip, samsung}, {chip, "KR|없음"}}
	same(t, c.lookup(pairs...), "PENDING\nPENDING\nPENDING\nPENDING\nPENDING")
	if c.woken != 1 {
		t.Errorf("woken = %d", c.woken)
	}
	c.work()
	related := "CLEAR SAME 2 2025-12-22~2026-12-21"
	same(t, c.lookup(pairs...), related+"\nNONE <nil> -3 2025-12-22~2026-12-21\nNONE <nil> 3 2024-12-23~2026-12-20\n"+related+"\nINSUFFICIENT_DATA <nil> <nil> 2025-12-22~2026-12-21")
	expect(t, db, "SELECT string_agg(concat_ws(' ', stock_series_key, benchmark_key), ', ' ORDER BY 1, stock_series_key) FROM (SELECT DISTINCT stock_series_key, benchmark_key FROM relations) r",
		"KR|005930 INDEX|KOSPI, KR|없음, US|NVDA INDEX|NASDAQ")

	for _, bad := range []string{`{`, `{"pairs":[]}`, `{"pairs":[{"interest_series_key":"US|NVDA","stock_series_key":"US|NVDA"}]}`,
		`{"pairs":[{"interest_series_key":"` + chip + `","stock_series_key":"INDEX|KOSPI"}]}`,
		`{"pairs":[{"interest_series_key":"naver|\u0000","stock_series_key":"US|NVDA"}]}`,
		`{"pairs":[` + strings.TrimSuffix(strings.Repeat(`{"interest_series_key":"`+chip+`","stock_series_key":"US|NVDA"},`, 201), ",") + `]}`} {
		c.call(c.valid("openid"), "POST", "/api/v1/relations/lookup", bad, 400)
	}

	// 다른 서비스가 멈추면 전의 결과를 그대로 주고, 살아나면 다시 계산한다.
	must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{samsung}}, c.now))
	c.world.set(func() { c.world.broken = true })
	c.now = c.now.Add(time.Minute)
	c.work()
	same(t, c.lookup(pairs[0]), related)
	expect(t, db, "SELECT count(*) FROM relations WHERE attempts = 1 AND wanted > calculated", "2")
	c.world.set(func() { c.world.broken = false })
	c.now = c.now.Add(time.Minute)
	c.work()
	expect(t, db, "SELECT count(*) FROM relations WHERE wanted > calculated OR attempts > 0", "0")

	// 90일 동안 묻지 않으면 지운다.
	c.now = c.now.AddDate(0, 0, 60)
	c.lookup(pairs[0])
	c.now = c.now.AddDate(0, 0, 31)
	must(t, c.store.Clean(t.Context(), c.now))
	expect(t, db, "SELECT string_agg(stock_series_key, ' ') FROM relations", samsung)
	expect(t, db, "SELECT count(*) FROM inbox", "0")
}

// testWaiting은 저장한 지 얼마 안 돼 아직 값이 없는 시계열이다.
func testWaiting(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	fresh := c.world.series[chip]
	c.world.set(func() { delete(c.world.series, chip); c.world.states[chip] = "QUEUED" })
	c.lookup([2]string{chip, samsung})
	c.work()
	same(t, c.lookup([2]string{chip, samsung}), "PENDING")
	c.world.set(func() { c.world.states[chip] = "WAITING_QUOTA" })
	c.now = c.now.Add(time.Minute)
	c.work()
	same(t, c.lookup([2]string{chip, samsung}), "INSUFFICIENT_DATA <nil> <nil> 2025-12-22~2026-12-21")
	c.world.set(func() { c.world.series[chip], c.world.states[chip] = fresh, "READY" })
	must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{chip}}, c.now))
	c.now = c.now.Add(time.Minute)
	c.work()
	same(t, c.lookup([2]string{chip, samsung}), "CLEAR SAME 2 2025-12-22~2026-12-21")
}

func testEvidence(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	ask := func(interest, stock, more string, want int) map[string]any {
		t.Helper()
		query := url.Values{"interest_series_key": {interest}, "stock_series_key": {stock}}.Encode()
		return c.call(c.valid("openid"), "GET", "/api/v1/relations/evidence?"+query+more, "", want)
	}
	evidence := ask(chip, samsung, "", 200)
	relation := evidence["relation"].(map[string]any)
	same(t, fmt.Sprint(relation["verdict"], relation["direction"], relation["lag_weeks"], evidence["confidence"], evidence["return_basis"], len(evidence["lags"].([]any))), "CLEARSAME2HIGHEXCESS9")
	same(t, compact(t, evidence["criteria"]), `{"clear_correlation":0.4,"false_discovery_rate":0.1,"minimum_period_days":183,"moderate_correlation":0.2}`)
	same(t, compact(t, []any{evidence["sample_weeks"], evidence["trend"].(map[string]any)["period"], evidence["cycle"].(map[string]any)["period"], evidence["surge"].(map[string]any)["period"]}),
		`[52.2,{"from":"2021-12-20","to":"2026-12-20"},{"from":"2023-03-13","to":"2026-12-20"},{"from":"2022-12-19","to":"2026-12-13"}]`)
	if surge := evidence["surge"].(map[string]any); surge["count"].(float64) < 5 || surge["win_rate_percent"] == nil {
		t.Errorf("%v", surge)
	}

	chosen := ask(chip, samsung, "&from=2025-03-01&to=2025-12-31&return_basis=ABSOLUTE", 200)
	same(t, compact(t, []any{chosen["relation"].(map[string]any)["period"], chosen["sample_weeks"], chosen["return_basis"]}), `[{"from":"2025-03-01","to":"2025-12-31"},43.6,"ABSOLUTE"]`)
	weekly := ask(google, nvidia, "", 200)
	same(t, compact(t, []any{weekly["sample_weeks"], weekly["criteria"].(map[string]any)["minimum_period_days"]}), "[102,365]")
	same(t, compact(t, ask(google, nvidia, "&from=2026-01-01&to=2026-12-21", 400)["minimum_period_days"]), "365")
	expect(t, db, "SELECT count(*) FROM relations", "0") // 저장하지 않는다

	for more, code := range map[string]string{
		"&from=2026-09-22&to=2026-12-22": "PERIOD_TOO_SHORT",
		"&from=2021-12-21&to=2026-12-22": "PERIOD_OUT_OF_RANGE",
		"&from=2026-01-01&to=2026-12-23": "PERIOD_OUT_OF_RANGE",
		"&from=2026-01-01":               "INVALID_REQUEST",
		"&from=2026-12-01&to=2026-01-01": "INVALID_REQUEST",
		"&return_basis=X":                "INVALID_REQUEST",
	} {
		same(t, fmt.Sprint(more, ask(chip, samsung, more, 400)["code"]), more+code)
	}
	if ask(chip, samsung, "&from=2021-12-22&to=2026-12-22", 200)["relation"].(map[string]any)["verdict"] != "CLEAR" {
		t.Error("5년 전체")
	}
	same(t, fmt.Sprint(ask(chip, "KR|없음", "", 404)["code"]), "SERIES_NOT_FOUND")
	ask(samsung, chip, "", 400)

	// 새로 상장해 데이터가 모자란 종목
	c.world.set(func() {
		days := c.world.series[samsung]
		c.world.series[samsung] = days[len(days)-60:]
	})
	short := ask(chip, samsung, "", 200)
	same(t, compact(t, []any{short["relation"].(map[string]any)["verdict"], short["relation"].(map[string]any)["correlation"], short["lags"], short["confidence"], short["trend"].(map[string]any)["correlation"], short["cycle"].(map[string]any)["match_percent"]}),
		`["INSUFFICIENT_DATA",null,[],"LOW",null,null]`)
	c.world.set(func() { delete(c.world.series, chip); c.world.states[chip] = "FAILED" })
	ask(chip, samsung, "", 200)
	c.world.set(func() { c.world.broken = true })
	ask(chip, samsung, "", 503)
}

func testTokens(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	evidence := "/api/v1/relations/evidence?" + url.Values{"interest_series_key": {chip}, "stock_series_key": {samsung}}.Encode()
	later := time.Now().Add(time.Minute)
	for name, token := range map[string]string{
		"없음":      "",
		"아무 글자":   "abc",
		"만료":      c.token("openid", issuer, "stock-insight-api", time.Now().Add(-time.Minute)),
		"다른 발급자":  c.token("openid", "http://evil.test", "stock-insight-api", later),
		"다른 받는 곳": c.token("openid", issuer, "web", later),
		"서비스":     c.valid("internal"),
	} {
		t.Log(name)
		c.call(token, "GET", evidence, "", 401)
		c.call(token, "POST", "/api/v1/relations/lookup", `{"pairs":[]}`, 401)
	}
	c.call(c.valid("openid"), "GET", evidence, "", 200)
}

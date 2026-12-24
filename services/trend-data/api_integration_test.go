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

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/api"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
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
	document, err := openapi3.NewLoader().LoadFromFile("../../contracts/trend-data/api/openapi.yaml")
	must(t, err)
	document.Servers = nil
	c.router, err = gorillamux.NewRouter(document)
	must(t, err)
	return c
}

func (c *client) start(db *pgxpool.Pool, jwks string) {
	plans, err := newPlans()
	must(c.t, err)
	data := &store.Store{DB: db, Plans: plans}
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
	return c.call(c.valid("openid"), "GET", "/api/v1/interest-series?"+query.Encode(), "", 200)["series"].([]any)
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
	w := newWorld(t, db)
	w.naver.holes = []time.Time{interest.Date(2026, 11, 3), interest.Date(2026, 11, 4)}
	c := newClient(t, db, w.now)
	user, service := c.valid("openid"), c.valid("internal")
	resolve := func(parameters string) any {
		return c.call(user, "GET", "/api/v1/interest-keys?"+parameters, "", 200)
	}
	word := url.QueryEscape(" ＨＢＭ  반도체 ")
	same(t, resolve("provider=NAVER&keyword="+word+"&device=mo&gender=f&ages=4&ages=3"),
		`{"keyword":"hbm 반도체","provider":"NAVER","series_key":"naver|hbm 반도체|device=mo|gender=f|age=3,4","state":"NOT_COLLECTED"}`)
	same(t, resolve("provider=GOOGLE&keyword=NVIDIA&geo=US"),
		`{"keyword":"nvidia","provider":"GOOGLE","series_key":"google|nvidia|geo=US|type=web","state":"NOT_COLLECTED"}`)
	for _, bad := range []string{"keyword=a", "provider=NAVER", "provider=NAVER&keyword=a&device=tv", "provider=NAVER&keyword=a&ages=12", "provider=GOOGLE&keyword=a", "provider=GOOGLE&keyword=a&geo=CN", "provider=NAVER&keyword=%00"} {
		c.call(user, "GET", "/api/v1/interest-keys?"+bad, "", 400)
	}

	nvidia := googleKey("nvidia")
	answer := c.call(service, "POST", "/api/v1/internal/collections", `{"purpose":"USER_REQUEST","series_keys":["`+chip+`","`+nvidia+`","`+chip+`"]}`, 202)
	same(t, answer["items"], `[{"created":true,"series_key":"`+chip+`","state":"QUEUED"},{"created":true,"series_key":"`+nvidia+`","state":"QUEUED"},{"created":false,"series_key":"`+chip+`","state":"QUEUED"}]`)
	if c.woken != 1 {
		t.Errorf("woken = %d", c.woken)
	}
	for _, bad := range []string{`{`, `{"purpose":"X","series_keys":["` + chip + `"]}`, `{"purpose":"DISCOVERY","series_keys":[]}`} {
		c.call(service, "POST", "/api/v1/internal/collections", bad, 400)
	}
	c.call(service, "POST", "/api/v1/internal/collections", `{"purpose":"DISCOVERY","series_keys":["US|NVDA"]}`, 404)

	// 받기 전에는 빈 값과 상태가 온다.
	same(t, c.series("day", chip, nvidia, chipPC), `[`+
		`{"conditions":{"device":"all","gender":"all"},"interval":"day","keyword":"반도체","missing":[],"points":[],"provider":"NAVER","range":{"end":null,"start":null},"resolution":"day","revision":null,"series_key":"`+chip+`","state":"QUEUED","updated_at":null},`+
		`{"conditions":{"geo":"US"},"interval":"day","keyword":"nvidia","missing":[],"points":[],"provider":"GOOGLE","range":{"end":null,"start":null},"resolution":"week","revision":null,"series_key":"`+nvidia+`","state":"QUEUED","updated_at":null},`+
		`{"conditions":{"device":"pc","gender":"all"},"interval":"day","keyword":"반도체","missing":[],"points":[],"provider":"NAVER","range":{"end":null,"start":null},"resolution":"day","revision":null,"series_key":"`+chipPC+`","state":"NOT_COLLECTED","updated_at":null}]`)

	w.collect()
	day := c.series("day", chip)[0].(map[string]any)
	points := day["points"].([]any)
	if len(points) != 1824 {
		t.Errorf("빠진 날은 없어야 한다: %d칸", len(points))
	}
	same(t, points[len(points)-1], `{"average":57.14,"covers":{"end":"2026-12-09","start":"2026-12-09"},"date":"2026-12-09","value":50,"yoy_percent":null}`)
	same(t, []any{day["missing"], day["range"], day["state"], day["revision"]}, `[[{"end":"2026-11-04","start":"2026-11-03"}],{"end":"2026-12-09","start":"2021-12-10"},"READY",1]`)
	week := c.series("week", chip)[0].(map[string]any)["points"].([]any)
	same(t, week[len(week)-1], `{"average":95.61,"covers":{"end":"2026-12-06","start":"2026-11-30"},"date":"2026-11-30","value":95.24,"yoy_percent":0.39}`)
	google := c.series("day", nvidia)[0].(map[string]any)
	points = google["points"].([]any)
	same(t, []any{points[len(points)-1], google["resolution"]}, `[{"average":null,"covers":{"end":"2026-12-05","start":"2026-11-29"},"date":"2026-11-30","value":51.52,"yoy_percent":null},"week"]`)
	month := c.series("month", nvidia)[0].(map[string]any)["points"].([]any)
	same(t, month[len(month)-1].(map[string]any)["covers"], `{"end":"2026-11-30","start":"2026-11-01"}`)

	c.call(user, "GET", "/api/v1/interest-series?interval=year&keys="+url.QueryEscape(chip), "", 400)
	c.call(user, "GET", "/api/v1/interest-series?interval=day", "", 400)
	c.call(user, "GET", "/api/v1/interest-series?interval=day&keys=US%7CNVDA", "", 404)

	keys := url.Values{"keys": {nvidia, "US|NVDA", chipPC}}
	same(t, c.call(service, "GET", "/api/v1/internal/interest-keys?"+keys.Encode(), "", 200)["items"],
		`[{"keyword":"nvidia","provider":"GOOGLE","series_key":"`+nvidia+`","state":"READY"},{"keyword":"반도체","provider":"NAVER","series_key":"`+chipPC+`","state":"NOT_COLLECTED"}]`)
	c.call(service, "GET", "/api/v1/internal/interest-keys", "", 400)
}

func testTokens(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db, time.Now())
	search, series := "/api/v1/interest-keys?provider=NAVER&keyword=a", "/api/v1/interest-series?interval=week&keys="+url.QueryEscape(chip)
	internal := "/api/v1/internal/interest-keys?keys=" + url.QueryEscape(chip)
	later := time.Now().Add(time.Minute)
	for name, token := range map[string]string{
		"없음":      "",
		"아무 글자":   "abc",
		"만료":      c.token("openid", issuer, "stock-insight-api", time.Now().Add(-time.Minute)),
		"다른 발급자":  c.token("openid", "http://evil.test", "stock-insight-api", later),
		"다른 받는 곳": c.token("openid", issuer, "web", later),
	} {
		t.Log(name)
		for _, path := range []string{search, series, internal} {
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
	c.call(signed, "GET", series, "", 200)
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

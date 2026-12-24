//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/analysis"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/messaging"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/rabbitmq"
)

// checkEvent는 이벤트를 약속서의 JSON Schema와 비교한다.
func checkEvent(t *testing.T, folder string, body []byte) map[string]any {
	t.Helper()
	parsed, err := jsonschema.UnmarshalJSON(strings.NewReader(string(body)))
	must(t, err)
	event := parsed.(map[string]any)
	path, err := filepath.Abs(fmt.Sprintf("../../contracts/%s/events/%s.schema.json", folder, event["type"]))
	must(t, err)
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	schema, err := compiler.Compile(path)
	must(t, err)
	if err := schema.Validate(parsed); err != nil {
		t.Errorf("약속서와 다르다: %v\n%s", err, body)
	}
	return event["data"].(map[string]any)
}

// sendAll은 outbox를 비우고 보낸 것을 한 줄씩 준다.
func sendAll(t *testing.T, s *store.Store) string {
	t.Helper()
	var lines []string
	_, err := s.SendEvents(t.Context(), 1000, time.Now(), func(events []store.Event) error {
		for _, event := range events {
			body, err := json.Marshal(event)
			must(t, err)
			data := checkEvent(t, "market-data", body)
			if event.Type == "split.detected" {
				lines = append(lines, fmt.Sprint(data["series_key"], " ", data["date"], " ", data["from"], ":", data["to"], " ", data["state"]))
			} else {
				lines = append(lines, fmt.Sprint(data["market"], " ", data["all_series"], " ", data["series_keys"], " ", data["data_through"]))
			}
		}
		return nil
	})
	must(t, err)
	return strings.Join(lines, "\n")
}

func sameText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("결과\n%s\n기대\n%s", got, want)
	}
}

func testKREvents(t *testing.T, db *pgxpool.Pool) {
	fake := krMarket()
	collector := krCollector(t, db, fake)
	must(t, collector.CollectKR(t.Context()))
	// 며칠을 받아도 시장마다 한 번 알린다. 이유를 모르는 000002는 알리지 않는다.
	sameText(t, sendAll(t, collector.Store), strings.Join([]string{
		"KR|000001 2020-01-09 1:1.25 APPLIED",
		"KR|069500 2020-01-09 1:2 APPLIED",
		"KR|035720 2020-01-14 1:5 APPLIED",
		"KR|000003 2020-01-15 10:1 APPLIED",
		"KR true [] 2020-01-17",
		"INDEX true [] 2020-01-17",
	}, "\n"))
	must(t, collector.CollectKR(t.Context()))
	sameText(t, sendAll(t, collector.Store), "")

	must(t, collector.Store.CancelSplit(t.Context(), "KR|035720", market.Date(2020, 1, 14)))
	must(t, collector.Store.CancelSplit(t.Context(), "KR|000002", market.Date(2020, 1, 10)))
	must(t, collector.CollectKR(t.Context()))
	sameText(t, sendAll(t, collector.Store), "KR|035720 2020-01-14 1:5 CANCELLED\nKR true [] 2020-01-17")

	// 보내지 못하면 남아 있다가 다시 간다.
	_, err := db.Exec(t.Context(), "UPDATE market_revisions SET revision = revision + 1 WHERE market = 'KR'")
	must(t, err)
	must(t, collector.Store.AnnouncePrices(t.Context(), "KR"))
	failure := errors.New("끊김")
	if _, err := collector.Store.SendEvents(t.Context(), 10, time.Now(), func([]store.Event) error { return failure }); !errors.Is(err, failure) {
		t.Errorf("err = %v", err)
	}
	sameText(t, sendAll(t, collector.Store), "KR true [] 2020-01-17")
}

const (
	card1 = "00000000-0000-4000-8000-000000000001"
	card2 = "00000000-0000-4000-8000-000000000002"
)

var eventCount int

func eventID() string {
	eventCount++
	return fmt.Sprintf("10000000-0000-4000-8000-%012d", eventCount)
}

func testSubscriptions(t *testing.T, db *pgxpool.Pool) {
	now := time.Date(2026, 6, 9, 20, 0, 0, 0, market.NewYork)
	fake := usMarket(market.Date(2026, 6, 26))
	collector := usCollector(t, db, fake, &now)
	s := collector.Store
	id := addNVDA(t, s)
	change := func(card string, active bool, version int64) {
		t.Helper()
		must(t, s.ReceiveSubscription(t.Context(), eventID(), store.Subscription{ID: card, SeriesKey: "US|NVDA", Active: active, Version: version}, now))
	}
	refreshed := func() bool {
		t.Helper()
		last := "SELECT coalesce(max(date)::text, '') FROM raw_prices WHERE instrument_id = " + fmt.Sprint(id)
		before := query(t, db, last)
		must(t, collector.CollectUS(t.Context()))
		return query(t, db, last) != before
	}
	c := newClient(t, db, now)
	state := func() any {
		t.Helper()
		c.now = now
		answer := c.call(c.valid("openid"), "GET", "/api/v1/price-series?keys=US%7CNVDA&interval=day", "", 200)
		return answer["series"].([]any)[0].(map[string]any)["state"]
	}

	// 수집을 부탁하지 않았어도 구독이 생기면 받는다.
	change(card1, true, 1)
	if !refreshed() {
		t.Error("구독이 생겼는데 받지 않았다")
	}
	sameText(t, sendAll(t, s), "US false [US|NVDA] 2026-06-09\nINDEX true [] 2026-06-09")

	// 구독이 있으면 날마다 이어 받고, 그사이의 분할도 알린다.
	now = time.Date(2026, 6, 12, 20, 0, 0, 0, market.NewYork)
	if got := state(); got != "DELAYED" {
		t.Errorf("state = %v", got)
	}
	if !refreshed() {
		t.Error("구독이 있는데 갱신하지 않았다")
	}
	if got := state(); got != "READY" {
		t.Errorf("state = %v", got)
	}
	sameText(t, sendAll(t, s), "US|NVDA 2026-06-10 1:10 APPLIED\nUS false [US|NVDA] 2026-06-12\nINDEX true [] 2026-06-12")

	// 순서가 바뀌어도 높은 버전이 이긴다. 다른 카드가 남아 있으면 계속 갱신한다.
	change(card1, false, 3)
	change(card1, true, 2)
	change(card2, true, 1)
	now = time.Date(2026, 6, 15, 20, 0, 0, 0, market.NewYork)
	if !refreshed() {
		t.Error("남은 카드가 있는데 멈췄다")
	}
	change(card2, false, 2)
	now = time.Date(2026, 6, 16, 20, 0, 0, 0, market.NewYork)
	if refreshed() {
		t.Error("구독이 없는데 갱신했다")
	}
	if got := state(); got != "READY" {
		t.Errorf("쉬는 시계열은 지연이 아니다: %v", got)
	}

	// 같은 이벤트가 두 번 와도 한 번만 반영한다.
	repeated := eventID()
	for range 2 {
		must(t, s.ReceiveSubscription(t.Context(), repeated, store.Subscription{ID: card1, SeriesKey: "US|NVDA", Active: true, Version: 4}, now))
	}
	expect(t, db, "SELECT count(*)::text FROM inbox WHERE event_id = '"+repeated+"'", "1")
	if !refreshed() {
		t.Error("다시 저장했는데 이어 받지 않았다")
	}
	change(card1, false, 5)

	// 마지막으로 쓴 지 90일이 지나면 지운다. 화면에서 보면 늦춰진다. 관리자가 정한 분할은 남는다.
	must(t, s.CancelSplit(t.Context(), "US|NVDA", market.Date(2026, 6, 10)))
	viewed := now.AddDate(0, 0, 50)
	must(t, s.ReceiveViews(t.Context(), eventID(), []string{"US|NVDA"}, market.DateIn(viewed, market.Seoul), viewed))
	kept := "SELECT concat_ws(' ', (SELECT count(*) > 0 FROM raw_prices WHERE instrument_id = " + fmt.Sprint(id) + "), (SELECT count(*) FROM collections), (SELECT string_agg(state, ' ') FROM splits))"
	now = viewed.AddDate(0, 0, 90)
	must(t, collector.Clean(t.Context()))
	expect(t, db, kept, "t 3 CANCELLED")
	expect(t, db, "SELECT count(*)::text FROM subscriptions", "0") // 비활성은 30일까지만
	now = now.AddDate(0, 0, 1)
	must(t, collector.Clean(t.Context()))
	expect(t, db, kept, "f 2 CANCELLED")
	if got := state(); got != "NOT_COLLECTED" {
		t.Errorf("state = %v", got)
	}

	// 구독이 있으면 오래돼도 지우지 않는다. 전에 실패한 종목도 새로 저장하면 다시 받는다.
	change(card2, true, 9)
	_, err := db.Exec(t.Context(), "UPDATE collections SET state = 'FAILED', attempts = 4 WHERE instrument_id = $1", id)
	must(t, err)
	change(card1, true, 9)
	expect(t, db, "SELECT state || attempts FROM collections WHERE instrument_id = "+fmt.Sprint(id), "QUEUED0")
	now = now.AddDate(1, 0, 0)
	must(t, collector.Clean(t.Context()))
	expect(t, db, "SELECT count(*)::text FROM collections", "3")
}

// testReconcile은 놓친 이벤트를 analysis의 답으로 메우는지 본다. 가짜의 요청과 응답을 약속서와 비교한다.
func testReconcile(t *testing.T, db *pgxpool.Pool) {
	s := &store.Store{DB: db}
	addNVDA(t, s)
	now := time.Now()
	old := now.Add(-time.Hour)
	for _, sub := range []store.Subscription{
		{ID: card1, SeriesKey: "US|NVDA", Active: true, Version: 1},  // 지워졌는데 몰랐다
		{ID: card1, SeriesKey: "US|GONE", Active: true, Version: 1},  // 시계열 전체가 지워졌다
		{ID: card1, SeriesKey: "US|SAME", Active: true, Version: 1},  // 같다
		{ID: card2, SeriesKey: "US|NVDA", Active: false, Version: 2}, // 다시 저장했는데 몰랐다
	} {
		must(t, s.ReceiveSubscription(t.Context(), eventID(), sub, old))
	}
	const card3 = "00000000-0000-4000-8000-000000000003"
	must(t, s.ReceiveSubscription(t.Context(), eventID(), store.Subscription{ID: card3, SeriesKey: "US|NVDA", Active: true, Version: 1}, now.Add(time.Minute))) // 비교를 시작한 뒤에 왔다

	document, err := openapi3.NewLoader().LoadFromFile("../../contracts/analysis/api/openapi.yaml")
	must(t, err)
	document.Servers = nil
	router, err := gorillamux.NewRouter(document)
	must(t, err)
	asked := []string{}
	fake := http.NewServeMux()
	answer := func(w http.ResponseWriter, r *http.Request, body string) {
		if r.Header.Get("Authorization") != "Bearer service-token" {
			t.Errorf("토큰 = %q", r.Header.Get("Authorization"))
		}
		route, params, err := router.FindRoute(r)
		must(t, err)
		request := &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route, Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		must(t, openapi3filter.ValidateRequest(r.Context(), request))
		response := &openapi3filter.ResponseValidationInput{RequestValidationInput: request, Status: 200, Header: http.Header{"Content-Type": {"application/json"}}}
		response.SetBodyBytes([]byte(body))
		must(t, openapi3filter.ValidateResponse(r.Context(), response))
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, body)
	}
	fake.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		if id != "market-data" || secret != "secret" || r.FormValue("grant_type") != "client_credentials" || r.FormValue("scope") != "internal" {
			t.Errorf("토큰 요청이 다르다: %s %v", id, r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"access_token":"service-token","token_type":"Bearer","expires_in":600}`)
	})
	asOf := now.Format(time.RFC3339Nano)
	fake.HandleFunc("GET /api/v1/internal/subscription-counts", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			answer(w, r, `{"as_of":"`+asOf+`","items":[{"series_key":"US|NVDA","active_count":1},{"series_key":"KR|005930","active_count":7}],"next_cursor":"2"}`)
			return
		}
		answer(w, r, `{"as_of":"`+asOf+`","items":[{"series_key":"US|SAME","active_count":1}],"next_cursor":null}`)
	})
	fake.HandleFunc("GET /api/v1/internal/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("series_key")
		asked = append(asked, key)
		items := ""
		if key == "US|NVDA" {
			items = `{"subscription_id":"` + card2 + `","version":3}`
		}
		answer(w, r, `{"as_of":"`+asOf+`","items":[`+items+`]}`)
	})
	base := serve(t, fake)
	woken := 0
	reconciler := &analysis.Reconciler{
		BaseURL: base, HTTP: analysis.NewHTTPClient(t.Context(), market.NewHTTPClient(), base+"/oauth2/token", "secret"),
		Store: s, Now: time.Now, Subscribed: func() { woken++ },
	}
	must(t, reconciler.Reconcile(t.Context()))
	slices.Sort(asked)
	sameText(t, strings.Join(asked, " "), "US|GONE US|NVDA")
	expect(t, db, `SELECT string_agg(concat_ws(' ', series_key, right(subscription_id::text, 1), version), ', ' ORDER BY series_key, subscription_id)
		FROM subscriptions WHERE active`, "US|NVDA 2 3, US|NVDA 3 1, US|SAME 1 1")
	expect(t, db, "SELECT count(*)::text FROM collections c JOIN instruments i ON i.id = instrument_id WHERE series_key = 'US|NVDA'", "1")
	if woken != 1 {
		t.Errorf("woken = %d", woken)
	}
}

func testMessaging(t *testing.T, db *pgxpool.Pool) {
	broker, err := rabbitmq.Run(t.Context(), "rabbitmq:4.4.2-management-alpine")
	testcontainers.CleanupContainer(t, broker)
	must(t, err)
	address, err := broker.AmqpURL(t.Context())
	must(t, err)

	s := &store.Store{DB: db}
	addNVDA(t, s)
	woken := make(chan struct{}, 10)
	messenger := &messaging.Messenger{
		URL: address, Store: s, Now: time.Now, Subscribed: func() { woken <- struct{}{} },
		PollInterval: 20 * time.Millisecond, RetryWait: 100 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { messenger.Run(ctx); close(stopped) }()
	defer func() { cancel(); <-stopped }()

	conn, err := amqp.Dial(address)
	must(t, err)
	channel, err := conn.Channel()
	must(t, err)
	// 받는 쪽(insight)이 할 일을 대신한다.
	must(t, channel.ExchangeDeclare(messaging.Exchange, amqp.ExchangeTopic, true, false, false, false, nil))
	_, err = channel.QueueDeclare("test", true, false, false, false, nil)
	must(t, err)
	must(t, channel.QueueBind("test", "#", messaging.Exchange, false, nil))
	received, err := channel.Consume("test", "", true, false, false, false, nil)
	must(t, err)
	next := func() string {
		t.Helper()
		select {
		case delivery := <-received:
			return fmt.Sprint(delivery.RoutingKey, " ", checkEvent(t, "market-data", delivery.Body)["revision"])
		case <-time.After(20 * time.Second):
			t.Fatal("이벤트가 오지 않았다")
			return ""
		}
	}
	change := func() {
		t.Helper()
		_, err := db.Exec(t.Context(), "UPDATE market_revisions SET revision = revision + 1 WHERE market = 'KR'")
		must(t, err)
		must(t, s.AnnouncePrices(t.Context(), "KR"))
	}
	_, err = db.Exec(t.Context(), "INSERT INTO market_days (calendar, date, state) VALUES ('KR', '2026-06-01', 'OPEN')")
	must(t, err)
	change()
	sameText(t, next(), "prices.updated 2")

	send := func(kind, body string) {
		t.Helper()
		must(t, channel.PublishWithContext(t.Context(), messaging.AnalysisExchange, kind, false, false, amqp.Publishing{Body: []byte(body)}))
	}
	subscription := func(event, key, state string, version int) string {
		body := fmt.Sprintf(`{"event_id":"%s","type":"subscription.changed","version":1,"occurred_at":"2026-06-01T00:00:00Z","data":{"subscription_id":"%s","series_key":"%s","state":"%s","version":%d}}`,
			event, card1, key, state, version)
		checkEvent(t, "analysis", []byte(body))
		return body
	}
	eventually := func(sql, want string) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); query(t, db, sql) != want; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				expect(t, db, sql, want)
				return
			}
		}
	}
	// 관심도와 국내 종목은 저장하지 않는다. 같은 이벤트가 두 번 와도 된다.
	send("subscription.changed", subscription(eventID(), "naver|반도체|device=all|gender=all|age=all", "ACTIVE", 1))
	send("subscription.changed", subscription(eventID(), "KR|005930", "ACTIVE", 1))
	first := subscription(eventID(), "US|NVDA", "ACTIVE", 1)
	send("subscription.changed", first)
	send("subscription.changed", first)
	send("subscription.changed", subscription(eventID(), "US|NVDA", "INACTIVE", 2))
	eventually("SELECT string_agg(concat_ws(' ', series_key, active, version), ', ') FROM subscriptions", "US|NVDA f 2")
	<-woken

	_, err = db.Exec(t.Context(), "UPDATE collections SET last_used_on = '2020-01-01'")
	must(t, err)
	views := fmt.Sprintf(`{"event_id":"%s","type":"series.viewed","version":1,"occurred_at":"2026-06-01T00:00:00Z","data":{"series_keys":["US|NVDA","KR|005930"],"viewed_on":"2026-06-01"}}`, eventID())
	checkEvent(t, "analysis", []byte(views))
	send("series.viewed", views)
	eventually("SELECT max(last_used_on)::text FROM collections", "2026-06-01")

	// 모양이 틀린 것은 DLQ로 가고 뒤의 것은 계속 처리한다.
	send("subscription.changed", `{"event_id":"잘못"}`)
	send("subscription.changed", subscription(eventID(), "US|NVDA", "ACTIVE", 3))
	eventually("SELECT string_agg(concat_ws(' ', active, version), ', ') FROM subscriptions", "t 3")
	dead := func() (count int) {
		for deadline := time.Now().Add(20 * time.Second); count == 0 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			delivery, found, err := channel.Get(messaging.DeadQueue, true)
			must(t, err)
			if found {
				sameText(t, string(delivery.Body), `{"event_id":"잘못"}`)
				count++
			}
		}
		return count
	}
	if dead() != 1 {
		t.Error("DLQ에 없다")
	}

	// DB가 멈춘 동안 온 이벤트는 DLQ로 가지 않고, DB가 돌아오면 반영된다.
	resume := stopDatabase(t, db)
	send("subscription.changed", subscription(eventID(), "US|NVDA", "INACTIVE", 4))
	time.Sleep(5 * time.Second) // 0.1초마다 다시 하므로 RabbitMQ의 기본 한도인 20번을 넘긴다
	resume()
	eventually("SELECT string_agg(concat_ws(' ', active, version), ', ') FROM subscriptions", "f 4")
	if _, found, err := channel.Get(messaging.DeadQueue, true); err != nil || found {
		t.Errorf("DLQ가 비어 있어야 한다: %v %v", found, err)
	}

	// 연결이 끊긴 동안의 이벤트는 다시 이어진 뒤 간다.
	code, _, err := broker.Exec(t.Context(), []string{"rabbitmqctl", "close_all_connections", "test"})
	if must(t, err); code != 0 {
		t.Fatalf("rabbitmqctl exited with %d", code)
	}
	change()
	conn, err = amqp.Dial(address)
	must(t, err)
	defer conn.Close() //nolint:errcheck // 검사가 끝났다
	channel, err = conn.Channel()
	must(t, err)
	received, err = channel.Consume("test", "", true, false, false, false, nil)
	must(t, err)
	sameText(t, next(), "prices.updated 3")
	eventually("SELECT count(*)::text FROM outbox WHERE published_at IS NULL", "0")
}

// stopDatabase는 이 검사의 DB만 끊고 새 연결을 막는다. 돌려준 함수를 부르면 다시 열린다.
func stopDatabase(t *testing.T, db *pgxpool.Pool) (resume func()) {
	t.Helper()
	config := db.Config().ConnConfig.Copy()
	name := config.Database
	config.Database = "postgres"
	admin, err := pgx.ConnectConfig(t.Context(), config)
	must(t, err)
	_, err = admin.Exec(t.Context(), "ALTER DATABASE "+name+" ALLOW_CONNECTIONS false")
	must(t, err)
	_, err = admin.Exec(t.Context(), "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", name)
	must(t, err)
	return func() {
		_, err := admin.Exec(t.Context(), "ALTER DATABASE "+name+" ALLOW_CONNECTIONS true")
		must(t, err)
		must(t, admin.Close(t.Context()))
	}
}

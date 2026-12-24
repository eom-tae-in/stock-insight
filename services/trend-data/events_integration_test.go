//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/analysis"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/messaging"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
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
			data := checkEvent(t, "trend-data", body)
			lines = append(lines, fmt.Sprint(event.Type, " ", data["series_key"], " ", data["revision"], " ", data["data_through"]))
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
	w := newWorld(t, db)
	change := func(card string, active bool, version int64) {
		t.Helper()
		must(t, w.store.ReceiveSubscription(t.Context(), eventID(), store.Subscription{ID: card, SeriesKey: chip, Active: active, Version: version}, w.now))
	}
	// 수집을 부탁하지 않았어도 구독이 생기면 받는다.
	change(card1, true, 1)
	w.collect()
	sameText(t, sendAll(t, w.store), "interest.updated "+chip+" 1 2026-12-09")
	w.collect()
	sameText(t, sendAll(t, w.store), "")

	// 순서가 바뀌어도 높은 버전이 이긴다. 다른 카드가 남아 있으면 계속 갱신하고, 없어지면 바로 멈춘다.
	change(card1, false, 3)
	change(card1, true, 2)
	change(card2, true, 1)
	w.nextDay()
	w.collect()
	sameText(t, sendAll(t, w.store), "interest.updated "+chip+" 2 2026-12-10")
	change(card2, false, 2)
	w.nextDay()
	w.nextDay()
	w.nextDay()
	w.naver.asked = nil
	w.collect()
	sameText(t, fmt.Sprint(w.naver.asked), "[]")
	c := newClient(t, db, w.now)
	view := func() string {
		c.now = w.now
		series := c.series("month", chip)[0].(map[string]any)
		return fmt.Sprint(series["state"], " ", series["revision"], " ", len(series["points"].([]any)))
	}
	sameText(t, view(), "READY 2 59") // 쉬는 시계열은 지연이 아니다

	// 같은 이벤트가 두 번 와도 한 번만 반영하고, 다시 저장하면 이어서 갱신한다.
	repeated := eventID()
	for range 2 {
		must(t, w.store.ReceiveSubscription(t.Context(), repeated, store.Subscription{ID: card1, SeriesKey: chip, Active: true, Version: 4}, w.now))
	}
	expect(t, db, "SELECT count(*)::text FROM inbox WHERE event_id = '"+repeated+"'", "1")
	w.collect()
	sameText(t, sendAll(t, w.store), "interest.updated "+chip+" 3 2026-12-13")
	change(card1, false, 5)

	// 마지막으로 쓴 지 90일이 지나면 지운다. 화면에서 보면 늦춰진다.
	viewed := w.now.AddDate(0, 0, 50)
	must(t, w.store.ReceiveViews(t.Context(), eventID(), []string{chip}, interest.DateIn(viewed, interest.Seoul), viewed))
	w.now = viewed.AddDate(0, 0, 90)
	must(t, w.collector.Clean(t.Context()))
	expect(t, db, "SELECT count(*)::text FROM revisions", "2")
	expect(t, db, "SELECT count(*)::text FROM subscriptions", "0") // 비활성은 30일까지만
	w.now = w.now.AddDate(0, 0, 1)
	must(t, w.collector.Clean(t.Context()))
	expect(t, db, "SELECT count(*)::text FROM revisions", "0")
	sameText(t, view(), "NOT_COLLECTED <nil> 0")

	// 지운 뒤 다시 받아도 판 번호는 이어진다. 구독이 있으면 오래돼도 지우지 않는다.
	change(card2, true, 9)
	w.naver.published = interest.DateIn(w.now, interest.Seoul).AddDate(0, 0, -1)
	w.collect()
	sameText(t, sendAll(t, w.store), "interest.updated "+chip+" 4 "+w.naver.published.Format(time.DateOnly))
	w.now = w.now.AddDate(1, 0, 0)
	must(t, w.collector.Clean(t.Context()))
	expect(t, db, "SELECT count(*)::text FROM revisions", "1")
}

// testReconcile은 놓친 이벤트를 analysis의 답으로 메우는지 본다. 가짜의 요청과 응답을 약속서와 비교한다.
func testReconcile(t *testing.T, db *pgxpool.Pool) {
	s := newWorld(t, db).store
	now := time.Now()
	old := now.Add(-time.Hour)
	for _, sub := range []store.Subscription{
		{ID: card1, SeriesKey: chip, Active: true, Version: 1},            // 지워졌는데 몰랐다
		{ID: card1, SeriesKey: naverKey("없어짐"), Active: true, Version: 1}, // 시계열 전체가 지워졌다
		{ID: card1, SeriesKey: naverKey("같음"), Active: true, Version: 1},  // 같다
		{ID: card2, SeriesKey: chip, Active: false, Version: 2},           // 다시 저장했는데 몰랐다
	} {
		must(t, s.ReceiveSubscription(t.Context(), eventID(), sub, old))
	}
	const card3 = "00000000-0000-4000-8000-000000000003"
	must(t, s.ReceiveSubscription(t.Context(), eventID(), store.Subscription{ID: card3, SeriesKey: chip, Active: true, Version: 1}, now.Add(time.Minute))) // 비교를 시작한 뒤에 왔다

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
		if id != "trend-data" || secret != "secret" || r.FormValue("grant_type") != "client_credentials" || r.FormValue("scope") != "internal" {
			t.Errorf("토큰 요청이 다르다: %s %v", id, r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"access_token":"service-token","token_type":"Bearer","expires_in":600}`)
	})
	asOf := now.Format(time.RFC3339Nano)
	fake.HandleFunc("GET /api/v1/internal/subscription-counts", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			answer(w, r, `{"as_of":"`+asOf+`","items":[{"series_key":"`+chip+`","active_count":1},{"series_key":"KR|005930","active_count":7}],"next_cursor":"2"}`)
			return
		}
		answer(w, r, `{"as_of":"`+asOf+`","items":[{"series_key":"`+naverKey("같음")+`","active_count":1}],"next_cursor":null}`)
	})
	fake.HandleFunc("GET /api/v1/internal/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("series_key")
		asked = append(asked, key)
		items := ""
		if key == chip {
			items = `{"subscription_id":"` + card2 + `","version":3}`
		}
		answer(w, r, `{"as_of":"`+asOf+`","items":[`+items+`]}`)
	})
	base := serve(t, fake)
	woken := 0
	reconciler := &analysis.Reconciler{
		BaseURL: base, HTTP: analysis.NewHTTPClient(t.Context(), interest.NewHTTPClient(), base+"/oauth2/token", "secret"),
		Store: s, Now: time.Now, Subscribed: func() { woken++ },
	}
	must(t, reconciler.Reconcile(t.Context()))
	slices.Sort(asked)
	sameText(t, strings.Join(asked, " "), chip+" "+naverKey("없어짐"))
	expect(t, db, `SELECT string_agg(concat_ws(' ', split_part(series_key, '|device', 1), right(subscription_id::text, 1), version), ', ' ORDER BY series_key, subscription_id)
		FROM subscriptions WHERE active`, "naver|같음 1 1, naver|반도체 2 3, naver|반도체 3 1")
	expect(t, db, "SELECT string_agg(state, ' ') FROM series WHERE series_key = '"+chip+"'", "QUEUED")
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

	s := newWorld(t, db).store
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
			return fmt.Sprint(delivery.RoutingKey, " ", checkEvent(t, "trend-data", delivery.Body)["revision"])
		case <-time.After(20 * time.Second):
			t.Fatal("이벤트가 오지 않았다")
			return ""
		}
	}
	change := func() {
		t.Helper()
		_, err := db.Exec(t.Context(), `INSERT INTO outbox (type, data) VALUES ('interest.updated',
			jsonb_build_object('series_key', $1::text, 'revision', (SELECT count(*) + 1 FROM outbox), 'data_through', '2026-06-01'))`, chip)
		must(t, err)
	}
	change()
	sameText(t, next(), "interest.updated 1")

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
	// 주가는 저장하지 않는다. 같은 이벤트가 두 번 와도 된다.
	send("subscription.changed", subscription(eventID(), "US|NVDA", "ACTIVE", 1))
	send("subscription.changed", subscription(eventID(), "KR|005930", "ACTIVE", 1))
	first := subscription(eventID(), chip, "ACTIVE", 1)
	send("subscription.changed", first)
	send("subscription.changed", first)
	send("subscription.changed", subscription(eventID(), chip, "INACTIVE", 2))
	eventually("SELECT string_agg(concat_ws(' ', series_key, active, version), ', ') FROM subscriptions", chip+" f 2")
	<-woken

	_, err = db.Exec(t.Context(), "UPDATE series SET last_used_on = '2020-01-01'")
	must(t, err)
	views := fmt.Sprintf(`{"event_id":"%s","type":"series.viewed","version":1,"occurred_at":"2026-06-01T00:00:00Z","data":{"series_keys":["%s","KR|005930"],"viewed_on":"2026-06-01"}}`, eventID(), chip)
	checkEvent(t, "analysis", []byte(views))
	send("series.viewed", views)
	eventually("SELECT max(last_used_on)::text FROM series", "2026-06-01")

	// 모양이 틀린 것은 DLQ로 가고 뒤의 것은 계속 처리한다.
	send("subscription.changed", `{"event_id":"잘못"}`)
	send("subscription.changed", subscription(eventID(), chip, "ACTIVE", 3))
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
	send("subscription.changed", subscription(eventID(), chip, "INACTIVE", 4))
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
	sameText(t, next(), "interest.updated 2")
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

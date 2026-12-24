//go:build integration

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/messaging"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/rabbitmq"
)

var eventCount atomic.Int32

func eventID() string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", eventCount.Add(1)) }

// waiting은 다시 계산할 쌍이다.
const waiting = `SELECT string_agg(split_part(interest_series_key, '|', 2) || ' ' || stock_series_key, ', ' ORDER BY interest_series_key, stock_series_key)
	FROM relations WHERE wanted > calculated`

func testChanges(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	pairs := [][2]string{{chip, samsung}, {chip, nvidia}, {google, nvidia}}
	c.lookup(pairs...)
	c.work()
	change := func(want string, change store.Change) {
		t.Helper()
		must(t, c.store.ReceiveChange(t.Context(), eventID(), change, c.now))
		expect(t, db, waiting, want)
		c.now = c.now.Add(time.Minute)
		c.work()
		expect(t, db, waiting, "")
	}
	change("반도체 KR|005930", store.Change{All: "KR"})
	change("nvidia US|NVDA, 반도체 US|NVDA", store.Change{Keys: []string{"US|AAPL", nvidia}})
	change("nvidia US|NVDA, 반도체 US|NVDA", store.Change{Keys: []string{"INDEX|NASDAQ"}})
	change("nvidia US|NVDA, 반도체 KR|005930, 반도체 US|NVDA", store.Change{All: "INDEX"})
	change("nvidia US|NVDA", store.Change{Keys: []string{google}})
	change("", store.Change{Keys: []string{"US|AAPL"}})

	// 주가, 지수, 관심도 이벤트가 잇따라 오거나 같은 것이 다시 와도 한 번만 계산한다.
	before := c.world.count("/api/v1/interest-series")
	repeated := eventID()
	for _, id := range []string{repeated, repeated, eventID()} {
		must(t, c.store.ReceiveChange(t.Context(), id, store.Change{Keys: []string{samsung}}, c.now))
	}
	expect(t, db, "SELECT wanted - calculated FROM relations WHERE stock_series_key = '"+samsung+"'", "2")
	c.work() // 아직 기다린다
	c.now = c.now.Add(time.Minute)
	c.work()
	if got := c.world.count("/api/v1/interest-series") - before; got != 1 {
		t.Errorf("%d번 계산했다", got)
	}

	// 계산하는 사이에 데이터가 바뀌면 옛 결과로 끝내지 않고 다시 계산한다.
	must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{samsung}}, c.now))
	c.now = c.now.Add(time.Minute)
	job, err := c.store.NextRelation(t.Context(), c.now)
	must(t, err)
	if again, err := c.store.NextRelation(t.Context(), c.now); err != nil || again != nil {
		t.Errorf("같은 쌍을 둘이 집었다: %v %v", again, err)
	}
	must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{samsung}}, c.now))
	old := store.Relation{Verdict: "NONE", From: c.now, To: c.now, CalculatedAt: c.now}
	must(t, c.store.SaveRelation(t.Context(), job, old))
	expect(t, db, waiting, "반도체 KR|005930")
	c.work()
	expect(t, db, waiting, "")
	must(t, c.store.SaveRelation(t.Context(), job, old)) // 늦게 끝난 옛 계산은 버린다
	same(t, c.lookup(pairs[0]), "CLEAR SAME 2 2025-12-22~2026-12-21")

	// 여러 번 실패해 오래 쉬게 되더라도, 그사이 온 이벤트가 정한 때는 미루지 않는다.
	must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{samsung}}, c.now))
	c.now = c.now.Add(time.Minute)
	job, err = c.store.NextRelation(t.Context(), c.now)
	must(t, err)
	must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{samsung}}, c.now))
	must(t, c.store.PostponeRelation(t.Context(), job, c.now.Add(time.Hour)))
	c.now = c.now.Add(time.Minute)
	c.work()
	expect(t, db, waiting, "")
}

// event는 약속서에 맞는 이벤트를 만든다.
func event(t *testing.T, folder, id, kind, data string) string {
	t.Helper()
	body := fmt.Sprintf(`{"event_id":"%s","type":"%s","version":1,"occurred_at":"2026-12-22T00:00:00Z","data":%s}`, id, kind, data)
	parsed, err := jsonschema.UnmarshalJSON(strings.NewReader(body))
	must(t, err)
	path, err := filepath.Abs("../../contracts/" + folder + "/events/" + kind + ".schema.json")
	must(t, err)
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	schema, err := compiler.Compile(path)
	must(t, err)
	must(t, schema.Validate(parsed))
	return body
}

func testMessaging(t *testing.T, db *pgxpool.Pool) {
	broker, err := rabbitmq.Run(t.Context(), "rabbitmq:4.4.2-management-alpine")
	testcontainers.CleanupContainer(t, broker)
	must(t, err)
	address, err := broker.AmqpURL(t.Context())
	must(t, err)

	s := &store.Store{DB: db}
	woken := make(chan struct{}, 100)
	messenger := &messaging.Messenger{
		URL: address, Store: s, Now: time.Now, Changed: func() { woken <- struct{}{} }, RetryWait: 100 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { messenger.Run(ctx); close(stopped) }()
	defer func() { cancel(); <-stopped }()

	conn, err := amqp.Dial(address)
	must(t, err)
	channel, err := conn.Channel()
	must(t, err)
	eventually := func(sql, want string) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); query(t, db, sql) != want; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				expect(t, db, sql, want)
				return
			}
		}
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := channel.QueueDeclarePassive(messaging.Queue, true, false, false, false, nil); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatal(err)
		}
		channel, err = conn.Channel()
		must(t, err)
	}
	// 큐를 만든 뒤 이벤트 종류를 붙이는 사이에 보내면 사라지므로, 받기 시작할 때까지 기다린다.
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		queue, err := channel.QueueDeclarePassive(messaging.Queue, true, false, false, false, nil)
		must(t, err)
		if queue.Consumers == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	send := func(exchange, kind, body string) {
		t.Helper()
		must(t, channel.PublishWithContext(t.Context(), exchange, kind, false, false, amqp.Publishing{Body: []byte(body)}))
	}

	_, err = s.Lookup(t.Context(), []store.Pair{{Interest: chip, Stock: samsung}, {Interest: chip, Stock: nvidia}}, time.Now())
	must(t, err)
	const wanted = "SELECT string_agg(wanted::text, ' ' ORDER BY stock_series_key) FROM relations"
	kr := event(t, "market-data", eventID(), "prices.updated", `{"market":"KR","all_series":true,"series_keys":[],"data_through":"2026-12-21","revision":5}`)
	send(messaging.MarketExchange, "prices.updated", kr)
	send(messaging.MarketExchange, "prices.updated", kr) // 같은 이벤트가 두 번 왔다
	eventually(wanted, "2 1")
	select {
	case <-woken:
	case <-time.After(20 * time.Second):
		t.Fatal("일꾼을 깨우지 않았다")
	}
	send(messaging.MarketExchange, "prices.updated", event(t, "market-data", eventID(), "prices.updated", `{"market":"US","all_series":false,"series_keys":["US|NVDA"],"data_through":"2026-12-21","revision":2}`))
	eventually(wanted, "2 2")
	send(messaging.MarketExchange, "split.detected", event(t, "market-data", eventID(), "split.detected", `{"split_id":"0193f0c0-0000-7000-8000-000000000001","series_key":"US|NVDA","date":"2024-06-10","from":1,"to":10,"state":"APPLIED","revision":3}`))
	eventually(wanted, "2 3")
	interest := event(t, "trend-data", eventID(), "interest.updated", `{"series_key":"`+chip+`","revision":2,"data_through":"2026-12-21"}`)
	send(messaging.TrendExchange, "interest.updated", interest)
	eventually(wanted, "3 4")

	// 모양이 틀린 것은 DLQ로 가고 뒤의 것은 계속 처리한다.
	send(messaging.TrendExchange, "interest.updated", `{"event_id":"잘못"}`)
	send(messaging.TrendExchange, "interest.updated", strings.Replace(event(t, "trend-data", eventID(), "interest.updated", `{"series_key":"x","revision":2,"data_through":"2026-12-21"}`), `"x"`, `""`, 1))
	send(messaging.TrendExchange, "interest.updated", event(t, "trend-data", eventID(), "interest.updated", `{"series_key":"`+chip+`","revision":3,"data_through":"2026-12-22"}`))
	eventually(wanted, "4 5")
	dead := 0
	for deadline := time.Now().Add(20 * time.Second); dead < 2 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, found, err := channel.Get(messaging.DeadQueue, true); err != nil {
			t.Fatal(err)
		} else if found {
			dead++
		}
	}
	if dead != 2 {
		t.Errorf("DLQ에 %d건", dead)
	}

	// DB가 멈춘 동안 온 이벤트는 DLQ로 가지 않고, DB가 돌아오면 반영된다.
	resume := stopDatabase(t, db)
	send(messaging.MarketExchange, "prices.updated", event(t, "market-data", eventID(), "prices.updated", `{"market":"INDEX","all_series":false,"series_keys":["US|NVDA"],"data_through":"2026-12-21","revision":2}`))
	time.Sleep(3 * time.Second)
	resume()
	eventually(wanted, "4 6")
	if _, found, err := channel.Get(messaging.DeadQueue, true); err != nil || found {
		t.Errorf("DLQ가 비어 있어야 한다: %v %v", found, err)
	}

	// 연결이 끊긴 동안 온 이벤트는 다시 이어진 뒤 받는다.
	code, _, err := broker.Exec(t.Context(), []string{"rabbitmqctl", "close_all_connections", "test"})
	if must(t, err); code != 0 {
		t.Fatalf("rabbitmqctl exited with %d", code)
	}
	conn, err = amqp.Dial(address)
	must(t, err)
	defer conn.Close() //nolint:errcheck // 검사가 끝났다
	channel, err = conn.Channel()
	must(t, err)
	send(messaging.TrendExchange, "interest.updated", event(t, "trend-data", eventID(), "interest.updated", `{"series_key":"`+chip+`","revision":4,"data_through":"2026-12-23"}`))
	eventually(wanted, "5 7")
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

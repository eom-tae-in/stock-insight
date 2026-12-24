//go:build integration

package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/naver"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/serpapi"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const chip, chipPC = "naver|반도체|device=all|gender=all|age=all", "naver|반도체|device=pc|gender=all|age=all"

func naverKey(keyword string) string { return "naver|" + keyword + "|device=all|gender=all|age=all" }
func googleKey(keyword string) string {
	return "google|" + keyword + "|geo=US|type=web"
}

type world struct {
	t         *testing.T
	db        *pgxpool.Pool
	now       time.Time
	naver     *fakeNaver
	google    *fakeSerpAPI
	collector *collect.Collector
	store     *store.Store
}

// newWorld는 2026년 12월 10일(목) 오전의 가짜 공급원과 수집기를 만든다. 네이버는 어제까지 냈다.
func newWorld(t *testing.T, db *pgxpool.Pool) *world {
	t.Helper()
	plans, err := newPlans()
	must(t, err)
	w := &world{t: t, db: db, now: time.Date(2026, 12, 10, 9, 0, 0, 0, interest.Seoul), store: &store.Store{DB: db, Plans: plans}}
	w.naver = &fakeNaver{published: interest.Date(2026, 12, 9), quiet: map[string]time.Time{}, failing: map[string]int{}}
	w.google = &fakeSerpAPI{now: &w.now, left: 250, renewsOn: "2027-01-05", unknown: map[string]bool{}}
	clock := func() time.Time { return w.now }
	w.collector = collect.New(w.store)
	w.collector.Now, w.collector.NaverInterval, w.collector.GoogleInterval = clock, 0, 0
	w.collector.Naver = &naver.Client{BaseURL: serve(t, w.naver), KeyID: "id", Key: "key", HTTP: http.DefaultClient}
	w.collector.Google = &serpapi.Client{BaseURL: serve(t, w.google), Key: "secret-key", HTTP: http.DefaultClient, Now: clock}
	return w
}

func (w *world) request(text, pool string) (state string, created bool) {
	w.t.Helper()
	key, err := interest.Parse(text)
	must(w.t, err)
	state, created, err = w.store.Request(w.t.Context(), key, pool, w.now)
	must(w.t, err)
	return state, created
}

var subscriptionVersion atomic.Int64

func (w *world) subscribe(card, text string, active bool) {
	w.t.Helper()
	must(w.t, w.store.ReceiveSubscription(w.t.Context(), eventID(), store.Subscription{
		ID: card, SeriesKey: text, Active: active, Version: subscriptionVersion.Add(1),
	}, w.now))
}

func (w *world) collect() {
	w.t.Helper()
	must(w.t, w.collector.CollectNaver(w.t.Context()))
	must(w.t, w.collector.CollectGoogle(w.t.Context()))
}

// nextDay는 하루를 보내고 네이버가 하루치를 더 내게 한다.
func (w *world) nextDay() {
	w.now = w.now.AddDate(0, 0, 1)
	w.naver.published = w.naver.published.AddDate(0, 0, 1)
}

func (w *world) used(provider string) string {
	w.t.Helper()
	return query(w.t, w.db, `SELECT string_agg(concat_ws(' ', to_char(period_ends_on, 'MM-DD'), pool, used), ', ' ORDER BY period_ends_on, pool)
		FROM provider_usage WHERE used > 0 AND provider = '`+provider+`'`)
}

func (w *world) state(text string) string {
	w.t.Helper()
	return query(w.t, w.db, "SELECT concat_ws(' ', state, attempts, revision, data_through) FROM series WHERE series_key = '"+text+"'")
}

func testNaver(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	hole := interest.Date(2026, 11, 4)
	w.naver.holes = []time.Time{hole}
	w.naver.quiet["새말"] = interest.Date(2026, 12, 7)
	w.naver.quiet["없는말"] = interest.Date(2016, 1, 1)
	for _, text := range []string{chip, chipPC, naverKey("새말"), naverKey("없는말")} {
		if state, created := w.request(text, quota.User); state != "QUEUED" || !created {
			t.Fatalf("state %s created %v", state, created)
		}
	}
	if state, created := w.request(chip, quota.User); state != "QUEUED" || created {
		t.Fatalf("두 번 부탁해도 한 번만 받아야 한다: %s %v", state, created)
	}
	w.collect()
	// 네이버가 낸 날은 시계열이 몇 개든 한 번만 확인한다.
	sameText(t, strings.Join(w.naver.asked, " "), "날씨 반도체 반도체 새말 없는말")
	sameText(t, w.used("NAVER"), "01-01 CHECK 1, 01-01 USER 4")
	sameText(t, w.state(chip), "READY 0 1 2026-12-09")

	tail := func(text string) string {
		return query(t, db, `SELECT concat_ws(' ', starts_on, step_days, cardinality(r.values), r.values[cardinality(r.values)-3:])
			FROM revisions r JOIN series s ON s.id = series_id AND s.revision = r.revision WHERE series_key = '`+text+`'`)
	}
	sameText(t, tail(chip), "2021-12-10 1 1826 {100,50,50,50}")
	// 검색이 끊긴 날과 검색이 없던 말은 0이다. 네이버가 빠뜨린 날만 빈다.
	sameText(t, tail(naverKey("새말")), "2021-12-10 1 1826 {100,0,0,0}")
	sameText(t, tail(naverKey("없는말")), "2021-12-10 1 1826 {0,0,0,0}")
	for _, text := range []string{chip, naverKey("없는말")} {
		sameText(t, query(t, db, `SELECT string_agg((starts_on + n::int - 1)::text, ' ') FROM revisions r JOIN series s ON s.id = series_id,
			unnest(r.values) WITH ORDINALITY AS u(value, n) WHERE value IS NULL AND series_key = '`+text+`'`), "2026-11-04")
	}

	// 구독이 있는 것만 날마다 바꾼다. 어제 값이 나오기 전에는 한 시간마다 확인만 한다.
	w.subscribe(card1, chip, true)
	w.now = w.now.AddDate(0, 0, 1)
	w.naver.asked = nil
	w.collect()
	w.now = w.now.Add(59 * time.Minute)
	w.collect()
	sameText(t, strings.Join(w.naver.asked, " "), "날씨")
	w.now = w.now.Add(time.Minute)
	w.naver.published = w.naver.published.AddDate(0, 0, 1)
	w.collect()
	w.collect()
	sameText(t, strings.Join(w.naver.asked, " "), "날씨 날씨 반도체")
	sameText(t, w.state(chip), "READY 0 2 2026-12-10")
	sameText(t, w.state(chipPC), "READY 0 1 2026-12-09")

	// 지금 판과 바로 앞의 판만 남는다.
	w.nextDay()
	w.collect()
	sameText(t, query(t, db, `SELECT string_agg(r.revision::text, ' ' ORDER BY r.revision) FROM revisions r JOIN series s ON s.id = series_id AND series_key = '`+chip+`'`), "2 3")
}

func testNaverQuota(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	w.store.Plans[interest.Naver] = quota.Plan{Shares: []quota.Share{
		{Limit: 6, Pools: []string{quota.User, quota.Refresh, quota.Check}}, {Limit: 1, Pools: []string{quota.Discovery}},
	}}
	for i := range 7 {
		w.request(naverKey(fmt.Sprint("말", i)), quota.User)
	}
	w.request(naverKey("후보1"), quota.Discovery)
	w.request(naverKey("후보2"), quota.Discovery)
	w.collect()
	sameText(t, w.used("NAVER"), "01-01 CHECK 1, 01-01 DISCOVERY 1, 01-01 USER 5")
	states := "SELECT string_agg(split_part(series_key, '|', 2) || ' ' || state, ', ' ORDER BY id) FROM series WHERE state <> 'READY'"
	expect(t, db, states, "말5 WAITING_QUOTA, 말6 WAITING_QUOTA, 후보2 WAITING_QUOTA")
	if state, created := w.request(naverKey("늦은말"), quota.User); state != "WAITING_QUOTA" || !created {
		t.Errorf("한도가 없으면 바로 알려야 한다: %s %v", state, created)
	}
	w.now = w.now.AddDate(0, 0, 10)
	calls := len(w.naver.asked)
	w.collect()
	if len(w.naver.asked) != calls {
		t.Error("한도를 다 쓰고도 불렀다")
	}

	// 다음 달이 되면 기다리던 것을 이어 받는다.
	w.now = time.Date(2027, 1, 1, 0, 30, 0, 0, interest.Seoul)
	w.naver.published = interest.Date(2026, 12, 31)
	w.collect()
	expect(t, db, states, "")
	sameText(t, w.used("NAVER"), "01-01 CHECK 1, 01-01 DISCOVERY 1, 01-01 USER 5, 02-01 CHECK 1, 02-01 DISCOVERY 1, 02-01 USER 3")

	// 한꺼번에 몰려도 남은 두 건만 나간다.
	var reserved atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			receipt, err := w.store.Reserve(t.Context(), interest.Naver, quota.User, w.now)
			if err != nil {
				t.Error(err)
			}
			if receipt != nil {
				reserved.Add(1)
			}
		})
	}
	group.Wait()
	if reserved.Load() != 2 {
		t.Errorf("%d건이 나갔다", reserved.Load())
	}
}

// 갱신할 것이 하루 몫보다 많으면 보는 사람이 많고 최근에 본 것부터 받는다.
func testRefreshOrder(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	for _, word := range []string{"하나", "둘", "셋"} {
		w.subscribe(card1, naverKey(word), true)
	}
	w.subscribe(card2, naverKey("셋"), true)
	w.collect()
	w.nextDay()
	must(t, w.store.ReceiveViews(t.Context(), eventID(), []string{naverKey("둘")}, interest.DateIn(w.now, interest.Seoul), w.now))
	// 11일까지의 몫은 11건이고 이미 8건을 썼다. 네이버를 확인하면 두 건이 남는다.
	_, err := db.Exec(t.Context(), "UPDATE provider_usage SET used = used + 4 WHERE pool = 'USER'")
	must(t, err)
	w.store.Plans[interest.Naver] = quota.Plan{Shares: []quota.Share{{Limit: 31, Pools: []string{quota.User, quota.Refresh, quota.Check}}}}
	w.naver.asked = nil
	w.collect()
	sameText(t, strings.Join(w.naver.asked, " "), "날씨 셋 둘")
	// 밀린 것은 다음 몫이 생기면 받는다. 12일의 몫은 네이버를 확인하는 데 쓴다.
	for days, want := range []string{"날씨", "날씨", "날씨 하나"} {
		w.now = w.now.AddDate(0, 0, days/2+1)
		w.naver.asked = nil
		w.collect()
		sameText(t, strings.Join(w.naver.asked, " "), want)
	}
}

func testGoogle(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	w.google.left = 14 // 여유 10건은 남긴다
	w.google.unknown["zzzz"] = true
	for _, word := range []string{"nvidia", "zzzz", "tesla", "apple"} {
		w.request(googleKey(word), quota.User)
	}
	w.request("google|ai|geo=WW|type=web", quota.User)
	w.collect()
	sameText(t, strings.Join(w.google.asked, ", "), "nvidia US, zzzz US, tesla US, apple US")
	sameText(t, w.used("GOOGLE"), "01-05 USER 4")
	sameText(t, w.state(googleKey("nvidia")), "READY 0 1 2026-12-05")
	sameText(t, w.state(googleKey("zzzz")), "FAILED 1 0")
	sameText(t, w.state("google|ai|geo=WW|type=web"), "WAITING_QUOTA 0 0")
	expect(t, db, "SELECT concat_ws(' ', starts_on, step_days, cardinality(r.values)) FROM revisions r LIMIT 1", "2021-12-05 7 261")

	// 데이터가 없던 말은 한 달 동안 다시 묻지 않는다.
	if state, created := w.request(googleKey("zzzz"), quota.User); state != "FAILED" || created {
		t.Errorf("state %s created %v", state, created)
	}

	// 다시 채워지면 이어 받는다. 공급원이 세지 않은 실패는 되돌린다.
	w.now = time.Date(2027, 1, 5, 12, 0, 0, 0, interest.Seoul)
	w.google.left, w.google.renewsOn, w.google.asked = 250, "2027-02-05", nil
	w.google.status = http.StatusServiceUnavailable
	w.collect()
	sameText(t, w.used("GOOGLE"), "01-05 USER 4")
	expect(t, db, "SELECT remaining::text FROM provider_accounts", "250")
	w.google.status = 0
	w.now = w.now.Add(time.Minute)
	w.collect()
	sameText(t, strings.Join(w.google.asked, ", "), "ai , ai ")
	sameText(t, w.used("GOOGLE"), "01-05 USER 4, 02-05 USER 1")

	// 다른 곳에서 다 써 버렸으면 공급원의 말을 따르고 부르지 않는다.
	w.google.left = 0
	w.request(googleKey("intel"), quota.User)
	w.collect()
	sameText(t, w.state(googleKey("intel")), "WAITING_QUOTA 0 0")
	sameText(t, w.used("GOOGLE"), "01-05 USER 4, 02-05 USER 1")
	expect(t, db, "SELECT count(*)::text FROM provider_blocks", "0")
	if w.google.searches != 5 {
		t.Errorf("검색 %d건", w.google.searches)
	}
}

func testGoogleCadence(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	key := googleKey("nvidia")
	w.subscribe(card1, key, true)
	refreshed := []string{}
	for range 130 {
		before := w.google.searches
		w.google.left, w.google.renewsOn = 250, w.now.AddDate(0, 0, 20).Format(time.DateOnly)
		must(t, w.collector.CollectGoogle(t.Context()))
		if w.google.searches > before {
			refreshed = append(refreshed, w.now.Format("01-02"))
		}
		w.now = w.now.AddDate(0, 0, 1)
	}
	// 화요일마다, 30일 동안 보지 않으면 2주, 60일이면 4주마다 받는다.
	sameText(t, strings.Join(refreshed, " "), "12-10 12-15 12-22 12-29 01-05 01-19 02-02 03-02 03-30")

	// 끝난 주를 늦게 주면 하루 뒤에 다시 묻는다. 같은 날 되풀이하지 않는다.
	must(t, w.store.ReceiveViews(t.Context(), eventID(), []string{key}, interest.DateIn(w.now, interest.Seoul), w.now))
	w.google.lag = 2
	before := w.google.searches
	for range 3 {
		must(t, w.collector.CollectGoogle(t.Context()))
	}
	if w.google.searches != before+1 {
		t.Errorf("%d번 받았다", w.google.searches-before)
	}
}

func testOutage(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	w.subscribe(card1, chip, true)
	w.subscribe(card1, chipPC, true)
	w.subscribe(card1, naverKey("전력"), true)
	w.collect()
	c := newClient(t, w.db, w.now)
	view := func() (string, int) {
		c.now = w.now
		series := c.series("day", chip)[0].(map[string]any)
		return fmt.Sprint(series["state"], " ", series["revision"], " ", series["range"].(map[string]any)["end"]), len(series["points"].([]any))
	}

	// 며칠 멈춰도 마지막 데이터를 보여 주고, 세 번 이어서 실패하면 점점 오래 쉰다.
	w.nextDay()
	w.collect() // 11일에 10일까지 받는다
	w.nextDay()
	w.naver.failing[""] = http.StatusBadGateway
	w.naver.asked = nil
	for range 2 {
		if err := w.collector.CollectNaver(t.Context()); err == nil {
			t.Error("실패를 알리지 않았다")
		}
	}
	for _, wait := range []time.Duration{5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 6 * time.Hour} {
		if err := w.collector.CollectNaver(t.Context()); err == nil {
			t.Error("실패를 알리지 않았다")
		}
		until, err := w.store.BlockedUntil(t.Context(), interest.Naver)
		must(t, err)
		if !until.Equal(w.now.Add(wait)) {
			t.Errorf("%v 쉬어야 하는데 %v까지다", wait, until)
		}
		calls := len(w.naver.asked)
		must(t, w.collector.CollectNaver(t.Context()))
		if len(w.naver.asked) != calls {
			t.Error("쉬는 동안 불렀다")
		}
		w.now = until
	}
	if len(w.naver.asked) != 7 {
		t.Errorf("멈춘 동안 %d번 불렀다", len(w.naver.asked))
	}
	if state, points := view(); state != "READY 2 2026-12-10" || points != 1826 {
		t.Errorf("%s, %d칸", state, points)
	}
	w.now = w.now.AddDate(0, 0, 1)
	if state, points := view(); state != "DELAYED 2 2026-12-10" || points != 1826 {
		t.Errorf("%s, %d칸", state, points)
	}

	// 쉬는 동안 새 수집은 받지 않는다. 이미 있는 것은 된다.
	_, err := db.Exec(t.Context(), "UPDATE provider_blocks SET blocked_until = $1", w.now.Add(time.Hour))
	must(t, err)
	body := func(key string) string { return `{"purpose":"USER_REQUEST","series_keys":["` + key + `"]}` }
	c.now = w.now
	c.call(c.valid("internal"), "POST", "/api/v1/internal/collections", body(naverKey("새말")), 503)
	c.call(c.valid("internal"), "POST", "/api/v1/internal/collections", body(chip), 202)
	c.call(c.valid("internal"), "POST", "/api/v1/internal/collections", body(googleKey("nvidia")), 202)

	w.now = w.now.Add(time.Hour)
	w.naver.published = interest.DateIn(w.now, interest.Seoul).AddDate(0, 0, -1)
	delete(w.naver.failing, "")
	w.collect()
	if state, _ := view(); state != "READY 3 "+w.naver.published.Format(time.DateOnly) {
		t.Error(state)
	}
	expect(t, db, "SELECT count(*)::text FROM provider_blocks", "0")
}

// 한 검색어의 문제로 다른 검색어의 수집이 멈추지 않는다.
func testBrokenSeries(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	w.naver.failing["고장"], w.naver.failing["거절"] = 500, 400
	w.request(naverKey("고장"), quota.User)
	w.request(naverKey("거절"), quota.User)
	w.collect()
	sameText(t, w.state(naverKey("고장")), "QUEUED 1 0")
	sameText(t, w.state(naverKey("거절")), "FAILED 1 0")
	for i := range 3 {
		w.now = w.now.Add(2 * time.Hour)
		w.request(naverKey(fmt.Sprint("말", i)), quota.User)
		w.collect()
		sameText(t, w.state(naverKey(fmt.Sprint("말", i))), "READY 0 1 2026-12-09")
	}
	sameText(t, w.state(naverKey("고장")), "FAILED 4 0")
	delete(w.naver.failing, "고장")
	if state, created := w.request(naverKey("고장"), quota.User); state != "QUEUED" || !created {
		t.Errorf("실패한 것은 다시 부탁하면 받는다: %s %v", state, created)
	}
	w.collect()
	sameText(t, w.state(naverKey("고장")), "READY 0 1 2026-12-09")

	// 갑자기 모두 0으로 온 것은 믿지 않고 전의 판을 둔다.
	w.subscribe(card1, chip, true)
	w.collect()
	w.nextDay()
	w.naver.quiet["반도체"] = interest.Date(2016, 1, 1)
	w.collect()
	sameText(t, w.state(chip), "READY 1 1 2026-12-09")

	// 열쇠가 거절되면 한 번 만에 쉬고, 시계열의 실패로 세지 않는다.
	w.naver.failing[""] = http.StatusUnauthorized
	w.request(naverKey("새말"), quota.User)
	w.naver.asked = nil
	w.collect()
	sameText(t, w.state(naverKey("새말")), "QUEUED 0 0")
	if len(w.naver.asked) != 1 {
		t.Errorf("거절된 뒤에도 불렀다: %v", w.naver.asked)
	}
}

func query(t *testing.T, db *pgxpool.Pool, sql string) string {
	t.Helper()
	var got *string
	if err := db.QueryRow(t.Context(), sql).Scan(&got); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("%v\n%s", err, sql)
	}
	if got == nil {
		return ""
	}
	return *got
}

func expect(t *testing.T, db *pgxpool.Pool, sql, want string) {
	t.Helper()
	if got := query(t, db, sql); got != want {
		t.Errorf("%s\n결과 %s\n기대 %s", sql, got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func (a *API) getCollectionStatus(w http.ResponseWriter, r *http.Request) error {
	statuses, err := a.Collector.Statuses(r.Context())
	if err != nil {
		return err
	}
	type item struct {
		Source       string     `json:"source"`
		State        string     `json:"state"`
		DataThrough  *string    `json:"data_through"`
		BlockedUntil *time.Time `json:"blocked_until"`
		SeriesCount  int        `json:"series_count"`
		FailedCount  int        `json:"failed_count"`
	}
	items := []item{}
	for _, s := range statuses {
		items = append(items, item{s.Source, s.State, dateOrNil(s.DataThrough), s.BlockedUntil, s.Count, s.Failed})
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) listFailures(w http.ResponseWriter, r *http.Request) error {
	failures, err := a.Store.Failures(r.Context(), 200)
	if err != nil {
		return err
	}
	type item struct {
		SeriesKey     string     `json:"series_key"`
		Name          string     `json:"name"`
		Reason        string     `json:"reason"`
		Attempts      int        `json:"attempts"`
		LastFailedAt  *time.Time `json:"last_failed_at"`
		NextAttemptAt *time.Time `json:"next_attempt_at"`
	}
	items := []item{}
	for _, f := range failures {
		next := &f.NextAttemptAt
		if f.Stopped {
			next = nil
		}
		items = append(items, item{f.SeriesKey, f.Name, f.Reason, f.Attempts, f.LastFailedAt, next})
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) recollect(w http.ResponseWriter, r *http.Request) error {
	var request struct {
		Source     string   `json:"source"`
		SeriesKeys []string `json:"series_keys"`
	}
	if err := decode(w, r, &request); err != nil {
		return err
	}
	if request.Source != market.KR && request.Source != market.US && request.Source != market.Index {
		return invalid("source는 KR, US, INDEX다")
	}
	if request.SeriesKeys != nil {
		if _, err := seriesKeys(request.SeriesKeys, 200); err != nil {
			return err
		}
	}
	requeued, err := a.Collector.Recollect(r.Context(), request.Source, request.SeriesKeys)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusAccepted, map[string]any{"requeued": requeued})
}

type splitRecord struct {
	SplitID        string    `json:"split_id"`
	SeriesKey      string    `json:"series_key"`
	Name           string    `json:"name"`
	Date           string    `json:"date"`
	Kind           string    `json:"kind"`
	From           float64   `json:"from"`
	To             float64   `json:"to"`
	Source         string    `json:"source"`
	State          string    `json:"state"`
	DecidedByAdmin bool      `json:"decided_by_admin"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func toSplitRecord(s store.SplitRecord) splitRecord {
	return splitRecord{
		s.ID, s.SeriesKey, s.Name, s.Date.Format(time.DateOnly), s.Kind, s.From, s.To, s.Source, s.State, s.DecidedByAdmin, s.UpdatedAt,
	}
}

func (a *API) listSplits(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	q := query.Get("q")
	if utf8.RuneCountInString(q) > 100 {
		return invalid("q는 100자까지다")
	}
	found, err := a.Store.Splits(r.Context(), q, 200)
	if err != nil {
		return err
	}
	items := []splitRecord{}
	for _, record := range found {
		items = append(items, toSplitRecord(record))
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) decideSplit(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("split_id")
	if !uuid.MatchString(id) {
		return invalid("split_id가 잘못됐다")
	}
	var request struct {
		State string `json:"state"`
	}
	if err := decode(w, r, &request); err != nil {
		return err
	}
	if request.State != "APPLIED" && request.State != "CANCELLED" {
		return invalid("state는 APPLIED나 CANCELLED다")
	}
	record, err := a.Store.DecideSplit(r.Context(), id, request.State == "APPLIED")
	return a.writeSplit(w, r, record, err)
}

func (a *API) putSplit(w http.ResponseWriter, r *http.Request) error {
	var request struct {
		SeriesKey string  `json:"series_key"`
		Date      string  `json:"date"`
		From      float64 `json:"from"`
		To        float64 `json:"to"`
	}
	if err := decode(w, r, &request); err != nil {
		return err
	}
	if _, err := seriesKeys([]string{request.SeriesKey}, 1); err != nil {
		return err
	}
	date, err := time.Parse(time.DateOnly, request.Date)
	if err != nil || date.Year() < 1900 || date.After(market.DateIn(a.Now(), market.Seoul)) {
		return invalid("date는 오늘까지의 날짜다")
	}
	const most = 100_000
	if !(request.From > 0 && request.From <= most && request.To > 0 && request.To <= most) || request.From == request.To {
		return invalid("from과 to는 0보다 크고 서로 다른 수다")
	}
	record, err := a.Store.PutSplit(r.Context(), request.SeriesKey, market.Split{Date: date, From: request.From, To: request.To})
	return a.writeSplit(w, r, record, err)
}

// writeSplit은 바뀐 가격도 바로 알린다. 다음 수집을 기다리면 그동안 관계가 옛 가격으로 남는다.
func (a *API) writeSplit(w http.ResponseWriter, r *http.Request, record *store.SplitRecord, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return &problem{status: http.StatusNotFound, code: "SERIES_NOT_FOUND", detail: "분할 기록이나 종목을 찾지 못했다"}
	}
	if err != nil {
		return err
	}
	for _, name := range []string{market.KR, market.US} {
		if err := a.Store.AnnouncePrices(r.Context(), name); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, toSplitRecord(*record))
}

func decode(w http.ResponseWriter, r *http.Request, into any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(into); err != nil {
		return invalid("JSON이 아니다")
	}
	return nil
}

func dateOrNil(date *time.Time) *string {
	if date == nil {
		return nil
	}
	text := date.Format(time.DateOnly)
	return &text
}

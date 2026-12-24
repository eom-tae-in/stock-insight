package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

func (a *API) getCollectionStatus(w http.ResponseWriter, r *http.Request) error {
	statuses, err := a.Collector.Statuses(r.Context())
	if err != nil {
		return err
	}
	type budget struct {
		Used   int     `json:"used"`
		Limit  int     `json:"limit"`
		EndsOn *string `json:"ends_on"`
	}
	type item struct {
		Source       string     `json:"source"`
		State        string     `json:"state"`
		DataThrough  *string    `json:"data_through"`
		BlockedUntil *time.Time `json:"blocked_until"`
		SeriesCount  int        `json:"series_count"`
		FailedCount  int        `json:"failed_count"`
		Budget       budget     `json:"budget"`
	}
	items := []item{}
	for _, s := range statuses {
		items = append(items, item{
			s.Source, s.State, dateOrNil(s.DataThrough), s.BlockedUntil, s.Count, s.Failed,
			budget{s.Budget.Used, s.Budget.Limit, dateOrNil(s.Budget.EndsOn)},
		})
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
		key, err := interest.Parse(f.SeriesKey)
		if err != nil {
			return err
		}
		next := &f.NextAttemptAt
		if f.Stopped {
			next = nil
		}
		items = append(items, item{f.SeriesKey, key.Keyword, f.Reason, f.Attempts, f.LastFailedAt, next})
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) recollect(w http.ResponseWriter, r *http.Request) error {
	var request struct {
		Source     string   `json:"source"`
		SeriesKeys []string `json:"series_keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&request); err != nil {
		return invalid("JSON이 아니다")
	}
	if request.Source != interest.Naver && request.Source != interest.Google {
		return invalid("source는 NAVER나 GOOGLE이다")
	}
	if request.SeriesKeys != nil && (len(request.SeriesKeys) < 1 || len(request.SeriesKeys) > 200) {
		return invalid("키는 1개에서 200개까지다")
	}
	requeued, err := a.Collector.Recollect(r.Context(), request.Source, request.SeriesKeys)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusAccepted, map[string]any{"requeued": requeued})
}

func dateOrNil(date *time.Time) *string {
	if date == nil {
		return nil
	}
	text := date.Format(time.DateOnly)
	return &text
}

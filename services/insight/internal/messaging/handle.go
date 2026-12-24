package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// handle은 바뀐 시계열이 들어간 관계를 다시 계산하게 한다. 모르는 항목은 무시한다.
func (m *Messenger) handle(ctx context.Context, body []byte) error {
	var event struct {
		ID      string          `json:"event_id"`
		Type    string          `json:"type"`
		Version int             `json:"version"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	if !uuid.MatchString(event.ID) || event.Version != 1 {
		return fmt.Errorf("%w: 번호 %q, 버전 %d", errInvalid, event.ID, event.Version)
	}
	change, err := toChange(event.Type, event.Data)
	if err != nil {
		return err
	}
	if err := m.Store.ReceiveChange(ctx, event.ID, change, m.Now()); err != nil {
		return err
	}
	m.Changed()
	return nil
}

func toChange(kind string, content []byte) (change store.Change, err error) {
	var data struct {
		Market     string   `json:"market"`
		AllSeries  bool     `json:"all_series"`
		SeriesKeys []string `json:"series_keys"`
		SeriesKey  string   `json:"series_key"`
	}
	if err := json.Unmarshal(content, &data); err != nil {
		return change, fmt.Errorf("%w: %w", errInvalid, err)
	}
	switch kind {
	case pricesUpdated:
		if data.AllSeries {
			if !slices.Contains([]string{"KR", "US", "INDEX"}, data.Market) {
				return change, fmt.Errorf("%w: 시장 %q", errInvalid, data.Market)
			}
			return store.Change{All: data.Market}, nil
		}
		change.Keys = data.SeriesKeys
	case splitDetected, interestUpdated:
		change.Keys, change.Interest = []string{data.SeriesKey}, kind == interestUpdated
	default:
		return change, fmt.Errorf("%w: 종류 %q", errInvalid, kind)
	}
	if len(change.Keys) == 0 || slices.Contains(change.Keys, "") {
		return change, fmt.Errorf("%w: 시계열이 없다", errInvalid)
	}
	return change, nil
}

package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// handle은 contracts/analysis/events/의 이벤트를 반영한다. 모르는 항목은 무시한다.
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
	switch event.Type {
	case subscriptionChanged:
		return m.subscription(ctx, event.ID, event.Data)
	case seriesViewed:
		return m.viewed(ctx, event.ID, event.Data)
	}
	return fmt.Errorf("%w: 종류 %q", errInvalid, event.Type)
}

func (m *Messenger) subscription(ctx context.Context, eventID string, content []byte) error {
	var data struct {
		ID        string `json:"subscription_id"`
		SeriesKey string `json:"series_key"`
		State     string `json:"state"`
		Version   int64  `json:"version"`
	}
	if err := json.Unmarshal(content, &data); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	if !uuid.MatchString(data.ID) || data.SeriesKey == "" || data.Version < 1 ||
		(data.State != "ACTIVE" && data.State != "INACTIVE") {
		return fmt.Errorf("%w: 구독 %s", errInvalid, content)
	}
	if !store.Subscribable(data.SeriesKey) {
		return nil
	}
	change := store.Subscription{
		ID: data.ID, SeriesKey: data.SeriesKey, Active: data.State == "ACTIVE", Version: data.Version,
	}
	if err := m.Store.ReceiveSubscription(ctx, eventID, change, m.Now()); err != nil {
		return err
	}
	if change.Active {
		m.Subscribed()
	}
	return nil
}

func (m *Messenger) viewed(ctx context.Context, eventID string, content []byte) error {
	var data struct {
		SeriesKeys []string `json:"series_keys"`
		ViewedOn   string   `json:"viewed_on"`
	}
	if err := json.Unmarshal(content, &data); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	viewedOn, err := time.Parse(time.DateOnly, data.ViewedOn)
	if err != nil || len(data.SeriesKeys) == 0 {
		return fmt.Errorf("%w: 조회 %s", errInvalid, content)
	}
	keys := slices.DeleteFunc(data.SeriesKeys, func(key string) bool { return !store.Subscribable(key) })
	if len(keys) == 0 {
		return nil
	}
	return m.Store.ReceiveViews(ctx, eventID, keys, viewedOn, m.Now())
}

// Package analysis는 구독의 원본을 가진 analysis와 하루 한 번 맞춘다(ADR-0006).
package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

const (
	pageSize    = "5000"
	maxBodySize = 16 << 20
)

// Reconciler는 analysis의 답으로 놓친 구독 이벤트를 메운다.
type Reconciler struct {
	BaseURL string
	HTTP    *http.Client // 서비스 토큰을 붙인다
	Store   *store.Store
	Now     func() time.Time
	// Subscribed는 구독이 바뀌었을 때 부른다.
	Subscribed func()
}

// NewHTTPClient는 auth에서 받은 서비스 토큰을 붙이는 클라이언트를 만든다.
func NewHTTPClient(ctx context.Context, base *http.Client, tokenURL, secret string) *http.Client {
	config := clientcredentials.Config{
		ClientID:     "market-data",
		ClientSecret: secret,
		TokenURL:     tokenURL,
		Scopes:       []string{"internal"},
		AuthStyle:    oauth2.AuthStyleInHeader,
	}
	client := config.Client(context.WithValue(ctx, oauth2.HTTPClient, base))
	client.Timeout = base.Timeout
	return client
}

// Reconcile은 시계열별 활성 구독 수를 비교하고, 다른 것만 자세히 받아 맞춘다.
func (r *Reconciler) Reconcile(ctx context.Context) error {
	remote, err := r.counts(ctx)
	if err != nil {
		return err
	}
	local, err := r.Store.ActiveCounts(ctx)
	if err != nil {
		return err
	}
	different := map[string]bool{}
	for key, count := range remote {
		if store.Subscribable(key) && local[key] != count {
			different[key] = true
		}
	}
	for key := range local {
		if remote[key] == 0 {
			different[key] = true
		}
	}
	for key := range different {
		if err := r.fix(ctx, key); err != nil {
			return err
		}
	}
	if len(different) > 0 {
		slog.Warn("subscriptions differed", "series", len(different))
		r.Subscribed()
	}
	return nil
}

func (r *Reconciler) counts(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{}
	query := url.Values{"owner": {"market-data"}, "limit": {pageSize}}
	for {
		var page struct {
			Items []struct {
				SeriesKey   string `json:"series_key"`
				ActiveCount int    `json:"active_count"`
			} `json:"items"`
			NextCursor *string `json:"next_cursor"`
		}
		if err := r.get(ctx, "/api/v1/internal/subscription-counts", query, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			counts[item.SeriesKey] = item.ActiveCount
		}
		if page.NextCursor == nil {
			return counts, nil
		}
		if *page.NextCursor == query.Get("cursor") {
			return nil, errors.New("구독 수의 다음 쪽이 바뀌지 않는다")
		}
		query.Set("cursor", *page.NextCursor)
	}
}

func (r *Reconciler) fix(ctx context.Context, seriesKey string) error {
	var answer struct {
		AsOf  time.Time `json:"as_of"`
		Items []struct {
			ID      string `json:"subscription_id"`
			Version int64  `json:"version"`
		} `json:"items"`
	}
	if err := r.get(ctx, "/api/v1/internal/subscriptions", url.Values{"series_key": {seriesKey}}, &answer); err != nil {
		return err
	}
	if answer.AsOf.IsZero() {
		return errors.New("구독의 기준 시각이 없다")
	}
	active := make([]store.Subscription, len(answer.Items))
	for i, item := range answer.Items {
		active[i] = store.Subscription{ID: item.ID, Version: item.Version}
	}
	return r.Store.ReplaceSubscriptions(ctx, seriesKey, active, answer.AsOf, r.Now())
}

func (r *Reconciler) get(ctx context.Context, path string, query url.Values, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, r.BaseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	response, err := r.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close() //nolint:errcheck // 읽기만 했다
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("analysis %s: HTTP %d", path, response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxBodySize)).Decode(target)
}

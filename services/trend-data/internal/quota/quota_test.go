package quota

import (
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

func TestAllows(t *testing.T) {
	plan := Plan{Reserve: 10, Shares: []Share{{Limit: 310, Pools: []string{User, Refresh}}, {Limit: 5, Pools: []string{Discovery}}}}
	period := Month(time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)) // 한국은 12월 1일이다
	if !period.StartsOn.Equal(interest.Date(2026, 12, 1)) || !period.EndsOn.Equal(interest.Date(2027, 1, 1)) {
		t.Fatalf("period = %v", period)
	}
	left := func(count int) *int { return &count }
	tests := []struct {
		name      string
		pool      string
		used      map[string]int
		day       int
		remaining *int
		want      bool
	}{
		{"새 수집은 몫을 다 쓸 때까지", User, map[string]int{Refresh: 309}, 1, nil, true},
		{"함께 쓰는 몫이 찼다", User, map[string]int{User: 10, Refresh: 300}, 31, nil, false},
		{"첫날의 갱신", Refresh, map[string]int{Refresh: 9}, 1, nil, true},
		{"첫날의 몫을 다 썼다", Refresh, map[string]int{Refresh: 10}, 1, nil, false},
		{"새 수집도 갱신의 몫에서 뺀다", Refresh, map[string]int{User: 5, Refresh: 5}, 1, nil, false},
		{"덜 쓴 몫은 넘어간다", Refresh, map[string]int{Refresh: 10}, 10, nil, true},
		{"마지막 날에도 한도를 넘지 않는다", Refresh, map[string]int{Refresh: 310}, 31, nil, false},
		{"다른 몫은 영향이 없다", Discovery, map[string]int{User: 310}, 1, nil, true},
		{"공급원이 알려 준 수가 더 적다", User, nil, 1, left(10), false},
		{"여유보다 하나 많다", User, nil, 1, left(11), true},
		{"몫이 없는 쓰임새", Check, nil, 1, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := plan.Allows(tt.pool, tt.used, period, interest.Date(2026, 12, tt.day), tt.remaining); got != tt.want {
				t.Errorf("Allows = %v", got)
			}
		})
	}
}

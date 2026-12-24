package relation

import (
	"math"
	"testing"
	"time"
)

// 2026-12-07은 월요일이다. 지수가 끝난 주만 만들고, 그 주에 마지막으로 거래된 값을 쓴다.
func TestWeeks(t *testing.T) {
	at := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	days := NewLine(Day, []Point{{at(2), 1}, {at(4), 2}, {at(7), 3}, {at(9), 4}, {at(21), 5}, {at(22), 6}})
	finished := NewLine(Week, []Point{{at(7), 100}, {at(14), 100}, {at(21), 100}})
	weeks := days.Weeks(finished)
	if got := Week.First(weeks.Start); !got.Equal(at(7)) {
		t.Errorf("첫 주 = %v", got)
	}
	want := []float64{4, math.NaN(), 6} // 14일의 주에는 거래가 없었다
	if len(weeks.Values) != len(want) {
		t.Fatalf("주 = %v, want %v", weeks.Values, want)
	}
	for i, value := range want {
		if got := weeks.Values[i]; got != value && !(math.IsNaN(got) && math.IsNaN(value)) {
			t.Errorf("%d번째 주 = %v, want %v", i, got, value)
		}
	}
	if !days.Weeks(Line{}).Empty() || !(Line{}).Weeks(finished).Empty() {
		t.Error("한쪽이 비어 있으면 비어야 한다")
	}
}

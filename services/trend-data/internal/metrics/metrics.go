// Package metrics는 관심도를 주와 월로 묶고 지표를 계산한다.
// 규칙은 contracts/README.md의 "계산 규칙"이고, 괄호의 번호는 그 목록의 번호다.
package metrics

import (
	"math"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

// Interval은 보기 단위다.
type Interval string

// 보기 단위.
const (
	Day   Interval = "day"
	Week  Interval = "week"
	Month Interval = "month"
)

// 주 단위로 받은 시계열의 한 칸
const weekly = 7

// Point는 한 칸의 값과 지표다. Start와 End는 값이 실제로 나타내는 날짜다. 계산할 수 없는 지표는 nil이다.
type Point struct {
	Date, Start, End time.Time
	Value            float64
	Average, YoY     *float64
}

// Range는 이어진 날짜 구간이다.
type Range struct{ Start, End time.Time }

type slot struct {
	date, start, end time.Time
	value            *float64 // 수집이 통째로 빠진 칸은 nil
}

// Resolution은 칸 하나가 실제로 나타내는 길이다. 주 단위로 받은 것은 일로 물어도 주다.
func Resolution(interval Interval, series interest.Series) Interval {
	if interval == Day && series.Step == weekly {
		return Week
	}
	return interval
}

// Calculate는 지표가 붙은 칸을 오래된 순서로 돌려준다.
func Calculate(interval Interval, series interest.Series) []Point {
	var slots []slot
	switch {
	case series.Step == weekly && interval != Month:
		slots = weekSlots(series)
	case interval == Day:
		slots = daySlots(series)
	default:
		slots = meanSlots(interval, series)
	}
	if interval != Day || series.Step == weekly {
		rescale(slots)
	}

	averages := make([]*float64, len(slots))
	if interval != Day || series.Step != weekly {
		averages = movingAverages(slots, map[Interval]int{Day: 7, Week: 13, Month: 3}[interval])
	}
	// 1년 전과 비교하는 값. 주는 13주 평균, 월은 그달의 값이다(7).
	compared := averages
	if interval == Month {
		compared = make([]*float64, len(slots))
		for i, slot := range slots {
			compared[i] = slot.value
		}
	}
	byDate := make(map[time.Time]*float64, len(slots))
	for i, slot := range slots {
		byDate[slot.date] = compared[i]
	}

	points := make([]Point, 0, len(slots))
	for i, slot := range slots {
		if slot.value == nil {
			continue
		}
		point := Point{Date: slot.date, Start: slot.start, End: slot.end, Value: *slot.value, Average: averages[i]}
		switch interval {
		case Week:
			point.YoY = change(compared[i], byDate[slot.date.AddDate(0, 0, -364)])
		case Month:
			point.YoY = change(compared[i], byDate[slot.date.AddDate(-1, 0, 0)])
		}
		points = append(points, point)
	}
	return points
}

// Missing은 공급원이 빠뜨린 구간이다(5).
func Missing(series interest.Series) []Range {
	ranges := []Range{}
	open := false
	for i, value := range series.Values {
		start := series.Start.AddDate(0, 0, i*series.Step)
		end := start.AddDate(0, 0, series.Step-1)
		switch {
		case value != nil:
			open = false
		case open:
			ranges[len(ranges)-1].End = end
		default:
			ranges = append(ranges, Range{start, end})
			open = true
		}
	}
	return ranges
}

func daySlots(series interest.Series) []slot {
	slots := make([]slot, len(series.Values))
	for i, value := range series.Values {
		date := series.Start.AddDate(0, 0, i)
		slots[i] = slot{date, date, date, value}
	}
	return slots
}

// weekSlots는 일요일에 시작하는 Google 주를 다음 날 월요일의 주에 붙인다.
func weekSlots(series interest.Series) []slot {
	slots := make([]slot, len(series.Values))
	for i, value := range series.Values {
		sunday := series.Start.AddDate(0, 0, i*weekly)
		slots[i] = slot{sunday.AddDate(0, 0, 1), sunday, sunday.AddDate(0, 0, 6), value}
	}
	return slots
}

// meanSlots는 날의 값을 주나 달로 묶어 평균을 낸다. 앞뒤가 잘린 칸은 버린다(2, 3).
func meanSlots(interval Interval, series interest.Series) []slot {
	var slots []slot
	last := series.End()
	start := series.Start
	if label := labelOf(interval, start); label.Before(start) {
		start = next(interval, label)
	}
	for ; ; start = next(interval, start) {
		end := next(interval, start).AddDate(0, 0, -1)
		if end.After(last) {
			return slots
		}
		sum, count := 0.0, 0
		for date := start; !date.After(end); date = date.AddDate(0, 0, 1) {
			if value := series.Values[daysBetween(series.Start, date)/series.Step]; value != nil {
				sum += *value
				count++
			}
		}
		current := slot{date: start, start: start, end: end}
		if count > 0 {
			mean := sum / float64(count)
			current.value = &mean
		}
		slots = append(slots, current)
	}
}

func daysBetween(from, to time.Time) int { return int(to.Sub(from) / (24 * time.Hour)) }

func labelOf(interval Interval, date time.Time) time.Time {
	if interval == Week {
		return date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
	}
	return date.AddDate(0, 0, 1-date.Day())
}

func next(interval Interval, label time.Time) time.Time {
	if interval == Week {
		return label.AddDate(0, 0, 7)
	}
	return label.AddDate(0, 1, 0)
}

// rescale은 가장 높은 칸을 100으로 다시 맞춘다. 모두 0이면 그대로 0이다(4).
func rescale(slots []slot) {
	peak := 0.0
	for _, slot := range slots {
		if slot.value != nil {
			peak = max(peak, *slot.value)
		}
	}
	for i, slot := range slots {
		if slot.value == nil {
			continue
		}
		value := 0.0
		if peak > 0 {
			value = round2(float64(*slot.value / peak * 100))
		}
		slots[i].value = &value
	}
}

// movingAverages는 끝에서 size칸이 모두 있을 때만 평균을 낸다. 오래된 날부터 더한다(6, 10).
func movingAverages(slots []slot, size int) []*float64 {
	averages := make([]*float64, len(slots))
next:
	for i := size - 1; i < len(slots); i++ {
		sum := 0.0
		for _, slot := range slots[i-size+1 : i+1] {
			if slot.value == nil {
				continue next
			}
			sum += *slot.value
		}
		average := round2(sum / float64(size))
		averages[i] = &average
	}
	return averages
}

// change는 past에서 current로 바뀐 비율(%)이다(7).
func change(current, past *float64) *float64 {
	if current == nil || past == nil || *past == 0 {
		return nil
	}
	percent := round2(float64((*current - *past) / *past * 100))
	return &percent
}

// round2는 JavaScript의 Math.round와 같게 반올림한다. math.Round는 음수의 절반을 반대로 보낸다(9).
// float64()는 ARM이 곱셈과 덧셈을 한 번에 계산해 끝자리가 달라지는 것을 막는다(10).
func round2(value float64) float64 {
	return math.Floor(float64(value*100)+0.5) / 100
}

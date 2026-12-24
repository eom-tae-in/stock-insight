// Package metrics는 일별 가격에서 주·월 가격과 지표를 계산한다.
// 규칙은 contracts/README.md의 "계산 규칙"이고, 번호는 그 목록의 번호다.
package metrics

import (
	"math"
	"time"
)

// Price는 분할을 반영한 하루 가격이다. TradedClose는 그날의 실제 종가다.
type Price struct {
	Date                   time.Time
	Open, High, Low, Close float64
	Volume                 float64
	TradedClose            float64
}

// Point는 한 칸(일, 주, 월)의 가격과 지표다. 계산할 수 없는 지표는 nil이다.
type Point struct {
	Price
	Average, YoY, Gap *float64
}

// Range는 이어진 날짜 구간이다.
type Range struct{ Start, End time.Time }

// Interval은 보기 단위다.
type Interval string

// 보기 단위.
const (
	Day   Interval = "day"
	Week  Interval = "week"
	Month Interval = "month"
)

// Calculate는 지표가 붙은 칸을 오래된 순서로 돌려준다.
// tradingDays는 이 종목이 거래될 수 있었던 날이고, 마지막 가격 뒤의 예정일도 들어 있어야 한다.
// 둘 다 날짜순이다.
func Calculate(interval Interval, tradingDays []time.Time, prices []Price) []Point {
	if len(prices) == 0 {
		return []Point{}
	}
	slots := groupSlots(interval, tradingDays, prices)
	size := map[Interval]int{Day: 7, Week: 13, Month: 3}[interval]
	averages := movingAverages(slots, size)

	// 1년 전과 비교하는 값. 주는 13주 평균, 월은 그달의 종가다(7).
	compared := averages
	if interval == Month {
		compared = make([]*float64, len(slots))
		for i, slot := range slots {
			if slot.price != nil {
				compared[i] = &slot.price.Close
			}
		}
	}
	byLabel := make(map[time.Time]*float64, len(slots))
	for i, slot := range slots {
		byLabel[slot.label] = compared[i]
	}

	points := make([]Point, 0, len(slots))
	for i, slot := range slots {
		if slot.price == nil {
			continue
		}
		point := Point{Price: *slot.price, Average: averages[i]}
		point.Date = slot.label
		switch interval {
		case Week:
			point.YoY = change(compared[i], byLabel[slot.label.AddDate(0, 0, -364)])
			point.Gap = change(&slot.price.Close, averages[i])
		case Month:
			point.YoY = change(compared[i], byLabel[slot.label.AddDate(-1, 0, 0)])
		}
		points = append(points, point)
	}
	return points
}

// Missing은 거래일인데 가격이 없는 구간이다. 마지막 가격보다 뒤는 아직 오지 않은 날이라 넣지 않는다(5).
func Missing(tradingDays []time.Time, prices []Price) []Range {
	ranges := []Range{}
	if len(prices) == 0 {
		return ranges
	}
	open, next := false, 0
	for _, date := range arrived(tradingDays, prices) {
		for next < len(prices) && prices[next].Date.Before(date) {
			next++
		}
		switch {
		case next < len(prices) && prices[next].Date.Equal(date):
			open = false
		case open:
			ranges[len(ranges)-1].End = date
		default:
			ranges = append(ranges, Range{date, date})
			open = true
		}
	}
	return ranges
}

type slot struct {
	label time.Time
	price *Price // 수집이 통째로 빠진 칸은 nil
}

func groupSlots(interval Interval, tradingDays []time.Time, prices []Price) []slot {
	last := prices[len(prices)-1].Date
	if interval == Day {
		tradingDays = arrived(tradingDays, prices)
	}
	var slots []slot
	next := 0
	for start := 0; start < len(tradingDays); {
		label := labelOf(interval, tradingDays[start])
		end := start + 1
		for end < len(tradingDays) && labelOf(interval, tradingDays[end]).Equal(label) {
			end++
		}
		// 이 칸의 마지막 거래 예정일이 아직 오지 않았으면 끝나지 않은 칸이다(2).
		if tradingDays[end-1].After(last) {
			break
		}
		current := slot{label: label}
		for _, date := range tradingDays[start:end] {
			for next < len(prices) && prices[next].Date.Before(date) {
				next++
			}
			if next < len(prices) && prices[next].Date.Equal(date) {
				current.add(prices[next])
			}
		}
		slots = append(slots, current)
		start = end
	}
	return slots
}

func (s *slot) add(price Price) {
	if s.price == nil {
		s.price = &price
		return
	}
	s.price.High = max(s.price.High, price.High)
	s.price.Low = min(s.price.Low, price.Low)
	s.price.Close = price.Close
	s.price.TradedClose = price.TradedClose
	s.price.Volume += price.Volume
}

func arrived(tradingDays []time.Time, prices []Price) []time.Time {
	last := prices[len(prices)-1].Date
	for i, date := range tradingDays {
		if date.After(last) {
			return tradingDays[:i]
		}
	}
	return tradingDays
}

func labelOf(interval Interval, date time.Time) time.Time {
	switch interval {
	case Week:
		return date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
	case Month:
		return date.AddDate(0, 0, 1-date.Day())
	default:
		return date
	}
}

// movingAverages는 끝에서 size칸이 모두 있을 때만 평균을 낸다. 오래된 날부터 더한다(6, 10).
func movingAverages(slots []slot, size int) []*float64 {
	averages := make([]*float64, len(slots))
next:
	for i := size - 1; i < len(slots); i++ {
		sum := 0.0
		for _, slot := range slots[i-size+1 : i+1] {
			if slot.price == nil {
				continue next
			}
			sum += slot.price.Close
		}
		average := round2(sum / float64(size))
		averages[i] = &average
	}
	return averages
}

// change는 past에서 current로 바뀐 비율(%)이다(7, 8).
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

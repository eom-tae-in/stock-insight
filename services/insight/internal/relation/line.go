// Package relation은 관심도와 주가가 같이 움직였는지 계산한다. 규칙은 ADR-0011과 ADR-0030에 있다.
package relation

import (
	"math"
	"time"
)

// Unit은 한 칸의 길이다. 네이버는 일, Google이 들어가면 주다.
type Unit int

// 칸의 길이.
const (
	Day Unit = iota
	Week
)

// week는 한 주가 몇 칸인지다. 변화는 늘 한 주 전과 비교한다.
func (u Unit) week() int {
	if u == Day {
		return 7
	}
	return 1
}

// perWeek는 한 주에 비교하는 값이 몇 개인지다. 일 단위는 거래일마다 하나다.
func (u Unit) perWeek() int {
	if u == Day {
		return 5
	}
	return 1
}

const monday = 4 // 1970-01-05

// Index는 날짜가 몇 번째 칸인지다. 주는 월요일에 시작한다.
func (u Unit) Index(date time.Time) int {
	days := int(math.Floor(float64(date.Unix()) / 86400))
	if u == Day {
		return days
	}
	return int(math.Floor(float64(days-monday) / 7))
}

// First와 Last는 칸이 담는 첫날과 마지막 날이다.
func (u Unit) First(index int) time.Time {
	if u == Week {
		index = index*7 + monday
	}
	return time.Unix(int64(index)*86400, 0).UTC()
}

// Last는 칸이 담는 마지막 날이다.
func (u Unit) Last(index int) time.Time {
	if u == Week {
		return u.First(index).AddDate(0, 0, 6)
	}
	return u.First(index)
}

// Line은 이어진 칸의 값이다. 값이 없는 칸은 NaN이다.
type Line struct {
	Start  int
	Values []float64
}

// Point는 날짜가 붙은 값이다. 주는 월요일 날짜다.
type Point struct {
	Date  time.Time
	Value float64
}

// NewLine은 날짜순인 값을 칸에 놓는다.
func NewLine(unit Unit, points []Point) Line {
	if len(points) == 0 {
		return Line{}
	}
	start := unit.Index(points[0].Date)
	line := blank(start, unit.Index(points[len(points)-1].Date))
	for _, point := range points {
		line.Values[unit.Index(point.Date)-start] = point.Value
	}
	return line
}

func blank(start, end int) Line {
	line := Line{start, make([]float64, max(0, end-start+1))}
	for i := range line.Values {
		line.Values[i] = math.NaN()
	}
	return line
}

// Empty는 값이 하나도 없는지다.
func (l Line) Empty() bool { return len(l.Values) == 0 }

// End는 마지막 칸이다.
func (l Line) End() int { return l.Start + len(l.Values) - 1 }

// At은 칸의 값이다. 없으면 NaN이다.
func (l Line) At(index int) float64 {
	if index < l.Start || index > l.End() {
		return math.NaN()
	}
	return l.Values[index-l.Start]
}

// difference는 step칸 전과의 차이다. 관심도는 0일 수 있어 비율 대신 차이를 쓴다.
func (l Line) difference(step int) Line {
	return l.compare(step, func(now, before float64) float64 { return now - before })
}

// growth는 step칸 전부터의 변화율이다. 전의 값이 0이면 NaN이다.
func (l Line) growth(step int) Line {
	return l.compare(step, func(now, before float64) float64 {
		if before == 0 {
			return math.NaN()
		}
		return now/before - 1
	})
}

func (l Line) compare(step int, change func(now, before float64) float64) Line {
	result := blank(l.Start+step, l.End())
	for i := range result.Values {
		result.Values[i] = change(l.Values[i+step], l.Values[i])
	}
	return result
}

// minus는 다른 줄을 뺀다.
func (l Line) minus(other Line) Line {
	result := blank(l.Start, l.End())
	for i, value := range l.Values {
		result.Values[i] = value - other.At(l.Start+i)
	}
	return result
}

// Weeks는 일 값을 주로 묶어 그 주의 마지막 값을 남긴다. finished에 값이 있는 주, 곧 끝난 주만 만든다.
func (l Line) Weeks(finished Line) Line {
	if l.Empty() || finished.Empty() {
		return Line{}
	}
	week := func(day int) int { return Week.Index(Day.First(day)) }
	result := blank(max(week(l.Start), finished.Start), min(week(l.End()), finished.End()))
	for i, value := range l.Values {
		at := week(l.Start+i) - result.Start
		if at >= 0 && at < len(result.Values) && !math.IsNaN(value) && !math.IsNaN(finished.At(at+result.Start)) {
			result.Values[at] = value
		}
	}
	return result
}

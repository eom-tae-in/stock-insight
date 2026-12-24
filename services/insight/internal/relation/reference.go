package relation

import (
	"math"
	"time"
)

// 근거 보기의 참고 값에 쓰는 숫자(ADR-0011, ADR-0030).
const (
	year          = 52 // 주
	quarter       = 13
	surgeSpread   = 2  // 직전 52주 평균보다 표준편차의 몇 배를 넘어야 급증인지
	enoughSurges  = 10 // 이보다 적으면 "횟수 부족"
	minimumTrend  = 2 * year
	minimumCycles = year
)

// Weekly는 한 시계열의 주 값과 수집 서비스가 계산한 지표다. 없는 값은 NaN이다.
type Weekly struct{ Value, Average, YoY Line }

// Surge는 관심도가 크게 뛴 뒤 한 주의 주가다.
type Surge struct {
	Count   int
	Enough  bool
	Average *float64 // %
	WinRate *float64 // %
	Period  Period
}

// Trend는 13주 평균의 13주 변화율끼리의 상관이다.
type Trend struct {
	Correlation *float64
	Period      Period
}

// Cycle은 전년 대비 방향이 같았던 주의 비율과 지금 국면이다.
type Cycle struct {
	Match         *float64 // %
	InterestPhase *string
	PricePhase    *string
	Period        Period
}

// Up과 Down은 전년과 비교한 국면이다.
const (
	Up   = "UP"
	Down = "DOWN"
)

// Surges는 급증한 뒤 한 주의 수익률을 모은다. 이어진 급증은 첫 주만 센다.
func Surges(interest, price Line, index *Index) Surge {
	returns := price.growth(1)
	if index != nil {
		returns = returns.minus(index.growth)
	}
	first := max(interest.Start+year, returns.Start-1)
	last := min(interest.End(), returns.End()-1)
	result := Surge{Period: weeks(first, last)}
	sum, wins := 0.0, 0
	before := false
	for i := interest.Start + year; i <= last; i++ {
		surged := surged(interest, i)
		if after := returns.At(i + 1); surged && !before && !math.IsNaN(after) {
			result.Count++
			sum += after
			if after > 0 {
				wins++
			}
		}
		before = surged
	}
	result.Enough = result.Count >= enoughSurges
	if result.Count > 0 {
		average := Round(sum / float64(result.Count) * 100)
		rate := Round(float64(wins) / float64(result.Count) * 100)
		result.Average, result.WinRate = &average, &rate
	}
	return result
}

func surged(interest Line, at int) bool {
	sum, squares, count := 0.0, 0.0, 0.0
	for i := at - year; i < at; i++ {
		if value := interest.At(i); !math.IsNaN(value) {
			sum, squares, count = sum+value, squares+float64(value*value), count+1
		}
	}
	if count < year*fullest {
		return false
	}
	mean := sum / count
	spread := math.Sqrt(max(0, squares/count-float64(mean*mean)))
	return interest.At(at) > mean+float64(surgeSpread*spread)+1e-9 // 늘 같은 값이 계산 오차로 급증이 되지 않게 한다
}

// Trends는 긴 흐름이 같았는지 본다. 데이터가 2년보다 짧으면 상관이 nil이다.
func Trends(interest, price Weekly, index *Weekly) Trend {
	first := max(interest.Value.Start, price.Value.Start)
	last := min(interest.Value.End(), price.Value.End())
	result := Trend{Period: weeks(first, last)}
	if last-first+1 < minimumTrend {
		return result
	}
	left, right := interest.Average.growth(quarter), price.Average.growth(quarter)
	if index != nil {
		right = right.minus(index.Average.growth(quarter))
	}
	var a, b []float64
	for i := first; i <= last; i++ {
		if x, y := left.At(i), right.At(i); !math.IsNaN(x) && !math.IsNaN(y) {
			a, b = append(a, x), append(b, y)
		}
	}
	if len(a) < year {
		return result
	}
	if correlation, _ := spearman(a, b, 1); !math.IsNaN(correlation) {
		correlation = Round(correlation)
		result.Correlation = &correlation
	}
	return result
}

// Cycles는 전년 대비 방향을 비교한다. 시장 수익률은 빼지 않는다.
func Cycles(interest, price Weekly) Cycle {
	first := max(interest.YoY.Start, price.YoY.Start)
	last := min(interest.YoY.End(), price.YoY.End())
	for first < last && math.IsNaN(interest.YoY.At(first)*price.YoY.At(first)) {
		first++ // 전년이 없는 첫해를 뺀다
	}
	result := Cycle{
		Period: weeks(first, last), InterestPhase: phase(interest.YoY), PricePhase: phase(price.YoY),
	}
	same, count := 0, 0
	for i := first; i <= last; i++ {
		// 0은 위도 아래도 아니므로 세지 않는다.
		if product := interest.YoY.At(i) * price.YoY.At(i); !math.IsNaN(product) && product != 0 {
			count++
			if product > 0 {
				same++
			}
		}
	}
	if count >= minimumCycles {
		match := Round(float64(same) / float64(count) * 100)
		result.Match = &match
	}
	return result
}

func phase(yoy Line) *string {
	if yoy.Empty() {
		return nil
	}
	result := Up
	switch latest := yoy.At(yoy.End()); {
	case math.IsNaN(latest) || latest == 0:
		return nil
	case latest < 0:
		result = Down
	}
	return &result
}

// weeks는 주 번호를 날짜로 바꾼다. 겹치는 주가 없으면 비어 있다.
func weeks(first, last int) Period {
	if last < first {
		return Period{}
	}
	return Period{From: Week.First(first), To: Week.Last(last)}
}

// Empty는 기간이 없는지다.
func (p Period) Empty() bool { return p.From.Equal(time.Time{}) }

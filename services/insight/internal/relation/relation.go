package relation

import (
	"math"
	"slices"
	"time"

	"gonum.org/v1/gonum/stat"
	"gonum.org/v1/gonum/stat/distuv"
)

// 판정과 신뢰도. 값은 contracts/insight/api/openapi.yaml과 같다.
const (
	Clear            = "CLEAR"
	Moderate         = "MODERATE"
	None             = "NONE"
	InsufficientData = "INSUFFICIENT_DATA"

	High = "HIGH"
	Low  = "LOW"

	Same     = "SAME"
	Opposite = "OPPOSITE"
)

// 판정 기준(ADR-0011, ADR-0030).
const (
	ClearCorrelation    = 0.4
	ModerateCorrelation = 0.2
	// FalseDiscoveryRate는 신뢰도 "보통"의 기준이다. 우연히 통과할 비율이 이 아래여야 한다.
	FalseDiscoveryRate = 0.10
	// highConfidence는 신뢰도 "높음"의 기준이다.
	highConfidence = 0.05

	maxLag  = 4 // 주
	lags    = 2*maxLag + 1
	minLag  = 10   // 시차 하나를 계산하는 데 필요한 표본(주)
	fullest = 0.75 // 최소 기간에서 휴장일을 빼고 남아야 하는 비율
)

// MinimumDays는 분석 기간의 최소 일수다.
func (u Unit) MinimumDays() int {
	if u == Day {
		return 183
	}
	return 365
}

// defaultFrom은 기본 기간의 첫 칸이다. 일은 1년, 주는 2년이다.
func (u Unit) defaultFrom(to int) int {
	if u == Day {
		return u.Index(u.First(to).AddDate(-1, 0, 1))
	}
	return to - 103
}

// DefaultPeriod는 last에 끝나는 기본 기간이다.
func (u Unit) DefaultPeriod(last time.Time) Period {
	to := u.Index(last)
	if u.Last(to).After(last) {
		to--
	}
	return Period{u.First(u.defaultFrom(to)), u.Last(to)}
}

// late는 고른 기간의 끝에 데이터가 아직 오지 않은 것으로 봐 주는 칸 수다. Google은 길면 4주마다 받는다.
func (u Unit) late() int {
	if u == Day {
		return 14
	}
	return 5
}

// Period는 분석 기간이다. 끝날도 들어간다.
type Period struct{ From, To time.Time }

// Lag는 시차 하나의 상관이다. 양수면 관심도가 먼저다.
type Lag struct {
	Weeks       int
	Correlation float64
	covered     float64 // 비교한 주
	sample      float64 // 겹친 만큼 줄인 표본
}

// Result는 한 쌍을 계산한 것이다. Judge로 판정한다.
type Result struct {
	Period Period
	// Enough가 거짓이면 데이터가 모자라다. 그때는 아래에 Sample만 있다.
	Enough      bool
	Sample      float64 // 겹치지 않게 센 표본(주)
	Lags        []Lag
	LagWeeks    int
	Correlation float64
	// Chance는 관계가 없을 때 이만한 상관이 나올 확률이다. 시차 9개를 본 것까지 반영했다.
	Chance float64
}

// Interest는 여러 종목과 비교하려고 준비한 관심도다.
type Interest struct {
	unit   Unit
	line   Line
	change Line
}

// NewInterest는 관심도의 주간 변화를 미리 계산한다.
func NewInterest(unit Unit, line Line) *Interest {
	return &Interest{unit, line, line.difference(unit.week())}
}

// Index는 시장 지수다.
type Index struct{ growth Line }

// NewIndex는 지수의 주간 수익률을 미리 계산한다.
func NewIndex(unit Unit, line Line) *Index { return &Index{line.growth(unit.week())} }

// Relate는 관심도의 주간 변화와 주가의 주간 수익률을 시차마다 비교한다.
// index가 있으면 시장 수익률을 뺀다. period가 nil이면 최근 데이터의 기본 기간이다.
func (x *Interest) Relate(price Line, index *Index, period *Period) Result {
	unit := x.unit
	if x.line.Empty() || price.Empty() {
		if period != nil {
			return Result{Period: *period}
		}
		return Result{}
	}
	arrived := min(x.line.End(), price.End())
	from, to := unit.defaultFrom(arrived), arrived
	result := Result{}
	if period != nil {
		from, to = unit.Index(period.From), unit.Index(period.To)
		if unit.First(from).Before(period.From) {
			from++ // 통째로 들어가는 주만 쓴다
		}
		if unit.Last(to).After(period.To) {
			to--
		}
		result.Period = *period
	}
	first := max(from, x.line.Start, price.Start)
	if period == nil {
		result.Period = Period{unit.First(min(first, to)), unit.Last(to)}
	}
	end := to
	if to-arrived > unit.late() {
		end = arrived
	}

	returns := price.growth(unit.week())
	if index != nil {
		returns = returns.minus(index.growth)
	}
	all := make([]Lag, 0, lags)
	left, right := make([]float64, 0, to-from+1), make([]float64, 0, to-from+1)
	for weeks := -maxLag; weeks <= maxLag; weeks++ {
		left, right = left[:0], right[:0]
		for i := from; i <= min(to, returns.End()); i++ {
			a, b := x.change.At(i-weeks*unit.week()), returns.At(i)
			if !math.IsNaN(a) && !math.IsNaN(b) {
				left, right = append(left, a), append(right, b)
			}
		}
		covered := float64(len(left)) / float64(unit.perWeek())
		if weeks == 0 {
			result.Sample = covered
		}
		if covered < minLag {
			continue
		}
		if correlation, sample := spearman(left, right, unit.perWeek()); !math.IsNaN(correlation) {
			all = append(all, Lag{weeks, correlation, covered, sample})
		}
	}
	days := int(unit.Last(end).Sub(unit.First(first)).Hours()/24) + 1
	if days < unit.minimumSpan() || result.Sample < fullest*float64(unit.MinimumDays())/7 || len(all) == 0 {
		return result
	}
	best := all[0]
	for _, lag := range all[1:] {
		// 크기가 같으면 0에 가까운 시차를 고른다.
		if a, b := math.Abs(lag.Correlation), math.Abs(best.Correlation); a > b || a == b && abs(lag.Weeks) < abs(best.Weeks) {
			best = lag
		}
	}
	result.Enough, result.Lags = true, all
	result.Sample, result.LagWeeks, result.Correlation = best.covered, best.Weeks, best.Correlation
	result.Chance = min(1, lags*chance(best.Correlation, best.sample))
	return result
}

// minimumSpan은 데이터가 이어져야 하는 일수다. 주는 통째로 들어간 것만 세므로 앞뒤로 잘린 한 주를 봐준다.
func (u Unit) minimumSpan() int {
	if u == Day {
		return u.MinimumDays()
	}
	return u.MinimumDays() - 13
}

func abs(value int) int { return max(value, -value) }

// chance는 관계가 없을 때 이보다 큰 상관이 나올 확률이다(양쪽).
func chance(correlation, sample float64) float64 {
	rest := 1 - correlation*correlation
	if rest <= 0 {
		return 0
	}
	t := math.Abs(correlation) * math.Sqrt((sample-2)/rest)
	return 2 * distuv.StudentsT{Mu: 0, Sigma: 1, Nu: sample - 2}.CDF(-t)
}

// spearman은 순위 상관과, 이웃한 값이 겹치는 만큼 줄인 표본 수다. 한쪽이 모두 같은 값이면 NaN이다.
func spearman(left, right []float64, perWeek int) (correlation, sample float64) {
	a, b := ranks(left), ranks(right)
	if constant(a) || constant(b) {
		return math.NaN(), 0
	}
	return max(-1, min(1, stat.Correlation(a, b, nil))), float64(len(a)) / overlap(a, perWeek)
}

// overlap은 관계가 없을 때 상관의 분산이 겹침 때문에 몇 배가 되는지다(Bartlett).
// 주간 수익률은 날마다 하루씩만 바뀌므로 k일 떨어진 두 값은 1 − k/5만큼 닮았고, 5일부터는 겹치지 않는다.
// 관심도의 변화가 얼마나 닮았는지는 데이터에서 잰다. 늘 1과 perWeek 사이다.
func overlap(ranks []float64, perWeek int) float64 {
	mean := stat.Mean(ranks, nil)
	total := 0.0
	for _, rank := range ranks {
		total += float64((rank - mean) * (rank - mean))
	}
	factor := 1.0
	for k := 1; k < perWeek; k++ {
		shared := 0.0
		for i := k; i < len(ranks); i++ {
			shared += float64((ranks[i] - mean) * (ranks[i-k] - mean))
		}
		factor += 2 * (1 - float64(k)/float64(perWeek)) * shared / total
	}
	return max(1, min(float64(perWeek), factor))
}

func constant(values []float64) bool {
	return !slices.ContainsFunc(values, func(value float64) bool { return value != values[0] })
}

// ranks는 순위를 매긴다. 같은 값은 순위의 평균을 나눠 갖는다.
func ranks(values []float64) []float64 {
	type entry struct {
		value float64
		at    int
	}
	order := make([]entry, len(values))
	for i, value := range values {
		order[i] = entry{value, i}
	}
	slices.SortFunc(order, func(a, b entry) int {
		switch {
		case a.value < b.value:
			return -1
		case a.value > b.value:
			return 1
		}
		return 0
	})
	result := make([]float64, len(values))
	for start := 0; start < len(order); {
		end := start + 1
		for end < len(order) && order[end].value == order[start].value {
			end++
		}
		for _, item := range order[start:end] {
			result[item.at] = float64(start+end-1) / 2
		}
		start = end
	}
	return result
}

// Verdict는 화면에 보일 판정이다. 데이터가 모자라면 LagWeeks와 Correlation이 nil이다.
type Verdict struct {
	Verdict, Confidence string
	Direction           *string
	LagWeeks            *int
	Correlation         *float64
}

// Judge는 우연일 확률로 신뢰도를 정하고 판정한다. 후보가 여럿이면 Adjust로 고친 확률을 준다.
func (r Result) Judge(chance float64) Verdict {
	if !r.Enough {
		return Verdict{Verdict: InsufficientData, Confidence: Low}
	}
	// 보이는 숫자와 판정이 어긋나지 않게 반올림한 값으로 판정한다.
	correlation, weeks := Round(r.Correlation), r.LagWeeks
	verdict := Verdict{Verdict: None, Confidence: Low, LagWeeks: &weeks, Correlation: &correlation}
	switch {
	case chance <= highConfidence:
		verdict.Confidence = High
	case chance <= FalseDiscoveryRate:
		verdict.Confidence = Moderate
	}
	size := math.Abs(correlation)
	switch {
	case size >= ClearCorrelation && verdict.Confidence == High:
		verdict.Verdict = Clear
	case size >= ModerateCorrelation && verdict.Confidence != Low:
		verdict.Verdict = Moderate
	default:
		return verdict
	}
	direction := Same
	if correlation < 0 {
		direction = Opposite
	}
	verdict.Direction = &direction
	return verdict
}

// Adjust는 후보를 여럿 본 만큼 확률을 올린다(Benjamini-Hochberg). 이 값이 q 이하인 것을 고르면
// 그 가운데 우연히 통과한 비율이 평균 q를 넘지 않는다.
func Adjust(chances []float64) []float64 {
	order := make([]int, len(chances))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		switch {
		case chances[a] < chances[b]:
			return -1
		case chances[a] > chances[b]:
			return 1
		}
		return a - b
	})
	result := make([]float64, len(chances))
	lowest := 1.0
	for i := len(order) - 1; i >= 0; i-- {
		lowest = min(lowest, chances[order[i]]*float64(len(chances))/float64(i+1))
		result[order[i]] = lowest
	}
	return result
}

// Round는 소수 둘째 자리까지 반올림한다. 음수의 절반은 0에 가까운 쪽이다(contracts/README.md의 9번).
func Round(value float64) float64 {
	return (math.Floor(float64(value*100)+0.5) + 0) / 100
}

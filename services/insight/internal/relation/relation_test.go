package relation

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 5e-5 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// 손으로 확인한 예시. 첫 줄은 위키백과의 Spearman 예시로 1 − 6·194 ÷ (10·99) = −29/165다.
func TestSpearman(t *testing.T) {
	tests := []struct {
		name        string
		left, right []float64
		want        float64
	}{
		{"널리 쓰는 예시", []float64{106, 100, 86, 101, 99, 103, 97, 113, 112, 110}, []float64{7, 27, 2, 50, 28, 29, 20, 12, 6, 17}, -29.0 / 165},
		{"순서가 같음", []float64{1, 2, 3, 4}, []float64{1, 10, 11, 1000}, 1},
		{"순서가 반대", []float64{1, 2, 3, 4}, []float64{9, 7, 0, -5}, -1},
		{"하나만 어긋남: 1 − 6·2 ÷ (5·24)", []float64{1, 2, 3, 4, 5}, []float64{1, 2, 3, 5, 4}, 0.9},
		{"같은 값은 순위를 나눠 갖는다: 4.5 ÷ √(4.5·5)", []float64{1, 2, 2, 4}, []float64{1, 2, 3, 4}, 4.5 / math.Sqrt(4.5*5)},
		{"한쪽이 늘 같음", []float64{3, 3, 3}, []float64{1, 2, 3}, math.NaN()},
	}
	for _, tt := range tests {
		got, _ := spearman(tt.left, tt.right, 1)
		if math.IsNaN(tt.want) != math.IsNaN(got) {
			t.Errorf("%s: %v", tt.name, got)
		} else if !math.IsNaN(got) {
			near(t, tt.name, got, tt.want)
		}
	}
}

// t 분포표의 값으로 확인한다. 자유도 10에서 양쪽 5%는 2.228, 1%는 3.169다.
func TestChance(t *testing.T) {
	for _, tt := range []struct{ t, want float64 }{{2.228, 0.05}, {3.169, 0.01}, {0, 1}} {
		correlation := tt.t / math.Sqrt(10+tt.t*tt.t)
		if got := chance(correlation, 12); math.Abs(got-tt.want) > 1e-4 {
			t.Errorf("chance(t=%v) = %v, want %v", tt.t, got, tt.want)
		}
	}
	near(t, "완전한 상관", chance(1, 12), 0)
}

func TestAdjust(t *testing.T) {
	// 5·0.01/1, 5·0.02/2, 5·0.03/3 → 0.05, 5·0.5/4 = 0.625, 5·0.9/5 = 0.9
	want := []float64{0.625, 0.05, 0.05, 0.9, 0.05}
	for i, got := range Adjust([]float64{0.5, 0.01, 0.03, 0.9, 0.02}) {
		near(t, fmt.Sprint(i), got, want[i])
	}
	if len(Adjust(nil)) != 0 {
		t.Error("빈 후보")
	}
}

func TestJudge(t *testing.T) {
	tests := []struct {
		correlation, chance float64
		want                string
	}{
		{0.4, 0.05, "CLEAR HIGH SAME"},
		{-0.41, 0.01, "CLEAR HIGH OPPOSITE"},
		{0.395, 0.01, "CLEAR HIGH SAME"}, // 0.4로 보이므로 0.4로 판정한다
		{0.39, 0.01, "MODERATE HIGH SAME"},
		{0.6, 0.06, "MODERATE MODERATE SAME"},
		{-0.2, 0.1, "MODERATE MODERATE OPPOSITE"},
		{0.19, 0.001, "NONE HIGH -"},
		{0.6, 0.11, "NONE LOW -"},
	}
	for _, tt := range tests {
		verdict := Result{Enough: true, Correlation: tt.correlation}.Judge(tt.chance)
		direction := "-"
		if verdict.Direction != nil {
			direction = *verdict.Direction
		}
		if got := fmt.Sprint(verdict.Verdict, " ", verdict.Confidence, " ", direction); got != tt.want {
			t.Errorf("Judge(%v, %v) = %s, want %s", tt.correlation, tt.chance, got, tt.want)
		}
	}
	if verdict := (Result{}).Judge(0); verdict.Verdict != InsufficientData || verdict.LagWeeks != nil || verdict.Correlation != nil {
		t.Errorf("데이터 부족: %+v", verdict)
	}
}

func TestRound(t *testing.T) {
	for value, want := range map[float64]float64{3.125: 3.13, -3.125: -3.12, 0.004: 0, -0.004: 0} {
		if got := Round(value); got != want || math.Signbit(got) != (want < 0) {
			t.Errorf("Round(%v) = %v, want %v", value, got, want)
		}
	}
}

func TestUnit(t *testing.T) {
	sunday := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	week := Week.Index(sunday)
	if first, last := Week.First(week), Week.Last(week); first != sunday.AddDate(0, 0, -6) || last != sunday {
		t.Errorf("%v %v", first, last)
	}
	if Week.Index(sunday.AddDate(0, 0, 1)) != week+1 {
		t.Error("월요일은 다음 주다")
	}
	if Day.First(Day.Index(sunday)) != sunday {
		t.Error("일")
	}
}

// market은 평일만 있는 가격을 만든다. weekly(i)는 i번째 날에 끝나는 한 주의 수익률이다.
type market struct {
	start, days int
	random      *rand.Rand
}

func (m market) weekday(i int) bool { return Day.First(i).Weekday()%6 != 0 }

func (m market) walk(volatility float64) Line {
	line := blank(m.start, m.start+m.days-1)
	price := 100.0
	for i := range line.Values {
		if m.weekday(m.start + i) {
			price *= math.Exp(m.random.NormFloat64() * volatility)
			line.Values[i] = price
		}
	}
	return line
}

// search는 천천히 변하고, 요일마다 다르고, 가끔 크게 뛰는 검색량이다.
func (m market) search() Line {
	line := blank(m.start, m.start+m.days-1)
	level, spike := 0.0, 0.0
	for i := range line.Values {
		level = 0.97*level + 0.1*m.random.NormFloat64()
		spike *= 0.7
		if m.random.Float64() < 0.01 {
			spike += 2 * m.random.Float64()
		}
		week := 0.2 * math.Sin(2*math.Pi*float64(i)/7)
		line.Values[i] = math.Exp(level + spike + week + 0.05*m.random.NormFloat64())
	}
	return line
}

func newMarket(days int, seed uint64) market {
	return market{Day.Index(time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC)), days, rand.New(rand.NewPCG(seed, 1))} //nolint:gosec // 검사용 난수
}

// follow는 관심도의 주간 변화를 weeks주 뒤에 따라가는 주가다. 시장도 함께 오르내린다.
func (m market) follow(interest, index Line, weeks int, strength float64) Line {
	line := blank(m.start, m.start+m.days-1)
	change := interest.difference(1)
	price := 100.0
	for i := range line.Values {
		at := m.start + i
		if move := change.At(at - 7*weeks); !math.IsNaN(move) {
			price *= math.Exp(strength * move)
		}
		if m.weekday(at) {
			line.Values[i] = price * index.At(at) / 100
		}
	}
	return line
}

func TestRelateFindsLagAndDirection(t *testing.T) {
	m := newMarket(800, 3)
	interest, index := m.search(), m.walk(0.02)
	for weeks := -4; weeks <= 4; weeks++ {
		for _, strength := range []float64{0.05, -0.05} {
			price := m.follow(interest, index, weeks, strength)
			result := NewInterest(Day, interest).Relate(price, NewIndex(Day, index), nil)
			verdict := result.Judge(result.Chance)
			want := Same
			if strength < 0 {
				want = Opposite
			}
			if verdict.Verdict != Clear || *verdict.LagWeeks != weeks || *verdict.Direction != want || math.Abs(*verdict.Correlation) < 0.95 {
				t.Errorf("%d주 %v: %+v", weeks, strength, result)
			}
		}
	}
}

func TestRelateRemovesMarket(t *testing.T) {
	m := newMarket(800, 5)
	interest := m.search()
	flat := blank(m.start, m.start+m.days-1)
	for i := range flat.Values {
		flat.Values[i] = 100
	}
	index := m.follow(interest, flat, 0, 0.3) // 시장 전체가 관심도를 따라간다
	price := m.walk(0.01)
	for i := range price.Values {
		price.Values[i] *= index.Values[i]
	}
	x := NewInterest(Day, interest)
	absolute, excess := x.Relate(price, nil, nil), x.Relate(price, NewIndex(Day, index), nil)
	if absolute.Judge(absolute.Chance).Verdict != Clear || excess.Judge(excess.Chance).Verdict != None {
		t.Errorf("절대 %+v\n시장 대비 %+v", absolute, excess)
	}
}

// 항상 참인 성질: 크기를 바꿔도 같고, 순서만 바꾸지 않으면 같다.
func TestRelateInvariants(t *testing.T) {
	m := newMarket(800, 7)
	interest, index, price := m.search(), m.walk(0.01), m.walk(0.02)
	x := NewInterest(Day, interest).Relate(price, NewIndex(Day, index), nil)
	scale := func(line Line, factor float64) Line {
		values := slices.Clone(line.Values)
		for i := range values {
			values[i] *= factor
		}
		return Line{line.Start, values}
	}
	y := NewInterest(Day, scale(interest, 0.25)).Relate(scale(price, 50), NewIndex(Day, scale(index, 2)), nil)
	near(t, "최고점과 통화가 바뀌어도 같다", y.Correlation, x.Correlation)
	if x.LagWeeks != y.LagWeeks || len(x.Lags) != 9 {
		t.Errorf("%+v\n%+v", x, y)
	}
	for _, lag := range x.Lags {
		if math.Abs(lag.Correlation) > math.Abs(x.Correlation) || x.Chance < 0 || x.Chance > 1 {
			t.Errorf("%+v", x)
		}
	}
}

func TestPeriods(t *testing.T) {
	m := newMarket(800, 9)
	interest, price := m.search(), m.walk(0.02)
	last := m.start + m.days - 1 // 2027-03-16, 화요일
	date := func(text string) time.Time {
		parsed, err := time.Parse(time.DateOnly, text)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	cut := func(line Line, from, to int) Line {
		return Line{from, line.Values[from-line.Start : to-line.Start+1]}
	}
	check := func(name string, result Result, enough bool, from, to string) {
		t.Helper()
		if result.Enough != enough || result.Period != (Period{date(from), date(to)}) {
			t.Errorf("%s: %v %v", name, result.Enough, result.Period)
		}
	}
	x := NewInterest(Day, interest)
	check("기본은 최근 1년", x.Relate(price, nil, nil), true, "2026-03-17", "2027-03-16")
	check("늦게 온 쪽에 맞춘다", x.Relate(cut(price, m.start, last-4), nil, nil), true, "2026-03-13", "2027-03-12")
	check("여섯 달", x.Relate(cut(price, last-182, last), nil, nil), true, "2026-09-15", "2027-03-16")
	check("여섯 달에서 하루 모자람", x.Relate(cut(price, last-181, last), nil, nil), false, "2026-09-16", "2027-03-16")
	chosen := Period{date("2025-09-01"), date("2026-03-02")}
	check("고른 기간", x.Relate(price, nil, &chosen), true, "2025-09-01", "2026-03-02")
	recent := Period{Day.First(last - 180), Day.First(last + 2)}
	if !x.Relate(price, nil, &recent).Enough {
		t.Error("이틀 늦은 데이터는 봐준다")
	}
	old := Period{date("2024-06-01"), date("2025-03-01")}
	if result := x.Relate(price, nil, &old); result.Enough || result.Sample > 9 {
		t.Errorf("데이터가 없는 기간: %+v", result)
	}
	if result := x.Relate(Line{}, nil, nil); result.Enough {
		t.Error("가격이 없다")
	}

	weekly := func(line Line) Line {
		points := []Point{}
		for i := line.Start; i+6 <= line.End(); i += 7 { // 월요일부터
			points = append(points, Point{Day.First(i), line.At(i + 4)})
		}
		return NewLine(Week, points)
	}
	google := NewInterest(Week, weekly(interest))
	check("주는 최근 104주", google.Relate(weekly(price), nil, nil), true, "2025-03-17", "2027-03-14")
	year := Period{date("2026-01-01"), date("2026-12-31")}
	check("주 단위로 1년", google.Relate(weekly(price), nil, &year), true, "2026-01-01", "2026-12-31")
	if result := google.Relate(weekly(price), nil, &year); result.Sample > 51 || result.Sample < 47 {
		t.Errorf("통째로 든 주만 센다: %v", result.Sample)
	}
	near(t, "일 단위 표본은 겹친 만큼 줄인다", x.Relate(price, nil, &Period{date("2026-01-01"), date("2026-12-31")}).Lags[4].covered, 52.2)
}

// 관계가 없는 데이터에서 통과하는 비율이 10%를 넘지 않는지 본다. 난수의 씨앗이 정해져 있어 결과는 늘 같다.
func TestFalsePositives(t *testing.T) {
	const pairs = 1000
	passed := 0
	for seed := range uint64(pairs) {
		m := newMarket(420, seed+100)
		interest, index := m.search(), m.walk(0.01)
		result := NewInterest(Day, interest).Relate(m.walk(0.02), NewIndex(Day, index), nil)
		if verdict := result.Judge(result.Chance).Verdict; verdict == InsufficientData {
			t.Fatal(result)
		} else if verdict != None {
			passed++
		}
	}
	t.Logf("한 쌍: %d쌍 중 %d개 통과", pairs, passed)
	if passed > pairs/10 {
		t.Errorf("%d쌍 중 %d개가 우연히 통과했다", pairs, passed)
	}
}

// 후보 20개를 찾을 때 하나라도 우연히 통과하는 찾기가 10%를 넘지 않는지 본다.
func TestFalseDiscoveries(t *testing.T) {
	const searches, candidates = 150, 20
	found := 0
	for seed := range uint64(searches) {
		m := newMarket(420, seed+5000)
		interest, index := NewInterest(Day, m.search()), m.walk(0.01)
		results := make([]Result, candidates)
		chances := make([]float64, candidates)
		for i := range results {
			results[i] = interest.Relate(m.walk(0.02), NewIndex(Day, index), nil)
			chances[i] = results[i].Chance
		}
		for i, chance := range Adjust(chances) {
			if results[i].Judge(chance).Verdict != None {
				found++
				break
			}
		}
	}
	t.Logf("찾기: %d번 중 %d번 통과", searches, found)
	if found > searches/10 {
		t.Errorf("%d번 중 %d번에서 우연히 통과했다", searches, found)
	}
}

func weeklyLine(values ...float64) Line { return Line{0, values} }

func TestSurges(t *testing.T) {
	interest := make([]float64, 80)
	price := make([]float64, 80)
	for i := range interest {
		interest[i], price[i] = 10+float64(i%2), 100
	}
	// 60주와 61주는 이어진 급증이라 한 번, 70주는 또 한 번이다. 다음 주에 10% 오르고 5% 내렸다.
	interest[60], interest[61], interest[70] = 50, 60, 90
	for i := 61; i < 80; i++ {
		price[i] = 110
	}
	for i := 71; i < 80; i++ {
		price[i] = 104.5
	}
	surge := Surges(weeklyLine(interest...), weeklyLine(price...), nil)
	if surge.Count != 2 || surge.Enough || *surge.Average != 2.5 || *surge.WinRate != 50 {
		t.Errorf("%+v", surge)
	}
	constant := make([]float64, 80)
	for i := range constant {
		constant[i] = 33.33
	}
	if surge := Surges(weeklyLine(constant...), weeklyLine(price...), nil); surge.Count != 0 || surge.Average != nil {
		t.Errorf("늘 같은 값: %+v", surge)
	}
	if surge := Surges(Line{}, weeklyLine(price...), nil); surge.Count != 0 || !surge.Period.Empty() {
		t.Errorf("데이터 없음: %+v", surge)
	}
}

func TestTrendsAndCycles(t *testing.T) {
	const size = 200
	wave := func(shift, strength float64) Weekly {
		values, average, yoy := make([]float64, size), make([]float64, size), make([]float64, size)
		for i := range values {
			values[i] = 100 + strength*math.Sin(float64(i)/20+shift)
			average[i], yoy[i] = values[i], math.NaN()
			if i >= 64 {
				yoy[i] = strength * math.Sin(float64(i)/20+shift)
			}
		}
		return Weekly{Line{0, values}, Line{0, average}, Line{0, yoy}}
	}
	interest := wave(0, 10)
	if trend := Trends(interest, wave(0, 30), nil); trend.Correlation == nil || *trend.Correlation < 0.99 {
		t.Errorf("함께 움직임: %+v", trend)
	}
	if trend := Trends(interest, wave(math.Pi, 10), nil); trend.Correlation == nil || *trend.Correlation > -0.9 {
		t.Errorf("반대로 움직임: %+v", trend)
	}
	short := interest
	short.Value = Line{0, interest.Value.Values[:103]}
	if trend := Trends(short, interest, nil); trend.Correlation != nil {
		t.Errorf("2년이 안 됨: %+v", trend)
	}
	cycle := Cycles(interest, wave(math.Pi, 10))
	if *cycle.Match != 0 || *cycle.InterestPhase == *cycle.PricePhase || cycle.Period.From != Week.First(64) {
		t.Errorf("%+v", cycle)
	}
	if cycle := Cycles(interest, interest); *cycle.Match != 100 {
		t.Errorf("%+v", cycle)
	}
	if cycle := Cycles(Weekly{}, interest); cycle.Match != nil || cycle.InterestPhase != nil || !cycle.Period.Empty() {
		t.Errorf("데이터 없음: %+v", cycle)
	}
}

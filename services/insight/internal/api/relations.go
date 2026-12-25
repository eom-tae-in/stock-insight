package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/calculate"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/relation"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
)

const (
	maxPairs   = 200
	yearsShown = 5
)

type pairBody struct {
	Interest string `json:"interest_series_key"`
	Stock    string `json:"stock_series_key"`
}

func (p pairBody) parse() (store.Pair, error) {
	if !validKey(p.Interest) || !validKey(p.Stock) || !source.IsInterest(p.Interest) || !source.IsStock(p.Stock) {
		return store.Pair{}, invalid("관심도 하나와 종목 하나의 키가 필요하다")
	}
	return store.Pair{Interest: p.Interest, Stock: p.Stock}, nil
}

type periodBody struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func toPeriod(from, to time.Time) periodBody {
	return periodBody{from.Format(time.DateOnly), to.Format(time.DateOnly)}
}

type relationBody struct {
	Verdict      string     `json:"verdict"`
	Direction    *string    `json:"direction"`
	LagWeeks     *int       `json:"lag_weeks"`
	Correlation  *float64   `json:"correlation"`
	Period       periodBody `json:"period"`
	CalculatedAt time.Time  `json:"calculated_at"`
}

func toRelation(r store.Relation) *relationBody {
	return &relationBody{r.Verdict, r.Direction, r.LagWeeks, r.Correlation, toPeriod(r.From, r.To), r.CalculatedAt.UTC()}
}

func (a *API) lookupRelations(w http.ResponseWriter, r *http.Request) error {
	var request struct {
		Pairs []pairBody `json:"pairs"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		return invalid("JSON이 아니다")
	}
	if len(request.Pairs) < 1 || len(request.Pairs) > maxPairs {
		return invalid("쌍은 1개에서 200개까지다")
	}
	pairs := make([]store.Pair, len(request.Pairs))
	for i, body := range request.Pairs {
		pair, err := body.parse()
		if err != nil {
			return err
		}
		pairs[i] = pair
	}
	found, err := a.Store.Lookup(r.Context(), pairs, a.Now())
	if err != nil {
		return err
	}
	type item struct {
		Pair     pairBody      `json:"pair"`
		State    string        `json:"state"`
		Relation *relationBody `json:"relation,omitempty"`
	}
	items := make([]item, len(pairs))
	pending := false
	for i, pair := range pairs {
		items[i] = item{Pair: request.Pairs[i], State: "PENDING"}
		if result, ok := found[pair]; ok {
			items[i].State, items[i].Relation = "READY", toRelation(result)
		} else {
			pending = true
		}
	}
	if pending {
		a.Wake()
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) getRelationEvidence(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	body := pairBody{query.Get("interest_series_key"), query.Get("stock_series_key")}
	pair, err := body.parse()
	if err != nil {
		return err
	}
	basis := query.Get("return_basis")
	if !query.Has("return_basis") {
		basis = "EXCESS"
	}
	if basis != "EXCESS" && basis != "ABSOLUTE" {
		return invalid("return_basis는 EXCESS나 ABSOLUTE다")
	}
	unit, today := source.Unit(pair.Interest), store.Today(a.Now())
	var period *relation.Period
	if query.Has("from") || query.Has("to") {
		if period, err = parsePeriod(query.Get("from"), query.Get("to"), unit, today); err != nil {
			return err
		}
	}
	evidence, err := calculate.Explain(r.Context(), a.Source, pair, period, basis == "EXCESS", a.Now())
	if err != nil {
		return upstream(r.Context(), err)
	}

	type lag struct {
		LagWeeks    int     `json:"lag_weeks"`
		Correlation float64 `json:"correlation"`
	}
	lags := make([]lag, len(evidence.Lags))
	for i, item := range evidence.Lags {
		lags[i] = lag{item.Weeks, relation.Round(item.Correlation)}
	}
	// 겹치는 데이터가 없으면 보려고 한 기간을 준다.
	whole := func(p relation.Period) periodBody {
		if p.Empty() {
			return toPeriod(today.AddDate(-yearsShown, 0, 0), today)
		}
		return toPeriod(p.From, p.To)
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"pair":         body,
		"relation":     toRelation(evidence.Relation),
		"return_basis": basis,
		"sample_weeks": relation.Round(evidence.Sample),
		"confidence":   evidence.Confidence,
		"criteria": map[string]any{
			"clear_correlation":    relation.ClearCorrelation,
			"moderate_correlation": relation.ModerateCorrelation,
			"false_discovery_rate": relation.FalseDiscoveryRate,
			"minimum_period_days":  unit.MinimumDays(),
		},
		"lags": lags,
		"surge": map[string]any{
			"count":                  evidence.Surge.Count,
			"enough":                 evidence.Surge.Enough,
			"average_return_percent": evidence.Surge.Average,
			"win_rate_percent":       evidence.Surge.WinRate,
			"period":                 whole(evidence.Surge.Period),
		},
		"trend": map[string]any{
			"correlation": evidence.Trend.Correlation,
			"period":      whole(evidence.Trend.Period),
		},
		"cycle": map[string]any{
			"match_percent":  evidence.Cycle.Match,
			"interest_phase": evidence.Cycle.InterestPhase,
			"price_phase":    evidence.Cycle.PricePhase,
			"period":         whole(evidence.Cycle.Period),
		},
	})
}

func parsePeriod(from, to string, unit relation.Unit, today time.Time) (*relation.Period, error) {
	first, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return nil, invalid("from과 to는 함께 보내는 날짜다")
	}
	last, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return nil, invalid("from과 to는 함께 보내는 날짜다")
	}
	days := int(last.Sub(first).Hours()/24) + 1
	switch {
	case days < 1:
		return nil, invalid("from이 to보다 늦다")
	case last.After(today) || first.Before(today.AddDate(-yearsShown, 0, 0)):
		return nil, &problem{status: http.StatusBadRequest, code: "PERIOD_OUT_OF_RANGE", detail: "최근 5년 안에서 고른다"}
	case days < unit.MinimumDays():
		return nil, &problem{
			status: http.StatusBadRequest, code: "PERIOD_TOO_SHORT", detail: "분석하기에 짧다", minimumDays: unit.MinimumDays(),
		}
	}
	return &relation.Period{From: first, To: last}, nil
}

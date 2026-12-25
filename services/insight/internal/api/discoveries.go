package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
)

const (
	defaultResults = 30
	maxResults     = 100
	// koreanTradingValue는 국내 종목 찾기에서 기본으로 보는 가장 적은 거래대금이다(화면 명세 7장).
	koreanTradingValue = 1e9
)

var (
	markets = []string{
		"KOSPI", "KOSDAQ", "NYSE", "NASDAQ", "AMEX", "NYSE_ARCA", "CBOE", "IEX", "TXSE", "OTHER",
	}
	productTypes = []string{"STOCK", "ETF", "ETN"}
)

// checkBase는 종목에서는 키워드만, 키워드에서는 종목만 찾게 한다.
func checkBase(base, target string) error {
	fits := false
	switch target {
	case store.Keyword:
		fits = source.IsStock(base)
	case store.KRStock, store.USStock:
		fits = source.IsInterest(base)
	}
	if !fits || !validKey(base) {
		return invalid("종목에서는 키워드만, 키워드에서는 종목만 찾는다")
	}
	return nil
}

func (a *API) startDiscovery(w http.ResponseWriter, r *http.Request) error {
	var request struct {
		Base   string `json:"base_series_key"`
		Target string `json:"target"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&request); err != nil {
		return invalid("JSON이 아니다")
	}
	if err := checkBase(request.Base, request.Target); err != nil {
		return err
	}
	id, created, err := a.Discoveries.Start(r.Context(), request.Base, request.Target)
	if err != nil {
		return upstream(r.Context(), err)
	}
	return writeJSON(w, http.StatusAccepted, map[string]any{"discovery_id": id, "created": created})
}

type discoveryBody struct {
	ID       string `json:"discovery_id"`
	Base     string `json:"base_series_key"`
	Target   string `json:"target"`
	State    string `json:"state"`
	Stage    string `json:"stage"`
	Progress struct {
		Done  int `json:"done"`
		Total int `json:"total"`
	} `json:"progress"`
	Candidates int  `json:"candidate_count"`
	Passed     *int `json:"passed_count"`
}

func toDiscovery(d *store.Discovery) discoveryBody {
	body := discoveryBody{
		ID: d.ID, Base: d.Base, Target: d.Target, State: d.State, Stage: d.Stage,
		Candidates: d.Candidates, Passed: d.Passed,
	}
	body.Progress.Done, body.Progress.Total = d.Done, d.Total
	return body
}

func (a *API) findDiscoveries(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	base, target := query.Get("base_series_key"), query.Get("target")
	if err := checkBase(base, target); err != nil {
		return err
	}
	found, err := a.Store.FindDiscovery(r.Context(), base, target, a.Now())
	if err != nil {
		return err
	}
	items := []discoveryBody{}
	if found != nil {
		items = append(items, toDiscovery(found))
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *API) readDiscovery(r *http.Request) (*store.Discovery, error) {
	missing := &problem{status: http.StatusNotFound, code: "DISCOVERY_NOT_FOUND", detail: "찾기가 없다"}
	id := r.PathValue("discovery_id")
	if !uuid.MatchString(id) {
		return nil, missing
	}
	found, err := a.Store.ReadDiscovery(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, missing
	}
	return found, nil
}

func (a *API) getDiscovery(w http.ResponseWriter, r *http.Request) error {
	found, err := a.readDiscovery(r)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, toDiscovery(found))
}

func (a *API) listDiscoveryResults(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	filter, err := parseFilter(query)
	if err != nil {
		return err
	}
	limit, offset := defaultResults, 0
	if query.Has("limit") {
		if limit, err = strconv.Atoi(query.Get("limit")); err != nil || limit < 1 || limit > maxResults {
			return invalid("limit은 1에서 100까지다")
		}
	}
	if query.Has("cursor") {
		if offset, err = strconv.Atoi(query.Get("cursor")); err != nil || offset < 1 {
			return invalid("cursor는 받은 그대로 보낸다")
		}
	}
	found, err := a.readDiscovery(r)
	if err != nil {
		return err
	}
	if found.State != store.Succeeded {
		return &problem{status: http.StatusConflict, code: "DISCOVERY_NOT_FINISHED", detail: "찾기가 끝나지 않았다"}
	}
	switch {
	case found.Target == store.Keyword:
		filter = nil
	case found.Target == store.KRStock && !query.Has("min_average_trading_value"):
		filter.MinTradingValue = koreanTradingValue
	}
	results, total, err := a.Store.Results(r.Context(), found.ID, filter, offset, limit)
	if err != nil {
		return err
	}

	type facts struct {
		Ticker       string   `json:"ticker"`
		Market       string   `json:"market"`
		ProductType  string   `json:"product_type"`
		Leveraged    bool     `json:"leveraged"`
		MarketCap    *float64 `json:"market_cap"`
		TradingValue *float64 `json:"average_trading_value"`
	}
	type item struct {
		Rank      int           `json:"rank"`
		SeriesKey string        `json:"series_key"`
		Name      string        `json:"name"`
		Stock     *facts        `json:"stock,omitempty"`
		Relation  *relationBody `json:"relation"`
	}
	items := make([]item, len(results))
	for i, result := range results {
		items[i] = item{
			Rank: offset + i + 1, SeriesKey: result.SeriesKey, Name: result.Name, Relation: toRelation(*result.Relation),
		}
		if stock := result.Stock; stock != nil {
			items[i].Stock = &facts{
				stock.Ticker, stock.Market, stock.ProductType, stock.Leveraged, stock.MarketCap, stock.AverageTradingValue,
			}
		}
	}
	var next *string
	if end := offset + len(items); len(items) > 0 && end < total {
		text := strconv.Itoa(end)
		next = &text
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "next_cursor": next})
}

func parseFilter(query url.Values) (*store.Filter, error) {
	filter := &store.Filter{Markets: query["markets"], ProductTypes: query["product_types"]}
	outside := func(values, known []string) bool {
		return slices.ContainsFunc(values, func(value string) bool { return !slices.Contains(known, value) })
	}
	if outside(filter.Markets, markets) || outside(filter.ProductTypes, productTypes) {
		return nil, invalid("모르는 시장이나 종류다")
	}
	for name, target := range map[string]*float64{
		"min_average_trading_value": &filter.MinTradingValue, "min_market_cap": &filter.MinCap,
	} {
		if !query.Has(name) {
			continue
		}
		value, err := strconv.ParseFloat(query.Get(name), 64)
		if err != nil || !(value >= 0) || value > 1e30 {
			return nil, invalid(name + "는 0 이상의 숫자다")
		}
		*target = value
	}
	if query.Has("include_leveraged") {
		switch query.Get("include_leveraged") {
		case "true":
			filter.Leveraged = true
		case "false":
		default:
			return nil, invalid("include_leveraged는 true나 false다")
		}
	}
	return filter, nil
}

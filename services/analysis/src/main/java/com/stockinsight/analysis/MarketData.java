package com.stockinsight.analysis;

import java.util.List;

/** contracts/market-data/api/openapi.yaml 가운데 이 서비스가 쓰는 것. */
record MarketData(Upstream upstream) {
    record Stock(String seriesKey, String name, String ticker, String market) {}

    private record Stocks(List<Stock> items) {}

    private record Series(String state) {}

    private record SeriesList(List<Series> series) {}

    Stock stock(String key) {
        return upstream
                .call(key, http -> http.get()
                        .uri("/api/v1/internal/stocks?keys={key}", key)
                        .retrieve()
                        .body(Stocks.class))
                .items().stream()
                .filter(stock -> stock.seriesKey().equals(key))
                .findFirst()
                .orElseThrow(() -> ProblemException.seriesNotFound(key));
    }

    /** 새로 수집하게 됐으면 true. */
    boolean startCollection(String key) {
        return upstream
                .call(key, http -> http.post()
                        .uri("/api/v1/internal/collections")
                        .body(Collected.Request.byUser(key))
                        .retrieve()
                        .body(Collected.Response.class))
                .created();
    }

    /** 이미 있거나 수집 중인지. 상태만 주는 주소가 없어 가장 작은 시계열을 받는다. */
    boolean isStarted(String key) {
        return upstream
                .call(key, http -> http.get()
                        .uri("/api/v1/price-series?keys={key}&interval=month", key)
                        .retrieve()
                        .body(SeriesList.class))
                .series().stream().allMatch(series -> Collected.started(series.state()));
    }
}

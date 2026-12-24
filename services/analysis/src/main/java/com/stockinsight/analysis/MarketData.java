package com.stockinsight.analysis;

import java.time.LocalDate;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** contracts/market-data/api/openapi.yaml 가운데 이 서비스가 쓰는 것. */
record MarketData(Upstream upstream) {
    record Stock(String seriesKey, String name, String ticker, String market) {}

    private record Stocks(List<Stock> items) {}

    private record Point(LocalDate date, Double gapPercent) {}

    private record Range(LocalDate end) {}

    private record Series(String seriesKey, String state, Range range, List<Point> points) {}

    private record SeriesList(List<Series> series) {}

    /** 마지막 주의 13주선 괴리. 값이 없는 키는 빠진다. */
    Map<String, WeeklyChanges.Value> lastGap(List<String> keys) {
        Map<String, WeeklyChanges.Value> values = new HashMap<>();
        for (Series series : upstream.weekSeries("/api/v1/price-series", keys, SeriesList.class).series()) {
            if (!series.points().isEmpty()) {
                Point last = series.points().getLast();
                values.put(series.seriesKey(), new WeeklyChanges.Value(last.date(), last.gapPercent()));
            }
        }
        return values;
    }

    /** 국내 주가가 이 날까지 들어왔는지. 매일 수집하는 코스피 지수로 본다. */
    boolean hasKoreanPricesThrough(LocalDate day) {
        return upstream.weekSeries("/api/v1/price-series", List.of("INDEX|KOSPI"), SeriesList.class).series().stream()
                .map(series -> series.range().end())
                .allMatch(end -> end != null && !end.isBefore(day));
    }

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

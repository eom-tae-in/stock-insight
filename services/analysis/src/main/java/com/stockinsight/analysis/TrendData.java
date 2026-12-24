package com.stockinsight.analysis;

import java.time.LocalDate;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** contracts/trend-data/api/openapi.yaml 가운데 이 서비스가 쓰는 것. */
record TrendData(Upstream upstream) {
    private record InterestKey(String seriesKey, String state) {}

    private record InterestKeys(List<InterestKey> items) {}

    private record Point(LocalDate date, Double yoyPercent) {}

    private record Series(String seriesKey, List<Point> points) {}

    private record SeriesList(List<Series> series) {}

    /** 마지막 주의 전년 대비. 값이 없는 키는 빠진다. */
    Map<String, WeeklyChanges.Value> lastYoy(List<String> keys) {
        Map<String, WeeklyChanges.Value> values = new HashMap<>();
        for (Series series : upstream.weekSeries("/api/v1/interest-series", keys, SeriesList.class).series()) {
            if (!series.points().isEmpty()) {
                Point last = series.points().getLast();
                values.put(series.seriesKey(), new WeeklyChanges.Value(last.date(), last.yoyPercent()));
            }
        }
        return values;
    }

    /** 이미 있거나 수집 중인지. 이 키를 만들 수 없으면 404다. */
    boolean isStarted(String key) {
        return upstream
                .call(key, http -> http.get()
                        .uri("/api/v1/internal/interest-keys?keys={key}", key)
                        .retrieve()
                        .body(InterestKeys.class))
                .items().stream()
                .filter(item -> item.seriesKey().equals(key))
                .findFirst()
                .map(item -> Collected.started(item.state()))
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
}

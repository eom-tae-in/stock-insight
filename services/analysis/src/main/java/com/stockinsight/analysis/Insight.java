package com.stockinsight.analysis;

import java.util.List;
import java.util.Optional;
import java.util.UUID;

/** contracts/insight/api/openapi.yaml 가운데 이 서비스가 쓰는 것. */
record Insight(Upstream upstream) {
    record Started(UUID discoveryId, boolean created) {}

    private record Request(String baseSeriesKey, DiscoveryTarget target) {}

    private record Discovery(UUID discoveryId) {}

    private record Discoveries(List<Discovery> items) {}

    Started start(String baseKey, DiscoveryTarget target) {
        return upstream.call(baseKey, http -> http.post()
                .uri("/api/v1/internal/discoveries")
                .body(new Request(baseKey, target))
                .retrieve()
                .body(Started.class));
    }

    /** 진행 중이거나 30일 안에 끝난 찾기. */
    Optional<UUID> find(String baseKey, DiscoveryTarget target) {
        return upstream
                .call(baseKey, http -> http.get()
                        .uri("/api/v1/discoveries?base_series_key={key}&target={target}", baseKey, target)
                        .retrieve()
                        .body(Discoveries.class))
                .items().stream()
                .findFirst()
                .map(Discovery::discoveryId);
    }
}

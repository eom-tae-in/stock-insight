package com.stockinsight.analysis;

import java.time.Clock;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** 수집 서비스가 하루 한 번 자기 구독 기록과 비교하는 원본(ADR-0006). 사용자 번호는 주지 않는다. */
@RestController
@RequestMapping("/api/v1/internal")
class SubscriptionController {
    record Count(String seriesKey, int activeCount) {}

    record Counts(Instant asOf, List<Count> items, String nextCursor) {}

    record Subscription(UUID subscriptionId, long version) {}

    record Subscriptions(Instant asOf, List<Subscription> items) {}

    private final JdbcTemplate jdbc;
    private final Clock clock;

    SubscriptionController(JdbcTemplate jdbc, Clock clock) {
        this.jdbc = jdbc;
        this.clock = clock;
    }

    @GetMapping("/subscription-counts")
    Counts counts(
            @RequestParam String owner,
            @RequestParam(defaultValue = "") String cursor,
            @RequestParam(defaultValue = "1000") int limit) {
        String column = switch (owner) {
            case "market-data" -> "stock_key";
            case "trend-data" -> "interest_key";
            default -> throw ProblemException.invalid("owner는 market-data나 trend-data다");
        };
        if (limit < 1 || limit > 5000 || cursor.indexOf('\0') >= 0) {
            throw ProblemException.invalid("cursor나 limit이 잘못됐다");
        }
        Instant asOf = clock.instant(); // 읽기 전의 시각이어야 그 뒤에 바뀐 것을 옛 답으로 덮지 않는다
        List<Count> found = jdbc.query("""
                select %1$s as series_key, count(*) as active_count from cards
                where %1$s > ? group by %1$s order by %1$s limit ?
                """.formatted(column),
                (row, number) -> new Count(row.getString("series_key"), row.getInt("active_count")),
                cursor, limit + 1);
        List<Count> page = found.subList(0, Math.min(limit, found.size()));
        return new Counts(asOf, page, found.size() > limit ? page.getLast().seriesKey() : null);
    }

    @GetMapping("/subscriptions")
    Subscriptions subscriptions(@RequestParam("series_key") String seriesKey) {
        String column = SeriesKind.of(seriesKey).isInterest() ? "interest_key" : "stock_key";
        Instant asOf = clock.instant();
        return new Subscriptions(asOf, jdbc.query(
                "select id, version from cards where " + column + " = ? order by id",
                (row, number) -> new Subscription(row.getObject("id", UUID.class), row.getLong("version")),
                seriesKey));
    }
}

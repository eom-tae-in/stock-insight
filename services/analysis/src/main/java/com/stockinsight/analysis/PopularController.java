package com.stockinsight.analysis;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.sql.Timestamp;
import java.time.Clock;
import java.time.Duration;
import java.util.List;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 여러 사용자의 저장을 모은 것. 한 사람의 저장이 드러나지 않게 5명 이상이 저장한 것만 준다. */
@RestController
@RequestMapping("/api/v1/popular")
class PopularController {
    private static final int MIN_USERS = 5;
    private static final Duration RECENT = Duration.ofDays(7);

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record Item(String seriesKey, Card.Stock stock) {}

    record Popular(List<Item> savedThisWeek, List<String> keywords) {}

    private final JdbcTemplate jdbc;
    private final Clock clock;
    /** 카드 전체를 읽는다. 홈을 열 때마다 하면 DB가 가장 먼저 막힌다(ADR-0039). */
    private final Cached<Popular> popular;

    PopularController(JdbcTemplate jdbc, Clock clock, AnalysisProperties properties) {
        this.jdbc = jdbc;
        this.clock = clock;
        this.popular = new Cached<>(properties.popularKeep(), clock, this::count);
    }

    @GetMapping
    Popular popular() {
        return popular.get();
    }

    /** 사용자가 적은 표기(keyword_label)는 남에게 보여 주지 않으므로 읽지 않는다. */
    private Popular count() {
        List<Item> recent = jdbc.query("""
                select series_key, max(name) as name, max(ticker) as ticker, max(market) as market
                from (
                    select user_id, created_at, interest_key as series_key,
                           null as name, null as ticker, null as market
                    from cards where interest_key is not null
                    union all
                    select user_id, created_at, stock_key, stock_name, stock_ticker, stock_market
                    from cards where stock_key is not null
                ) saved
                group by series_key
                having count(distinct user_id) >= ? and max(created_at) >= ?
                order by count(distinct user_id) filter (where created_at >= ?) desc, series_key
                limit 5
                """,
                (row, number) -> {
                    String key = row.getString("series_key");
                    String name = row.getString("name");
                    return new Item(key, name == null
                            ? null
                            : new Card.Stock(key, name, row.getString("ticker"), row.getString("market")));
                },
                MIN_USERS, since(), since());
        List<String> keywords = jdbc.queryForList("""
                select interest_key from cards where interest_key is not null
                group by interest_key having count(distinct user_id) >= ?
                order by count(distinct user_id) desc, interest_key limit 20
                """, String.class, MIN_USERS);
        return new Popular(recent, keywords);
    }

    private Timestamp since() {
        return Timestamp.from(clock.instant().minus(RECENT));
    }
}

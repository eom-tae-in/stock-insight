package com.stockinsight.analysis;

import io.micrometer.tracing.TraceContext;
import io.micrometer.tracing.Tracer;
import io.micrometer.tracing.propagation.Propagator;
import java.sql.Timestamp;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 보낼 이벤트를 업무 데이터와 같은 트랜잭션에 적는다(ADR-0005). 모양은 contracts/analysis/events/에 있다. */
@Component
class Outbox {
    private static final Duration KEEP_SENT = Duration.ofDays(7);

    sealed interface Data {
        String type();
    }

    record SubscriptionChanged(UUID subscriptionId, String seriesKey, String state, long version) implements Data {
        @Override
        public String type() {
            return "subscription.changed";
        }
    }

    record SeriesViewed(List<String> seriesKeys, LocalDate viewedOn) implements Data {
        @Override
        public String type() {
            return "series.viewed";
        }
    }

    record Event(long seq, UUID eventId, String type, Instant occurredAt, JsonNode data, String traceparent) {}

    private final JdbcTemplate jdbc;
    private final JsonMapper json;
    private final Clock clock;
    private final Tracer tracer;
    private final Propagator propagator;

    Outbox(JdbcTemplate jdbc, JsonMapper json, Clock clock, Tracer tracer, Propagator propagator) {
        this.jdbc = jdbc;
        this.json = json;
        this.clock = clock;
        this.tracer = tracer;
        this.propagator = propagator;
    }

    void add(Data data) {
        jdbc.update("insert into outbox (type, data, occurred_at, traceparent) values (?, ?::jsonb, ?, ?)",
                data.type(), json.writeValueAsString(data), Timestamp.from(clock.instant()), traceparent());
    }

    /** 이벤트는 나중에 따로 보내므로 지금 요청의 추적 번호를 함께 적어 둔다. */
    private String traceparent() {
        Map<String, String> headers = new HashMap<>();
        TraceContext context = tracer.currentTraceContext().context();
        if (context != null) {
            propagator.inject(context, headers, Map::put);
        }
        return headers.get("traceparent");
    }

    /** 아직 보내지 않은 것을 잠근다. 여러 대가 불러도 같은 것을 함께 집지 않는다. */
    List<Event> takeWaiting(int limit) {
        return jdbc.query("""
                select seq, event_id, type, occurred_at, data, traceparent from outbox
                where published_at is null order by seq limit ? for update skip locked
                """, (row, number) -> new Event(
                        row.getLong("seq"),
                        row.getObject("event_id", UUID.class),
                        row.getString("type"),
                        row.getTimestamp("occurred_at").toInstant(),
                        json.readTree(row.getString("data")),
                        row.getString("traceparent")), limit);
    }

    void markSent(List<Event> events) {
        Timestamp now = Timestamp.from(clock.instant());
        jdbc.batchUpdate("update outbox set published_at = ? where seq = ?",
                events.stream().map(event -> new Object[] {now, event.seq()}).toList());
    }

    @Scheduled(initialDelayString = "PT1M", fixedDelayString = "P1D")
    void clean() {
        jdbc.update("delete from outbox where published_at < ?", Timestamp.from(clock.instant().minus(KEEP_SENT)));
    }
}

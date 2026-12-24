package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.time.Instant;
import java.time.LocalDate;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import tools.jackson.databind.JsonNode;

/** 하루 횟수를 세는 요청과 함께 보기에서 쓰는 것. */
class RequestTest extends ServiceTest {
    @Test
    void onlyNewCollectionsAreCharged() {
        assertCollected(CHIPS, "SAVE", true, 9);
        assertCollected(CHIPS, "SAVE", false, 9);
        assertCollected(NVDA, "COMPARE", true, 8);
        assertCollected(NVDA, "COMPARE", false, 8);
        assertCollected(SAMSUNG, "COMPARE", false, 8);
        assertCollected("INDEX|KOSPI", "COMPARE", false, 8);
        SERVICES.states.put(GOOGLE, "DELAYED");
        assertCollected(GOOGLE, "COMPARE", false, 8);
    }

    @Test
    void usedUpDayStillAllowsWhatExistsAndSaving() {
        IntStream.range(0, 10).forEach(i -> assertCollected(naver(i), "COMPARE", true, 9 - i));
        for (String key : List.of(CHIPS, NVDA)) {
            Reply reply = collect(key, "COMPARE");
            assertThat(reply.status()).isEqualTo(429);
            assertThat(reply.code()).isEqualTo("DAILY_LIMIT_EXCEEDED");
            assertThat(reply.body().get("quota").get("remaining").asInt()).isZero();
            assertThat(Integer.parseInt(reply.retryAfter())).isBetween(1, 86_401);
            assertThat(SERVICES.states).doesNotContainKey(key);
        }
        SERVICES.states.put(NVDA, "READY");
        assertCollected(NVDA, "COMPARE", false, 0);
        assertCollected(naver(0), "COMPARE", false, 0);
        assertCollected(SAMSUNG, "COMPARE", false, 0);
        saved("KEYWORDS", CHIPS, null);
        assertThat(sendAs(UUID.randomUUID(), "GET", "/api/v1/usage", null).body()
                        .get("daily").get("collections").get("remaining").asInt())
                .as("다른 사용자의 횟수는 그대로다")
                .isEqualTo(10);
    }

    @Test
    void countsRefillAtMidnightInSeoul() {
        Instant beforeMidnight = Instant.parse("2030-01-01T14:58:00Z");
        clock.moveTo(beforeMidnight);
        assertCollected(CHIPS, "COMPARE", true, 9);
        assertThat(quota("collections").get("resets_at").asString()).isEqualTo("2030-01-01T15:00:00Z");
        clock.moveTo(beforeMidnight.plusSeconds(180));
        assertThat(quota("collections").get("remaining").asInt()).isEqualTo(10);
        assertThat(quota("collections").get("resets_at").asString()).isEqualTo("2030-01-02T15:00:00Z");
    }

    @Test
    void failedCollectionGivesTheCountBack() {
        SERVICES.down.add("market-data");
        Reply reply = collect(NVDA, "SAVE");
        assertThat(reply.status()).isEqualTo(503);
        assertThat(reply.code()).isEqualTo("UPSTREAM_UNAVAILABLE");
        assertThat(quota("collections").get("remaining").asInt()).isEqualTo(10);

        SERVICES.down.clear();
        assertThat(collect("US|NONE", "SAVE").code()).isEqualTo("SERIES_NOT_FOUND");
        assertThat(collect("naver|없는", "SAVE").code()).isEqualTo("SERIES_NOT_FOUND");
        assertThat(quota("collections").get("remaining").asInt()).isEqualTo(10);
    }

    @Test
    void comparingDoesNotCollectNewOverseasKeywords() {
        for (String state : List.of("NOT_COLLECTED", "FAILED")) {
            SERVICES.states.put(GOOGLE, state);
            assertThat(collect(GOOGLE, "COMPARE").code()).isEqualTo("OVERSEAS_KEYWORD_NOT_COLLECTED");
        }
        SERVICES.states.remove(GOOGLE);
        assertCollected(GOOGLE, "SAVE", true, 9);
    }

    @Test
    void doesNotCollectWhatCannotBeSaved() {
        List.of("a", "b", "c").forEach(name -> saved("KEYWORDS", "google|" + name + "|geo=US|type=web", null));
        assertThat(collect(GOOGLE, "SAVE").code()).isEqualTo("SAVE_LIMIT_EXCEEDED");
        assertCollected("google|a|geo=US|type=web", "SAVE", true, 9);
    }

    @Test
    void discoveriesAreCountedByTarget() {
        String first = discovered(NVDA, "KEYWORD", true, 2);
        assertThat(discovered(NVDA, "KEYWORD", false, 2)).isEqualTo(first);
        discovered(SAMSUNG, "KEYWORD", true, 1);
        discovered("KR|000660", "KEYWORD", true, 0);
        assertThat(discover("US|SPY", "KEYWORD").code()).isEqualTo("DAILY_LIMIT_EXCEEDED");
        assertThat(discovered(NVDA, "KEYWORD", false, 0)).as("횟수가 없어도 있는 결과는 본다").isEqualTo(first);
        discovered(CHIPS, "KR_STOCK", true, 9);
        discovered(CHIPS, "US_STOCK", true, 0);

        SERVICES.down.add("insight");
        assertThat(discover(GOOGLE, "KR_STOCK").status()).isEqualTo(503);
        assertThat(quota("kr_stock_discoveries").get("remaining").asInt()).isEqualTo(9);
    }

    @ParameterizedTest
    @CsvSource({"US|NVDA,US_STOCK", "naver|a,KEYWORD", "INDEX|KOSPI,KEYWORD", "NVDA,KEYWORD", "US|NVDA,OTHER"})
    void discoveriesNeedTheOtherSide(String key, String target) {
        assertThat(discover(key, target).status()).isEqualTo(400);
    }

    @Test
    void malformedRequestsAreRejected() {
        assertThat(collect(CHIPS, "OTHER").status()).isEqualTo(400);
        assertThat(collect("INDEX|KOSPI", "SAVE").status()).isEqualTo(400);
        assertThat(send("POST", "/api/v1/collection-requests", Map.of("series_key", CHIPS)).status()).isEqualTo(400);
        assertThat(send("POST", "/api/v1/series-views", "{}").status()).isEqualTo(400);
        assertThat(view(List.of()).status()).isEqualTo(400);
        assertThat(view(Collections.nCopies(21, NVDA)).status()).isEqualTo(400);
        assertThat(view(List.of("NVDA")).status()).isEqualTo(400);
        assertThat(view(Collections.singletonList(null)).status()).isEqualTo(400);
    }

    @Test
    void viewsAreRecordedWithoutTheUser() {
        clock.moveTo(Instant.parse("2030-02-01T15:30:00Z"));
        assertThat(view(List.of(CHIPS, NVDA, CHIPS)).status()).isEqualTo(204);
        String data = jdbc.queryForObject(
                "select data::text from outbox where type = 'series.viewed' and data->>'viewed_on' = ?",
                String.class, LocalDate.of(2030, 2, 2).toString());
        assertThat(data).contains(CHIPS, NVDA).containsOnlyOnce("반도체").doesNotContain(userId.toString());
    }

    private Reply view(List<String> keys) {
        return send("POST", "/api/v1/series-views", Collections.singletonMap("series_keys", keys));
    }

    private Reply collect(String key, String purpose) {
        return send("POST", "/api/v1/collection-requests", Map.of("series_key", key, "purpose", purpose));
    }

    private void assertCollected(String key, String purpose, boolean charged, int remaining) {
        Reply reply = collect(key, purpose);
        assertThat(reply.status()).as("%s", reply).isEqualTo(202);
        assertThat(reply.body().get("charged").asBoolean()).isEqualTo(charged);
        assertThat(reply.body().get("quota").get("remaining").asInt()).isEqualTo(remaining);
    }

    private Reply discover(String key, String target) {
        return send("POST", "/api/v1/discovery-requests", Map.of("base_series_key", key, "target", target));
    }

    private String discovered(String key, String target, boolean charged, int remaining) {
        Reply reply = discover(key, target);
        assertThat(reply.status()).as("%s", reply).isEqualTo(202);
        assertThat(reply.body().get("charged").asBoolean()).isEqualTo(charged);
        assertThat(reply.body().get("quota").get("remaining").asInt()).isEqualTo(remaining);
        return reply.body().get("discovery_id").asString();
    }

    private JsonNode quota(String kind) {
        return send("GET", "/api/v1/usage", null).body().get("daily").get(kind);
    }
}

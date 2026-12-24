package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.stream.IntStream;
import java.util.stream.StreamSupport;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import tools.jackson.databind.JsonNode;

/** 내 키워드와 내 종목. */
class CardTest extends ServiceTest {
    @Test
    void savesPairWithNamesFromTheOwners() {
        String cardId = saved("KEYWORDS", CHIPS, NVDA);

        JsonNode card = send("GET", "/api/v1/cards/" + cardId, null).body();
        assertThat(card.get("keyword").get("label").asString()).isEqualTo("반도체");
        assertThat(card.get("keyword").get("provider").asString()).isEqualTo("NAVER");
        assertThat(card.get("stock").get("name").asString()).isEqualTo("엔비디아");
        assertThat(card.get("stock").get("ticker").asString()).isEqualTo("NVDA");
        assertThat(events(cardId)).containsExactly(CHIPS + " ACTIVE 1", NVDA + " ACTIVE 1");
    }

    @Test
    void savesUsEtfListedOnArca() {
        assertThat(save("STOCKS", null, "US|SPY").body().get("stock").get("market").asString()).isEqualTo("NYSE_ARCA");
    }

    @Test
    void collectionsAreIndependent() {
        String keywords = saved("KEYWORDS", CHIPS, NVDA);
        assertThat(ids("STOCKS")).isEmpty();
        String stocks = saved("STOCKS", CHIPS, NVDA);
        assertThat(ids("KEYWORDS")).containsExactly(keywords);
        send("DELETE", "/api/v1/cards/" + keywords, null);
        assertThat(ids("STOCKS")).containsExactly(stocks);
    }

    @Test
    void sameCardIsRejectedWithItsId() {
        for (String stock : new String[] {null, NVDA}) {
            String cardId = saved("KEYWORDS", CHIPS, stock);
            Reply again = save("KEYWORDS", CHIPS, stock);
            assertThat(again.status()).isEqualTo(409);
            assertThat(again.code()).isEqualTo("CARD_ALREADY_EXISTS");
            assertThat(again.body().get("card_id").asString()).isEqualTo(cardId);
        }
    }

    @Test
    void singleCardGetsCounterpartOnce() {
        String cardId = saved("STOCKS", null, NVDA);
        assertThat(attach(cardId, SAMSUNG, null).status()).as("종목 카드에는 키워드만 붙는다").isEqualTo(400);
        assertThat(attach(cardId, CHIPS, null).status()).as("표기가 있어야 한다").isEqualTo(400);

        Reply attached = attach(cardId, CHIPS, "반도체");
        assertThat(attached.status()).isEqualTo(200);
        assertThat(attached.body().get("keyword").get("series_key").asString()).isEqualTo(CHIPS);
        assertThat(events(cardId)).containsExactly(NVDA + " ACTIVE 1", CHIPS + " ACTIVE 2");

        assertThat(attach(cardId, GOOGLE, "nvidia").code()).isEqualTo("COUNTERPART_ALREADY_SET");

        send("DELETE", "/api/v1/cards/" + cardId, null);
        assertThat(events(cardId)).endsWith(CHIPS + " INACTIVE 3", NVDA + " INACTIVE 3");
    }

    @Test
    void attachingCannotMakeTheSameCardTwice() {
        String pair = saved("KEYWORDS", CHIPS, NVDA);
        String single = saved("KEYWORDS", CHIPS, null);
        Reply attached = attach(single, NVDA, null);
        assertThat(attached.code()).isEqualTo("CARD_ALREADY_EXISTS");
        assertThat(attached.body().get("card_id").asString()).isEqualTo(pair);
        assertThat(send("GET", "/api/v1/cards/" + single, null).body().has("stock")).isFalse();
    }

    @Test
    void deletedCardIsGoneAtOnce() {
        String cardId = saved("KEYWORDS", CHIPS, NVDA);
        assertThat(send("DELETE", "/api/v1/cards/" + cardId, null).status()).isEqualTo(204);
        assertThat(send("GET", "/api/v1/cards/" + cardId, null).code()).isEqualTo("CARD_NOT_FOUND");
        assertThat(send("DELETE", "/api/v1/cards/" + cardId, null).status()).isEqualTo(404);
        assertThat(jdbc.queryForObject("select count(*) from cards where id = ?::uuid", Integer.class, cardId)).isZero();
        assertThat(saved("KEYWORDS", CHIPS, NVDA)).as("다시 저장하면 새 번호다").isNotEqualTo(cardId);
    }

    @Test
    void othersCardsLookLikeMissingCards() {
        String cardId = saved("KEYWORDS", CHIPS, null);
        UUID stranger = UUID.randomUUID();
        Map<String, String> stock = Map.of("counterpart_series_key", NVDA);

        assertThat(sendAs(stranger, "GET", "/api/v1/cards?collection=KEYWORDS", null).body().get("items")).isEmpty();
        for (Reply reply : List.of(
                sendAs(stranger, "GET", "/api/v1/cards/" + cardId, null),
                sendAs(stranger, "PATCH", "/api/v1/cards/" + cardId, stock),
                sendAs(stranger, "DELETE", "/api/v1/cards/" + cardId, null))) {
            Reply missing = sendAs(stranger, "GET", "/api/v1/cards/" + UUID.randomUUID(), null);
            assertThat(reply).isEqualTo(missing);
        }
        assertThat(saveAs(stranger, "KEYWORDS", CHIPS, null).status()).as("남이 저장한 것과 상관없다").isEqualTo(201);
        assertThat(ids("KEYWORDS")).containsExactly(cardId);
        assertThat(events(cardId)).containsExactly(CHIPS + " ACTIVE 1");
    }

    @Test
    void pagesFromNewestEvenWhenTheLastSeenCardIsDeleted() {
        List<String> saved = IntStream.range(0, 5).mapToObj(i -> saved("KEYWORDS", naver(i), null)).toList();
        JsonNode first = send("GET", "/api/v1/cards?collection=KEYWORDS&limit=2", null).body();
        assertThat(ids(first)).containsExactly(saved.get(4), saved.get(3));
        send("DELETE", "/api/v1/cards/" + saved.get(3), null);
        String next = "/api/v1/cards?collection=KEYWORDS&limit=3&cursor=" + first.get("next_cursor").asString();
        JsonNode last = send("GET", next, null).body();
        assertThat(ids(last)).containsExactly(saved.get(2), saved.get(1), saved.get(0));
        assertThat(last.get("next_cursor").isNull()).isTrue();
    }

    @Test
    void limitCountsDistinctSeriesAcrossBothCollections() {
        saved("KEYWORDS", GOOGLE, NVDA);
        saved("STOCKS", GOOGLE, NVDA);
        saved("KEYWORDS", GOOGLE, SAMSUNG);
        saved("KEYWORDS", "google|b|geo=US|type=web", null);
        saved("KEYWORDS", "google|c|geo=US|type=web", null);
        assertThat(save("KEYWORDS", "google|d|geo=US|type=web", null).code()).isEqualTo("SAVE_LIMIT_EXCEEDED");
        assertThat(attach(saved("STOCKS", null, NVDA), "google|d|geo=US|type=web", "d").code())
                .isEqualTo("SAVE_LIMIT_EXCEEDED");
        saved("STOCKS", GOOGLE, SAMSUNG);
        saved("KEYWORDS", CHIPS, null);

        JsonNode usage = send("GET", "/api/v1/usage", null).body().get("saved");
        assertThat(usage.toString()).isEqualTo("""
                {"kr_stocks":{"limit":100,"used":1},"us_stocks":{"limit":30,"used":1},\
                "naver_keywords":{"limit":100,"used":1},"google_keywords":{"limit":3,"used":3}}""");
    }

    @Test
    void savingAtTheSameTimeKeepsTheLimitAndMakesOneCard() throws Exception {
        List<Integer> statuses = atOnce(8, i -> save("KEYWORDS", "google|" + i + "|geo=US|type=web", null).status());
        assertThat(statuses).containsOnly(201, 409).filteredOn(status -> status == 201).hasSize(3);

        statuses = atOnce(8, i -> save("STOCKS", null, NVDA).status());
        assertThat(statuses).containsOnly(201, 409).filteredOn(status -> status == 201).hasSize(1);
    }

    @Test
    void unknownSeriesAreNotSaved() {
        assertThat(save("KEYWORDS", "naver|없는", null).code()).isEqualTo("SERIES_NOT_FOUND");
        assertThat(save("STOCKS", null, "US|NONE").code()).isEqualTo("SERIES_NOT_FOUND");
        assertThat(ids("KEYWORDS")).isEmpty();
    }

    @Test
    void nothingIsSavedWhileTheOwnerIsDown() {
        SERVICES.down.add("market-data");
        Reply reply = save("KEYWORDS", CHIPS, NVDA);
        assertThat(reply.status()).isEqualTo(503);
        assertThat(reply.code()).isEqualTo("UPSTREAM_UNAVAILABLE");
        assertThat(reply.retryAfter()).isEqualTo("121");
        assertThat(ids("KEYWORDS")).isEmpty();
        assertThat(save("KEYWORDS", CHIPS, null).status()).as("종목이 없는 카드는 저장된다").isEqualTo(201);
    }

    @ParameterizedTest
    @ValueSource(strings = {
        "",
        "[]",
        "{}",
        "{'collection':'KEYWORDS'}",
        "{'collection':'OTHER','stock_series_key':'US|NVDA'}",
        "{'collection':'KEYWORDS','stock_series_key':'US|NVDA'}",
        "{'collection':'STOCKS','interest_series_key':'naver|a','keyword_label':'a'}",
        "{'collection':'STOCKS','stock_series_key':'INDEX|KOSPI'}",
        "{'collection':'STOCKS','stock_series_key':'naver|a'}",
        "{'collection':'STOCKS','stock_series_key':'NVDA'}",
        "{'collection':'STOCKS','stock_series_key':'US|NVDA','keyword_label':'a'}",
        "{'collection':'KEYWORDS','interest_series_key':'naver|a'}",
        "{'collection':'KEYWORDS','interest_series_key':'naver|a','keyword_label':' '}",
        "{'collection':'KEYWORDS','interest_series_key':'naver|a','keyword_label':'a\\u0000'}",
        "{'collection':'KEYWORDS','interest_series_key':'naver|a\\u0000','keyword_label':'a'}",
        "{'collection':'KEYWORDS','interest_series_key':'US|NVDA','keyword_label':'a'}",
    })
    void malformedCardsAreRejectedBeforeCallingAnyone(String body) {
        Reply reply = send("POST", "/api/v1/cards", body.replace('\'', '"'));
        assertThat(reply.status()).isEqualTo(400);
        assertThat(reply.code()).isEqualTo("INVALID_REQUEST");
        assertThat(SERVICES.received).isEmpty();
    }

    @Test
    void labelMayHaveHundredCharactersButNotMore() {
        for (var expected : Map.of(100, 201, 101, 400).entrySet()) {
            Reply reply = send("POST", "/api/v1/cards", Map.of(
                    "collection", "KEYWORDS",
                    "interest_series_key", CHIPS,
                    "keyword_label", "😀".repeat(expected.getKey())));
            assertThat(reply.status()).isEqualTo(expected.getValue());
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {
        "", "?collection=OTHER", "?collection=STOCKS&limit=0", "?collection=STOCKS&limit=501",
        "?collection=STOCKS&limit=a", "?collection=STOCKS&cursor=a", "?collection=STOCKS&cursor=2026-01-01T00:00:00Z_a",
        "?collection=STOCKS&cursor=-999999999-01-01T00:00:00Z_00000000-0000-0000-0000-000000000000",
    })
    void malformedListRequestsAreRejected(String query) {
        assertThat(send("GET", "/api/v1/cards" + query, null).status()).isEqualTo(400);
    }

    private Reply attach(String cardId, String key, String label) {
        Map<String, String> body = label == null
                ? Map.of("counterpart_series_key", key)
                : Map.of("counterpart_series_key", key, "keyword_label", label);
        return send("PATCH", "/api/v1/cards/" + cardId, body);
    }

    private List<String> ids(String collection) {
        return ids(send("GET", "/api/v1/cards?collection=" + collection, null).body());
    }

    private static List<String> ids(JsonNode page) {
        return StreamSupport.stream(page.get("items").spliterator(), false)
                .map(card -> card.get("card_id").asString())
                .toList();
    }

    private static List<Integer> atOnce(int count, java.util.function.IntFunction<Integer> request) throws Exception {
        try (ExecutorService pool = Executors.newFixedThreadPool(count)) {
            List<Future<Integer>> running = new ArrayList<>();
            for (int i = 0; i < count; i++) {
                int number = i;
                running.add(pool.submit(() -> request.apply(number)));
            }
            List<Integer> results = new ArrayList<>();
            for (Future<Integer> result : running) {
                results.add(result.get());
            }
            return results;
        }
    }
}

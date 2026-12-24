package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.stream.IntStream;
import java.util.stream.StreamSupport;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import tools.jackson.databind.JsonNode;

/** 많이 저장한 것과 근거 보기의 기본 조건. */
class HomeTest extends ServiceTest {
    private static final String PATH = "/api/v1/evidence-default";

    /** 다른 검사가 저장한 카드도 세므로 비우고 시작한다. */
    @BeforeEach
    void noCards() {
        jdbc.update("delete from cards");
    }

    @Test
    void popularNeedsFiveDifferentUsers() {
        List<UUID> users = users(4);
        users.forEach(user -> saveAs(user, "KEYWORDS", CHIPS, NVDA));
        // 한 사람이 두 보관함에 저장해도 한 명이다.
        saveAs(users.getFirst(), "STOCKS", CHIPS, NVDA);
        JsonNode popular = popular();
        assertThat(popular.get("saved_this_week")).isEmpty();
        assertThat(popular.get("keywords")).isEmpty();

        saveAs(UUID.randomUUID(), "KEYWORDS", CHIPS, null);
        popular = popular();
        assertThat(keys(popular)).containsExactly(CHIPS);
        assertThat(popular.get("keywords").get(0).asString()).isEqualTo(CHIPS);
        assertThat(popular.toString()).as("사용자가 적은 표기는 주지 않는다").doesNotContain("label");
    }

    @Test
    void popularCountsTheLastSevenDays() {
        Instant now = Instant.now();
        clock.moveTo(now.minus(Duration.ofDays(8)));
        users(6).forEach(user -> saveAs(user, "KEYWORDS", CHIPS, null));
        users(5).forEach(user -> saveAs(user, "STOCKS", null, NVDA));
        clock.restore();
        assertThat(keys(popular())).as("지난 7일에 저장한 사람이 없다").isEmpty();

        saveAs(UUID.randomUUID(), "KEYWORDS", CHIPS, null);
        users(2).forEach(user -> saveAs(user, "STOCKS", null, NVDA));
        JsonNode popular = popular();
        assertThat(keys(popular)).containsExactly(NVDA, CHIPS);
        assertThat(popular.get("saved_this_week").get(0).get("stock").get("name").asString()).isEqualTo("엔비디아");
        assertThat(popular.get("saved_this_week").get(1).has("stock")).isFalse();
    }

    @Test
    void evidenceDefaultIsKeptPerUser() {
        assertThat(evidenceDefault(userId)).isNull();

        assertThat(send("PUT", PATH, Map.of("analysis_months", 24, "return_basis", "ABSOLUTE")).status())
                .isEqualTo(204);
        assertThat(evidenceDefault(userId).toString())
                .isEqualTo("{\"analysis_months\":24,\"return_basis\":\"ABSOLUTE\"}");
        assertThat(evidenceDefault(UUID.randomUUID())).isNull();

        send("PUT", PATH, Map.of("return_basis", "EXCESS"));
        assertThat(evidenceDefault(userId).toString()).isEqualTo("{\"return_basis\":\"EXCESS\"}");

        sendAs(UUID.randomUUID(), "DELETE", PATH, null);
        assertThat(evidenceDefault(userId)).isNotNull();
        assertThat(send("DELETE", PATH, null).status()).isEqualTo(204);
        assertThat(evidenceDefault(userId)).isNull();
    }

    @ParameterizedTest
    @ValueSource(strings = {
        "{}",
        "{'analysis_months':12}",
        "{'analysis_months':7,'return_basis':'EXCESS'}",
        "{'return_basis':'OTHER'}",
    })
    void unknownConditionsAreRejected(String body) {
        assertThat(send("PUT", PATH, body.replace('\'', '"')).code()).isEqualTo("INVALID_REQUEST");
    }

    private JsonNode popular() {
        return send("GET", "/api/v1/popular", null).body();
    }

    /** 정한 적이 없으면 null이다. */
    private JsonNode evidenceDefault(UUID user) {
        return sendAs(user, "GET", PATH, null).body().get("evidence_default");
    }

    private static List<String> keys(JsonNode popular) {
        return StreamSupport.stream(popular.get("saved_this_week").spliterator(), false)
                .map(item -> item.get("series_key").asString())
                .toList();
    }

    private static List<UUID> users(int count) {
        return IntStream.range(0, count).mapToObj(i -> UUID.randomUUID()).toList();
    }
}

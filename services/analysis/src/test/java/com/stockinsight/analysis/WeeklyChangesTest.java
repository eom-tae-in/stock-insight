package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 홈(web)과 같은 정답 데이터로 확인한다. */
class WeeklyChangesTest {
    private static final JsonNode GOLDEN =
            new JsonMapper().readTree(Contract.file("analysis/testdata/weekly-changes.json").toFile());

    @Test
    void lastWeekIsTheLatestFinishedOne() {
        assertThat(WeeklyChanges.lastWeek(LocalDate.parse("2026-12-21"))).isEqualTo("2026-12-14");
        assertThat(WeeklyChanges.lastWeek(LocalDate.parse("2026-12-27"))).isEqualTo("2026-12-14");
    }

    static Stream<JsonNode> cases() {
        return GOLDEN.get("cases").valueStream();
    }

    @ParameterizedTest
    @MethodSource("cases")
    void sameChangesAsHome(JsonNode golden) {
        List<Card> cards = golden.get("cards").valueStream().map(WeeklyChangesTest::card).toList();
        List<List<String>> found = WeeklyChanges.find(
                        cards, values(golden.get("yoy")), values(golden.get("gap")), LocalDate.parse(GOLDEN.get("week").asString()))
                .stream()
                .map(change -> row(
                        change.kind().name(),
                        change.keyword().label(),
                        change.stock() == null ? null : change.stock().name(),
                        change.text()))
                .toList();
        assertThat(found).as(golden.get("name").asString()).isEqualTo(golden.get("expected").valueStream()
                .map(expected -> row(expected.valueStream().map(WeeklyChangesTest::text).toArray(String[]::new)))
                .toList());
    }

    private static Card card(JsonNode pair) {
        String keyword = text(pair.get(0));
        String stock = text(pair.get(1));
        return new Card(
                UUID.randomUUID(),
                Collection.KEYWORDS,
                keyword == null ? null : new Card.Keyword(keyword, keyword),
                stock == null ? null : new Card.Stock(stock, stock, "1", "KOSPI"),
                Instant.EPOCH);
    }

    private static Map<String, WeeklyChanges.Value> values(JsonNode node) {
        Map<String, WeeklyChanges.Value> values = new HashMap<>();
        node.properties().forEach(entry -> values.put(entry.getKey(), new WeeklyChanges.Value(
                LocalDate.parse(entry.getValue().get(0).asString()),
                entry.getValue().get(1).isNull() ? null : entry.getValue().get(1).asDouble())));
        return values;
    }

    private static List<String> row(String... parts) {
        return new ArrayList<>(java.util.Arrays.asList(parts));
    }

    private static String text(JsonNode node) {
        return node.isNull() ? null : node.asString();
    }
}

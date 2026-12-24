package com.stockinsight.analysis;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.DayOfWeek;
import java.time.LocalDate;
import java.time.temporal.TemporalAdjusters;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;

/**
 * 메일에 넣을 이번 주 변화. 홈(web의 weekly-changes.ts)과 같은 것을 골라야 하므로
 * 두 곳이 contracts/analysis/testdata/weekly-changes.json을 함께 통과한다.
 */
final class WeeklyChanges {
    static final double SURGE = 20;
    private static final double SLOWDOWN = -15;
    /** 화면에 -0.0%로 보이는 것은 아래가 아니다. */
    private static final double BELOW = -0.05;
    private static final int MAX = 3;

    enum Kind {
        DIVERGENCE,
        SURGE,
        SLOWDOWN
    }

    /** 마지막 주의 월요일과 그 주의 값(%). 값은 null일 수 있다. */
    record Value(LocalDate week, Double percent) {}

    /** gap은 DIVERGENCE에만 있다. */
    record Change(Kind kind, Card.Keyword keyword, Card.Stock stock, double yoy, Double gap) {
        String text() {
            String amount = percent(yoy);
            return switch (kind) {
                case DIVERGENCE -> "%s 관심도는 1년 전보다 %s 높고, %s%s 13주 평균보다 %s 아래예요"
                        .formatted(keyword.label(), amount, stock.name(), endsWithConsonant(stock.name()) ? "은" : "는", percent(gap));
                case SURGE -> "%s 관심도가 1년 전보다 %s 높아요".formatted(keyword.label(), amount);
                case SLOWDOWN -> "%s 관심도가 1년 전보다 %s 낮아요".formatted(keyword.label(), amount);
            };
        }

        private static String percent(double value) {
            // web의 toFixed와 같은 쪽으로 반올림한다. String.format은 185.45를 다르게 올린다.
            return new BigDecimal(Math.abs(value)).setScale(1, RoundingMode.HALF_UP) + "%";
        }
    }

    private WeeklyChanges() {}

    /** 끝난 주 가운데 가장 최근 것의 월요일. */
    static LocalDate lastWeek(LocalDate today) {
        return today.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY)).minusWeeks(1);
    }

    /** 갱신이 두 주 넘게 밀린 것은 "이번 주"의 변화가 아니므로 null이다. */
    static Double latest(Value value, LocalDate week) {
        return value == null || value.week().isBefore(week.minusWeeks(1)) ? null : value.percent();
    }

    static List<Change> find(List<Card> cards, Map<String, Value> yoys, Map<String, Value> gaps, LocalDate week) {
        Map<List<String>, Change> divergences = new LinkedHashMap<>();
        Map<String, Change> moves = new LinkedHashMap<>();
        for (Card card : cards) {
            if (card.keyword() == null) {
                continue;
            }
            String key = card.keyword().seriesKey();
            Double yoy = latest(yoys.get(key), week);
            if (yoy == null || (yoy < SURGE && yoy > SLOWDOWN)) {
                continue;
            }
            Double gap = card.stock() == null ? null : latest(gaps.get(card.stock().seriesKey()), week);
            if (yoy >= SURGE && gap != null && gap <= BELOW) {
                divergences.putIfAbsent(
                        List.of(key, card.stock().seriesKey()),
                        new Change(Kind.DIVERGENCE, card.keyword(), card.stock(), yoy, gap));
            }
            // 같은 키워드라면 함께 볼 종목이 있는 카드를 보여 준다.
            Change known = moves.get(key);
            if (known == null || (known.stock() == null && card.stock() != null)) {
                moves.put(key, new Change(yoy >= SURGE ? Kind.SURGE : Kind.SLOWDOWN, card.keyword(), card.stock(), yoy, null));
            }
        }
        Set<String> diverged = divergences.values().stream()
                .map(change -> change.keyword().seriesKey())
                .collect(Collectors.toSet());
        List<Change> changes = new ArrayList<>(divergences.values());
        moves.values().stream().filter(change -> !diverged.contains(change.keyword().seriesKey())).forEach(changes::add);
        changes.sort(Comparator.comparing(Change::kind)
                .thenComparing(change -> Math.abs(change.yoy()), Comparator.reverseOrder()));
        return changes.stream().limit(MAX).toList();
    }

    /** web의 josa.ts와 같은 규칙이다. */
    private static boolean endsWithConsonant(String word) {
        String text = word.stripTrailing();
        if (text.isEmpty()) {
            return false;
        }
        char last = text.charAt(text.length() - 1);
        return last >= '가' && last <= '힣'
                ? (last - '가') % 28 != 0
                : "013678lmnr".indexOf(Character.toLowerCase(last)) >= 0;
    }
}

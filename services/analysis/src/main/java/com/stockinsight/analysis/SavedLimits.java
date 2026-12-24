package com.stockinsight.analysis;

import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

/** 저장 한도(ADR-0010). 같은 시계열은 여러 카드에 있어도 한 번 센다. */
@Component
class SavedLimits {
    record SaveLimit(int limit, int used) {}

    private final CardRepository cards;
    private final AnalysisProperties.Saved limits;

    SavedLimits(CardRepository cards, AnalysisProperties properties) {
        this.cards = cards;
        this.limits = properties.saved();
    }

    /** 이 시계열들을 더 저장할 수 없으면 409다. */
    void check(UUID userId, List<String> keys) {
        Set<String> saved = cards.findSeriesKeys(userId);
        Map<SeriesKind, Integer> used = count(saved);
        for (String key : keys) {
            SeriesKind kind = SeriesKind.of(key);
            if (!saved.contains(key) && used.merge(kind, 1, Integer::sum) > limits.limit(kind)) {
                throw ProblemException.conflict("SAVE_LIMIT_EXCEEDED");
            }
        }
    }

    Map<SeriesKind, SaveLimit> usage(UUID userId) {
        Map<SeriesKind, Integer> used = count(cards.findSeriesKeys(userId));
        Map<SeriesKind, SaveLimit> usage = new EnumMap<>(SeriesKind.class);
        for (SeriesKind kind : SeriesKind.values()) {
            usage.put(kind, new SaveLimit(limits.limit(kind), used.getOrDefault(kind, 0)));
        }
        return usage;
    }

    private static Map<SeriesKind, Integer> count(Set<String> keys) {
        Map<SeriesKind, Integer> counts = new EnumMap<>(SeriesKind.class);
        keys.forEach(key -> counts.merge(SeriesKind.of(key), 1, Integer::sum));
        return counts;
    }
}

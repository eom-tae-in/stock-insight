package com.stockinsight.analysis;

import java.util.List;
import java.util.Set;

/** 수집 서비스 두 곳이 같은 모양으로 주고받는 수집 요청. */
final class Collected {
    private static final Set<String> NOT_STARTED = Set.of("NOT_COLLECTED", "FAILED");

    private Collected() {}

    record Request(List<String> seriesKeys, String purpose) {
        static Request byUser(String key) {
            return new Request(List.of(key), "USER_REQUEST");
        }
    }

    record Response(List<Item> items) {
        boolean created() {
            return items.stream().anyMatch(Item::created);
        }
    }

    record Item(String seriesKey, String state, boolean created) {}

    /** 이미 있거나 수집 중인지. 실패한 것은 다시 부탁할 수 있으므로 없는 것으로 본다. */
    static boolean started(String state) {
        return !NOT_STARTED.contains(state);
    }
}

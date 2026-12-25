package com.stockinsight.analysis;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.concurrent.locks.ReentrantLock;
import java.util.function.Supplier;

/**
 * 모든 사용자에게 같은, 계산이 무거운 값. keep 동안은 다시 계산하지 않는다.
 * 지난 뒤에는 한 요청만 새로 계산하고, 그동안 온 요청은 기다리지 않고 전의 값을 받는다.
 */
final class Cached<T> {
    private record Entry<T>(T value, Instant until) {}

    private final Duration keep;
    private final Clock clock;
    private final Supplier<T> load;
    private final ReentrantLock loading = new ReentrantLock();
    private volatile Entry<T> entry;

    Cached(Duration keep, Clock clock, Supplier<T> load) {
        this.keep = keep;
        this.clock = clock;
        this.load = load;
    }

    T get() {
        Entry<T> seen = entry;
        if (seen != null && clock.instant().isBefore(seen.until)) {
            return seen.value;
        }
        if (seen == null) {
            loading.lock();
        } else if (!loading.tryLock()) {
            return seen.value;
        }
        try {
            // 기다리는 사이에 다른 요청이 계산했으면 그것을 쓴다.
            if (entry == seen) {
                entry = new Entry<>(load.get(), clock.instant().plus(keep));
            }
            return entry.value;
        } finally {
            loading.unlock();
        }
    }
}

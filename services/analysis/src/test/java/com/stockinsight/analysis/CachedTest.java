package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.Duration;
import java.time.Instant;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.Test;

class CachedTest {
    private static final Duration KEEP = Duration.ofMinutes(5);
    private static final Instant START = Instant.parse("2026-12-25T00:00:00Z");

    private final ServiceTest.MovableClock clock = new ServiceTest.MovableClock();
    private final AtomicInteger loads = new AtomicInteger();

    CachedTest() {
        clock.moveTo(START);
    }

    @Test
    void loadsAgainOnlyAfterKeep() {
        Cached<Integer> cached = new Cached<>(KEEP, clock, loads::incrementAndGet);
        assertThat(cached.get()).isEqualTo(1);
        clock.moveTo(START.plus(KEEP).minusSeconds(60));
        assertThat(cached.get()).isEqualTo(1);
        clock.moveTo(START.plus(KEEP).plusSeconds(1));
        assertThat(cached.get()).isEqualTo(2);
    }

    @Test
    void othersGetTheOldValueWhileOneLoads() throws Exception {
        CountDownLatch started = new CountDownLatch(1);
        CountDownLatch finish = new CountDownLatch(1);
        Cached<Integer> cached = new Cached<>(KEEP, clock, () -> {
            int load = loads.incrementAndGet();
            if (load > 1) {
                started.countDown();
                await(finish);
            }
            return load;
        });
        cached.get();
        clock.moveTo(START.plus(KEEP).plusSeconds(1));

        CompletableFuture<Integer> loading = CompletableFuture.supplyAsync(cached::get);
        assertThat(started.await(5, TimeUnit.SECONDS)).isTrue();
        assertThat(cached.get()).isEqualTo(1);
        finish.countDown();
        assertThat(loading.get(5, TimeUnit.SECONDS)).isEqualTo(2);
        assertThat(cached.get()).isEqualTo(2);
    }

    @Test
    void failureIsNotKept() {
        Cached<Integer> cached = new Cached<>(KEEP, clock, () -> {
            if (loads.incrementAndGet() == 1) {
                throw new IllegalStateException("DB에 닿지 못했다");
            }
            return loads.get();
        });
        assertThatThrownBy(cached::get).isInstanceOf(IllegalStateException.class);
        assertThat(cached.get()).isEqualTo(2);
    }

    private static void await(CountDownLatch latch) {
        try {
            assertThat(latch.await(5, TimeUnit.SECONDS)).isTrue();
        } catch (InterruptedException exception) {
            throw new IllegalStateException(exception);
        }
    }
}

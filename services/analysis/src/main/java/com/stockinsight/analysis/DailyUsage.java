package com.stockinsight.analysis;

import java.time.Clock;
import java.time.Duration;
import java.time.LocalDate;
import java.time.ZoneId;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/** 사용자마다 하루에 쓴 횟수를 센다. 하루는 한국 시간 자정에 바뀐다. */
@Component
class DailyUsage {
    static final ZoneId SEOUL = ZoneId.of("Asia/Seoul");
    private static final int KEEP_DAYS = 7;

    enum Kind {
        COLLECTION,
        KEYWORD_DISCOVERY,
        KR_STOCK_DISCOVERY,
        US_STOCK_DISCOVERY,
        CONFIRMATION_MAIL
    }

    private final JdbcTemplate jdbc;
    private final AnalysisProperties.Daily limits;
    private final Clock clock;

    DailyUsage(JdbcTemplate jdbc, AnalysisProperties properties, Clock clock) {
        this.jdbc = jdbc;
        this.limits = properties.daily();
        this.clock = clock;
    }

    LocalDate today() {
        return LocalDate.now(clock.withZone(SEOUL));
    }

    /** 남은 횟수가 있으면 하나 쓰고 true. 동시에 불러도 한도를 넘지 않는다. */
    boolean use(UUID userId, LocalDate day, Kind kind) {
        int limit = limits.limit(kind);
        return limit > 0 && jdbc.update("""
                insert into daily_usage as u (user_id, used_on, kind, used) values (?, ?, ?, 1)
                on conflict (user_id, used_on, kind) do update set used = u.used + 1 where u.used < ?
                """, userId, day, kind.name(), limit) == 1;
    }

    /** 쓴 날의 횟수를 되돌린다. 자정을 넘겼어도 오늘의 횟수가 늘지 않는다. */
    void giveBack(UUID userId, LocalDate day, Kind kind) {
        jdbc.update("update daily_usage set used = used - 1 where user_id = ? and used_on = ? and kind = ? and used > 0",
                userId, day, kind.name());
    }

    DailyQuota quota(UUID userId, Kind kind) {
        LocalDate today = today();
        int used = jdbc.queryForList("select used from daily_usage where user_id = ? and used_on = ? and kind = ?",
                        Integer.class, userId, today, kind.name()).stream()
                .findFirst()
                .orElse(0);
        int limit = limits.limit(kind);
        return new DailyQuota(
                limit, Math.max(0, limit - used), today.plusDays(1).atStartOfDay(SEOUL).toInstant());
    }

    ProblemException exceeded(UUID userId, Kind kind) {
        DailyQuota quota = quota(userId, kind);
        return ProblemException.dailyLimitExceeded(quota, Duration.between(clock.instant(), quota.resetsAt()));
    }

    @Scheduled(initialDelayString = "PT1M", fixedDelayString = "P1D")
    void clean() {
        jdbc.update("delete from daily_usage where used_on < ?", today().minusDays(KEEP_DAYS));
    }
}

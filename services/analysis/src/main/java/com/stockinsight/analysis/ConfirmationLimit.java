package com.stockinsight.analysis;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.util.Locale;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/** 한 주소가 하루에 받는 확인 메일을 센다. 계정을 바꿔 가며 남에게 여러 번 보내지 못하게 한다. */
@Component
class ConfirmationLimit {
    private final JdbcTemplate jdbc;
    private final DailyUsage days;
    private final Clock clock;
    private final int limit;

    ConfirmationLimit(JdbcTemplate jdbc, DailyUsage days, Clock clock, AnalysisProperties properties) {
        this.jdbc = jdbc;
        this.days = days;
        this.clock = clock;
        this.limit = properties.mail().confirmationsPerAddress();
    }

    /** 남은 횟수가 있으면 하나 쓰고 true. 동시에 불러도 한도를 넘지 않는다. */
    boolean use(String address, LocalDate day) {
        return jdbc.update("""
                insert into confirmation_mail_counts as c (address_hash, day, sent) values (?, ?, 1)
                on conflict (address_hash, day) do update set sent = c.sent + 1 where c.sent < ?
                """, hash(address), day, limit) == 1;
    }

    void giveBack(String address, LocalDate day) {
        jdbc.update("update confirmation_mail_counts set sent = sent - 1 where address_hash = ? and day = ? and sent > 0",
                hash(address), day);
    }

    ProblemException exceeded() {
        Instant tomorrow = days.today().plusDays(1).atStartOfDay(DailyUsage.SEOUL).toInstant();
        return ProblemException.dailyLimitExceeded(
                new DailyQuota(limit, 0, tomorrow), Duration.between(clock.instant(), tomorrow));
    }

    @Scheduled(initialDelayString = "PT1M", fixedDelayString = "PT1H")
    void clean() {
        jdbc.update("delete from confirmation_mail_counts where day < ?", days.today());
    }

    /** 대소문자와 +꼬리표만 다른 주소는 같은 사람에게 간다. */
    private static byte[] hash(String address) {
        String person = address.toLowerCase(Locale.ROOT).replaceFirst("\\+[^@]*@", "@");
        try {
            return MessageDigest.getInstance("SHA-256").digest(person.getBytes(StandardCharsets.UTF_8));
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException(exception);
        }
    }
}

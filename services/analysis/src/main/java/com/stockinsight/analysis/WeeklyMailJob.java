package com.stockinsight.analysis;

import java.sql.Timestamp;
import java.time.Clock;
import java.time.DayOfWeek;
import java.time.LocalDate;
import java.time.LocalTime;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Function;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/**
 * 주간 요약 메일을 보낸다(ADR-0015). 월요일에는 지난주 국내 주가가 모두 들어온 뒤에만 보내고,
 * 늦었거나 하루 한도를 넘긴 것은 화요일에 보낸다. 보내기 전에 그 주를 적으므로 한 사람에게 두 번 가지 않는다.
 */
@Component
class WeeklyMailJob {
    private static final Logger log = LoggerFactory.getLogger(WeeklyMailJob.class);
    private static final LocalTime START = LocalTime.of(18, 0);
    private static final int KEYS_PER_REQUEST = 20;

    private record Reader(UUID userId, String address, String token, LocalDate lastWeek) {}

    /** 여러 사람이 같은 시계열을 저장하므로 한 번 받은 것을 이번 발송 동안 다시 쓴다. */
    private static final class Values {
        private final Map<String, WeeklyChanges.Value> known = new HashMap<>();
        private final Function<List<String>, Map<String, WeeklyChanges.Value>> source;

        Values(Function<List<String>, Map<String, WeeklyChanges.Value>> source) {
            this.source = source;
        }

        Map<String, WeeklyChanges.Value> load(Collection<String> keys) {
            List<String> missing = keys.stream().distinct().filter(key -> !known.containsKey(key)).toList();
            for (int from = 0; from < missing.size(); from += KEYS_PER_REQUEST) {
                List<String> part = missing.subList(from, Math.min(missing.size(), from + KEYS_PER_REQUEST));
                Map<String, WeeklyChanges.Value> values = source.apply(part);
                part.forEach(key -> known.put(key, values.get(key)));
            }
            return known;
        }
    }

    private final JdbcTemplate jdbc;
    private final CardRepository cards;
    private final TrendData trendData;
    private final MarketData marketData;
    private final Mailer mailer;
    private final MailTemplates templates;
    private final Clock clock;

    WeeklyMailJob(
            JdbcTemplate jdbc,
            CardRepository cards,
            TrendData trendData,
            MarketData marketData,
            Mailer mailer,
            MailTemplates templates,
            Clock clock) {
        this.jdbc = jdbc;
        this.cards = cards;
        this.trendData = trendData;
        this.marketData = marketData;
        this.mailer = mailer;
        this.templates = templates;
        this.clock = clock;
    }

    @Scheduled(cron = "${analysis.mail.schedule}", zone = "Asia/Seoul")
    void run() {
        LocalDate today = LocalDate.now(clock.withZone(DailyUsage.SEOUL));
        LocalDate week = WeeklyChanges.lastWeek(today);
        try {
            List<Reader> readers = waiting(week);
            if (readers.isEmpty()) {
                return;
            }
            // 금요일이 휴장이었으면 화요일에 보낸다.
            if (today.getDayOfWeek() == DayOfWeek.MONDAY && !marketData.hasKoreanPricesThrough(week.plusDays(4))) {
                return;
            }
            send(readers, week);
        } catch (ProblemException exception) {
            // 다음 차례에 이어서 한다.
            log.warn("주간 요약 메일에 넣을 데이터를 받지 못했다", exception);
        }
    }

    /** 이번 발송이 시작된 뒤에 켠 사람은 다음 주부터 받는다. 지난번에 못 받은 사람이 먼저다. */
    private List<Reader> waiting(LocalDate week) {
        return jdbc.query("""
                select user_id, address, token, last_week from weekly_mails
                where confirmed_at < ? and (last_week is null or last_week < ?)
                order by last_week nulls first, confirmed_at
                """,
                (row, number) -> new Reader(
                        row.getObject("user_id", UUID.class),
                        row.getString("address"),
                        row.getString("token"),
                        row.getObject("last_week", LocalDate.class)),
                Timestamp.from(week.plusWeeks(1).atTime(START).atZone(DailyUsage.SEOUL).toInstant()), week);
    }

    private void send(List<Reader> readers, LocalDate week) {
        Values yoys = new Values(trendData::lastYoy);
        Values gaps = new Values(marketData::lastGap);
        int sent = 0;
        int failed = 0;
        try {
            for (Reader reader : readers) {
                List<WeeklyChanges.Change> changes;
                try {
                    changes = changes(reader.userId(), yoys, gaps, week);
                } catch (ProblemException exception) {
                    if (exception.problem().status() != HttpStatus.NOT_FOUND.value()) {
                        throw exception;
                    }
                    // 한 사람의 카드가 잘못됐다고 나머지까지 못 받으면 안 된다.
                    log.warn("없는 시계열이 있어 한 사람의 주간 요약을 건너뛴다", exception);
                    failed++;
                    continue;
                }
                if (!claim(reader, week) || changes.isEmpty()) {
                    continue;
                }
                switch (mailer.send(reader.address(), templates.summary(changes, week, reader.token()))) {
                    case SENT -> sent++;
                    case FAILED -> failed++;
                    case LIMIT_REACHED -> {
                        release(reader, week);
                        log.info("오늘 보낼 수 있는 메일을 다 썼다. 남은 것은 다음 날 보낸다");
                        return;
                    }
                    case UNAVAILABLE -> {
                        release(reader, week);
                        log.warn("메일 서버를 쓸 수 없어 다음 차례에 이어서 보낸다");
                        return;
                    }
                }
            }
        } finally {
            if (sent + failed > 0) {
                log.info("주간 요약 메일 {}통을 보냈고 {}통은 보내지 못했다", sent, failed);
            }
        }
    }

    /** 홈과 같은 순서로 카드를 본다. 주가는 관심이 급등한 키워드의 짝만 받는다. */
    private List<WeeklyChanges.Change> changes(UUID userId, Values yoys, Values gaps, LocalDate week) {
        List<Card> mine = new ArrayList<>(cards.findByUserId(userId));
        mine.removeIf(card -> card.keyword() == null);
        mine.sort(Comparator.comparing(Card::collection, Comparator.reverseOrder())
                .thenComparing(Card::createdAt, Comparator.reverseOrder()));
        Map<String, WeeklyChanges.Value> yoy =
                yoys.load(mine.stream().map(card -> card.keyword().seriesKey()).toList());
        List<String> stocks = mine.stream()
                .filter(card -> card.stock() != null)
                .filter(card -> {
                    Double value = WeeklyChanges.latest(yoy.get(card.keyword().seriesKey()), week);
                    return value != null && value >= WeeklyChanges.SURGE;
                })
                .map(card -> card.stock().seriesKey())
                .toList();
        return WeeklyChanges.find(mine, yoy, gaps.load(stocks), week);
    }

    /** 그 사이 껐거나, 주소를 바꿨거나, 다른 곳에서 보내고 있으면 false다. */
    private boolean claim(Reader reader, LocalDate week) {
        return jdbc.update("""
                update weekly_mails set last_week = ?
                where user_id = ? and token = ? and confirmed_at is not null and (last_week is null or last_week < ?)
                """, week, reader.userId(), reader.token(), week) == 1;
    }

    private void release(Reader reader, LocalDate week) {
        jdbc.update("update weekly_mails set last_week = ? where user_id = ? and last_week = ?",
                reader.lastWeek(), reader.userId(), week);
    }
}

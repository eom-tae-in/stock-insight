package com.stockinsight.analysis;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.security.SecureRandom;
import java.sql.Timestamp;
import java.time.Clock;
import java.time.Duration;
import java.time.LocalDate;
import java.util.Base64;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** 주간 요약 메일을 켜고 끈다. 주소는 확인 메일의 버튼을 눌러야 쓴다. */
@RestController
class WeeklyMailController {
    private static final String PATH = "/api/v1/weekly-mail";
    static final String CONFIRMATION = PATH + "/confirmation";
    static final String UNSUBSCRIPTION = PATH + "/unsubscription";

    private static final Duration CONFIRM_WITHIN = Duration.ofHours(24);
    private static final int MAX_ADDRESS = 254;
    private static final Pattern ADDRESS = Pattern.compile("[A-Za-z0-9._%+'-]{1,64}@([A-Za-z0-9-]+\\.)+[A-Za-z]{2,}");
    private static final SecureRandom RANDOM = new SecureRandom();

    enum State {
        WAITING,
        ON
    }

    record WeeklyMail(String address, State state) {}

    /** 켜지 않았으면 비어 있다. */
    @JsonInclude(JsonInclude.Include.NON_NULL)
    record Saved(WeeklyMail weeklyMail) {}

    record Wanted(String address) {}

    record Link(String token) {}

    record Confirmed(boolean confirmed) {}

    private final JdbcTemplate jdbc;
    private final DailyUsage daily;
    private final ConfirmationLimit recipients;
    private final Mailer mailer;
    private final MailTemplates templates;
    private final Clock clock;

    WeeklyMailController(
            JdbcTemplate jdbc,
            DailyUsage daily,
            ConfirmationLimit recipients,
            Mailer mailer,
            MailTemplates templates,
            Clock clock) {
        this.jdbc = jdbc;
        this.daily = daily;
        this.recipients = recipients;
        this.mailer = mailer;
        this.templates = templates;
        this.clock = clock;
    }

    @GetMapping(PATH)
    Saved get(@AuthenticationPrincipal Jwt token) {
        return new Saved(find(Users.id(token)));
    }

    @PutMapping(PATH)
    WeeklyMail turnOn(@AuthenticationPrincipal Jwt token, @RequestBody Wanted wanted) {
        UUID userId = Users.id(token);
        String address = wanted.address() == null ? "" : wanted.address().strip();
        if (address.length() > MAX_ADDRESS || !ADDRESS.matcher(address).matches()) {
            throw ProblemException.invalid("address가 메일 주소가 아니다");
        }
        WeeklyMail saved = find(userId);
        if (saved != null && saved.state() == State.ON && saved.address().equals(address)) {
            return saved;
        }
        LocalDate today = daily.today();
        if (!daily.use(userId, today, DailyUsage.Kind.CONFIRMATION_MAIL)) {
            throw daily.exceeded(userId, DailyUsage.Kind.CONFIRMATION_MAIL);
        }
        if (!recipients.use(address, today)) {
            daily.giveBack(userId, today, DailyUsage.Kind.CONFIRMATION_MAIL);
            throw recipients.exceeded();
        }
        String link = newToken();
        // 보낸 뒤에 저장한다. 보내지 못했으면 쓰던 주소가 그대로 남는다.
        Mailer.Result result = mailer.sendConfirmation(address, templates.confirmation(link));
        if (result != Mailer.Result.SENT) {
            if (result != Mailer.Result.FAILED) {
                daily.giveBack(userId, today, DailyUsage.Kind.CONFIRMATION_MAIL);
                recipients.giveBack(address, today);
            }
            throw ProblemException.upstreamUnavailable(null, new IllegalStateException("확인 메일: " + result));
        }
        jdbc.update("""
                insert into weekly_mails (user_id, address, token, asked_at) values (?, ?, ?, ?)
                on conflict (user_id) do update
                set address = excluded.address, token = excluded.token, asked_at = excluded.asked_at, confirmed_at = null
                """, userId, address, link, Timestamp.from(clock.instant()));
        return new WeeklyMail(address, State.WAITING);
    }

    @DeleteMapping(PATH)
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void turnOff(@AuthenticationPrincipal Jwt token) {
        jdbc.update("delete from weekly_mails where user_id = ?", Users.id(token));
    }

    @PostMapping(CONFIRMATION)
    Confirmed confirm(@RequestBody Link link) {
        return new Confirmed(jdbc.update("""
                update weekly_mails set confirmed_at = coalesce(confirmed_at, ?)
                where token = ? and (confirmed_at is not null or asked_at > ?)
                """, Timestamp.from(clock.instant()), required(link), oldestAsk()) == 1);
    }

    @PostMapping(UNSUBSCRIPTION)
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void unsubscribe(@RequestBody Link link) {
        jdbc.update("delete from weekly_mails where token = ?", required(link));
    }

    /** 확인하지 않은 주소는 남의 것일 수 있어 오래 두지 않는다. */
    @Scheduled(initialDelayString = "PT1M", fixedDelayString = "PT1H")
    void forgetUnconfirmed() {
        jdbc.update("delete from weekly_mails where confirmed_at is null and asked_at <= ?", oldestAsk());
    }

    private WeeklyMail find(UUID userId) {
        return jdbc.query(
                        """
                        select address, confirmed_at is not null as confirmed from weekly_mails
                        where user_id = ? and (confirmed_at is not null or asked_at > ?)
                        """,
                        (row, number) -> new WeeklyMail(
                                row.getString("address"), row.getBoolean("confirmed") ? State.ON : State.WAITING),
                        userId, oldestAsk()).stream()
                .findFirst()
                .orElse(null);
    }

    private Timestamp oldestAsk() {
        return Timestamp.from(clock.instant().minus(CONFIRM_WITHIN));
    }

    private static String required(Link link) {
        if (link.token() == null) {
            throw ProblemException.invalid("token이 없다");
        }
        return link.token();
    }

    private static String newToken() {
        byte[] bytes = new byte[32];
        RANDOM.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }
}

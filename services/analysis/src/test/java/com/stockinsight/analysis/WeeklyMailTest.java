package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.time.LocalDate;
import java.time.ZonedDateTime;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.mail.javamail.JavaMailSenderImpl;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 메일을 켜고 끄기, 월요일과 화요일의 발송. */
class WeeklyMailTest extends ServiceTest {
    private static final String PATH = "/api/v1/weekly-mail";
    private static final String ADDRESS = "minseo@example.com";
    private static final LocalDate WEEK = LocalDate.of(2027, 3, 1);
    private static final ZonedDateTime MONDAY = WEEK.plusWeeks(1).atTime(18, 5).atZone(DailyUsage.SEOUL);
    private static final HttpClient HTTP = HttpClient.newHttpClient();
    private static final JsonMapper JSON = new JsonMapper();

    @Autowired
    private WeeklyMailJob job;

    @Autowired
    private WeeklyMailController controller;

    @Autowired
    private ConfirmationLimit limit;

    @Autowired
    private JavaMailSenderImpl smtp;

    @BeforeEach
    void start() throws Exception {
        jdbc.update("delete from weekly_mails");
        jdbc.update("delete from mail_counts");
        jdbc.update("delete from confirmation_mail_counts");
        mailpit("DELETE", "/api/v1/messages", "{}");
        SERVICES.week = WEEK;
        SERVICES.koreanPricesEnd = WEEK.plusDays(4);
        clock.moveTo(MONDAY.minusHours(3).toInstant());
    }

    @AfterEach
    void mailServerWorksAgain() throws Exception {
        smtp.setPort(MAILPIT.getMappedPort(1025));
        rejectRecipients(0);
    }

    @Test
    void turnsOnOnlyAfterTheButtonInTheMail() throws Exception {
        assertThat(state()).isNull();
        assertThat(ask(ADDRESS).body().get("state").asString()).isEqualTo("WAITING");
        assertThat(state()).isEqualTo("WAITING");
        JsonNode mail = mails().getFirst();
        assertThat(mail.get("To").get(0).get("Address").asString()).isEqualTo(ADDRESS);
        String token = token(mail);

        assertThat(confirm("다른값")).isFalse();
        assertThat(state()).isEqualTo("WAITING");
        assertThat(confirm(token)).isTrue();
        assertThat(confirm(token)).as("두 번 눌러도 된다").isTrue();
        assertThat(state()).isEqualTo("ON");

        ask(ADDRESS);
        assertThat(mails()).as("확인한 주소는 다시 묻지 않는다").hasSize(1);
        ask("new@example.com");
        assertThat(state()).as("바꾼 주소도 확인한다").isEqualTo("WAITING");
        assertThat(confirm(token)).as("앞 주소의 링크").isFalse();

        assertThat(send("DELETE", PATH, null).status()).isEqualTo(204);
        assertThat(state()).isNull();
        assertThat(rows()).isZero();
    }

    @Test
    void linkExpiresInADayAndTheAddressIsForgotten() throws Exception {
        ask(ADDRESS);
        String token = token(mails().getFirst());
        clock.moveTo(MONDAY.plusHours(22).toInstant());
        assertThat(confirm(token)).isFalse();
        assertThat(state()).isNull();
        controller.forgetUnconfirmed();
        assertThat(rows()).isZero();
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "minseo", "a@b", "a@example.com\r\nBcc: b@example.com", "a@example.com,b@example.com", "가@example.com"})
    void wrongAddressesAreRejected(String address) {
        assertThat(ask(address).code()).isEqualTo("INVALID_REQUEST");
    }

    @Test
    void fiveConfirmationsADay() throws Exception {
        for (int i = 0; i < 5; i++) {
            assertThat(ask("a" + i + "@example.com").status()).isEqualTo(200);
        }
        assertThat(ask("a5@example.com").code()).isEqualTo("DAILY_LIMIT_EXCEEDED");
        assertThat(mails()).hasSize(5);
    }

    @Test
    void oneAddressGetsThreeConfirmationsADayFromAnyone() throws Exception {
        for (String same : List.of("victim@example.com", "Victim@Example.com", "victim+1@example.com")) {
            assertThat(ask(UUID.randomUUID(), same).status()).isEqualTo(200);
        }
        UUID another = UUID.randomUUID();
        assertThat(ask(another, "victim@example.com").code()).isEqualTo("DAILY_LIMIT_EXCEEDED");
        assertThat(ask(another, "someone@example.com").status()).as("다른 주소는 된다").isEqualTo(200);
        assertThat(mails()).hasSize(4);

        clock.moveTo(MONDAY.plusDays(1).toInstant());
        limit.clean();
        assertThat(jdbc.queryForObject("select count(*) from confirmation_mail_counts", Integer.class)).isZero();
        assertThat(ask(another, "victim@example.com").status()).isEqualTo(200);
    }

    @Test
    void confirmationsLeaveRoomForTheWeeklyMails() throws Exception {
        turnOn();
        savedSurge();
        jdbc.update("update mail_counts set sent = 100, confirmations = 100");
        assertThat(ask(UUID.randomUUID(), "new@example.com").code()).isEqualTo("UPSTREAM_UNAVAILABLE");
        assertThat(mails()).isEmpty();
        runAt(MONDAY);
        assertThat(mails()).hasSize(1);
    }

    @Test
    void deadMailServerKeepsTheOldAddress() throws Exception {
        turnOn();
        smtp.setPort(1);
        assertThat(ask("new@example.com").code()).isEqualTo("UPSTREAM_UNAVAILABLE");
        assertThat(state()).isEqualTo("ON");
        assertThat(jdbc.queryForObject("select sent from mail_counts", Integer.class)).as("못 보낸 것은 세지 않는다").isOne();
    }

    @Test
    void sendsTheChangesOnceOnMondayEvening() throws Exception {
        turnOn();
        saved("STOCKS", CHIPS, SAMSUNG);
        saved("KEYWORDS", naver(1), null);
        SERVICES.weekly.putAll(Map.of(CHIPS, 48.2, SAMSUNG, -4.3, naver(1), -18.3));
        runAt(MONDAY);
        runAt(MONDAY.plusMinutes(5));
        runAt(MONDAY.plusDays(1));

        List<JsonNode> mails = mails();
        assertThat(mails).hasSize(1);
        JsonNode mail = mails.getFirst();
        assertThat(mail.get("Subject").asString()).isEqualTo("[StockInsight] 이번 주에 달라진 카드 2개");
        for (String body : List.of(mail.get("Text").asString(), mail.get("HTML").asString())) {
            assertThat(body)
                    .contains("3.1 ~ 3.7 주 기준", "관심↑ 주가↓", "삼성전자 × 반도체", "48.2%", "4.3% 아래예요", "관심 둔화", "18.3% 낮아요")
                    .contains("예측이 아니에요", "관심도 네이버 데이터랩 · 주가 금융위원회");
        }
        String token = token(mail);
        JsonNode headers = JSON.readTree(
                mailpit("GET", "/api/v1/message/" + mail.get("ID").asString() + "/headers", null));
        assertThat(headers.get("List-Unsubscribe").get(0).asString())
                .isEqualTo("<https://web.example/api/mail/unsubscribe?token=" + token + ">");
        assertThat(headers.get("List-Unsubscribe-Post").get(0).asString()).isEqualTo("List-Unsubscribe=One-Click");

        assertThat(unsubscribe(token)).isEqualTo(204);
        assertThat(unsubscribe(token)).as("두 번 눌러도 된다").isEqualTo(204);
        assertThat(rows()).isZero();
        SERVICES.week = WEEK.plusWeeks(1);
        SERVICES.koreanPricesEnd = WEEK.plusDays(11);
        runAt(MONDAY.plusWeeks(1));
        assertThat(mails()).as("그만 받으면 다음 주에 오지 않는다").hasSize(1);
    }

    @Test
    void waitsForFridayPricesUntilTuesday() throws Exception {
        turnOn();
        savedSurge();
        SERVICES.koreanPricesEnd = WEEK.plusDays(3);
        runAt(MONDAY);
        assertThat(mails()).isEmpty();
        runAt(MONDAY.plusDays(1));
        assertThat(mails()).hasSize(1);
    }

    @Test
    void nothingToSay() throws Exception {
        saved("KEYWORDS", CHIPS, null);
        SERVICES.weekly.put(CHIPS, 3.0);
        turnOn();
        ask(UUID.randomUUID(), "waiting@example.com");
        mailpit("DELETE", "/api/v1/messages", "{}");
        runAt(MONDAY);
        assertThat(mails()).as("달라진 카드가 없거나 확인하지 않은 주소").isEmpty();
    }

    @Test
    void dailyLimitMovesTheRestToTuesday() throws Exception {
        turnOn();
        savedSurge();
        jdbc.update("update mail_counts set sent = 300 where day = ?", MONDAY.toLocalDate());
        runAt(MONDAY.plusMinutes(1));
        assertThat(mails()).isEmpty();
        runAt(MONDAY.plusDays(1));
        assertThat(mails()).hasSize(1);
    }

    @Test
    void deadServicesAreTriedAgainButRejectedMailIsNot() throws Exception {
        turnOn();
        savedSurge();
        SERVICES.down.add("trend-data");
        runAt(MONDAY);
        SERVICES.down.clear();
        smtp.setPort(1);
        runAt(MONDAY.plusMinutes(5));
        assertThat(mails()).isEmpty();
        smtp.setPort(MAILPIT.getMappedPort(1025));
        rejectRecipients(100);
        runAt(MONDAY.plusMinutes(10));
        rejectRecipients(0);
        runAt(MONDAY.plusMinutes(15));
        assertThat(mails()).as("거절당한 메일은 다시 보내지 않는다").isEmpty();
    }

    private void savedSurge() {
        saved("KEYWORDS", CHIPS, null);
        SERVICES.weekly.put(CHIPS, 50.0);
    }

    /** 켠 뒤 받은 메일을 비운다. */
    private void turnOn() throws Exception {
        jdbc.update("delete from mail_counts");
        ask(ADDRESS);
        assertThat(confirm(token(mails().getFirst()))).isTrue();
        mailpit("DELETE", "/api/v1/messages", "{}");
    }

    private void runAt(ZonedDateTime time) {
        clock.moveTo(time.toInstant());
        job.run();
    }

    private Reply ask(String address) {
        return ask(userId, address);
    }

    private Reply ask(UUID user, String address) {
        return sendAs(user, "PUT", PATH, Map.of("address", address));
    }

    private boolean confirm(String token) {
        return sendAs((String) null, "POST", PATH + "/confirmation", Map.of("token", token)).body().get("confirmed").asBoolean();
    }

    private int unsubscribe(String token) {
        return sendAs((String) null, "POST", PATH + "/unsubscription", Map.of("token", token)).status();
    }

    /** 켜지 않았으면 null이다. */
    private String state() {
        JsonNode mail = send("GET", PATH, null).body().get("weekly_mail");
        return mail == null ? null : mail.get("state").asString();
    }

    private int rows() {
        return jdbc.queryForObject("select count(*) from weekly_mails", Integer.class);
    }

    private static String token(JsonNode mail) {
        Matcher link = Pattern.compile("https://web\\.example/mail/(?:confirm|unsubscribe)\\?token=([\\w-]{43})")
                .matcher(mail.get("Text").asString());
        assertThat(link.find()).isTrue();
        return link.group(1);
    }

    /** 새것부터 */
    private static List<JsonNode> mails() throws Exception {
        List<JsonNode> mails = new java.util.ArrayList<>();
        for (JsonNode item : JSON.readTree(mailpit("GET", "/api/v1/messages", null)).get("messages")) {
            mails.add(JSON.readTree(mailpit("GET", "/api/v1/message/" + item.get("ID").asString(), null)));
        }
        return mails;
    }

    private static void rejectRecipients(int probability) throws Exception {
        mailpit("PUT", "/api/v1/chaos", "{\"Recipient\":{\"ErrorCode\":550,\"Probability\":" + probability + "}}");
    }

    private static String mailpit(String method, String path, String body) throws Exception {
        HttpRequest request = HttpRequest.newBuilder(
                        URI.create("http://" + MAILPIT.getHost() + ":" + MAILPIT.getMappedPort(8025) + path))
                .timeout(Duration.ofSeconds(10))
                .method(method, body == null ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofString(body))
                .build();
        HttpResponse<String> response = HTTP.send(request, HttpResponse.BodyHandlers.ofString());
        assertThat(response.statusCode()).as("%s %s", path, response.body()).isEqualTo(200);
        return response.body();
    }
}

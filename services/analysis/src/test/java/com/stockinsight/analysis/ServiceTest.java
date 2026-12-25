package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Tag;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.testcontainers.service.connection.ServiceConnection;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Primary;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.containers.wait.strategy.Wait;
import org.testcontainers.postgresql.PostgreSQLContainer;
import org.testcontainers.rabbitmq.RabbitMQContainer;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 실제 PostgreSQL과 RabbitMQ에 서비스 하나를 띄우고 모든 검사가 같이 쓴다. 사용자는 검사마다 새로 만든다. */
@Tag("integration")
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@Import(ServiceTest.Containers.class)
abstract class ServiceTest {
    static final String CHIPS = "naver|반도체|device=all|gender=all|age=all";
    static final String GOOGLE = "google|nvidia|geo=US|type=web";
    static final String NVDA = "US|NVDA";
    static final String SAMSUNG = "KR|005930";
    /** 모든 요청에 붙이는 추적 번호 */
    static final String TRACE_ID = "0af7651916cd43dd8448eb211c80319c";
    static final FakeServices SERVICES = new FakeServices();

    /** 받은 메일을 보여 주는 가짜 메일 서버. chaos로 거절하게 할 수 있다. */
    static final GenericContainer<?> MAILPIT = new GenericContainer<>("axllent/mailpit:v1.35.1")
            .withExposedPorts(1025, 8025)
            .withEnv("MP_ENABLE_CHAOS", "true")
            .waitingFor(Wait.forHttp("/readyz").forPort(8025));

    static {
        MAILPIT.start();
    }

    private static final Contract CONTRACT = new Contract("analysis");
    private static final HttpClient HTTP = HttpClient.newHttpClient();
    private static final JsonMapper JSON = new JsonMapper();

    @TestConfiguration(proxyBeanMethods = false)
    static class Containers {
        @Bean
        @ServiceConnection
        PostgreSQLContainer postgres() {
            return new PostgreSQLContainer("postgres:18.7-alpine");
        }

        @Bean
        @ServiceConnection
        RabbitMQContainer rabbitmq() {
            return new RabbitMQContainer("rabbitmq:4.4.2-management-alpine");
        }

        @Bean
        @Primary
        MovableClock testClock() {
            return new MovableClock();
        }
    }

    static final class MovableClock extends Clock {
        private volatile Duration ahead = Duration.ZERO;

        void moveTo(Instant instant) {
            ahead = Duration.between(Instant.now(), instant);
        }

        void restore() {
            ahead = Duration.ZERO;
        }

        @Override
        public Instant instant() {
            return Instant.now().plus(ahead);
        }

        @Override
        public ZoneId getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(ZoneId zone) {
            return Clock.fixed(instant(), zone);
        }
    }

    record Reply(int status, JsonNode body, String retryAfter) {
        String code() {
            return body.get("code").asString();
        }
    }

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("RABBITMQ_URL", () -> "amqp://overridden-by-the-container");
        registry.add("OIDC_ISSUER", () -> FakeServices.ISSUER);
        registry.add("OIDC_JWKS_URI", () -> SERVICES.url("/jwks"));
        registry.add("OIDC_TOKEN_URI", () -> SERVICES.url("/token"));
        registry.add("OIDC_CLIENT_SECRET", () -> "analysis-secret");
        registry.add("MARKET_DATA_URL", () -> SERVICES.url("/market-data"));
        registry.add("TREND_DATA_URL", () -> SERVICES.url("/trend-data"));
        registry.add("SMTP_HOST", MAILPIT::getHost);
        registry.add("SMTP_PORT", () -> MAILPIT.getMappedPort(1025));
        registry.add("SMTP_STARTTLS", () -> false);
        registry.add("MAIL_FROM", () -> "no-reply@example.com");
        registry.add("WEB_URL", () -> "https://web.example");
        registry.add("WEEKLY_MAIL_SCHEDULE", () -> "-"); // 검사가 직접 부른다
        registry.add("POPULAR_KEEP", () -> "0s"); // 저장한 것이 바로 보이는지 확인한다
        registry.add("INSIGHT_URL", () -> SERVICES.url("/insight"));
    }

    @Value("${local.server.port}")
    private int port;

    @Autowired
    JdbcTemplate jdbc;

    @Autowired
    MovableClock clock;

    final UUID userId = UUID.randomUUID();

    @BeforeEach
    void resetServices() {
        SERVICES.reset();
        clock.restore();
    }

    @AfterEach
    void onlyPromisedRequests() {
        assertThat(SERVICES.broken).isEmpty();
        assertThat(SERVICES.received).as("사용자 번호는 다른 서비스에 보내지 않는다").noneMatch(call -> call.contains(userId.toString()));
    }

    Reply send(String method, String path, Object body) {
        return sendAs(SERVICES.userToken(userId), method, path, body);
    }

    Reply sendAs(UUID user, String method, String path, Object body) {
        return sendAs(SERVICES.userToken(user), method, path, body);
    }

    /** 받은 응답을 약속서와 비교한다. */
    Reply sendAs(String token, String method, String path, Object body) {
        HttpResponse<String> response = exchange(token, method, path, body);
        CONTRACT.checkResponse(
                method, response.uri(), response.statusCode(), response.headers().map(), response.body());
        return new Reply(
                response.statusCode(),
                response.body().isEmpty() ? null : JSON.readTree(response.body()),
                response.headers().firstValue("Retry-After").orElse(null));
    }

    HttpResponse<String> exchange(String token, String method, String path, Object body) {
        HttpRequest.Builder request = HttpRequest.newBuilder(
                URI.create("http://localhost:" + port + path.replace("|", "%7C")))
                .header("traceparent", "00-" + TRACE_ID + "-b7ad6b7169203331-01");
        if (token != null) {
            request.header("Authorization", "Bearer " + token);
        }
        if (body != null) {
            request.header("Content-Type", "application/json");
        }
        request.method(method, body == null
                ? HttpRequest.BodyPublishers.noBody()
                : HttpRequest.BodyPublishers.ofString(body instanceof String text ? text : JSON.writeValueAsString(body)));
        try {
            return HTTP.send(request.build(), HttpResponse.BodyHandlers.ofString());
        } catch (IOException exception) {
            throw new IllegalStateException(exception);
        } catch (InterruptedException exception) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(exception);
        }
    }

    Reply save(String collection, String interestKey, String stockKey) {
        return saveAs(userId, collection, interestKey, stockKey);
    }

    Reply saveAs(UUID user, String collection, String interestKey, String stockKey) {
        Map<String, String> card = new java.util.HashMap<>(Map.of("collection", collection));
        if (interestKey != null) {
            card.put("interest_series_key", interestKey);
            card.put("keyword_label", "반도체");
        }
        if (stockKey != null) {
            card.put("stock_series_key", stockKey);
        }
        return sendAs(user, "POST", "/api/v1/cards", card);
    }

    /** 저장하고 카드 번호를 준다. */
    String saved(String collection, String interestKey, String stockKey) {
        Reply reply = save(collection, interestKey, stockKey);
        assertThat(reply.status()).as("%s", reply).isEqualTo(201);
        return reply.body().get("card_id").asString();
    }

    static String naver(int number) {
        return "naver|키워드" + number + "|device=all|gender=all|age=all";
    }

    List<String> events(String cardId) {
        return jdbc.queryForList("""
                select concat_ws(' ', data->>'series_key', data->>'state', data->>'version') from outbox
                where type = 'subscription.changed' and data->>'subscription_id' = ? order by seq
                """, String.class, cardId);
    }
}

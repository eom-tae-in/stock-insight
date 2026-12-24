package com.stockinsight.gateway;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.http.HttpResponse;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.containers.GenericContainer;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;

@Tag("integration")
@Testcontainers
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = "REQUESTS_PER_MINUTE=5")
class UserRateLimitTest {
    @Container
    static final GenericContainer<?> REDIS = new GenericContainer<>("redis:8.12.2-alpine").withExposedPorts(6379);

    private static final FakeServices SERVICES = new FakeServices();

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        SERVICES.register(registry);
        registry.add("REDIS_URL", () -> "redis://" + REDIS.getHost() + ":" + REDIS.getMappedPort(6379));
    }

    @Value("${local.server.port}")
    private int port;

    @Test
    void limitIsSharedAcrossServicesButNotAcrossUsers() throws Exception {
        String user = SERVICES.token();
        String[] paths = {"/api/v1/usage", "/api/v1/stocks", "/api/v1/interest-keys", "/api/v1/account", "/api/v1/cards"};
        for (String path : paths) {
            assertThat(new Client(port).get(path, user).statusCode()).as(path).isEqualTo(200);
        }
        HttpResponse<String> limited = new Client(port).get("/api/v1/discoveries", user);
        assertThat(limited.statusCode()).isEqualTo(429);
        assertThat(limited.headers().firstValue("Retry-After")).isPresent();
        assertThat(limited.body()).contains("\"code\":\"RATE_LIMITED\"");

        assertThat(new Client(port).get("/api/v1/usage", SERVICES.token()).statusCode()).isEqualTo(200);
    }

    @Test
    void mailLinksShareOneLimit() throws Exception {
        String link = "/api/v1/weekly-mail/unsubscription";
        for (int i = 0; i < 5; i++) {
            HttpResponse<String> passed = new Client(port).post(link);
            assertThat(passed.statusCode()).isEqualTo(200);
            assertThat(passed.body()).isEqualTo("analysis");
        }
        assertThat(new Client(port).post(link).statusCode()).isEqualTo(429);
    }
}

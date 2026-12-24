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
    void mailLinksAreCountedByAddress() throws Exception {
        for (int i = 0; i < 5; i++) {
            assertThat(unsubscribe("203.0.113.7")).isEqualTo(200);
        }
        assertThat(unsubscribe("203.0.113.7")).isEqualTo(429);
        assertThat(unsubscribe("::ffff:203.0.113.7")).as("같은 IPv4").isEqualTo(429);
        assertThat(unsubscribe("203.0.113.8")).as("다른 사람은 막히지 않는다").isEqualTo(200);

        for (int i = 0; i < 5; i++) {
            assertThat(unsubscribe("2001:db8:1:2::" + i)).isEqualTo(200);
        }
        assertThat(unsubscribe("2001:db8:1:2:ffff::1")).as("한 사람이 가진 IPv6").isEqualTo(429);
        assertThat(unsubscribe("2001:db8:1:3::1")).isEqualTo(200);
    }

    @Test
    void wrongAddressesShareTheSendersLimit() throws Exception {
        for (String wrong : new String[] {"", "example.com", "1.2.3", "203.0.113.7, 1.1.1.1", "x".repeat(500)}) {
            assertThat(unsubscribe(wrong)).isEqualTo(200);
        }
        assertThat(unsubscribe("another")).isEqualTo(429);
    }

    private int unsubscribe(String clientIp) throws Exception {
        return new Client(port)
                .post("/api/v1/weekly-mail/unsubscription", "X-Client-Ip", clientIp)
                .statusCode();
    }
}

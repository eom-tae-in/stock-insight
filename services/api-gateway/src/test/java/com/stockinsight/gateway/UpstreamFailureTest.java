package com.stockinsight.gateway;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.http.HttpResponse;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = "REDIS_URL=redis://127.0.0.1:1")
class UpstreamFailureTest {
    private static final FakeServices SERVICES = new FakeServices();

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        SERVICES.register(registry);
        registry.add("ANALYSIS_URL", () -> "http://127.0.0.1:1");
    }

    @Value("${local.server.port}")
    private int port;

    @Test
    void stoppedServiceIsReportedAsUnavailable() throws Exception {
        HttpResponse<String> response = new Client(port).get("/api/v1/usage", SERVICES.token());
        assertThat(response.statusCode()).isEqualTo(503);
        assertThat(response.body()).contains("\"code\":\"UPSTREAM_UNAVAILABLE\"");
    }
}

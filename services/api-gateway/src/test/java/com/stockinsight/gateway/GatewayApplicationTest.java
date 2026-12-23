package com.stockinsight.gateway;

import static org.assertj.core.api.Assertions.assertThat;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;

@SpringBootTest(
    webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
    properties = {
        "OIDC_ISSUER=http://auth.invalid",
        "OIDC_JWKS_URI=http://auth.invalid/oauth2/jwks"
    })
class GatewayApplicationTest {
    @Value("${local.server.port}")
    private int port;

    @Test
    void healthIsOpen() throws Exception {
        assertThat(status("/actuator/health/liveness")).isEqualTo(200);
    }

    @Test
    void requestWithoutTokenIsRejected() throws Exception {
        assertThat(status("/api/v1/cards")).isEqualTo(401);
    }

    private int status(String path) throws IOException, InterruptedException {
        try (HttpClient client = HttpClient.newHttpClient()) {
            HttpRequest request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path)).build();
            return client.send(request, HttpResponse.BodyHandlers.discarding()).statusCode();
        }
    }
}

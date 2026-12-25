package com.stockinsight.gateway;

import static org.assertj.core.api.Assertions.assertThat;

import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.JWSHeader;
import com.nimbusds.jose.crypto.MACSigner;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.PlainJWT;
import com.nimbusds.jwt.SignedJWT;
import java.io.InputStream;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.Date;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.yaml.snakeyaml.Yaml;

/** Redis 없이 켠다. 요청 수 제한이 멈춰도 나머지는 그대로 동작해야 한다. */
@SpringBootTest(
        webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "REDIS_URL=redis://127.0.0.1:1")
class GatewayApplicationTest {
    private static final FakeServices SERVICES = new FakeServices();

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        SERVICES.register(registry);
    }

    @Value("${local.server.port}")
    private int port;

    @Test
    void healthIsOpen() throws Exception {
        assertThat(get("/actuator/health/liveness", null).statusCode()).isEqualTo(200);
        assertThat(get("/actuator/health/readiness", null).statusCode()).isEqualTo(200);
    }

    @ParameterizedTest
    @ValueSource(strings = {"auth", "analysis", "market-data", "trend-data", "insight"})
    void everyPublicPathInTheContractReachesItsServiceAndInternalPathsDoNot(String service) throws Exception {
        for (String path : contractPaths(service)) {
            HttpResponse<String> response = get(path.replaceAll("\\{[^}]+}", "0193f0aa-0000-7000-8000-000000000001"),
                    SERVICES.token(claims -> claims.claim("admin", true), SERVICES.key));
            if (path.startsWith("/api/v1/internal/")) {
                assertThat(response.statusCode()).as(path).isEqualTo(404);
            } else {
                assertThat(response.body()).as(path).isEqualTo(service);
            }
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {
        "/api/v1/cards/../internal/subscriptions",
        "/api/v1/cards/%2e%2e/internal/subscriptions",
        "/api/v1/cards/..%2finternal/subscriptions",
        "/api/v1/cards//../internal/subscriptions",
        "/oauth2/token",
        "/actuator/env"
    })
    void otherPathsAreNotForwarded(String path) throws Exception {
        SERVICES.lastHeaders = null;
        assertThat(get(path, SERVICES.token()).statusCode()).isIn(400, 404);
        assertThat(SERVICES.lastHeaders).isNull();
    }

    @Test
    void userHeadersFromOutsideAreRemoved() throws Exception {
        get("/api/v1/usage", SERVICES.token(), "X-User-Id", "someone", "X-Admin", "true");
        assertThat(SERVICES.lastHeaders).doesNotContainKeys("X-user-id", "X-admin");
        assertThat(SERVICES.lastHeaders.getFirst("Authorization")).startsWith("Bearer ");
    }

    @Test
    void theTraceContinuesToTheService() throws Exception {
        String traceId = "0af7651916cd43dd8448eb211c80319c";
        for (String kept : List.of("01", "00")) {
            get("/api/v1/usage", SERVICES.token(), "traceparent", "00-" + traceId + "-b7ad6b7169203331-" + kept);
            assertThat(SERVICES.lastHeaders.getFirst("traceparent")).matches("00-" + traceId + "-[0-9a-f]{16}-" + kept);
        }
        // 무엇을 남길지는 web이 정한다. 번호 없이 온 요청은 남기지 않는다.
        get("/api/v1/usage", SERVICES.token());
        assertThat(SERVICES.lastHeaders.getFirst("traceparent")).doesNotContain(traceId).doesNotEndWith("-01");
    }

    @Test
    void requestWithoutTokenIsRejected() throws Exception {
        assertRejected(null);
        assertThat(get("/api/v1/internal/subscriptions", null).statusCode()).isEqualTo(401);
    }

    @Test
    void onlyMailLinksWorkWithoutToken() throws Exception {
        for (String link : List.of("/api/v1/weekly-mail/confirmation", "/api/v1/weekly-mail/unsubscription")) {
            assertThat(new Client(port).post(link).body()).as(link).isEqualTo("analysis");
            assertThat(get(link, null).statusCode()).as(link).isEqualTo(401);
        }
        SERVICES.lastHeaders = null;
        assertThat(new Client(port).post("/api/v1/weekly-mail").statusCode()).isEqualTo(401);
        assertThat(new Client(port).post("/api/v1/weekly-mail/confirmation/../../cards").statusCode()).isIn(400, 401, 404);
        assertThat(SERVICES.lastHeaders).isNull();
    }

    @Test
    void forgedTokensAreRejected() throws Exception {
        assertRejected("not-a-token");
        assertRejected(SERVICES.token(claims -> claims, FakeServices.newKey()));
        assertRejected(SERVICES.token(claims -> claims.issuer("http://evil.test"), SERVICES.key));
        assertRejected(SERVICES.token(claims -> claims.audience("web"), SERVICES.key));

        // 내용을 바꾸고 서명은 그대로 둔 토큰
        String[] parts = SERVICES.token().split("\\.");
        assertRejected(parts[0] + "." + SERVICES.token().split("\\.")[1] + "." + parts[2]);

        JWTClaimsSet claims = SignedJWT.parse(SERVICES.token()).getJWTClaimsSet();
        assertRejected(new PlainJWT(claims).serialize());

        // 누구나 아는 공개키를 비밀값처럼 써서 서명한 토큰
        SignedJWT confused = new SignedJWT(new JWSHeader.Builder(JWSAlgorithm.HS256).keyID("auth").build(), claims);
        confused.sign(new MACSigner(SERVICES.key.toRSAPublicKey().getEncoded()));
        assertRejected(confused.serialize());
    }

    @Test
    void expiredTokensAreRejected() throws Exception {
        assertRejected(SERVICES.token(
                claims -> claims.expirationTime(Date.from(Instant.now().minusSeconds(120))), SERVICES.key));
    }

    @Test
    void serviceTokensCannotUseThisEntrance() throws Exception {
        String token = SERVICES.token(
                claims -> claims.subject("analysis").claim("scope", List.of("internal")), SERVICES.key);
        HttpResponse<String> response = get("/api/v1/cards", token);
        assertThat(response.statusCode()).isEqualTo(403);
        assertThat(response.body()).contains("\"code\":\"FORBIDDEN\"");
    }

    @Test
    void onlyAdminsReachAdminPaths() throws Exception {
        SERVICES.lastHeaders = null;
        String path = "/api/v1/admin/notices";
        assertThat(get(path, null).statusCode()).isEqualTo(401);
        assertThat(get(path, SERVICES.token()).statusCode()).isEqualTo(403);
        assertThat(get(path, SERVICES.token(), "X-Admin", "true").statusCode()).isEqualTo(403);
        for (Object forged : List.of("true", 1, false)) {
            assertThat(get(path, SERVICES.token(claims -> claims.claim("admin", forged), SERVICES.key)).statusCode())
                    .as("%s", forged).isEqualTo(403);
        }
        assertThat(get(path, SERVICES.token(
                claims -> claims.claim("scope", List.of("internal")).claim("admin", true), SERVICES.key)).statusCode())
                .as("서비스 토큰").isEqualTo(403);
        assertThat(SERVICES.lastHeaders).isNull();
    }

    private void assertRejected(String token) throws Exception {
        SERVICES.lastHeaders = null;
        HttpResponse<String> response = get("/api/v1/cards", token);
        assertThat(response.statusCode()).isEqualTo(401);
        assertThat(response.headers().firstValue("Content-Type")).hasValue("application/problem+json");
        assertThat(response.body()).contains("\"code\":\"UNAUTHENTICATED\"");
        assertThat(SERVICES.lastHeaders).isNull();
    }

    private HttpResponse<String> get(String path, String token, String... headers) throws Exception {
        return new Client(port).get(path, token, headers);
    }

    private static List<String> contractPaths(String service) throws Exception {
        try (InputStream file = Files.newInputStream(Path.of("../../contracts", service, "api/openapi.yaml"))) {
            Map<String, Map<String, Object>> contract = new Yaml().load(file);
            return contract.get("paths").keySet().stream().filter(path -> path.startsWith("/api/")).toList();
        }
    }
}

package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.net.http.HttpResponse;
import java.time.Instant;
import java.util.Date;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

/** 토큰 확인. */
class AccessTest extends ServiceTest {
    private static final String CARDS = "/api/v1/cards?collection=KEYWORDS";
    private static final String COUNTS = "/api/v1/internal/subscription-counts?owner=trend-data";

    @Test
    void forgedAndForeignTokensAreRejected() {
        String subject = userId.toString();
        assertUnauthenticated(null);
        assertUnauthenticated("abc");
        assertUnauthenticated(FakeServices.sign(
                claims -> claims.subject(subject).claim("scope", List.of("openid")), FakeServices.newKey("test")));
        assertUnauthenticated(FakeServices.sign(claims -> claims.subject(subject)
                .claim("scope", List.of("openid")).issuer("http://evil.example"), SERVICES.key));
        assertUnauthenticated(FakeServices.sign(claims -> claims.subject(subject)
                .claim("scope", List.of("openid")).audience("web"), SERVICES.key));
        assertUnauthenticated(FakeServices.sign(claims -> claims.subject(subject)
                .claim("scope", List.of("openid")).expirationTime(Date.from(Instant.now().minusSeconds(120))), SERVICES.key));
        assertUnauthenticated(FakeServices.sign(claims -> claims.subject("not-a-user")
                .claim("scope", List.of("openid")), SERVICES.key));
        assertUnauthenticated(SERVICES.serviceToken("market-data"));
        assertThat(sendAs((String) null, "POST", "/api/v1/cards", Map.of()).status()).isEqualTo(401);
    }

    /** 모르는 열쇠로 서명한 토큰이 오면 열쇠를 다시 받는다. auth가 바꾼 새 열쇠일 수 있어 401로 답하지 않는다. */
    @Test
    void unreachableAuthIsNotAFailedLogin() {
        String token = FakeServices.sign(
                claims -> claims.subject(userId.toString()).claim("scope", List.of("openid")),
                FakeServices.newKey("rotated"));
        SERVICES.down.add("auth");
        HttpResponse<String> response = exchange(token, "GET", CARDS, null); // 약속서의 조회에는 503이 없다
        SERVICES.down.clear();
        assertThat(response.statusCode()).isEqualTo(503);
        assertThat(response.body()).contains("\"UPSTREAM_UNAVAILABLE\"");
        assertUnauthenticated(token);
    }

    @Test
    void usersCannotReadSubscriptions() {
        assertThat(sendAs((String) null, "GET", COUNTS, null).status()).isEqualTo(401);
        Reply reply = send("GET", COUNTS, null);
        assertThat(reply.status()).isEqualTo(403);
        assertThat(reply.code()).isEqualTo("FORBIDDEN");
        assertThat(sendAs(SERVICES.serviceToken("trend-data"), "GET", COUNTS, null).status()).isEqualTo(200);
    }

    private void assertUnauthenticated(String token) {
        Reply reply = sendAs(token, "GET", CARDS, null);
        assertThat(reply.status()).isEqualTo(401);
        assertThat(reply.code()).isEqualTo("UNAUTHENTICATED");
    }
}

package com.stockinsight.auth;

import com.nimbusds.jose.jwk.source.JWKSource;
import com.nimbusds.jose.proc.SecurityContext;
import java.net.http.HttpClient;
import java.sql.Timestamp;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.client.JdkClientHttpRequestFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.security.oauth2.jose.jws.SignatureAlgorithm;
import org.springframework.security.oauth2.jwt.JwsHeader;
import org.springframework.security.oauth2.jwt.JwtClaimsSet;
import org.springframework.security.oauth2.jwt.JwtEncoder;
import org.springframework.security.oauth2.jwt.JwtEncoderParameters;
import org.springframework.security.oauth2.jwt.NimbusJwtEncoder;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;

/**
 * 탈퇴한 사람의 카드와 설정을 analysis에서 지운다. analysis가 멈춰 있으면 살아날 때까지 다시 한다.
 *
 * <p>탈퇴해도 이미 준 access 토큰은 끝날 때까지 쓸 수 있어, 그 사이 다시 저장한 것이 남을 수 있다. 그래서 바로 한 번,
 * 토큰이 모두 끝난 뒤에 한 번 더 지운다.
 */
@Component
class WithdrawalEraser {
    private static final Logger log = LoggerFactory.getLogger(WithdrawalEraser.class);
    private static final Duration RETRY = Duration.ofMinutes(1);
    /** 서비스마다 시계가 조금 달라도 토큰이 끝났다고 볼 여유. */
    private static final Duration CLOCK_SKEW = Duration.ofMinutes(2);

    private record Withdrawal(UUID userId, Instant requestedAt) {}

    private final JdbcTemplate jdbc;
    private final JwtEncoder tokens;
    private final AuthProperties properties;
    private final RestClient analysis;

    WithdrawalEraser(JdbcTemplate jdbc, JWKSource<SecurityContext> keys, AuthProperties properties) {
        this.jdbc = jdbc;
        this.tokens = new NimbusJwtEncoder(keys);
        this.properties = properties;
        var requests = new JdkClientHttpRequestFactory(
                HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3)).build());
        requests.setReadTimeout(Duration.ofSeconds(10));
        this.analysis = RestClient.builder()
                .baseUrl(properties.analysisUrl().toString())
                .requestFactory(requests)
                .build();
    }

    @Scheduled(fixedDelayString = "PT2S")
    void run() {
        List<Withdrawal> waiting = jdbc.query(
                "select user_id, requested_at from withdrawals where next_attempt_at <= now() order by next_attempt_at limit 100",
                (row, number) -> new Withdrawal(
                        row.getObject("user_id", UUID.class), row.getTimestamp("requested_at").toInstant()));
        for (Withdrawal withdrawal : waiting) {
            Instant startedAt = Instant.now();
            try {
                erase(withdrawal.userId());
            } catch (RestClientException exception) {
                // 주소에 사용자 번호가 있으므로 예외의 글은 남기지 않는다.
                log.warn("탈퇴한 사람의 데이터를 아직 지우지 못했다: {}", exception.getClass().getSimpleName());
                postpone(withdrawal, startedAt.plus(RETRY));
                continue;
            }
            Instant tokensEnd = withdrawal.requestedAt().plus(properties.accessTokenTtl()).plus(CLOCK_SKEW);
            if (startedAt.isAfter(tokensEnd)) {
                jdbc.update("delete from withdrawals where user_id = ?", withdrawal.userId());
            } else {
                postpone(withdrawal, tokensEnd);
            }
        }
    }

    private void postpone(Withdrawal withdrawal, Instant until) {
        // 1초를 더해, 다시 할 때는 반드시 토큰이 끝난 뒤가 되게 한다.
        jdbc.update("update withdrawals set next_attempt_at = ? where user_id = ?",
                Timestamp.from(until.plusSeconds(1)), withdrawal.userId());
    }

    private void erase(UUID userId) {
        analysis.delete()
                .uri("/api/v1/internal/users/{id}", userId)
                .headers(headers -> headers.setBearerAuth(serviceToken()))
                .retrieve()
                .toBodilessEntity();
    }

    /** 다른 서비스가 받는 서비스 토큰과 같은 모양이다. 자기에게 HTTP로 부탁하지 않고 직접 서명한다. */
    private String serviceToken() {
        Instant now = Instant.now();
        return tokens.encode(JwtEncoderParameters.from(
                        JwsHeader.with(SignatureAlgorithm.RS256).build(),
                        JwtClaimsSet.builder()
                                .issuer(properties.issuer().toString())
                                .subject("auth")
                                .audience(List.of(TokenServerConfig.API_AUDIENCE))
                                .claim("scope", List.of("internal"))
                                .issuedAt(now)
                                .expiresAt(now.plus(RETRY))
                                .build()))
                .getTokenValue();
    }
}

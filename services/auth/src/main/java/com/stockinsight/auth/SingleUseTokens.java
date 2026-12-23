package com.stockinsight.auth;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.List;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.authentication.AuthenticationProvider;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.AuthenticationException;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeAuthenticationToken;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2RefreshTokenAuthenticationToken;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

/**
 * 코드와 refresh 토큰을 한 번만 쓰게 한다.
 *
 * <p>Spring은 갱신할 때 새 refresh 토큰을 주지만 옛 토큰을 기억하지 않아, 훔친 토큰이 다시 와도 모르는 토큰으로만 본다.
 * 여기서 쓴 토큰의 지문을 남기고, 같은 것이 또 오면 그 로그인에서 나온 토큰을 모두 끊는다. 두 요청이 동시에 와도
 * 하나만 통과하도록 로그인 기록의 줄을 잠근다.
 */
@Component
class SingleUseTokens {
    private static final Logger log = LoggerFactory.getLogger(SingleUseTokens.class);

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transaction;

    SingleUseTokens(JdbcTemplate jdbc, PlatformTransactionManager transactions) {
        this.jdbc = jdbc;
        this.transaction = new TransactionTemplate(transactions);
    }

    AuthenticationProvider guard(AuthenticationProvider delegate) {
        return new AuthenticationProvider() {
            @Override
            public Authentication authenticate(Authentication authentication) {
                // 거절할 때도 "모두 끊기"는 저장되어야 하므로 예외를 거래 밖에서 던진다.
                Result result = transaction.execute(status -> {
                    try {
                        return new Result(authenticateOnce(delegate, authentication), null);
                    } catch (AuthenticationException exception) {
                        return new Result(null, exception);
                    }
                });
                if (result.failure() != null) {
                    throw result.failure();
                }
                return result.success();
            }

            @Override
            public boolean supports(Class<?> authentication) {
                return delegate.supports(authentication);
            }
        };
    }

    private record Result(Authentication success, AuthenticationException failure) {}

    private Authentication authenticateOnce(AuthenticationProvider delegate, Authentication authentication) {
        if (authentication instanceof OAuth2AuthorizationCodeAuthenticationToken code) {
            jdbc.queryForList(
                    "select id from oauth2_authorization where authorization_code_value = ? for update",
                    String.class, code.getCode());
            return delegate.authenticate(authentication);
        }
        if (!(authentication instanceof OAuth2RefreshTokenAuthenticationToken refresh)) {
            return delegate.authenticate(authentication);
        }
        byte[] hash = sha256(refresh.getRefreshToken());
        List<String> current = jdbc.queryForList(
                "select id from oauth2_authorization where refresh_token_value = ? for update",
                String.class, refresh.getRefreshToken());
        if (current.isEmpty()) {
            int revoked = jdbc.update("""
                    delete from oauth2_authorization
                    where id = (select authorization_id from used_refresh_tokens where token_hash = ?)
                    """, hash);
            if (revoked > 0) {
                log.warn("이미 쓴 refresh 토큰이 다시 와서 그 로그인을 끊었다");
            }
            return delegate.authenticate(authentication);
        }
        Authentication success = delegate.authenticate(authentication);
        jdbc.update(
                "insert into used_refresh_tokens (token_hash, authorization_id) values (?, ?)",
                hash, current.getFirst());
        return success;
    }

    private static byte[] sha256(String value) {
        try {
            return MessageDigest.getInstance("SHA-256").digest(value.getBytes(StandardCharsets.UTF_8));
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException(exception);
        }
    }
}

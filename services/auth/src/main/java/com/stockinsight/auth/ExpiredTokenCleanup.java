package com.stockinsight.auth;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/** 끝난 로그인 기록을 지운다. 쓴 refresh 토큰의 지문도 함께 지워진다. */
@Component
class ExpiredTokenCleanup {
    private final JdbcTemplate jdbc;

    ExpiredTokenCleanup(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Scheduled(fixedDelayString = "PT1H", initialDelayString = "PT1M")
    int run() {
        // 로그아웃은 끝난 ID 토큰으로도 할 수 있어야 해서 하루 더 둔다. greatest는 null을 건너뛴다.
        return jdbc.update("""
                delete from oauth2_authorization
                where greatest(authorization_code_expires_at, access_token_expires_at, refresh_token_expires_at)
                    < now() - interval '1 day'
                """);
    }
}

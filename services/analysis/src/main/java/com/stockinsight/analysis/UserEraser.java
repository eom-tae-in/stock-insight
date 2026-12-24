package com.stockinsight.analysis;

import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** 탈퇴한 사람의 것을 모두 지운다. 사용자 번호가 있는 표를 더하면 여기에도 더한다. 빠뜨리면 WithdrawalTest가 알려 준다. */
@RestController
class UserEraser {
    /** 지우기만 하면 되는 표. 카드는 구독이 끝난 것을 알려야 해서 따로 지운다. */
    private static final List<String> TABLES = List.of("daily_usage", "evidence_defaults", "notice_dismissals", "weekly_mails");

    private final CardStore cards;
    private final JdbcTemplate jdbc;

    UserEraser(CardStore cards, JdbcTemplate jdbc) {
        this.cards = cards;
        this.jdbc = jdbc;
    }

    @DeleteMapping("/api/v1/internal/users/{userId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    @Transactional
    public void erase(@AuthenticationPrincipal Jwt token, @PathVariable UUID userId) {
        if (!"auth".equals(token.getSubject())) {
            throw new AccessDeniedException("auth만 부를 수 있다");
        }
        cards.deleteAll(userId);
        TABLES.forEach(table -> jdbc.update("delete from " + table + " where user_id = ?", userId));
    }
}

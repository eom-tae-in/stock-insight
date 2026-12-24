package com.stockinsight.auth;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import tools.jackson.databind.PropertyNamingStrategies.SnakeCaseStrategy;
import tools.jackson.databind.annotation.JsonNaming;

/** 관리자가 사용자를 찾아 정지하고 푼다. */
@RestController
@RequestMapping("/api/v1/admin/accounts")
class AdminAccountController {
    private static final int LIMIT = 50;

    @JsonNaming(SnakeCaseStrategy.class)
    record AdminAccount(
            UUID userId,
            String provider,
            String email,
            Instant createdAt,
            Instant lastSeenAt,
            Instant suspendedAt,
            boolean admin) {}

    record AdminAccounts(List<AdminAccount> items) {}

    private final AccountService accounts;
    private final JdbcTemplate jdbc;

    AdminAccountController(AccountService accounts, JdbcTemplate jdbc) {
        this.accounts = accounts;
        this.jdbc = jdbc;
    }

    @GetMapping
    ResponseEntity<AdminAccounts> search(@RequestParam(defaultValue = "") String q) {
        String text = q.strip();
        List<AdminAccount> found = jdbc.query("""
                select id, provider, email, created_at, last_seen_at, suspended_at, admin from accounts
                where ? = '' or strpos(lower(email), lower(?)) > 0 or strpos(id::text, lower(?)) > 0
                order by last_seen_at desc nulls last, created_at desc limit ?
                """, AdminAccountController::read, text, text, text, LIMIT);
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(new AdminAccounts(found));
    }

    @PutMapping("/{userId}/suspension")
    ResponseEntity<?> suspend(@PathVariable UUID userId) {
        return switch (accounts.suspend(userId)) {
            case DONE -> ResponseEntity.noContent().build();
            case NOT_FOUND -> Problem.response(HttpStatus.NOT_FOUND, "ACCOUNT_NOT_FOUND");
            case ADMIN -> Problem.response(HttpStatus.CONFLICT, "ACCOUNT_IS_ADMIN");
        };
    }

    @DeleteMapping("/{userId}/suspension")
    ResponseEntity<?> resume(@PathVariable UUID userId) {
        return accounts.resume(userId)
                ? ResponseEntity.noContent().build()
                : Problem.response(HttpStatus.NOT_FOUND, "ACCOUNT_NOT_FOUND");
    }

    private static AdminAccount read(ResultSet row, int number) throws SQLException {
        return new AdminAccount(
                row.getObject("id", UUID.class),
                row.getString("provider"),
                row.getString("email"),
                instant(row.getTimestamp("created_at")),
                instant(row.getTimestamp("last_seen_at")),
                instant(row.getTimestamp("suspended_at")),
                row.getBoolean("admin"));
    }

    private static Instant instant(Timestamp time) {
        return time == null ? null : time.toInstant();
    }
}

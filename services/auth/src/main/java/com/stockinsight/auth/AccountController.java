package com.stockinsight.auth;

import java.time.Instant;
import java.util.UUID;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
import tools.jackson.databind.PropertyNamingStrategies.SnakeCaseStrategy;
import tools.jackson.databind.annotation.JsonNaming;

@RestController
class AccountController {
    private final AccountService accounts;

    AccountController(AccountService accounts) {
        this.accounts = accounts;
    }

    @JsonNaming(SnakeCaseStrategy.class)
    record AccountResponse(UUID userId, String provider, String email, Instant createdAt, boolean admin) {}

    @GetMapping("/api/v1/account")
    ResponseEntity<?> account(@AuthenticationPrincipal Jwt token) {
        // 토큰이 살아 있어도 계정이 지워졌거나 정지됐으면 로그인하지 않은 것과 같다.
        return accounts.active(UUID.fromString(token.getSubject()))
                .<ResponseEntity<?>>map(account -> ResponseEntity.ok()
                        .cacheControl(CacheControl.noStore())
                        .body(new AccountResponse(
                                account.id(), account.provider(), account.email(), account.createdAt(), account.admin())))
                .orElseGet(() -> Problem.response(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED"));
    }

    /** 탈퇴. 되돌릴 수 없다. */
    @DeleteMapping("/api/v1/account")
    ResponseEntity<?> withdraw(@AuthenticationPrincipal Jwt token) {
        return accounts.withdraw(UUID.fromString(token.getSubject()))
                ? ResponseEntity.noContent().build()
                : Problem.response(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED");
    }
}

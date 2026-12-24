package com.stockinsight.analysis;

import java.util.UUID;
import org.springframework.security.oauth2.jwt.Jwt;

/** 사용자 번호는 서명을 확인한 토큰에서만 읽는다. */
final class Users {
    private Users() {}

    static UUID id(Jwt token) {
        try {
            return UUID.fromString(token.getSubject());
        } catch (IllegalArgumentException | NullPointerException exception) {
            throw ProblemException.unauthenticated();
        }
    }
}

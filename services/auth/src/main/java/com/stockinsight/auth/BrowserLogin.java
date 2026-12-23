package com.stockinsight.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.util.List;
import java.util.UUID;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.context.SecurityContextImpl;
import org.springframework.security.web.context.HttpSessionSecurityContextRepository;
import org.springframework.stereotype.Component;

/**
 * 계정이 확인된 브라우저를 로그인 상태로 만든다. 남기는 것은 사용자 번호뿐이고, 이 번호가 토큰의 sub가 된다.
 * 소셜 로그인만 마친 사람은 여기를 거치지 않으므로 토큰을 받을 수 없다.
 */
@Component
class BrowserLogin {
    private final HttpSessionSecurityContextRepository contexts = new HttpSessionSecurityContextRepository();

    void signIn(UUID userId, HttpServletRequest request, HttpServletResponse response) {
        request.changeSessionId();
        var user = UsernamePasswordAuthenticationToken.authenticated(userId.toString(), null, List.of());
        contexts.saveContext(new SecurityContextImpl(user), request, response);
    }
}

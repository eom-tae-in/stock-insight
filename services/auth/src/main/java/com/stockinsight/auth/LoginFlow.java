package com.stockinsight.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpSession;
import java.io.Serializable;
import org.springframework.web.util.UriComponentsBuilder;

/**
 * 브라우저가 소셜 로그인을 다녀오는 동안 기억하는 것. web이 보낸 로그인 요청이고, 이미 검사를 통과했다.
 * 다녀온 뒤 이 요청을 그대로 다시 열어야 web의 state, nonce, PKCE가 끝까지 이어진다.
 */
record LoginFlow(String query, String redirectUri, String state) implements Serializable {
    private static final String ATTRIBUTE = LoginFlow.class.getName();

    static void start(HttpServletRequest request) {
        HttpSession session = request.getSession();
        PendingSignup.clear(session);
        session.setAttribute(ATTRIBUTE, new LoginFlow(
                request.getQueryString(), request.getParameter("redirect_uri"), request.getParameter("state")));
    }

    static LoginFlow current(HttpServletRequest request) {
        HttpSession session = request.getSession(false);
        return session == null ? null : (LoginFlow) session.getAttribute(ATTRIBUTE);
    }

    String authorizeUrl(AuthProperties properties) {
        return properties.issuer() + "/oauth2/authorize?" + query;
    }

    /** 실패를 web에 알리는 주소. */
    String errorUrl(String error) {
        return UriComponentsBuilder.fromUriString(redirectUri)
                .queryParam("error", "{error}")
                .queryParam("state", "{state}")
                .encode()
                .buildAndExpand(error, state)
                .toUriString();
    }
}

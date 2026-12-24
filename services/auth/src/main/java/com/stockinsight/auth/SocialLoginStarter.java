package com.stockinsight.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.util.Set;
import org.springframework.security.oauth2.client.registration.ClientRegistrationRepository;
import org.springframework.security.oauth2.client.web.AuthorizationRequestRepository;
import org.springframework.security.oauth2.client.web.DefaultOAuth2AuthorizationRequestResolver;
import org.springframework.security.oauth2.client.web.HttpSessionOAuth2AuthorizationRequestRepository;
import org.springframework.security.oauth2.core.endpoint.OAuth2AuthorizationRequest;
import org.springframework.stereotype.Component;

/** 아직 로그인하지 않은 브라우저를 사용자가 고른 공급자로 보낸다. */
@Component
class SocialLoginStarter {
    private static final Set<String> PROVIDERS = Set.of("google", "kakao", "naver");

    private final DefaultOAuth2AuthorizationRequestResolver resolver;
    private final AuthorizationRequestRepository<OAuth2AuthorizationRequest> requests =
            new HttpSessionOAuth2AuthorizationRequestRepository();

    SocialLoginStarter(ClientRegistrationRepository registrations) {
        resolver = new DefaultOAuth2AuthorizationRequestResolver(registrations);
    }

    static boolean isProvider(Object value) {
        return value instanceof String provider && PROVIDERS.contains(provider);
    }

    AuthorizationRequestRepository<OAuth2AuthorizationRequest> requests() {
        return requests;
    }

    /** 이 요청의 client_id, redirect_uri, PKCE, provider는 앞에서 이미 확인했다. */
    void redirectToProvider(HttpServletRequest request, HttpServletResponse response) throws IOException {
        LoginFlow.start(request);
        // state(그리고 OIDC면 nonce)를 새로 만들어 세션에 두고, 돌아왔을 때 같은 값인지 확인한다.
        OAuth2AuthorizationRequest social = resolver.resolve(request, request.getParameter("provider"));
        requests.saveAuthorizationRequest(social, request, response);
        response.sendRedirect(social.getAuthorizationRequestUri());
    }
}

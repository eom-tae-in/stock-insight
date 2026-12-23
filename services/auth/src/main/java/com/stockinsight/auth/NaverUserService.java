package com.stockinsight.auth;

import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.springframework.security.oauth2.client.userinfo.DefaultOAuth2UserService;
import org.springframework.security.oauth2.client.userinfo.OAuth2UserRequest;
import org.springframework.security.oauth2.client.userinfo.OAuth2UserService;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;
import org.springframework.security.oauth2.core.user.DefaultOAuth2User;
import org.springframework.security.oauth2.core.user.OAuth2User;
import org.springframework.web.client.RestOperations;

/** 네이버는 ID 토큰이 없어 사용자 정보 API를 부른다. 필요한 값이 response 안에 한 겹 더 들어 있다. */
class NaverUserService implements OAuth2UserService<OAuth2UserRequest, OAuth2User> {
    private final DefaultOAuth2UserService delegate = new DefaultOAuth2UserService();

    NaverUserService(RestOperations http) {
        delegate.setRestOperations(http);
    }

    @Override
    public OAuth2User loadUser(OAuth2UserRequest request) {
        if (!(delegate.loadUser(request).getAttribute("response") instanceof Map<?, ?> profile)
                || !(profile.get("id") instanceof String id)
                || id.isBlank()) {
            throw new OAuth2AuthenticationException("invalid_user_info_response");
        }
        Map<String, Object> attributes = new HashMap<>();
        attributes.put("id", id);
        if (profile.get("email") instanceof String email) {
            attributes.put("email", email);
        }
        return new DefaultOAuth2User(List.of(), attributes, "id");
    }
}

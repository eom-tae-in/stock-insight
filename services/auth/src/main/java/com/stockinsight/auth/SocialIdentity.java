package com.stockinsight.auth;

import java.io.Serializable;
import org.springframework.security.oauth2.client.authentication.OAuth2AuthenticationToken;
import org.springframework.security.oauth2.core.user.OAuth2User;

/** 공급자가 확인해 준 사람. 계정은 provider와 userId로만 찾고 이메일로는 찾지 않는다. */
record SocialIdentity(String provider, String userId, String email) implements Serializable {
    static SocialIdentity from(OAuth2AuthenticationToken authentication) {
        OAuth2User user = authentication.getPrincipal();
        String email = user.getAttribute("email");
        boolean unverified = Boolean.FALSE.equals(user.getAttribute("email_verified"));
        return new SocialIdentity(
                authentication.getAuthorizedClientRegistrationId(),
                user.getName(),
                email == null || email.isBlank() || unverified ? null : email);
    }
}

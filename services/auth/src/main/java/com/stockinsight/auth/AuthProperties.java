package com.stockinsight.auth;

import java.net.URI;
import java.time.Duration;
import java.util.Map;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties("auth")
public record AuthProperties(
        URI issuer,
        URI analysisUrl,
        String signingKey,
        boolean allowTemporarySigningKey,
        Duration accessTokenTtl,
        Duration refreshTokenTtl,
        Web web,
        Map<String, String> services,
        Terms terms,
        Map<String, String> socialIssuers) {

    public record Web(String secret, String redirectUri, URI homeUri) {}

    public record Terms(String version, String termsUrl, String privacyUrl) {}
}

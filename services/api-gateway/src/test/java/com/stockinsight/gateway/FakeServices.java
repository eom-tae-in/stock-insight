package com.stockinsight.gateway;

import com.nimbusds.jose.JOSEException;
import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.JWSHeader;
import com.nimbusds.jose.crypto.RSASSASigner;
import com.nimbusds.jose.jwk.JWKSet;
import com.nimbusds.jose.jwk.RSAKey;
import com.nimbusds.jose.jwk.gen.RSAKeyGenerator;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.SignedJWT;
import com.sun.net.httpserver.Headers;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Date;
import java.util.List;
import java.util.UUID;
import java.util.function.UnaryOperator;
import org.springframework.test.context.DynamicPropertyRegistry;

/** auth의 공개키와 뒤의 서비스 다섯 곳을 흉내 낸다. 각 서비스는 자기 이름을 답한다. */
final class FakeServices {
    static final String ISSUER = "http://auth.test";
    static final List<String> SERVICES = List.of("auth", "analysis", "market-data", "trend-data", "insight");

    final RSAKey key = newKey();
    volatile Headers lastHeaders;
    private final HttpServer server;

    FakeServices() {
        try {
            server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        } catch (IOException exception) {
            throw new IllegalStateException(exception);
        }
        server.createContext("/", exchange -> {
            boolean jwks = exchange.getRequestURI().getPath().equals("/oauth2/jwks");
            if (!jwks) {
                lastHeaders = exchange.getRequestHeaders();
            }
            // 서비스마다 다른 호스트 이름으로 부르므로 Host로 누구를 불렀는지 안다.
            byte[] body = (jwks ? new JWKSet(key.toPublicJWK()).toString()
                    : exchange.getRequestHeaders().getFirst("Host").replaceFirst("\\.localhost.*", ""))
                    .getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", jwks ? "application/json" : "text/plain");
            exchange.sendResponseHeaders(200, body.length);
            try (exchange) {
                exchange.getResponseBody().write(body);
            }
        });
        server.start();
    }

    void register(DynamicPropertyRegistry registry) {
        int port = server.getAddress().getPort();
        registry.add("OIDC_ISSUER", () -> ISSUER);
        registry.add("OIDC_JWKS_URI", () -> "http://127.0.0.1:" + port + "/oauth2/jwks");
        for (String service : SERVICES) {
            registry.add(service.toUpperCase(java.util.Locale.ROOT).replace('-', '_') + "_URL",
                    () -> "http://" + service + ".localhost:" + port);
        }
    }

    static RSAKey newKey() {
        try {
            return new RSAKeyGenerator(2048).keyID("auth").generate();
        } catch (JOSEException exception) {
            throw new IllegalStateException(exception);
        }
    }

    String token() {
        return token(claims -> claims, key);
    }

    String token(UnaryOperator<JWTClaimsSet.Builder> change, RSAKey signer) {
        Instant now = Instant.now();
        JWTClaimsSet.Builder claims = new JWTClaimsSet.Builder()
                .issuer(ISSUER)
                .audience("stock-insight-api")
                .subject(UUID.randomUUID().toString())
                .claim("scope", List.of("openid"))
                .issueTime(Date.from(now))
                .expirationTime(Date.from(now.plusSeconds(600)));
        SignedJWT jwt = new SignedJWT(
                new JWSHeader.Builder(JWSAlgorithm.RS256).keyID("auth").build(), change.apply(claims).build());
        try {
            jwt.sign(new RSASSASigner(signer));
        } catch (JOSEException exception) {
            throw new IllegalStateException(exception);
        }
        return jwt.serialize();
    }
}

package com.stockinsight.auth;

import com.nimbusds.jose.JOSEException;
import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.JWSHeader;
import com.nimbusds.jose.crypto.RSASSASigner;
import com.nimbusds.jose.jwk.JWKSet;
import com.nimbusds.jose.jwk.RSAKey;
import com.nimbusds.jose.jwk.gen.RSAKeyGenerator;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.SignedJWT;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Date;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.UnaryOperator;

/** Google, 카카오, 네이버를 흉내 낸다. 응답의 모양은 각 공급자의 문서를 따랐다. */
final class FakeSocial {
    static final Map<String, String> ISSUERS =
            Map.of("google", "https://accounts.google.com", "kakao", "https://kauth.kakao.com");

    record Person(String id, String email) {}

    private record Grant(String provider, Person person, String nonce, UnaryOperator<JWTClaimsSet.Builder> change, RSAKey key) {}

    final RSAKey key = newKey();
    private final HttpServer server;
    private final Map<String, Grant> grants = new ConcurrentHashMap<>();
    private final Map<String, Person> accessTokens = new ConcurrentHashMap<>();

    FakeSocial() {
        try {
            server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        } catch (IOException exception) {
            throw new IllegalStateException(exception);
        }
        server.createContext("/jwks", exchange -> reply(exchange, 200, new JWKSet(key.toPublicJWK()).toString()));
        server.createContext("/token", this::token);
        server.createContext("/me", exchange -> {
            String header = exchange.getRequestHeaders().getFirst("Authorization");
            Person person = accessTokens.get(header.substring("Bearer ".length()));
            String email = person.email() == null ? "" : ",\"email\":\"" + person.email() + "\"";
            reply(exchange, 200, "{\"resultcode\":\"00\",\"message\":\"success\",\"response\":{\"id\":\""
                    + person.id() + "\"" + email + "}}");
        });
        server.start();
    }

    String url(String path) {
        return "http://127.0.0.1:" + server.getAddress().getPort() + path;
    }

    static RSAKey newKey() {
        try {
            return new RSAKeyGenerator(2048).keyID("social").generate();
        } catch (JOSEException exception) {
            throw new IllegalStateException(exception);
        }
    }

    /** 사용자가 공급자 화면에서 동의한 것과 같다. 브라우저가 들고 돌아갈 code를 준다. */
    String approve(String provider, Person person, String nonce) {
        return approve(provider, person, nonce, claims -> claims, key);
    }

    String approve(String provider, Person person, String nonce, UnaryOperator<JWTClaimsSet.Builder> change, RSAKey signer) {
        String code = UUID.randomUUID().toString();
        grants.put(code, new Grant(provider, person, nonce, change, signer));
        return code;
    }

    private void token(HttpExchange exchange) throws IOException {
        String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
        String code = body.replaceAll("(?:.*&)?code=([^&]*).*", "$1");
        Grant grant = grants.remove(code);
        if (grant == null) {
            reply(exchange, 400, "{\"error\":\"invalid_grant\"}");
            return;
        }
        String accessToken = UUID.randomUUID().toString();
        accessTokens.put(accessToken, grant.person());
        // 네이버는 expires_in을 문자열로 준다.
        reply(exchange, 200, grant.provider().equals("naver")
                ? "{\"access_token\":\"" + accessToken + "\",\"token_type\":\"bearer\",\"expires_in\":\"3600\"}"
                : "{\"access_token\":\"" + accessToken + "\",\"token_type\":\"bearer\",\"expires_in\":3600,"
                        + "\"scope\":\"openid\",\"id_token\":\"" + idToken(grant) + "\"}");
    }

    private static String idToken(Grant grant) {
        Instant now = Instant.now();
        JWTClaimsSet.Builder claims = new JWTClaimsSet.Builder()
                .issuer(ISSUERS.get(grant.provider()))
                .audience(grant.provider() + "-app")
                .subject(grant.person().id())
                .issueTime(Date.from(now))
                .expirationTime(Date.from(now.plusSeconds(600)))
                .claim("nonce", grant.nonce())
                .claim("email", grant.person().email());
        try {
            SignedJWT jwt = new SignedJWT(
                    new JWSHeader.Builder(JWSAlgorithm.RS256).keyID("social").build(),
                    grant.change().apply(claims).build());
            jwt.sign(new RSASSASigner(grant.key()));
            return jwt.serialize();
        } catch (JOSEException exception) {
            throw new IllegalStateException(exception);
        }
    }

    private static void reply(HttpExchange exchange, int status, String json) throws IOException {
        byte[] bytes = json.getBytes(StandardCharsets.UTF_8);
        exchange.getResponseHeaders().set("Content-Type", "application/json;charset=utf-8");
        exchange.sendResponseHeaders(status, bytes.length);
        try (exchange) {
            exchange.getResponseBody().write(bytes);
        }
    }
}

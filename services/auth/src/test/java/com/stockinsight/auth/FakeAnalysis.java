package com.stockinsight.auth;

import com.nimbusds.jwt.SignedJWT;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.text.ParseException;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

/** 탈퇴한 사람을 지워 달라는 부탁만 받는 가짜 analysis. */
final class FakeAnalysis {
    private static final String USERS = "/api/v1/internal/users/";

    final Set<UUID> erased = ConcurrentHashMap.newKeySet();
    volatile boolean down;
    private final HttpServer server;

    FakeAnalysis() {
        try {
            server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        } catch (IOException exception) {
            throw new IllegalStateException(exception);
        }
        server.createContext(USERS, this::erase);
        server.start();
    }

    String url() {
        return "http://127.0.0.1:" + server.getAddress().getPort();
    }

    private void erase(HttpExchange exchange) throws IOException {
        int status = down ? 503 : !exchange.getRequestMethod().equals("DELETE") ? 405 : allowed(exchange) ? 204 : 403;
        if (status == 204) {
            erased.add(UUID.fromString(exchange.getRequestURI().getPath().substring(USERS.length())));
        }
        exchange.sendResponseHeaders(status, -1);
        exchange.close();
    }

    private static boolean allowed(HttpExchange exchange) {
        try {
            String token = exchange.getRequestHeaders().getFirst("Authorization").substring("Bearer ".length());
            var claims = SignedJWT.parse(token).getJWTClaimsSet();
            return claims.getStringListClaim("scope").contains("internal")
                    && claims.getAudience().contains("stock-insight-api")
                    && claims.getIssuer().equals(LoginTest.ISSUER);
        } catch (ParseException exception) {
            return false;
        }
    }
}

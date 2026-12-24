package com.stockinsight.analysis;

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
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.LocalDate;
import java.util.Base64;
import java.util.Date;
import java.util.List;
import java.util.Map;
import java.util.Queue;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.Executors;
import java.util.function.UnaryOperator;
import java.util.stream.Collectors;
import org.springframework.web.util.UriComponentsBuilder;
import org.springframework.web.util.UriUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 가짜 auth, market-data, trend-data, insight. 받은 요청과 준 답을 모두 약속서와 비교한다. */
final class FakeServices {
    static final String ISSUER = "http://auth.test";
    private static final JsonMapper JSON = new JsonMapper();
    private static final Map<String, Contract> CONTRACTS = Map.of(
            "market-data", new Contract("market-data"),
            "trend-data", new Contract("trend-data"),
            "insight", new Contract("insight"));

    /** 이름을 아는 종목. 나머지는 없는 종목이다. */
    static final Map<String, List<String>> STOCKS = Map.of(
            "US|NVDA", List.of("엔비디아", "NVDA", "NASDAQ"),
            "US|SPY", List.of("SPDR S&P 500 ETF", "SPY", "NYSE_ARCA"),
            "KR|005930", List.of("삼성전자", "005930", "KOSPI"),
            "KR|000660", List.of("SK하이닉스", "000660", "KOSPI"));

    private record Answer(int status, Object body) {
        static Answer problem(int status, String code) {
            return new Answer(status, Map.of("type", "about:blank", "title", "error", "status", status, "code", code));
        }
    }

    final RSAKey key = newKey("test");
    /** 시계열과 찾기의 상태. 없으면 수집한 적이 없는 것이다. */
    final Map<String, String> states = new ConcurrentHashMap<>();
    final Map<String, UUID> discoveries = new ConcurrentHashMap<>();
    /** 지난주의 전년 대비와 13주선 괴리(%). 없으면 점이 없다. */
    final Map<String, Double> weekly = new ConcurrentHashMap<>();
    volatile LocalDate week = LocalDate.EPOCH;
    volatile LocalDate koreanPricesEnd = LocalDate.EPOCH;
    /** 이 서비스는 503으로 답한다. */
    final Set<String> down = ConcurrentHashMap.newKeySet();
    /** 받은 요청. "서비스 방법 주소 본문" */
    final Queue<String> received = new ConcurrentLinkedQueue<>();
    /** 약속서와 다른 요청. 검사가 끝날 때 비어 있어야 한다. */
    final Queue<Throwable> broken = new ConcurrentLinkedQueue<>();

    private final HttpServer server;

    FakeServices() {
        try {
            server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        } catch (IOException exception) {
            throw new IllegalStateException(exception);
        }
        server.setExecutor(Executors.newVirtualThreadPerTaskExecutor());
        server.createContext("/jwks", exchange -> send(exchange, down.contains("auth")
                ? Answer.problem(503, "UPSTREAM_UNAVAILABLE")
                : new Answer(200, new JWKSet(key.toPublicJWK()).toJSONObject())));
        server.createContext("/token", exchange -> send(exchange, token(exchange)));
        for (String service : CONTRACTS.keySet()) {
            server.createContext("/" + service, exchange -> serve(service, exchange));
        }
        server.start();
    }

    String url(String path) {
        return "http://localhost:" + server.getAddress().getPort() + path;
    }

    void reset() {
        states.clear();
        discoveries.clear();
        weekly.clear();
        down.clear();
        received.clear();
        broken.clear();
    }

    String userToken(UUID userId) {
        return sign(claims -> claims.subject(userId.toString()).claim("scope", List.of("openid")), key);
    }

    String adminToken(UUID userId) {
        return sign(claims -> claims.subject(userId.toString()).claim("scope", List.of("openid")).claim("admin", true), key);
    }

    String serviceToken(String service) {
        return sign(claims -> claims.subject(service).claim("scope", List.of("internal")), key);
    }

    static String sign(UnaryOperator<JWTClaimsSet.Builder> change, RSAKey key) {
        JWTClaimsSet claims = change.apply(new JWTClaimsSet.Builder()
                        .issuer(ISSUER)
                        .audience("stock-insight-api")
                        .expirationTime(Date.from(Instant.now().plusSeconds(600))))
                .build();
        SignedJWT token = new SignedJWT(
                new JWSHeader.Builder(JWSAlgorithm.RS256).keyID(key.getKeyID()).build(), claims);
        try {
            token.sign(new RSASSASigner(key));
        } catch (JOSEException exception) {
            throw new IllegalStateException(exception);
        }
        return token.serialize();
    }

    static RSAKey newKey(String id) {
        try {
            return new RSAKeyGenerator(2048).keyID(id).generate();
        } catch (JOSEException exception) {
            throw new IllegalStateException(exception);
        }
    }

    private Answer token(HttpExchange exchange) throws IOException {
        String basic = "Basic " + Base64.getEncoder()
                .encodeToString("analysis:analysis-secret".getBytes(StandardCharsets.UTF_8));
        String form = body(exchange);
        if (!basic.equals(exchange.getRequestHeaders().getFirst("Authorization"))
                || !form.contains("grant_type=client_credentials")
                || !form.contains("scope=internal")) {
            return new Answer(401, Map.of("error", "invalid_client"));
        }
        return new Answer(200, Map.of(
                "access_token", serviceToken("analysis"), "token_type", "Bearer", "expires_in", 600, "scope", "internal"));
    }

    private void serve(String service, HttpExchange exchange) throws IOException {
        String method = exchange.getRequestMethod();
        URI uri = URI.create(exchange.getRequestURI().toString().substring(service.length() + 1));
        String body = body(exchange);
        received.add(service + " " + method + " " + UriUtils.decode(uri.toString(), StandardCharsets.UTF_8) + " " + body);
        Answer answer;
        try {
            CONTRACTS.get(service).checkRequest(method, uri, exchange.getRequestHeaders(), body);
            if (down.contains(service)) {
                send(exchange, Answer.problem(503, "UPSTREAM_UNAVAILABLE"));
                return;
            }
            answer = answer(service, method, uri, body);
            CONTRACTS.get(service).checkResponse(
                    method, uri, answer.status(), Map.of("Content-Type", List.of(contentType(answer))),
                    JSON.writeValueAsString(answer.body()));
        } catch (AssertionError | RuntimeException error) {
            broken.add(error);
            answer = Answer.problem(500, "BROKEN_CONTRACT");
        }
        send(exchange, answer);
    }

    private Answer answer(String service, String method, URI uri, String body) {
        String path = uri.getPath();
        Map<String, String> query = UriComponentsBuilder.fromUri(uri).build(true).getQueryParams().toSingleValueMap()
                .entrySet().stream()
                .collect(Collectors.toMap(
                        Map.Entry::getKey, entry -> UriUtils.decode(entry.getValue(), StandardCharsets.UTF_8)));
        JsonNode request = body.isEmpty() ? null : JSON.readTree(body);
        return switch (path) {
            case "/api/v1/internal/interest-keys" -> new Answer(200, Map.of("items", interestKeys(query.get("keys"))));
            case "/api/v1/internal/stocks" -> stocks(query.get("keys"));
            case "/api/v1/internal/collections" -> collect(service, request.get("series_keys").get(0).asString());
            case "/api/v1/interest-series" -> interest(keys(uri));
            case "/api/v1/price-series" -> prices(keys(uri), query.get("interval"));
            case "/api/v1/internal/discoveries" -> discover(
                    request.get("base_series_key").asString(), request.get("target").asString());
            case "/api/v1/discoveries" -> found(query.get("base_series_key"), query.get("target"));
            default -> throw new IllegalStateException(method + " " + path);
        };
    }

    private static List<String> keys(URI uri) {
        return UriComponentsBuilder.fromUri(uri).build(true).getQueryParams().get("keys").stream()
                .map(key -> UriUtils.decode(key, StandardCharsets.UTF_8))
                .toList();
    }

    private Answer interest(List<String> keys) {
        String series = keys.stream().map(key -> """
                {"series_key": "%s", "provider": "NAVER", "keyword": "키워드", "interval": "week", "resolution": "week",
                 "state": "READY", "updated_at": null, "revision": 1, "range": {"start": null, "end": null}, "points": [%s],
                 "missing": []}
                """.formatted(key, !weekly.containsKey(key) ? "" : """
                {"date": "%s", "covers": {"start": "%s", "end": "%s"}, "value": 50, "average": null, "yoy_percent": %s}
                """.formatted(week, week, week.plusDays(6), weekly.get(key)))).collect(Collectors.joining(","));
        return new Answer(200, JSON.readTree("{\"series\": [" + series + "]}"));
    }

    private List<Object> interestKeys(String key) {
        return key.contains("없는") ? List.of() : List.of(Map.of(
                "series_key", key,
                "provider", key.startsWith("naver|") ? "NAVER" : "GOOGLE",
                "keyword", key.split("\\|")[1],
                "state", states.getOrDefault(key, "NOT_COLLECTED")));
    }

    private static Answer stocks(String key) {
        List<String> stock = STOCKS.get(key);
        String items = stock == null ? "" : """
                {"series_key": "%s", "name": "%s", "ticker": "%s", "market": "%s", "country": "%s",
                 "product_type": "STOCK", "leveraged": false, "market_cap": null, "average_trading_value": null}
                """.formatted(key, stock.get(0), stock.get(1), stock.get(2), key.substring(0, 2));
        return new Answer(200, JSON.readTree("{\"items\": [" + items + "], \"next_cursor\": null}"));
    }

    private Answer collect(String service, String key) {
        boolean always = key.startsWith("KR|") || key.startsWith("INDEX|");
        if (service.equals("market-data") && !always && !STOCKS.containsKey(key)) {
            return Answer.problem(404, "SERIES_NOT_FOUND");
        }
        boolean created = !always && states.putIfAbsent(key, "QUEUED") == null;
        String state = always ? "READY" : states.get(key);
        return new Answer(202, Map.of("items", List.of(Map.of("series_key", key, "state", state, "created", created))));
    }

    private Answer prices(List<String> keys, String interval) {
        if (keys.stream().anyMatch(key -> !STOCKS.containsKey(key) && !key.startsWith("INDEX|"))) {
            return Answer.problem(404, "SERIES_NOT_FOUND");
        }
        String series = keys.stream().map(key -> """
                {"series_key": "%s", "name": "이름", "currency": "USD", "interval": "%s", "state": "%s",
                 "updated_at": null, "range": {"start": null, "end": %s}, "points": [%s], "missing": [], "splits": []}
                """.formatted(
                key, interval, states.getOrDefault(key, "NOT_COLLECTED"),
                key.startsWith("INDEX|") ? "\"" + koreanPricesEnd + "\"" : null,
                !weekly.containsKey(key) ? "" : """
                {"date": "%s", "open": 1, "high": 1, "low": 1, "close": 1, "volume": 1, "traded_close": 1,
                 "average": 1, "yoy_percent": null, "gap_percent": %s}
                """.formatted(week, weekly.get(key)))).collect(Collectors.joining(","));
        return new Answer(200, JSON.readTree("{\"series\": [" + series + "]}"));
    }

    private Answer discover(String key, String target) {
        UUID id = UUID.randomUUID();
        UUID running = discoveries.putIfAbsent(key + " " + target, id);
        return new Answer(202, Map.of("discovery_id", running == null ? id : running, "created", running == null));
    }

    private Answer found(String key, String target) {
        UUID id = discoveries.get(key + " " + target);
        String items = id == null ? "" : """
                {"discovery_id": "%s", "base_series_key": "%s", "target": "%s", "state": "RUNNING", "stage": "COLLECTING",
                 "progress": {"done": 0, "total": 20}, "candidate_count": 20, "passed_count": null}
                """.formatted(id, key, target);
        return new Answer(200, JSON.readTree("{\"items\": [" + items + "]}"));
    }

    private static String contentType(Answer answer) {
        return answer.status() < 400 ? "application/json" : "application/problem+json";
    }

    private static String body(HttpExchange exchange) throws IOException {
        return new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
    }

    private static void send(HttpExchange exchange, Answer answer) throws IOException {
        byte[] body = JSON.writeValueAsBytes(answer.body());
        exchange.getResponseHeaders().set("Content-Type", contentType(answer));
        if (answer.status() == 503) {
            exchange.getResponseHeaders().set("Retry-After", "120");
        }
        exchange.sendResponseHeaders(answer.status(), body.length);
        exchange.getResponseBody().write(body);
        exchange.close();
    }
}

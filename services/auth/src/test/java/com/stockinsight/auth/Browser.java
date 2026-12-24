package com.stockinsight.auth;

import static org.assertj.core.api.Assertions.assertThat;

import com.atlassian.oai.validator.OpenApiInteractionValidator;
import com.atlassian.oai.validator.model.Request.Method;
import com.atlassian.oai.validator.model.SimpleResponse;
import com.atlassian.oai.validator.report.LevelResolverFactory;
import java.io.IOException;
import java.net.HttpCookie;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.Base64;
import java.util.HashMap;
import java.util.Map;
import java.util.stream.Collectors;
import org.springframework.web.util.UriComponentsBuilder;
import org.springframework.web.util.UriUtils;

/** 쿠키를 기억하고 이동은 따라가지 않는 브라우저. 받은 응답을 모두 약속서와 비교한다. */
final class Browser {
    private static final OpenApiInteractionValidator CONTRACT = OpenApiInteractionValidator
            .createFor(Path.of("../../contracts/auth/api/openapi.yaml").toAbsolutePath().normalize().toUri().toString())
            .withLevelResolver(LevelResolverFactory.withAdditionalPropertiesIgnored()) // 항목 추가는 약속을 깨지 않는다
            .build();
    private static final HttpClient HTTP = HttpClient.newHttpClient();

    private final String origin;
    final Map<String, HttpCookie> cookies = new HashMap<>();

    Browser(int port) {
        origin = "http://localhost:" + port;
    }

    HttpResponse<String> get(String pathOrUrl) {
        return send(request(pathOrUrl).GET());
    }

    HttpResponse<String> getWithToken(String path, String token) {
        return send(request(path).header("Authorization", "Bearer " + token).GET());
    }

    HttpResponse<String> putWithToken(String path, String token) {
        return send(request(path).header("Authorization", "Bearer " + token).PUT(HttpRequest.BodyPublishers.noBody()));
    }

    HttpResponse<String> deleteWithToken(String path, String token) {
        return send(request(path).header("Authorization", "Bearer " + token).DELETE());
    }

    HttpResponse<String> post(String path, Map<String, String> form) {
        return send(form(path, form));
    }

    HttpResponse<String> postAs(String client, String secret, String path, Map<String, String> form) {
        String basic = Base64.getEncoder().encodeToString((client + ":" + secret).getBytes(StandardCharsets.UTF_8));
        return send(form(path, form).header("Authorization", "Basic " + basic));
    }

    static Map<String, String> query(String url) {
        return UriComponentsBuilder.fromUriString(url).build().getQueryParams().toSingleValueMap().entrySet().stream()
                .collect(Collectors.toMap(Map.Entry::getKey, entry -> UriUtils.decode(entry.getValue(), StandardCharsets.UTF_8)));
    }

    static String location(HttpResponse<String> response) {
        assertThat(response.statusCode()).as(response.body()).isEqualTo(302);
        return response.headers().firstValue("Location").orElseThrow();
    }

    private HttpRequest.Builder form(String path, Map<String, String> form) {
        String body = form.entrySet().stream()
                .map(entry -> entry.getKey() + "=" + UriUtils.encode(entry.getValue(), StandardCharsets.UTF_8))
                .collect(Collectors.joining("&"));
        return request(path)
                .header("Content-Type", "application/x-www-form-urlencoded")
                .POST(HttpRequest.BodyPublishers.ofString(body));
    }

    private HttpRequest.Builder request(String pathOrUrl) {
        HttpRequest.Builder request = HttpRequest.newBuilder(
                URI.create(origin + pathOrUrl.replaceFirst("^" + LoginTest.ISSUER, "")));
        if (!cookies.isEmpty()) {
            request.header("Cookie", cookies.values().stream()
                    .map(cookie -> cookie.getName() + "=" + cookie.getValue())
                    .collect(Collectors.joining("; ")));
        }
        return request;
    }

    private HttpResponse<String> send(HttpRequest.Builder builder) {
        HttpRequest request = builder.build();
        HttpResponse<String> response;
        try {
            response = HTTP.send(request, HttpResponse.BodyHandlers.ofString());
        } catch (IOException exception) {
            throw new IllegalStateException(exception);
        } catch (InterruptedException exception) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(exception);
        }
        for (String header : response.headers().allValues("Set-Cookie")) {
            for (HttpCookie cookie : HttpCookie.parse(header)) {
                if (cookie.getMaxAge() == 0) {
                    cookies.remove(cookie.getName());
                } else {
                    cookies.put(cookie.getName(), cookie);
                }
            }
        }
        compareWithContract(request, response);
        return response;
    }

    private static void compareWithContract(HttpRequest request, HttpResponse<String> response) {
        SimpleResponse.Builder actual = SimpleResponse.Builder.status(response.statusCode());
        response.headers().map().forEach((name, values) -> actual.withHeader(name, values));
        if (!response.body().isEmpty()) {
            actual.withBody(response.body());
        }
        var report = CONTRACT.validateResponse(
                request.uri().getPath(), Method.valueOf(request.method()), actual.build());
        assertThat(report.getMessages())
                .as(request.method() + " " + request.uri() + " " + response.statusCode() + " " + response.body())
                .isEmpty();
    }
}

package com.stockinsight.analysis;

import java.time.Duration;
import java.util.Collections;
import java.util.List;
import java.util.function.Function;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.security.oauth2.core.OAuth2AuthorizationException;
import org.springframework.web.client.HttpStatusCodeException;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;

/** 다른 서비스의 실패를 이 서비스의 약속서에 있는 오류로 바꾼다. */
record Upstream(RestClient http) {
    /** 주 단위 시계열. 키는 20개까지다. */
    <T> T weekSeries(String path, List<String> keys, Class<T> type) {
        return call(String.join(", ", keys), client -> client.get()
                .uri(address -> address.path(path)
                        .queryParam("keys", Collections.nCopies(keys.size(), "{key}").toArray())
                        .queryParam("interval", "week")
                        .build(keys.toArray()))
                .retrieve()
                .body(type));
    }

    <T> T call(String seriesKey, Function<RestClient, T> request) {
        try {
            T body = request.apply(http);
            if (body == null) {
                throw ProblemException.upstreamUnavailable(null, new IllegalStateException("빈 응답"));
            }
            return body;
        } catch (HttpStatusCodeException exception) {
            if (exception.getStatusCode() == HttpStatus.NOT_FOUND
                    && exception.getResponseBodyAsString().contains("\"SERIES_NOT_FOUND\"")) {
                throw ProblemException.seriesNotFound(seriesKey);
            }
            throw ProblemException.upstreamUnavailable(retryAfter(exception), exception);
        } catch (RestClientException | OAuth2AuthorizationException exception) {
            throw ProblemException.upstreamUnavailable(null, exception);
        }
    }

    private static Duration retryAfter(HttpStatusCodeException exception) {
        HttpHeaders headers = exception.getResponseHeaders();
        String seconds = headers == null ? null : headers.getFirst(HttpHeaders.RETRY_AFTER);
        return seconds != null && seconds.matches("\\d{1,9}") ? Duration.ofSeconds(Long.parseLong(seconds)) : null;
    }
}

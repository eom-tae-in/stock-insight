package com.stockinsight.gateway;

import java.net.ConnectException;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.TimeoutException;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.webflux.error.ErrorWebExceptionHandler;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.server.reactive.ServerHttpResponse;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ResponseStatusException;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

/** 이 서비스가 직접 답하는 오류를 약속서의 모양으로 만든다. 뒤의 서비스가 준 오류는 그대로 지나간다. */
@Component
@Order(-2) // Spring Boot의 기본 처리(-1)보다 먼저
class ProblemHandler implements ErrorWebExceptionHandler {
    private static final Logger log = LoggerFactory.getLogger(ProblemHandler.class);

    @Override
    public Mono<Void> handle(ServerWebExchange exchange, Throwable error) {
        if (exchange.getResponse().isCommitted()) {
            return Mono.error(error);
        }
        HttpStatus status = statusOf(error);
        if (status.is5xxServerError()) {
            log.error("요청을 처리하지 못했다: {}", exchange.getRequest().getPath(), error);
        }
        return write(exchange, status);
    }

    private static HttpStatus statusOf(Throwable error) {
        if (error instanceof ConnectException || error instanceof TimeoutException) {
            return HttpStatus.SERVICE_UNAVAILABLE;
        }
        if (error instanceof ResponseStatusException response) {
            HttpStatus status = HttpStatus.valueOf(response.getStatusCode().value());
            return status == HttpStatus.GATEWAY_TIMEOUT ? HttpStatus.SERVICE_UNAVAILABLE : status;
        }
        return HttpStatus.SERVICE_UNAVAILABLE;
    }

    static Mono<Void> write(ServerWebExchange exchange, HttpStatus status) {
        String code = switch (status) {
            case UNAUTHORIZED -> "UNAUTHENTICATED";
            case FORBIDDEN -> "FORBIDDEN";
            case TOO_MANY_REQUESTS -> "RATE_LIMITED";
            case HttpStatus other when other.is5xxServerError() -> "UPSTREAM_UNAVAILABLE";
            default -> "INVALID_REQUEST";
        };
        ServerHttpResponse response = exchange.getResponse();
        response.setStatusCode(status);
        response.getHeaders().setContentType(MediaType.APPLICATION_PROBLEM_JSON);
        if (status == HttpStatus.TOO_MANY_REQUESTS) {
            response.getHeaders().set("Retry-After", "1");
        }
        String body = "{\"type\":\"about:blank\",\"title\":\"%s\",\"status\":%d,\"code\":\"%s\"}"
                .formatted(status.getReasonPhrase(), status.value(), code);
        return response.writeWith(Mono.just(
                response.bufferFactory().wrap(body.getBytes(StandardCharsets.UTF_8))));
    }
}

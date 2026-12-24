package com.stockinsight.gateway;

import java.security.Principal;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.cloud.gateway.filter.ratelimit.RedisRateLimiter;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.Ordered;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

/**
 * 사용자마다 1분에 보낼 수 있는 요청 수를 모든 서비스를 합쳐 제한한다. Redis가 멈추면 제한 없이 통과시킨다.
 * 데이터 공급원의 한도는 각 서비스가 따로 지킨다.
 */
@Configuration
class UserRateLimitFilter {
    /** 한 요청에 60개를 쓰고 1초에 perMinute개를 채우면, 1분에 perMinute번이 된다. */
    @Bean
    RedisRateLimiter userRateLimiter(@Value("${gateway.requests-per-minute}") int perMinute) {
        return new RedisRateLimiter(perMinute, perMinute * 60L, 60);
    }

    @Bean
    GlobalFilter limitUsers(RedisRateLimiter limiter) {
        return new LimitUsers(limiter);
    }

    private record LimitUsers(RedisRateLimiter limiter) implements GlobalFilter, Ordered {
        @Override
        public Mono<Void> filter(
                ServerWebExchange exchange, GatewayFilterChain chain) {
            return exchange.getPrincipal()
                    .map(Principal::getName)
                    .defaultIfEmpty("anonymous") // 메일의 링크. 모두 합쳐 센다.
                    .flatMap(user -> limiter.isAllowed("user", user))
                    .flatMap(result -> result.isAllowed()
                            ? chain.filter(exchange)
                            : Mono.error(
                                    new ResponseStatusException(HttpStatus.TOO_MANY_REQUESTS)));
        }

        @Override
        public int getOrder() {
            return 0;
        }
    }
}

package com.stockinsight.gateway;

import java.util.List;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

/** 밖에서 넣은 사용자 헤더를 지운다. 누구인지는 토큰으로만 안다. */
@Component
public class IdentityHeaderFilter implements GlobalFilter, Ordered {
    private static final List<String> FORBIDDEN = List.of("X-User-Id", "X-User-Email", "X-Admin");

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        return chain.filter(exchange.mutate()
                .request(request -> request.headers(headers -> FORBIDDEN.forEach(headers::remove)))
                .build());
    }

    @Override
    public int getOrder() { return -1; }
}

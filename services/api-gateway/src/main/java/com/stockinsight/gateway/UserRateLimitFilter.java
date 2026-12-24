package com.stockinsight.gateway;

import io.netty.util.NetUtil;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.UnknownHostException;
import java.security.Principal;
import java.util.Arrays;
import java.util.HexFormat;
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
 * 로그인하지 않은 요청(메일의 링크)은 IP마다 센다. 데이터 공급원의 한도는 각 서비스가 따로 지킨다.
 */
@Configuration
class UserRateLimitFilter {
    /** 브라우저의 IP. web이 적는다. api-gateway는 밖에 열지 않으므로 web의 말을 믿는다. */
    static final String CLIENT_IP = "X-Client-Ip";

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
                    .switchIfEmpty(Mono.fromSupplier(() -> "ip:" + network(exchange)))
                    .flatMap(user -> limiter.isAllowed("user", user))
                    .flatMap(result -> result.isAllowed()
                            ? chain.filter(exchange)
                            : Mono.error(
                                    new ResponseStatusException(HttpStatus.TOO_MANY_REQUESTS)));
        }

        /** IPv6는 한 사람이 /64를 통째로 받으므로 앞 64비트만 본다. */
        private static String network(ServerWebExchange exchange) {
            String written = exchange.getRequest().getHeaders().getFirst(CLIENT_IP);
            // 이름을 DNS에 묻지 않고 숫자로 된 주소만 읽는다.
            byte[] address = written == null ? null : NetUtil.createByteArrayFromIpAddressString(written);
            if (address == null) {
                InetSocketAddress remote = exchange.getRequest().getRemoteAddress();
                if (remote == null) {
                    return "unknown";
                }
                address = remote.getAddress().getAddress();
            }
            try {
                // ::ffff:로 시작하는 IPv4는 IPv4로 바뀐다.
                address = InetAddress.getByAddress(address).getAddress();
            } catch (UnknownHostException exception) {
                throw new IllegalStateException(exception);
            }
            return HexFormat.of().formatHex(Arrays.copyOf(address, Math.min(address.length, 8)));
        }

        @Override
        public int getOrder() {
            return 0;
        }
    }
}

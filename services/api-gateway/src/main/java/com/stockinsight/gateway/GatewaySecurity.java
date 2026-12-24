package com.stockinsight.gateway;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.security.authorization.AuthorizationDecision;
import org.springframework.security.authorization.AuthorizationResult;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.web.server.ServerHttpSecurity;
import org.springframework.security.core.Authentication;
import org.springframework.security.oauth2.server.resource.authentication.JwtAuthenticationToken;
import org.springframework.security.web.server.SecurityWebFilterChain;
import org.springframework.security.web.server.context.NoOpServerSecurityContextRepository;

/** 공개키로 서명, 만료, 발급자, 대상을 확인한다. auth에 물어보지 않으므로 auth가 잠깐 멈춰도 동작한다. */
@Configuration
public class GatewaySecurity {
    @Bean
    SecurityWebFilterChain security(ServerHttpSecurity http) {
        return http
            .csrf(ServerHttpSecurity.CsrfSpec::disable)
            .httpBasic(ServerHttpSecurity.HttpBasicSpec::disable)
            .formLogin(ServerHttpSecurity.FormLoginSpec::disable)
            .logout(ServerHttpSecurity.LogoutSpec::disable)
            .securityContextRepository(NoOpServerSecurityContextRepository.getInstance())
            .authorizeExchange(auth -> auth
                .pathMatchers("/actuator/health/**").permitAll()
                // 메일의 링크는 로그인하지 않은 기기에서도 연다. analysis가 메일에 넣은 값을 확인한다.
                .pathMatchers(HttpMethod.POST, "/api/v1/weekly-mail/confirmation", "/api/v1/weekly-mail/unsubscription")
                .permitAll()
                // 뒤의 서비스도 다시 확인한다.
                .pathMatchers("/api/v1/admin/**").access((login, context) -> login.map(GatewaySecurity::isAdmin))
                // 서비스 토큰(scope=internal)은 사용자가 아니므로 이 입구를 쓰지 못한다.
                .anyExchange().hasAuthority("SCOPE_openid"))
            .oauth2ResourceServer(oauth -> oauth
                .jwt(Customizer.withDefaults())
                .authenticationEntryPoint((exchange, exception) ->
                    ProblemHandler.write(exchange, HttpStatus.UNAUTHORIZED))
                .accessDeniedHandler((exchange, exception) ->
                    ProblemHandler.write(exchange, HttpStatus.FORBIDDEN)))
            .build();
    }

    private static AuthorizationResult isAdmin(Authentication login) {
        return new AuthorizationDecision(login instanceof JwtAuthenticationToken jwt
            && Boolean.TRUE.equals(jwt.getToken().getClaim("admin"))
            && jwt.getAuthorities().stream().anyMatch(scope -> "SCOPE_openid".equals(scope.getAuthority())));
    }
}

package com.stockinsight.analysis;

import jakarta.servlet.DispatcherType;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.boot.security.oauth2.server.resource.autoconfigure.JwkSetUriJwtDecoderBuilderCustomizer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.security.authorization.AuthorityAuthorizationManager;
import org.springframework.security.authorization.AuthorizationManagers;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.oauth2.server.resource.authentication.JwtAuthenticationConverter;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.web.client.RestTemplate;
import tools.jackson.databind.json.JsonMapper;

/** 사용자 토큰(scope=openid)과 서비스 토큰(scope=internal)이 서로의 주소를 쓰지 못하게 한다. */
@Configuration
class SecurityConfig {
    private static final String INTERNAL = "/api/v1/internal/";
    private static final String ADMIN = "/api/v1/admin/";

    private final JsonMapper json;

    SecurityConfig(JsonMapper json) {
        this.json = json;
    }

    @Bean
    SecurityFilterChain security(HttpSecurity http) {
        JwtAuthenticationConverter authorities = new JwtAuthenticationConverter();
        authorities.setJwtGrantedAuthoritiesConverter(new ApiAuthorities());
        return http
                .csrf(AbstractHttpConfigurer::disable) // 쿠키를 쓰지 않는다
                .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .authorizeHttpRequests(requests -> requests
                        .dispatcherTypeMatchers(DispatcherType.ERROR).permitAll()
                        .requestMatchers("/actuator/health/**").permitAll()
                        // 메일의 링크. 로그인 대신 메일에 넣은 값을 확인한다.
                        .requestMatchers(HttpMethod.POST, WeeklyMailController.CONFIRMATION, WeeklyMailController.UNSUBSCRIPTION)
                        .permitAll()
                        .requestMatchers(INTERNAL + "**").hasAuthority("SCOPE_internal")
                        .requestMatchers(ADMIN + "**").access(AuthorizationManagers.allOf(
                                AuthorityAuthorizationManager.hasAuthority("SCOPE_openid"),
                                AuthorityAuthorizationManager.hasAuthority(ApiAuthorities.ADMIN)))
                        .anyRequest().hasAuthority("SCOPE_openid"))
                .oauth2ResourceServer(server -> server
                        .jwt(jwt -> jwt.jwtAuthenticationConverter(authorities))
                        .authenticationEntryPoint((request, response, exception) ->
                                write(response, HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED"))
                        .accessDeniedHandler((request, response, exception) -> deny(request, response)))
                .build();
    }

    private void deny(HttpServletRequest request, HttpServletResponse response) throws IOException {
        if (request.getRequestURI().startsWith(INTERNAL) || request.getRequestURI().startsWith(ADMIN)) {
            write(response, HttpStatus.FORBIDDEN, "FORBIDDEN");
        } else {
            write(response, HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED"); // 사용자 API의 약속서에는 403이 없다
        }
    }

    private void write(HttpServletResponse response, HttpStatus status, String code) throws IOException {
        response.setStatus(status.value());
        response.setContentType(MediaType.APPLICATION_PROBLEM_JSON_VALUE);
        if (status == HttpStatus.UNAUTHORIZED) {
            response.setHeader("WWW-Authenticate", "Bearer");
        }
        response.getOutputStream().write(json.writeValueAsBytes(Problem.of(status, code)));
    }

    /** auth가 답하지 않아도 요청이 오래 매달리지 않게 한다. */
    @Bean
    JwkSetUriJwtDecoderBuilderCustomizer jwksTimeout(AnalysisProperties properties) {
        RestTemplate http = new RestTemplate(ServiceClients.requestFactory(properties.services()));
        return decoder -> decoder.restOperations(http);
    }
}

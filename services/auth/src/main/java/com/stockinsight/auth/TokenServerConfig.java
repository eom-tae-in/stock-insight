package com.stockinsight.auth;

import com.nimbusds.jose.JOSEException;
import com.nimbusds.jose.jwk.JWKSet;
import com.nimbusds.jose.jwk.source.ImmutableJWKSet;
import com.nimbusds.jose.jwk.source.JWKSource;
import com.nimbusds.jose.proc.SecurityContext;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.security.GeneralSecurityException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.HeadersConfigurer.CacheControlConfig;
import org.springframework.security.core.Authentication;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.oauth2.core.AuthorizationGrantType;
import org.springframework.security.oauth2.core.ClientAuthenticationMethod;
import org.springframework.security.oauth2.core.DelegatingOAuth2TokenValidator;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;
import org.springframework.security.oauth2.core.OAuth2Error;
import org.springframework.security.oauth2.core.OAuth2ErrorCodes;
import org.springframework.security.oauth2.core.OAuth2TokenValidator;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.security.oauth2.jwt.JwtClaimNames;
import org.springframework.security.oauth2.jwt.JwtClaimValidator;
import org.springframework.security.oauth2.jwt.JwtDecoder;
import org.springframework.security.oauth2.jwt.JwtValidators;
import org.springframework.security.oauth2.jwt.NimbusJwtDecoder;
import org.springframework.security.oauth2.server.authorization.JdbcOAuth2AuthorizationService;
import org.springframework.security.oauth2.server.authorization.OAuth2AuthorizationService;
import org.springframework.security.oauth2.server.authorization.OAuth2TokenType;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeAuthenticationProvider;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeRequestAuthenticationContext;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeRequestAuthenticationException;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeRequestAuthenticationProvider;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeRequestAuthenticationToken;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2AuthorizationCodeRequestAuthenticationValidator;
import org.springframework.security.oauth2.server.authorization.authentication.OAuth2RefreshTokenAuthenticationProvider;
import org.springframework.security.oauth2.server.authorization.client.InMemoryRegisteredClientRepository;
import org.springframework.security.oauth2.server.authorization.client.RegisteredClient;
import org.springframework.security.oauth2.server.authorization.client.RegisteredClientRepository;
import org.springframework.security.oauth2.server.authorization.settings.AuthorizationServerSettings;
import org.springframework.security.oauth2.server.authorization.settings.ClientSettings;
import org.springframework.security.oauth2.server.authorization.settings.TokenSettings;
import org.springframework.security.oauth2.server.authorization.token.JwtEncodingContext;
import org.springframework.security.oauth2.server.authorization.token.OAuth2TokenCustomizer;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.header.writers.StaticHeadersWriter;
import org.springframework.security.web.savedrequest.NullRequestCache;
import org.springframework.security.web.session.HttpSessionEventPublisher;
import org.springframework.util.StringUtils;
import org.springframework.web.util.UriComponentsBuilder;

/** 표준 로그인 주소(/oauth2/**, /connect/logout)와 토큰의 내용을 정한다. */
@Configuration
class TokenServerConfig {
    static final String API_AUDIENCE = "stock-insight-api";

    private final AuthProperties properties;

    TokenServerConfig(AuthProperties properties) {
        this.properties = properties;
    }

    @Bean
    @Order(1)
    SecurityFilterChain tokenServer(HttpSecurity http, SocialLoginStarter starter, SingleUseTokens singleUseTokens) {
        return http
                .oauth2AuthorizationServer(server -> {
                    http.securityMatcher(server.getEndpointsMatcher());
                    server.oidc(oidc -> {});
                    server.authorizationEndpoint(endpoint -> endpoint
                            .authorizationResponseHandler(this::returnCode)
                            .authenticationProviders(providers -> providers.forEach(provider -> {
                                if (provider instanceof OAuth2AuthorizationCodeRequestAuthenticationProvider code) {
                                    code.setAuthenticationValidator(
                                            new OAuth2AuthorizationCodeRequestAuthenticationValidator()
                                                    .andThen(TokenServerConfig::requireOidcParameters));
                                }
                            })));
                    server.tokenEndpoint(endpoint -> endpoint.authenticationProviders(
                            providers -> providers.replaceAll(provider ->
                                    provider instanceof OAuth2RefreshTokenAuthenticationProvider
                                                    || provider instanceof OAuth2AuthorizationCodeAuthenticationProvider
                                            ? singleUseTokens.guard(provider)
                                            : provider)));
                })
                .authorizeHttpRequests(requests -> requests.anyRequest().authenticated())
                .requestCache(cache -> cache.requestCache(new NullRequestCache()))
                .exceptionHandling(errors -> errors.authenticationEntryPoint((request, response, exception) -> {
                    if (request.getRequestURI().equals("/oauth2/authorize")) {
                        starter.redirectToProvider(request, response);
                    } else {
                        // 클라이언트 비밀값 없이 토큰을 달라고 한 경우다.
                        response.setStatus(HttpStatus.UNAUTHORIZED.value());
                        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
                        response.getWriter().write("{\"error\":\"invalid_client\"}");
                    }
                }))
                .headers(headers -> headers
                        .cacheControl(CacheControlConfig::disable)
                        .addHeaderWriter(new StaticHeadersWriter("Cache-Control", "no-store")))
                .build();
    }

    /** openid가 없으면 ID 토큰이 없고, nonce가 없으면 web이 자기가 시작한 로그인인지 확인할 수 없다. */
    private static void requireOidcParameters(OAuth2AuthorizationCodeRequestAuthenticationContext context) {
        OAuth2AuthorizationCodeRequestAuthenticationToken request = context.getAuthentication();
        String missing = !request.getScopes().contains("openid") ? "scope"
                : !StringUtils.hasText(request.getState()) ? "state"
                : !(request.getAdditionalParameters().get("nonce") instanceof String nonce && !nonce.isBlank()) ? "nonce"
                : !SocialLoginStarter.isProvider(request.getAdditionalParameters().get("provider")) ? "provider"
                : null;
        if (missing != null) {
            throw new OAuth2AuthorizationCodeRequestAuthenticationException(
                    new OAuth2Error("invalid_request", "OAuth 2.0 Parameter: " + missing, null), request);
        }
    }

    /**
     * web에 코드를 주고 이 서비스의 로그인 상태는 바로 지운다. 로그인 상태는 web의 세션 하나로 충분하고,
     * 남겨 두면 다음에 다른 공급자를 눌러도 이전 계정으로 들어간다.
     */
    private void returnCode(HttpServletRequest request, HttpServletResponse response, Authentication authentication)
            throws IOException {
        var result = (OAuth2AuthorizationCodeRequestAuthenticationToken) authentication;
        request.getSession().invalidate();
        response.sendRedirect(UriComponentsBuilder.fromUriString(result.getRedirectUri())
                .queryParam("code", "{code}")
                .queryParam("state", "{state}")
                .encode()
                .buildAndExpand(result.getAuthorizationCode().getTokenValue(), result.getState())
                .toUriString());
    }

    @Bean
    RegisteredClientRepository clients(PasswordEncoder passwords) {
        List<RegisteredClient> clients = new ArrayList<>();
        clients.add(client("web", properties.web().secret(), passwords)
                .authorizationGrantType(AuthorizationGrantType.AUTHORIZATION_CODE)
                .authorizationGrantType(AuthorizationGrantType.REFRESH_TOKEN)
                .redirectUri(properties.web().redirectUri())
                .postLogoutRedirectUri(properties.web().homeUri().toString())
                .scope("openid")
                .clientSettings(ClientSettings.builder().requireProofKey(true).build())
                .tokenSettings(TokenSettings.builder()
                        .authorizationCodeTimeToLive(Duration.ofMinutes(1))
                        .accessTokenTimeToLive(properties.accessTokenTtl())
                        .refreshTokenTimeToLive(properties.refreshTokenTtl())
                        .reuseRefreshTokens(false)
                        .build())
                .build());
        for (Map.Entry<String, String> service : properties.services().entrySet()) {
            if (StringUtils.hasText(service.getValue())) {
                clients.add(client(service.getKey(), service.getValue(), passwords)
                        .authorizationGrantType(AuthorizationGrantType.CLIENT_CREDENTIALS)
                        .scope("internal")
                        .tokenSettings(TokenSettings.builder()
                                .accessTokenTimeToLive(properties.accessTokenTtl())
                                .build())
                        .build());
            }
        }
        return new InMemoryRegisteredClientRepository(clients);
    }

    private static RegisteredClient.Builder client(String id, String secret, PasswordEncoder passwords) {
        if (!StringUtils.hasText(secret)) {
            throw new IllegalStateException(id + "의 비밀값이 없다");
        }
        // DB의 로그인 기록이 이 번호를 가리키므로 다시 켜도 바뀌지 않아야 한다.
        return RegisteredClient.withId(id)
                .clientId(id)
                .clientSecret(passwords.encode(secret))
                .clientAuthenticationMethod(ClientAuthenticationMethod.CLIENT_SECRET_BASIC);
    }

    /**
     * 사람의 비밀번호가 아니라 서비스끼리 쓰는 긴 난수(deploy/README.md)만 확인한다. 추측할 수 없는 값이고 저장하지도 않아
     * 일부러 느리게 할 까닭이 없다. 기본 강도면 토큰을 갱신할 때마다 CPU를 수십 ms 쓴다(ADR-0039).
     */
    @Bean
    PasswordEncoder passwordEncoder() {
        return new BCryptPasswordEncoder(4);
    }

    @Bean
    OAuth2TokenCustomizer<JwtEncodingContext> accessTokens(AccountService accounts) {
        return context -> {
            if (OAuth2TokenType.ACCESS_TOKEN.equals(context.getTokenType())) {
                boolean service = AuthorizationGrantType.CLIENT_CREDENTIALS.equals(context.getAuthorizationGrantType());
                if (!service) {
                    // 코드를 받은 뒤 토큰으로 바꾸기 전에 탈퇴하거나 정지됐을 수 있다.
                    Account account = accounts.active(UUID.fromString(context.getPrincipal().getName()))
                            .orElseThrow(() -> new OAuth2AuthenticationException(OAuth2ErrorCodes.INVALID_GRANT));
                    accounts.seen(account.id());
                    if (account.admin()) {
                        context.getClaims().claim("admin", true);
                    }
                }
                // List.of()는 DB에 저장한 뒤 다시 읽지 못한다. Spring이 허용한 형식만 읽는다.
                context.getClaims().audience(new ArrayList<>(List.of(API_AUDIENCE)));
            }
        };
    }

    @Bean
    OAuth2AuthorizationService authorizations(JdbcTemplate jdbc, RegisteredClientRepository clients) {
        return new JdbcOAuth2AuthorizationService(jdbc, clients);
    }

    @Bean
    AuthorizationServerSettings authorizationServerSettings() {
        return AuthorizationServerSettings.builder().issuer(properties.issuer().toString()).build();
    }

    @Bean
    JWKSource<SecurityContext> signingKeys() throws GeneralSecurityException, JOSEException {
        return new ImmutableJWKSet<>(new JWKSet(SigningKey.load(properties)));
    }

    @Bean
    JwtDecoder accessTokenDecoder(JWKSource<SecurityContext> keys) {
        NimbusJwtDecoder decoder = NimbusJwtDecoder.withJwkSource(keys).build();
        OAuth2TokenValidator<Jwt> audience = new JwtClaimValidator<List<String>>(
                JwtClaimNames.AUD, values -> values != null && values.contains(API_AUDIENCE));
        decoder.setJwtValidator(new DelegatingOAuth2TokenValidator<>(
                JwtValidators.createDefaultWithIssuer(properties.issuer().toString()), audience));
        return decoder;
    }

    /** 세션이 사라진 것을 알려, 로그인 기록이 메모리에 쌓이지 않게 한다. */
    @Bean
    HttpSessionEventPublisher sessionEvents() {
        return new HttpSessionEventPublisher();
    }
}

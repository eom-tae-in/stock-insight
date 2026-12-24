package com.stockinsight.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.net.http.HttpClient;
import java.time.Duration;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.web.servlet.ServletContextInitializer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.http.client.JdkClientHttpRequestFactory;
import org.springframework.http.converter.FormHttpMessageConverter;
import org.springframework.security.authorization.AuthorityAuthorizationManager;
import org.springframework.security.authorization.AuthorizationManagers;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.AuthenticationException;
import org.springframework.security.oauth2.client.authentication.OAuth2AuthenticationToken;
import org.springframework.security.oauth2.client.OAuth2AuthorizedClient;
import org.springframework.security.oauth2.client.endpoint.RestClientAuthorizationCodeTokenResponseClient;
import org.springframework.security.oauth2.client.http.OAuth2ErrorResponseErrorHandler;
import org.springframework.security.oauth2.client.oidc.authentication.OidcIdTokenDecoderFactory;
import org.springframework.security.oauth2.client.oidc.authentication.OidcIdTokenValidator;
import org.springframework.security.oauth2.client.registration.ClientRegistration;
import org.springframework.security.oauth2.client.web.OAuth2AuthorizationRequestResolver;
import org.springframework.security.oauth2.client.web.OAuth2AuthorizedClientRepository;
import org.springframework.security.oauth2.core.DelegatingOAuth2TokenValidator;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;
import org.springframework.security.oauth2.core.endpoint.OAuth2AuthorizationRequest;
import org.springframework.security.oauth2.core.http.converter.OAuth2AccessTokenResponseHttpMessageConverter;
import org.springframework.security.oauth2.jwt.JwtDecoderFactory;
import org.springframework.security.oauth2.jwt.JwtIssuerValidator;
import org.springframework.security.oauth2.jwt.JwtTimestampValidator;
import org.springframework.security.oauth2.server.resource.authentication.JwtAuthenticationConverter;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.context.RequestAttributeSecurityContextRepository;
import org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository;
import org.springframework.security.web.savedrequest.NullRequestCache;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestTemplate;

/** 브라우저가 오는 주소(소셜 로그인에서 돌아오기, 가입 동의)와 내 계정 API를 지킨다. */
@Configuration
class BrowserSecurityConfig {
    private static final Logger log = LoggerFactory.getLogger(BrowserSecurityConfig.class);

    /** 우리가 시작한 로그인이 아닌 경우다. web에 알리면 진행 중인 다른 로그인을 망칠 수 있다. */
    private static final Set<String> NOT_OURS =
            Set.of("authorization_request_not_found", "invalid_request", "client_registration_not_found");

    private static final String ADMIN = "/api/v1/admin/";

    private final AuthProperties properties;

    BrowserSecurityConfig(AuthProperties properties) {
        this.properties = properties;
    }

    @Bean
    @Order(2)
    SecurityFilterChain api(HttpSecurity http) {
        JwtAuthenticationConverter authorities = new JwtAuthenticationConverter();
        authorities.setJwtGrantedAuthoritiesConverter(new ApiAuthorities());
        return http
                .securityMatcher("/api/**")
                // 서비스 토큰(scope=internal)은 사용자가 아니므로 받지 않는다.
                .authorizeHttpRequests(requests -> requests
                        .requestMatchers(ADMIN + "**").access(AuthorizationManagers.allOf(
                                AuthorityAuthorizationManager.hasAuthority("SCOPE_openid"),
                                AuthorityAuthorizationManager.hasAuthority(ApiAuthorities.ADMIN)))
                        .anyRequest().hasAuthority("SCOPE_openid"))
                .oauth2ResourceServer(server -> server
                        .jwt(jwt -> jwt.jwtAuthenticationConverter(authorities))
                        .authenticationEntryPoint((request, response, exception) ->
                                response.sendError(HttpStatus.UNAUTHORIZED.value()))
                        .accessDeniedHandler((request, response, exception) ->
                                response.sendError(request.getRequestURI().startsWith(ADMIN)
                                        ? HttpStatus.FORBIDDEN.value()
                                        : HttpStatus.UNAUTHORIZED.value())))
                .csrf(csrf -> csrf.disable())
                .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .requestCache(cache -> cache.requestCache(new NullRequestCache()))
                .build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain browser(HttpSecurity http, SocialLoginStarter starter, AccountService accounts, BrowserLogin login) {
        JdkClientHttpRequestFactory requests = new JdkClientHttpRequestFactory(
                HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3)).build());
        requests.setReadTimeout(Duration.ofSeconds(5));

        HttpSessionCsrfTokenRepository csrfTokens = new HttpSessionCsrfTokenRepository();
        csrfTokens.setParameterName("csrf_token");
        String webOrigin = properties.web().homeUri().resolve("/").toString();

        return http
                .authorizeHttpRequests(authorize -> authorize
                        .requestMatchers("/actuator/health/**", "/signup", "/signup.js", "/error").permitAll()
                        .anyRequest().denyAll())
                .oauth2Login(social -> social
                        .authorizationEndpoint(endpoint -> endpoint
                                .authorizationRequestResolver(new NoDirectStart())
                                .authorizationRequestRepository(starter.requests()))
                        .tokenEndpoint(endpoint -> endpoint.accessTokenResponseClient(tokenClient(requests)))
                        .userInfoEndpoint(endpoint ->
                                endpoint.userService(new NaverUserService(new RestTemplate(requests))))
                        .authorizedClientRepository(new ForgetProviderTokens())
                        .successHandler((request, response, authentication) ->
                                socialLoginSucceeded(request, response, authentication, accounts, login))
                        .failureHandler(this::socialLoginFailed))
                // 소셜 로그인만으로는 로그인 상태가 되지 않는다. 계정을 확인한 뒤 BrowserLogin이 저장한다.
                .securityContext(context -> context.securityContextRepository(new RequestAttributeSecurityContextRepository()))
                .csrf(csrf -> csrf.csrfTokenRepository(csrfTokens))
                .requestCache(cache -> cache.requestCache(new NullRequestCache()))
                .logout(logout -> logout.disable())
                .exceptionHandling(errors -> errors
                        .authenticationEntryPoint((request, response, exception) ->
                                response.sendError(HttpStatus.NOT_FOUND.value()))
                        .accessDeniedHandler((request, response, exception) ->
                                response.sendError(HttpStatus.BAD_REQUEST.value())))
                // 폼을 낸 뒤 web으로 돌아가므로 form-action에 web의 주소도 있어야 한다.
                .headers(headers -> headers.contentSecurityPolicy(policy -> policy.policyDirectives(
                        "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; "
                                + "form-action 'self' " + webOrigin)))
                .build();
    }

    private void socialLoginSucceeded(
            HttpServletRequest request,
            HttpServletResponse response,
            Authentication authentication,
            AccountService accounts,
            BrowserLogin login) throws IOException {
        LoginFlow flow = LoginFlow.current(request);
        if (flow == null) {
            response.sendError(HttpStatus.BAD_REQUEST.value());
            return;
        }
        SocialIdentity identity = SocialIdentity.from((OAuth2AuthenticationToken) authentication);
        Optional<UUID> userId = accounts.signIn(identity);
        if (userId.isPresent() && accounts.active(userId.get()).isEmpty()) {
            request.getSession().invalidate();
            response.sendRedirect(flow.errorUrl("account_suspended"));
        } else if (userId.isPresent()) {
            login.signIn(userId.get(), request, response);
            response.sendRedirect(flow.authorizeUrl(properties));
        } else {
            new PendingSignup(identity).save(request.getSession());
            response.sendRedirect("/signup");
        }
    }

    private void socialLoginFailed(
            HttpServletRequest request, HttpServletResponse response, AuthenticationException exception)
            throws IOException {
        String code = exception instanceof OAuth2AuthenticationException oauth
                ? oauth.getError().getErrorCode()
                : "server_error";
        LoginFlow flow = LoginFlow.current(request);
        if (flow == null || NOT_OURS.contains(code)) {
            response.sendError(HttpStatus.BAD_REQUEST.value());
            return;
        }
        boolean cancelled = code.equals("access_denied");
        if (!cancelled) {
            log.warn("소셜 로그인에 실패했다: {}", code, exception);
        }
        request.getSession().invalidate();
        response.sendRedirect(flow.errorUrl(cancelled ? "access_denied" : "server_error"));
    }

    private static RestClientAuthorizationCodeTokenResponseClient tokenClient(JdkClientHttpRequestFactory requests) {
        RestClientAuthorizationCodeTokenResponseClient client = new RestClientAuthorizationCodeTokenResponseClient();
        client.setRestClient(RestClient.builder()
                .requestFactory(requests)
                .configureMessageConverters(converters -> {
                    converters.addCustomConverter(new FormHttpMessageConverter());
                    converters.addCustomConverter(new OAuth2AccessTokenResponseHttpMessageConverter());
                })
                .defaultStatusHandler(new OAuth2ErrorResponseErrorHandler())
                .build());
        return client;
    }

    @Bean
    JwtDecoderFactory<ClientRegistration> socialIdTokenDecoders() {
        OidcIdTokenDecoderFactory factory = new OidcIdTokenDecoderFactory();
        factory.setJwtValidatorFactory(registration -> new DelegatingOAuth2TokenValidator<>(
                new JwtTimestampValidator(),
                new OidcIdTokenValidator(registration),
                new JwtIssuerValidator(properties.socialIssuers().get(registration.getRegistrationId()))));
        return factory;
    }

    /** https로 열리면 쿠키도 https로만 보낸다. 로컬의 http에서는 끈다. */
    @Bean
    ServletContextInitializer secureCookie() {
        boolean https = "https".equals(properties.issuer().getScheme());
        return context -> context.getSessionCookieConfig().setSecure(https);
    }

    /** 로그인은 /oauth2/authorize로만 시작한다. Spring이 여는 /oauth2/authorization/**은 쓰지 않는다. */
    private static final class NoDirectStart implements OAuth2AuthorizationRequestResolver {
        @Override
        public OAuth2AuthorizationRequest resolve(HttpServletRequest request) {
            return null;
        }

        @Override
        public OAuth2AuthorizationRequest resolve(HttpServletRequest request, String registrationId) {
            return null;
        }
    }

    /** 공급자의 토큰은 사용자를 확인한 뒤 쓸 일이 없어 저장하지 않는다. */
    private static final class ForgetProviderTokens implements OAuth2AuthorizedClientRepository {
        @Override
        public <T extends OAuth2AuthorizedClient> T loadAuthorizedClient(
                String registrationId, Authentication principal, HttpServletRequest request) {
            return null;
        }

        @Override
        public void saveAuthorizedClient(OAuth2AuthorizedClient client, Authentication principal,
                HttpServletRequest request, HttpServletResponse response) {}

        @Override
        public void removeAuthorizedClient(String registrationId, Authentication principal,
                HttpServletRequest request, HttpServletResponse response) {}
    }
}

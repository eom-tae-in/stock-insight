package com.stockinsight.analysis;

import io.micrometer.observation.ObservationRegistry;
import java.net.URI;
import java.net.http.HttpClient;
import java.util.List;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.client.JdkClientHttpRequestFactory;
import org.springframework.http.converter.FormHttpMessageConverter;
import org.springframework.security.authentication.AnonymousAuthenticationToken;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.authority.AuthorityUtils;
import org.springframework.security.oauth2.client.AuthorizedClientServiceOAuth2AuthorizedClientManager;
import org.springframework.security.oauth2.client.OAuth2AuthorizedClientProviderBuilder;
import org.springframework.security.oauth2.client.OAuth2AuthorizedClientService;
import org.springframework.security.oauth2.client.endpoint.RestClientClientCredentialsTokenResponseClient;
import org.springframework.security.oauth2.client.http.OAuth2ErrorResponseErrorHandler;
import org.springframework.security.oauth2.client.registration.ClientRegistrationRepository;
import org.springframework.security.oauth2.client.web.client.OAuth2ClientHttpRequestInterceptor;
import org.springframework.security.oauth2.core.http.converter.OAuth2AccessTokenResponseHttpMessageConverter;
import org.springframework.web.client.RestClient;

/** 다른 서비스를 서비스 토큰으로 부르는 클라이언트. 사용자 번호와 사용자 토큰은 보내지 않는다. */
@Configuration
class ServiceClients {
    private static final Authentication SELF =
            new AnonymousAuthenticationToken("analysis", "analysis", AuthorityUtils.createAuthorityList("SERVICE"));

    static JdkClientHttpRequestFactory requestFactory(AnalysisProperties.Services services) {
        HttpClient client = HttpClient.newBuilder().connectTimeout(services.connectTimeout()).build();
        JdkClientHttpRequestFactory factory = new JdkClientHttpRequestFactory(client);
        factory.setReadTimeout(services.readTimeout());
        return factory;
    }

    /** 토큰은 메모리에 두고 끝나기 전에 다시 받는다. 거절당하면 버린다. */
    @Bean
    OAuth2ClientHttpRequestInterceptor serviceToken(
            ClientRegistrationRepository registrations,
            OAuth2AuthorizedClientService tokens,
            AnalysisProperties properties,
            ObservationRegistry observations) {
        RestClientClientCredentialsTokenResponseClient tokenClient =
                new RestClientClientCredentialsTokenResponseClient();
        tokenClient.setRestClient(RestClient.builder()
                .requestFactory(requestFactory(properties.services()))
                .observationRegistry(observations)
                .configureMessageConverters(converters -> converters
                        .addCustomConverter(new FormHttpMessageConverter())
                        .addCustomConverter(new OAuth2AccessTokenResponseHttpMessageConverter()))
                .defaultStatusHandler(new OAuth2ErrorResponseErrorHandler())
                .build());
        var manager = new AuthorizedClientServiceOAuth2AuthorizedClientManager(registrations, tokens);
        manager.setAuthorizedClientProvider(OAuth2AuthorizedClientProviderBuilder.builder()
                .clientCredentials(grant -> grant.accessTokenResponseClient(tokenClient))
                .build());
        var interceptor = new OAuth2ClientHttpRequestInterceptor(manager);
        interceptor.setClientRegistrationIdResolver(request -> "internal");
        interceptor.setPrincipalResolver(request -> SELF);
        interceptor.setAuthorizationFailureHandler(
                OAuth2ClientHttpRequestInterceptor.authorizationFailureHandler(tokens));
        return interceptor;
    }

    @Bean
    MarketData marketData(
            RestClient.Builder builder, OAuth2ClientHttpRequestInterceptor token, AnalysisProperties properties) {
        return new MarketData(client(builder, token, properties, properties.services().marketData()));
    }

    @Bean
    TrendData trendData(
            RestClient.Builder builder, OAuth2ClientHttpRequestInterceptor token, AnalysisProperties properties) {
        return new TrendData(client(builder, token, properties, properties.services().trendData()));
    }

    @Bean
    Insight insight(
            RestClient.Builder builder, OAuth2ClientHttpRequestInterceptor token, AnalysisProperties properties) {
        return new Insight(client(builder, token, properties, properties.services().insight()));
    }

    private static Upstream client(
            RestClient.Builder builder,
            OAuth2ClientHttpRequestInterceptor token,
            AnalysisProperties properties,
            URI address) {
        return new Upstream(builder.clone()
                .baseUrl(address.toString())
                .requestFactory(requestFactory(properties.services()))
                .requestInterceptors(interceptors -> interceptors.addAll(List.of(token)))
                .build());
    }
}

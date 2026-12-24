package com.stockinsight.auth;

import java.util.function.BiConsumer;
import java.util.function.Supplier;

/** 검사에서 쓰는 설정. 비밀값은 모두 지어낸 것이다. */
final class TestSettings {
    private TestSettings() {}

    static void apply(BiConsumer<String, Supplier<Object>> add) {
        add.accept("AUTH_ISSUER", () -> LoginTest.ISSUER);
        add.accept("ANALYSIS_URL", () -> LoginTest.ANALYSIS.url());
        add.accept("AUTH_ALLOW_TEMPORARY_SIGNING_KEY", () -> true);
        add.accept("AUTH_WEB_CLIENT_SECRET", () -> "web-secret");
        add.accept("AUTH_WEB_REDIRECT_URI", () -> "http://web.test/api/auth/oidc/callback");
        add.accept("AUTH_WEB_HOME_URI", () -> "http://web.test/");
        add.accept("AUTH_ANALYSIS_CLIENT_SECRET", () -> "analysis-secret");
        for (String provider : new String[] {"google", "kakao", "naver"}) {
            add.accept(provider.toUpperCase(java.util.Locale.ROOT) + "_CLIENT_ID", () -> provider + "-app");
            add.accept(provider.toUpperCase(java.util.Locale.ROOT) + "_CLIENT_SECRET", () -> provider + "-secret");
        }
    }
}

package com.stockinsight.auth;

import static com.stockinsight.auth.Browser.location;
import static com.stockinsight.auth.Browser.query;
import static org.assertj.core.api.Assertions.assertThat;

import com.nimbusds.jose.crypto.RSASSAVerifier;
import com.nimbusds.jose.jwk.JWKSet;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.SignedJWT;
import com.stockinsight.auth.FakeSocial.Person;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Instant;
import java.util.Base64;
import java.util.Date;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.function.UnaryOperator;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.testcontainers.service.connection.ServiceConnection;
import org.springframework.context.annotation.Bean;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.postgresql.PostgreSQLContainer;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;

/** 가짜 소셜 로그인으로 가입부터 로그아웃까지 확인한다. 모든 응답은 Browser가 약속서와 비교한다. */
@Tag("integration")
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class LoginTest {
    static final String ISSUER = "http://auth.test";
    private static final String CALLBACK = "http://web.test/api/auth/oidc/callback";
    private static final String HOME = "http://web.test/";
    private static final String STATE = "state-0123456789abcdef";
    private static final String NONCE = "nonce-0123456789abcdef";
    private static final String VERIFIER = "v".repeat(43);
    private static final FakeSocial SOCIAL = new FakeSocial();
    static final FakeAnalysis ANALYSIS = new FakeAnalysis();

    @TestConfiguration(proxyBeanMethods = false)
    static class Database {
        @Bean
        @ServiceConnection
        PostgreSQLContainer postgres() {
            return new PostgreSQLContainer("postgres:18.7-alpine");
        }
    }

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        TestSettings.apply(registry::add);
        for (String provider : List.of("google", "kakao", "naver")) {
            String prefix = "spring.security.oauth2.client.provider." + provider;
            registry.add(prefix + ".token-uri", () -> SOCIAL.url("/token"));
            if (provider.equals("naver")) {
                registry.add(prefix + ".user-info-uri", () -> SOCIAL.url("/me"));
            } else {
                registry.add(prefix + ".jwk-set-uri", () -> SOCIAL.url("/jwks"));
            }
        }
    }

    @Value("${local.server.port}")
    private int port;

    @Autowired
    private JdbcTemplate jdbc;

    @Autowired
    private ExpiredTokenCleanup cleanup;

    @Autowired
    private WithdrawalEraser eraser;

    private Browser browser;

    @BeforeEach
    void openBrowser() {
        browser = new Browser(port);
    }

    @ParameterizedTest
    @ValueSource(strings = {"google", "kakao", "naver"})
    void newPersonSignsUpAndGetsTokens(String provider) throws Exception {
        Person person = person("new@example.com");
        String social = location(browser.get(authorizeUrl(provider)));
        assertThat(query(social)).containsEntry("client_id", provider + "-app")
                .containsEntry("redirect_uri", ISSUER + "/login/oauth2/code/" + provider);

        assertThat(location(comeBack(provider, person, social))).isEqualTo("/signup");
        assertThat(accountsOf(person)).isZero();

        JsonNode tokens = exchange(code(submitSignup()));
        assertThat(accountsOf(person)).isEqualTo(1);
        assertThat(location(browser.get(authorizeUrl(provider)))).as("코드를 준 뒤 로그인 상태가 남지 않는다").doesNotStartWith(CALLBACK);

        JWTClaimsSet access = verify(tokens.get("access_token").asString());
        assertThat(access.getAudience()).containsExactly("stock-insight-api");
        assertThat(access.getIssuer()).isEqualTo(ISSUER);
        assertThat(access.getClaims()).doesNotContainKeys("email", "name");
        JWTClaimsSet id = verify(tokens.get("id_token").asString());
        assertThat(id.getStringClaim("nonce")).isEqualTo(NONCE);
        assertThat(id.getAudience()).containsExactly("web");

        JsonNode account = json(browser.getWithToken("/api/v1/account", tokens.get("access_token").asString()));
        assertThat(account.get("user_id").asString()).isEqualTo(access.getSubject());
        assertThat(account.get("provider").asString()).isEqualTo(provider);
        assertThat(account.get("email").asString()).isEqualTo("new@example.com");
    }

    @Test
    void returningPersonSkipsSignupAndKeepsTheAccount() throws Exception {
        Person person = person(null);
        String first = subject(signUp("kakao", person));

        String authorize = location(comeBack("kakao", person, location(browser.get(authorizeUrl("kakao")))));
        assertThat(authorize).startsWith(ISSUER + "/oauth2/authorize?");
        JsonNode tokens = exchange(code(authorize));

        assertThat(subject(tokens)).isEqualTo(first);
        JsonNode account = json(browser.getWithToken("/api/v1/account", tokens.get("access_token").asString()));
        assertThat(account.get("email").isNull()).isTrue();
    }

    @Test
    void sameEmailOrSameIdAtAnotherProviderIsAnotherAccount() throws Exception {
        Person person = person("same@example.com");
        String kakao = subject(signUp("kakao", person));
        String google = subject(signUp("google", person));
        String naver = subject(signUp("naver", person));
        assertThat(List.of(kakao, google, naver)).doesNotHaveDuplicates();
    }

    @Test
    void signupNeedsEveryAgreementTheShownTermsAndTheFormToken() {
        Person person = person(null);
        comeBack("kakao", person, location(browser.get(authorizeUrl("kakao"))));
        Map<String, String> form = signupForm();
        for (String field : form.keySet()) {
            Map<String, String> broken = new HashMap<>(form);
            broken.put(field, "false");
            assertThat(browser.post("/signup", broken).statusCode()).as(field).isEqualTo(400);
            broken.remove(field);
            assertThat(browser.post("/signup", broken).statusCode()).as(field).isEqualTo(400);
        }
        assertThat(accountsOf(person)).isZero();

        // 동의하지 않은 사람이 로그인 주소를 다시 열어도 코드를 받지 못하고 공급자로 돌아간다.
        assertThat(location(browser.get(authorizeUrl("kakao")))).startsWith("https://kauth.kakao.com/");
    }

    @Test
    void signupPageIsOnlyForPeopleWhoJustCameBack() {
        assertThat(json(browser.get("/signup")).get("code").asString()).isEqualTo("SIGNUP_NOT_PENDING");
    }

    @Test
    void cancellingReturnsToWeb() {
        String social = location(browser.get(authorizeUrl("kakao")));
        String callback = "/login/oauth2/code/kakao?error=access_denied&state=" + encode(query(social).get("state"));
        assertThat(location(browser.get(callback))).isEqualTo(CALLBACK + "?error=access_denied&state=" + STATE);
    }

    @Test
    void callbackWithoutOurStateIsRejected() {
        location(browser.get(authorizeUrl("kakao")));
        String code = SOCIAL.approve("kakao", person(null), "any");
        assertThat(browser.get("/login/oauth2/code/kakao?state=forged&code=" + code).statusCode()).isEqualTo(400);
        assertThat(new Browser(port).get("/login/oauth2/code/kakao?state=forged&code=" + code).statusCode()).isEqualTo(400);
    }

    @Test
    void forgedSocialIdTokensAreRejected() {
        assertRejected(claims -> claims.issuer("https://evil.example"));
        assertRejected(claims -> claims.audience("other-app"));
        assertRejected(claims -> claims.expirationTime(Date.from(Instant.now().minusSeconds(3600))));
        assertRejected(claims -> claims.claim("nonce", "replayed"));

        Person person = person(null);
        String social = location(browser.get(authorizeUrl("google")));
        String code = SOCIAL.approve("google", person, query(social).get("nonce"), claims -> claims, FakeSocial.newKey());
        assertThat(location(browser.get(callbackUrl("google", social, code)))).contains("error=server_error");
    }

    private void assertRejected(UnaryOperator<JWTClaimsSet.Builder> change) {
        String social = location(browser.get(authorizeUrl("kakao")));
        String code = SOCIAL.approve("kakao", person(null), query(social).get("nonce"), change, SOCIAL.key);
        assertThat(location(browser.get(callbackUrl("kakao", social, code)))).contains("error=server_error");
    }

    @Test
    void authorizeDoesNotRedirectToUnknownPlaces() {
        assertThat(browser.get(authorizeUrl("kakao").replace("client_id=web", "client_id=other")).statusCode()).isEqualTo(400);
        assertThat(browser.get(authorizeUrl("kakao").replace("web.test", "evil.test")).statusCode()).isEqualTo(400);
    }

    @ParameterizedTest
    @ValueSource(strings = {"scope", "nonce", "code_challenge", "code_challenge_method", "provider"})
    void authorizeTellsWebAboutMissingParameters(String parameter) {
        String url = authorizeUrl("kakao").replaceAll("&" + parameter + "=[^&]*", "");
        assertThat(location(browser.get(url))).startsWith(CALLBACK + "?error=invalid_request").contains("state=" + STATE);
    }

    @Test
    void unknownProviderIsRejected() {
        assertThat(location(browser.get(authorizeUrl("facebook")))).startsWith(CALLBACK + "?error=invalid_request");
    }

    @Test
    void codeWorksOnceAndOnlyWithItsVerifier() throws Exception {
        Person person = person(null);
        signUp("kakao", person);
        String code = code(location(comeBack("kakao", person, location(browser.get(authorizeUrl("kakao"))))));

        Map<String, String> wrong = codeForm(code);
        wrong.put("code_verifier", "w".repeat(43));
        assertInvalidGrant(token(wrong));

        JsonNode tokens = exchange(code);
        assertInvalidGrant(token(codeForm(code)));
        assertInvalidGrant(refresh(tokens));
    }

    @Test
    void usedRefreshTokenEndsTheWholeLogin() throws Exception {
        JsonNode first = signUp("kakao", person(null));
        JsonNode second = json(refresh(first));
        assertThat(second.get("refresh_token")).isNotEqualTo(first.get("refresh_token"));
        assertThat(subject(second)).isEqualTo(subject(first));

        assertInvalidGrant(refresh(first));
        assertInvalidGrant(refresh(second));
    }

    @Test
    void onlyOneOfConcurrentRefreshesSucceeds() throws Exception {
        JsonNode tokens = signUp("kakao", person(null));
        try (var threads = Executors.newFixedThreadPool(8)) {
            List<Future<HttpResponse<String>>> results = threads.invokeAll(
                    java.util.Collections.nCopies(8, () -> refresh(tokens)));
            int succeeded = 0;
            for (Future<HttpResponse<String>> result : results) {
                succeeded += result.get().statusCode() == 200 ? 1 : 0;
            }
            assertThat(succeeded).isEqualTo(1);
        }
    }

    @Test
    void logoutRevokesTheRefreshTokenAndReturnsHome() throws Exception {
        JsonNode tokens = json(refresh(signUp("kakao", person(null))));
        Map<String, String> form = Map.of(
                "token", tokens.get("refresh_token").asString(), "token_type_hint", "refresh_token");
        assertThat(asWeb("/oauth2/revoke", form).statusCode()).isEqualTo(200);
        assertThat(asWeb("/oauth2/revoke", Map.of("token", "unknown")).statusCode()).isEqualTo(200);
        assertInvalidGrant(refresh(tokens));

        String logout = "/connect/logout?id_token_hint=" + tokens.get("id_token").asString() + "&post_logout_redirect_uri=";
        assertThat(location(browser.get(logout + encode(HOME)))).isEqualTo(HOME);
        assertThat(browser.get(logout + encode("http://evil.test/")).statusCode()).isEqualTo(400);
        assertThat(browser.get(logout.replaceFirst("hint=[^&]*", "hint=forged") + encode(HOME)).statusCode()).isEqualTo(400);
    }

    @Test
    void servicesGetInternalTokensThatAreNotUsers() throws Exception {
        Map<String, String> form = Map.of("grant_type", "client_credentials", "scope", "internal");
        JsonNode tokens = json(browser.postAs("analysis", "analysis-secret", "/oauth2/token", form));
        assertThat(tokens.has("refresh_token")).isFalse();
        JWTClaimsSet claims = verify(tokens.get("access_token").asString());
        assertThat(claims.getSubject()).isEqualTo("analysis");
        assertThat(claims.getStringListClaim("scope")).containsExactly("internal");
        assertThat(browser.getWithToken("/api/v1/account", tokens.get("access_token").asString()).statusCode()).isEqualTo(401);

        assertThat(browser.postAs("insight", "any", "/oauth2/token", form).statusCode()).as("비밀값을 정하지 않은 서비스").isEqualTo(401);
        assertThat(error(asWeb("/oauth2/token", form))).isEqualTo("unauthorized_client");
    }

    @Test
    void tokenEndpointNeedsTheClientSecret() {
        assertThat(error(browser.postAs("web", "wrong", "/oauth2/token", codeForm("any")))).isEqualTo("invalid_client");
        assertThat(error(browser.post("/oauth2/token", Map.of("grant_type", "refresh_token", "refresh_token", "any")))).isEqualTo("invalid_client");
    }

    @Test
    void accountNeedsAValidUserToken() throws Exception {
        JsonNode tokens = signUp("kakao", person(null));
        String access = tokens.get("access_token").asString();
        assertThat(browser.get("/api/v1/account").statusCode()).isEqualTo(401);
        assertThat(browser.getWithToken("/api/v1/account", access.substring(0, access.length() - 8) + "AAAAAAAA").statusCode())
                .isEqualTo(401);
        assertThat(browser.getWithToken("/api/v1/account", tokens.get("id_token").asString()).statusCode())
                .as("대상이 다른 토큰").isEqualTo(401);

        jdbc.update("delete from accounts where id = ?", UUID.fromString(subject(tokens)));
        assertThat(browser.getWithToken("/api/v1/account", access).statusCode()).as("지워진 계정").isEqualTo(401);
    }

    @Test
    void withdrawalEndsEveryLoginAndErasesOtherServicesTwice() throws Exception {
        Person person = person("leaving@example.com");
        JsonNode phone = signUp("kakao", person);
        String again = location(comeBack("kakao", person, location(browser.get(authorizeUrl("kakao")))));
        JsonNode laptop = exchange(code(again));
        JsonNode other = signUp("kakao", person(null));
        String access = phone.get("access_token").asString();
        UUID userId = UUID.fromString(subject(phone));

        assertThat(browser.deleteWithToken("/api/v1/account", access).statusCode()).isEqualTo(204);
        assertThat(accountsOf(person)).isZero();
        assertThat(logins(phone)).isZero();
        assertInvalidGrant(refresh(phone));
        assertInvalidGrant(refresh(laptop));
        assertThat(browser.deleteWithToken("/api/v1/account", access).statusCode()).as("이미 탈퇴함").isEqualTo(401);
        assertThat(refresh(other).statusCode()).as("다른 사람은 그대로다").isEqualTo(200);

        due(userId, "0 minutes");
        eraser.run();
        assertThat(ANALYSIS.erased).contains(userId);
        assertThat(waiting(userId)).as("이미 준 토큰이 끝난 뒤 한 번 더 지운다").isEqualTo(1);
        ANALYSIS.erased.clear();
        due(userId, "13 minutes");
        eraser.run();
        assertThat(ANALYSIS.erased).contains(userId);
        assertThat(waiting(userId)).isZero();

        // 다시 가입하면 새 계정이다.
        assertThat(subject(signUp("kakao", person))).isNotEqualTo(userId.toString());
    }

    @Test
    void withdrawalWaitsForAnalysis() throws Exception {
        JsonNode tokens = signUp("kakao", person(null));
        UUID userId = UUID.fromString(subject(tokens));
        ANALYSIS.down = true;
        try {
            assertThat(browser.deleteWithToken("/api/v1/account", tokens.get("access_token").asString()).statusCode())
                    .isEqualTo(204);
            due(userId, "13 minutes");
            eraser.run();
            assertThat(waiting(userId)).isEqualTo(1);
        } finally {
            ANALYSIS.down = false;
        }
        due(userId, "13 minutes");
        eraser.run();
        assertThat(ANALYSIS.erased).contains(userId);
        assertThat(waiting(userId)).isZero();
    }

    @Test
    void codeOfAWithdrawnPersonGivesNoToken() throws Exception {
        Person person = person(null);
        JsonNode tokens = signUp("kakao", person);
        String code = code(location(comeBack("kakao", person, location(browser.get(authorizeUrl("kakao"))))));
        jdbc.update("delete from accounts where id = ?", UUID.fromString(subject(tokens)));
        assertInvalidGrant(token(codeForm(code)));
        assertInvalidGrant(refresh(tokens));
    }

    @Test
    void suspendedPersonIsOutUntilAnAdminLetsThemBackIn() throws Exception {
        Person person = person("Noisy@example.com");
        JsonNode tokens = signUp("kakao", person);
        String access = tokens.get("access_token").asString();
        String suspension = "/api/v1/admin/accounts/" + subject(tokens) + "/suspension";
        String admin = adminToken();

        assertThat(browser.putWithToken(suspension, admin).statusCode()).isEqualTo(204);
        assertInvalidGrant(refresh(tokens));
        assertThat(browser.getWithToken("/api/v1/account", access).statusCode()).isEqualTo(401);
        assertThat(browser.deleteWithToken("/api/v1/account", access).statusCode()).isEqualTo(401);
        assertThat(accountsOf(person)).isEqualTo(1);
        assertThat(location(comeBack("kakao", person, location(browser.get(authorizeUrl("kakao"))))))
                .isEqualTo(CALLBACK + "?error=account_suspended&state=" + STATE);

        JsonNode found = json(browser.getWithToken("/api/v1/admin/accounts?q=noisy@EXAMPLE", admin)).get("items");
        assertThat(found).hasSize(1);
        assertThat(found.get(0).get("suspended_at").isNull()).isFalse();
        assertThat(found.get(0).get("last_seen_at").isNull()).isFalse();

        assertThat(browser.deleteWithToken(suspension, admin).statusCode()).isEqualTo(204);
        assertThat(location(comeBack("kakao", person, location(browser.get(authorizeUrl("kakao"))))))
                .startsWith(ISSUER + "/oauth2/authorize?");
    }

    @Test
    void onlyAdminsManageAccountsAndAdminsAreNotSuspended() throws Exception {
        JsonNode user = signUp("kakao", person(null));
        String access = user.get("access_token").asString();
        assertThat(verify(access).getClaims()).doesNotContainKey("admin");
        String target = "/api/v1/admin/accounts/" + subject(user) + "/suspension";
        assertThat(browser.getWithToken("/api/v1/admin/accounts", access).statusCode()).isEqualTo(403);
        assertThat(browser.putWithToken(target, access).statusCode()).isEqualTo(403);
        assertThat(browser.deleteWithToken(target, access).statusCode()).isEqualTo(403);
        assertThat(browser.get("/api/v1/admin/accounts").statusCode()).isEqualTo(401);

        String admin = adminToken();
        assertThat(json(browser.getWithToken("/api/v1/account", admin)).get("admin").asBoolean()).isTrue();
        String self = "/api/v1/admin/accounts/" + SignedJWT.parse(admin).getJWTClaimsSet().getSubject() + "/suspension";
        assertThat(browser.putWithToken(self, admin).statusCode()).isEqualTo(409);
        String nobody = "/api/v1/admin/accounts/" + UUID.randomUUID() + "/suspension";
        assertThat(browser.putWithToken(nobody, admin).statusCode()).isEqualTo(404);
        assertThat(browser.deleteWithToken(nobody, admin).statusCode()).isEqualTo(404);
        assertThat(json(browser.getWithToken("/api/v1/admin/accounts?q=" + subject(user), admin)).get("items")).hasSize(1);
    }

    /** 관리자로 정한 뒤 새로 받은 토큰부터 관리자다. */
    private String adminToken() throws Exception {
        JsonNode tokens = signUp("google", person(null));
        jdbc.update("update accounts set admin = true where id = ?", UUID.fromString(subject(tokens)));
        return json(refresh(tokens)).get("access_token").asString();
    }

    private void due(UUID userId, String ago) {
        jdbc.update("update withdrawals set next_attempt_at = now(), requested_at = now() - ?::interval where user_id = ?",
                ago, userId);
    }

    private int waiting(UUID userId) {
        return jdbc.queryForObject("select count(*) from withdrawals where user_id = ?", Integer.class, userId);
    }

    @Test
    void discoveryPointsAtTheIssuer() {
        JsonNode discovery = json(browser.get("/.well-known/openid-configuration"));
        assertThat(discovery.get("issuer").asString()).isEqualTo(ISSUER);
        assertThat(discovery.get("token_endpoint").asString()).isEqualTo(ISSUER + "/oauth2/token");
    }

    @Test
    void cleanupRemovesOnlyFinishedLogins() throws Exception {
        JsonNode old = signUp("kakao", person(null));
        JsonNode live = json(refresh(signUp("kakao", person(null))));
        json(refresh(old));
        jdbc.update("""
                update oauth2_authorization
                set authorization_code_expires_at = now() - interval '2 days',
                    access_token_expires_at = now() - interval '2 days',
                    refresh_token_expires_at = now() - interval '2 days'
                where principal_name = ?
                """, subject(old));
        cleanup.run();
        assertThat(logins(old)).isZero();
        assertThat(logins(live)).isEqualTo(1);
        assertThat(refresh(live).statusCode()).isEqualTo(200);
    }

    private int logins(JsonNode tokens) throws Exception {
        return jdbc.queryForObject(
                "select count(*) from oauth2_authorization where principal_name = ?", Integer.class, subject(tokens));
    }

    private static Person person(String email) {
        return new Person("person-" + UUID.randomUUID(), email);
    }

    private int accountsOf(Person person) {
        return jdbc.queryForObject("select count(*) from accounts where provider_user_id = ?", Integer.class, person.id());
    }

    private static String authorizeUrl(String provider) {
        return "/oauth2/authorize?response_type=code&client_id=web&redirect_uri=" + encode(CALLBACK)
                + "&scope=openid&state=" + STATE + "&nonce=" + NONCE + "&code_challenge=" + challenge()
                + "&code_challenge_method=S256&provider=" + provider;
    }

    private static String challenge() {
        try {
            return Base64.getUrlEncoder().withoutPadding().encodeToString(
                    MessageDigest.getInstance("SHA-256").digest(VERIFIER.getBytes(StandardCharsets.US_ASCII)));
        } catch (java.security.NoSuchAlgorithmException exception) {
            throw new IllegalStateException(exception);
        }
    }

    private static String encode(String value) {
        return java.net.URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    private HttpResponse<String> comeBack(String provider, Person person, String social) {
        return browser.get(callbackUrl(provider, social, SOCIAL.approve(provider, person, query(social).get("nonce"))));
    }

    private static String callbackUrl(String provider, String social, String code) {
        return "/login/oauth2/code/" + provider + "?state=" + encode(query(social).get("state")) + "&code=" + code;
    }

    private Map<String, String> signupForm() {
        String page = browser.get("/signup").body();
        return new HashMap<>(Map.of(
                "terms_agreed", "true", "privacy_agreed", "true", "over_14", "true",
                "terms_version", hidden(page, "terms_version"), "csrf_token", hidden(page, "csrf_token")));
    }

    private static String hidden(String page, String name) {
        Matcher matcher = Pattern.compile("name=\"" + name + "\"\\s+value=\"([^\"]+)\"").matcher(page);
        assertThat(matcher.find()).as(page).isTrue();
        return matcher.group(1);
    }

    private String submitSignup() {
        return location(browser.post("/signup", signupForm()));
    }

    private String code(String authorize) {
        String callback = location(browser.get(authorize));
        assertThat(callback).startsWith(CALLBACK + "?");
        assertThat(query(callback)).containsEntry("state", STATE);
        return query(callback).get("code");
    }

    private JsonNode signUp(String provider, Person person) {
        assertThat(location(comeBack(provider, person, location(browser.get(authorizeUrl(provider)))))).isEqualTo("/signup");
        return exchange(code(submitSignup()));
    }

    private static Map<String, String> codeForm(String code) {
        return new HashMap<>(Map.of(
                "grant_type", "authorization_code", "code", code, "redirect_uri", CALLBACK, "code_verifier", VERIFIER));
    }

    private JsonNode exchange(String code) {
        HttpResponse<String> response = token(codeForm(code));
        assertThat(response.statusCode()).as(response.body()).isEqualTo(200);
        return json(response);
    }

    private HttpResponse<String> refresh(JsonNode tokens) {
        return token(Map.of("grant_type", "refresh_token", "refresh_token", tokens.get("refresh_token").asString()));
    }

    private HttpResponse<String> token(Map<String, String> form) {
        return asWeb("/oauth2/token", form);
    }

    private HttpResponse<String> asWeb(String path, Map<String, String> form) {
        return new Browser(port).postAs("web", "web-secret", path, form);
    }

    private static void assertInvalidGrant(HttpResponse<String> response) {
        assertThat(response.statusCode()).as(response.body()).isEqualTo(400);
        assertThat(error(response)).isEqualTo("invalid_grant");
    }

    private static String error(HttpResponse<String> response) {
        return json(response).get("error").asString();
    }

    private static JsonNode json(HttpResponse<String> response) {
        return JsonMapper.shared().readTree(response.body());
    }

    private static String subject(JsonNode tokens) throws Exception {
        return SignedJWT.parse(tokens.get("access_token").asString()).getJWTClaimsSet().getSubject();
    }

    /** 다른 서비스가 하듯 공개키만으로 서명을 확인한다. */
    private JWTClaimsSet verify(String token) throws Exception {
        SignedJWT jwt = SignedJWT.parse(token);
        JWKSet keys = JWKSet.parse(browser.get("/oauth2/jwks").body());
        assertThat(keys.containsNonPublicKeys()).isFalse();
        var key = keys.getKeyByKeyId(jwt.getHeader().getKeyID()).toRSAKey();
        assertThat(jwt.verify(new RSASSAVerifier(key))).isTrue();
        return jwt.getJWTClaimsSet();
    }
}

package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

/** 공지와 관리자 API. */
class NoticeTest extends ServiceTest {
    private String admin;

    @BeforeEach
    void start() {
        jdbc.update("delete from notices");
        admin = SERVICES.adminToken(UUID.randomUUID());
    }

    @Test
    void onlyOneBannerIsUpAndInfoCanBeClosed() {
        String first = create("INFO", "첫 공지", true);
        assertThat(banner()).isEqualTo("첫 공지");
        assertThat(send("PUT", "/api/v1/notices/" + first + "/dismissal", null).status()).isEqualTo(204);
        assertThat(send("PUT", "/api/v1/notices/" + first + "/dismissal", null).status()).isEqualTo(204);
        assertThat(banner()).isNull();
        assertThat(sendAs(UUID.randomUUID(), "GET", "/api/v1/notices/banner", null).body().has("notice"))
                .as("다른 사람에게는 뜬다").isTrue();

        String second = create("CAUTION", "점검", true);
        send("PUT", "/api/v1/notices/" + second + "/dismissal", null);
        assertThat(banner()).as("주의는 닫을 수 없다").isEqualTo("점검");
        assertThat(jdbc.queryForList("select title from notices where banner", String.class)).containsExactly("점검");

        Reply fixed = sendAs(admin, "PUT", "/api/v1/admin/notices/" + second, draft("CAUTION", "점검 끝", false));
        assertThat(fixed.body().get("title").asString()).isEqualTo("점검 끝");
        assertThat(banner()).isNull();
        assertThat(send("GET", "/api/v1/notices", null).body().get("items")).hasSize(2);

        assertThat(sendAs(admin, "DELETE", "/api/v1/admin/notices/" + first, null).status()).isEqualTo(204);
        assertThat(send("GET", "/api/v1/notices", null).body().get("items")).hasSize(1);
    }

    @Test
    void wrongDraftsAreRejected() {
        for (Object wrong : List.of(
                draft("INFO", " ", false), draft("INFO", "가".repeat(101), false), draft("LOUD", "제목", false), Map.of())) {
            assertThat(sendAs(admin, "POST", "/api/v1/admin/notices", wrong).status()).as("%s", wrong).isEqualTo(400);
        }
        assertThat(sendAs(admin, "PUT", "/api/v1/admin/notices/" + UUID.randomUUID(), draft("INFO", "제목", true)).status())
                .isEqualTo(404);
    }

    @Test
    void usersAndServicesCannotUseAdminPaths() {
        String notice = create("INFO", "그대로", false);
        for (String token : List.of(SERVICES.userToken(userId), SERVICES.serviceToken("auth"))) {
            assertThat(sendAs(token, "POST", "/api/v1/admin/notices", draft("INFO", "몰래", true)).status()).isEqualTo(403);
            assertThat(sendAs(token, "PUT", "/api/v1/admin/notices/" + notice, draft("INFO", "몰래", true)).status())
                    .isEqualTo(403);
            assertThat(sendAs(token, "DELETE", "/api/v1/admin/notices/" + notice, null).status()).isEqualTo(403);
            assertThat(sendAs(token, "GET", "/api/v1/admin/card-counts?user_ids=" + userId, null).status()).isEqualTo(403);
        }
        assertThat(jdbc.queryForList("select title from notices", String.class)).containsExactly("그대로");
    }

    @Test
    void cardsAreCountedPerUser() {
        saved("KEYWORDS", CHIPS, null);
        saved("STOCKS", null, NVDA);
        UUID empty = UUID.randomUUID();
        Reply counts = sendAs(admin, "GET", "/api/v1/admin/card-counts?user_ids=" + userId + "&user_ids=" + empty, null);
        assertThat(counts.body().get("items")).hasSize(1);
        assertThat(counts.body().get("items").get(0).get("cards").asInt()).isEqualTo(2);
    }

    private String create(String level, String title, boolean banner) {
        Reply reply = sendAs(admin, "POST", "/api/v1/admin/notices", draft(level, title, banner));
        assertThat(reply.status()).as("%s", reply).isEqualTo(201);
        return reply.body().get("notice_id").asString();
    }

    private static Map<String, Object> draft(String level, String title, boolean banner) {
        return Map.of("level", level, "title", title, "body", "내용\n둘째 줄", "banner", banner);
    }

    private String banner() {
        var notice = send("GET", "/api/v1/notices/banner", null).body().get("notice");
        return notice == null ? null : notice.get("title").asString();
    }
}

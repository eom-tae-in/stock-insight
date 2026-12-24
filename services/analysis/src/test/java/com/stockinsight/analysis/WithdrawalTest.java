package com.stockinsight.analysis;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.Test;

/** 탈퇴한 사람의 데이터 지우기. */
class WithdrawalTest extends ServiceTest {
    @Test
    void everythingOfThePersonIsErased() {
        UUID other = UUID.randomUUID();
        String card = saved("KEYWORDS", CHIPS, NVDA);
        saveAs(other, "KEYWORDS", CHIPS, NVDA);
        send("POST", "/api/v1/collection-requests", Map.of("series_key", GOOGLE, "purpose", "SAVE"));
        send("PUT", "/api/v1/evidence-default", Map.of("return_basis", "EXCESS"));
        UUID notice = jdbc.queryForObject(
                "insert into notices (level, title, body) values ('INFO', '공지', '내용') returning id", UUID.class);
        send("PUT", "/api/v1/notices/" + notice + "/dismissal", null);
        send("PUT", "/api/v1/weekly-mail", Map.of("address", "person@example.com"));
        assertThat(rows(userId)).allSatisfy((table, count) -> assertThat(count).as(table).isPositive());

        assertThat(erase(SERVICES.serviceToken("auth"), userId).status()).isEqualTo(204);
        assertThat(rows(userId)).allSatisfy((table, count) -> assertThat(count).as(table).isZero());
        assertThat(rows(other).get("cards")).isEqualTo(1);
        assertThat(events(card)).containsExactly(
                CHIPS + " ACTIVE 1", NVDA + " ACTIVE 1", CHIPS + " INACTIVE 2", NVDA + " INACTIVE 2");
        assertThat(erase(SERVICES.serviceToken("auth"), userId).status()).as("다시 불러도 된다").isEqualTo(204);
    }

    @Test
    void onlyAuthMayErase() {
        saved("KEYWORDS", CHIPS, null);
        assertThat(erase(SERVICES.serviceToken("insight"), userId).status()).isEqualTo(403);
        assertThat(erase(SERVICES.userToken(userId), userId).status()).isEqualTo(403);
        assertThat(rows(userId).get("cards")).isEqualTo(1);
    }

    private Reply erase(String token, UUID user) {
        return sendAs(token, "DELETE", "/api/v1/internal/users/" + user, null);
    }

    /** 사용자 번호가 있는 모든 표. 새 표를 만들면 저절로 들어온다. */
    private Map<String, Integer> rows(UUID user) {
        List<String> tables = jdbc.queryForList("""
                select table_name from information_schema.columns
                where table_schema = 'public' and column_name = 'user_id' order by table_name
                """, String.class);
        Map<String, Integer> rows = new java.util.TreeMap<>();
        for (String table : tables) {
            rows.put(table, jdbc.queryForObject(
                    "select count(*) from " + table + " where user_id = ?", Integer.class, user));
        }
        return rows;
    }
}

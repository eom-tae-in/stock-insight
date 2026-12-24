package com.stockinsight.analysis;

import java.util.List;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** 관리자의 사용자 목록에 보일 카드 수. 무엇을 저장했는지는 주지 않는다. */
@RestController
class CardCountController {
    record Item(UUID userId, long cards) {}

    record CardCounts(List<Item> items) {}

    private final JdbcTemplate jdbc;

    CardCountController(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    /** 카드가 없는 사람은 빠진다. */
    @GetMapping("/api/v1/admin/card-counts")
    CardCounts count(@RequestParam("user_ids") List<UUID> userIds) {
        if (userIds.isEmpty() || userIds.size() > 50) {
            throw ProblemException.invalid("user_ids는 1개에서 50개까지다");
        }
        return new CardCounts(jdbc.query(
                "select user_id, count(*) as cards from cards where user_id = any(?) group by user_id",
                (row, number) -> new Item(row.getObject("user_id", UUID.class), row.getLong("cards")),
                (Object) userIds.toArray(UUID[]::new)));
    }
}

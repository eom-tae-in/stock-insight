package com.stockinsight.analysis;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** 공지. 읽는 것은 모두가, 쓰는 것은 관리자만 한다. */
@RestController
class NoticeController {
    private static final int LIMIT = 100;

    enum Level {
        INFO,
        CAUTION
    }

    record Notice(UUID noticeId, Level level, String title, String body, boolean banner, Instant publishedAt) {}

    record Notices(List<Notice> items) {}

    /** 띄울 것이 없으면 비어 있다. */
    @JsonInclude(JsonInclude.Include.NON_NULL)
    record Banner(Notice notice) {}

    record Draft(Level level, String title, String body, boolean banner) {
        Draft {
            title = title == null ? "" : title.strip();
            body = body == null ? "" : body.strip();
            if (level == null || title.isEmpty() || title.length() > 100 || body.isEmpty() || body.length() > 5000) {
                throw ProblemException.invalid("level은 INFO나 CAUTION, title은 100자, body는 5000자까지다");
            }
        }
    }

    private final JdbcTemplate jdbc;

    NoticeController(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @GetMapping("/api/v1/notices")
    Notices list() {
        return new Notices(jdbc.query(
                "select * from notices order by published_at desc, id limit " + LIMIT, NoticeController::read));
    }

    /** 지금 띄울 배너. 이 사람이 닫은 안내는 빼고, 주의는 늘 준다. */
    @GetMapping("/api/v1/notices/banner")
    Banner banner(@AuthenticationPrincipal Jwt token) {
        return new Banner(jdbc.query("""
                        select n.* from notices n
                        where n.banner and (n.level = 'CAUTION' or not exists (
                            select 1 from notice_dismissals d where d.notice_id = n.id and d.user_id = ?))
                        """, NoticeController::read, Users.id(token)).stream()
                .findFirst()
                .orElse(null));
    }

    @PutMapping("/api/v1/notices/{id}/dismissal")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void dismiss(@AuthenticationPrincipal Jwt token, @PathVariable UUID id) {
        // 그 사이 지워진 공지를 닫아도 원하는 결과라서 성공이다.
        jdbc.update("""
                insert into notice_dismissals (user_id, notice_id) select ?, id from notices where id = ?
                on conflict do nothing
                """, Users.id(token), id);
    }

    @PostMapping("/api/v1/admin/notices")
    @ResponseStatus(HttpStatus.CREATED)
    @Transactional
    public Notice create(@RequestBody Draft draft) {
        takeDownBanner(draft);
        return jdbc.queryForObject(
                "insert into notices (level, title, body, banner) values (?, ?, ?, ?) returning *",
                NoticeController::read, draft.level().name(), draft.title(), draft.body(), draft.banner());
    }

    @PutMapping("/api/v1/admin/notices/{id}")
    @Transactional
    public Notice update(@PathVariable UUID id, @RequestBody Draft draft) {
        takeDownBanner(draft);
        return jdbc.query("""
                        update notices set level = ?, title = ?, body = ?, banner = ?, updated_at = now()
                        where id = ? returning *
                        """, NoticeController::read,
                        draft.level().name(), draft.title(), draft.body(), draft.banner(), id).stream()
                .findFirst()
                .orElseThrow(ProblemException::noticeNotFound);
    }

    @DeleteMapping("/api/v1/admin/notices/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void delete(@PathVariable UUID id) {
        jdbc.update("delete from notices where id = ?", id);
    }

    private void takeDownBanner(Draft draft) {
        if (draft.banner()) {
            // 두 관리자가 함께 띄워도 하나만 남게 한 번에 하나씩 한다.
            jdbc.execute("lock table notices in share row exclusive mode");
            jdbc.update("update notices set banner = false where banner");
        }
    }

    private static Notice read(ResultSet row, int number) throws SQLException {
        return new Notice(
                row.getObject("id", UUID.class),
                Level.valueOf(row.getString("level")),
                row.getString("title"),
                row.getString("body"),
                row.getBoolean("banner"),
                row.getTimestamp("published_at").toInstant());
    }
}

package com.stockinsight.analysis;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.util.Set;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** 근거 보기를 처음 열 때의 조건. 카드의 판정에는 영향이 없다. */
@RestController
@RequestMapping("/api/v1/evidence-default")
class EvidenceDefaultController {
    private static final Set<Integer> MONTHS = Set.of(6, 12, 24, 60);

    enum ReturnBasis {
        EXCESS,
        ABSOLUTE
    }

    /** analysisMonths가 null이면 카드의 판정과 같은 기간이다. */
    @JsonInclude(JsonInclude.Include.NON_NULL)
    record EvidenceDefault(Integer analysisMonths, ReturnBasis returnBasis) {}

    /** 정한 적이 없으면 비어 있다. */
    @JsonInclude(JsonInclude.Include.NON_NULL)
    record Saved(EvidenceDefault evidenceDefault) {}

    private final JdbcTemplate jdbc;

    EvidenceDefaultController(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @GetMapping
    Saved get(@AuthenticationPrincipal Jwt token) {
        return new Saved(jdbc.query(
                        "select analysis_months, return_basis from evidence_defaults where user_id = ?",
                        (row, number) -> new EvidenceDefault(
                                row.getObject("analysis_months", Integer.class),
                                ReturnBasis.valueOf(row.getString("return_basis"))),
                        Users.id(token)).stream()
                .findFirst()
                .orElse(null));
    }

    @PutMapping
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void set(@AuthenticationPrincipal Jwt token, @RequestBody EvidenceDefault wanted) {
        UUID userId = Users.id(token);
        if (wanted.returnBasis() == null
                || (wanted.analysisMonths() != null && !MONTHS.contains(wanted.analysisMonths()))) {
            throw ProblemException.invalid("analysis_months는 6, 12, 24, 60이고 return_basis는 EXCESS나 ABSOLUTE다");
        }
        jdbc.update("""
                insert into evidence_defaults (user_id, analysis_months, return_basis) values (?, ?, ?)
                on conflict (user_id) do update
                set analysis_months = excluded.analysis_months, return_basis = excluded.return_basis
                """, userId, wanted.analysisMonths(), wanted.returnBasis().name());
    }

    @DeleteMapping
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void clear(@AuthenticationPrincipal Jwt token) {
        jdbc.update("delete from evidence_defaults where user_id = ?", Users.id(token));
    }
}

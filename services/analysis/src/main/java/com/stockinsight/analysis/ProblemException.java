package com.stockinsight.analysis;

import java.time.Duration;
import java.util.UUID;
import org.springframework.http.HttpStatus;

/** 약속서에 적힌 오류로 답하게 한다. */
final class ProblemException extends RuntimeException {
    private static final long serialVersionUID = 1L;

    private final transient Problem problem;
    private final Duration retryAfter;

    private ProblemException(Problem problem, Duration retryAfter, Throwable cause) {
        super(problem.code() + (problem.detail() == null ? "" : ": " + problem.detail()), cause);
        this.problem = problem;
        this.retryAfter = retryAfter;
    }

    private static ProblemException of(HttpStatus status, String code, String detail) {
        return new ProblemException(Problem.of(status, code, detail, null, null), null, null);
    }

    static ProblemException invalid(String detail) {
        return of(HttpStatus.BAD_REQUEST, "INVALID_REQUEST", detail);
    }

    static ProblemException unauthenticated() {
        return of(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED", null);
    }

    static ProblemException cardNotFound() {
        return of(HttpStatus.NOT_FOUND, "CARD_NOT_FOUND", null);
    }

    static ProblemException noticeNotFound() {
        return of(HttpStatus.NOT_FOUND, "NOTICE_NOT_FOUND", null);
    }

    static ProblemException seriesNotFound(String key) {
        return of(HttpStatus.NOT_FOUND, "SERIES_NOT_FOUND", key);
    }

    static ProblemException cardAlreadyExists(UUID cardId) {
        return new ProblemException(
                Problem.of(HttpStatus.CONFLICT, "CARD_ALREADY_EXISTS", null, cardId, null), null, null);
    }

    static ProblemException conflict(String code) {
        return of(HttpStatus.CONFLICT, code, null);
    }

    static ProblemException dailyLimitExceeded(DailyQuota quota, Duration untilReset) {
        return new ProblemException(
                Problem.of(HttpStatus.TOO_MANY_REQUESTS, "DAILY_LIMIT_EXCEEDED", null, null, quota), untilReset, null);
    }

    static ProblemException upstreamUnavailable(Duration retryAfter, Throwable cause) {
        return new ProblemException(
                Problem.of(HttpStatus.SERVICE_UNAVAILABLE, "UPSTREAM_UNAVAILABLE"), retryAfter, cause);
    }

    Problem problem() {
        return problem;
    }

    /** 모르면 null이다. */
    Duration retryAfter() {
        return retryAfter;
    }
}

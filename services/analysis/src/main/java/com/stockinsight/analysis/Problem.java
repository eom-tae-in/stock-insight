package com.stockinsight.analysis;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.util.UUID;
import org.springframework.http.HttpStatus;

/** 약속서의 오류 모양(RFC 9457에 code를 더한 것). */
@JsonInclude(JsonInclude.Include.NON_NULL)
record Problem(String type, String title, int status, String code, String detail, UUID cardId, DailyQuota quota) {
    static Problem of(HttpStatus status, String code) {
        return of(status, code, null, null, null);
    }

    static Problem of(HttpStatus status, String code, String detail, UUID cardId, DailyQuota quota) {
        return new Problem("about:blank", status.getReasonPhrase(), status.value(), code, detail, cardId, quota);
    }
}

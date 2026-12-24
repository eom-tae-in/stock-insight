package com.stockinsight.auth;

import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;

/** 약속서의 오류 모양(RFC 9457에 code를 더한 것). */
record Problem(String type, String title, int status, String code) {
    static ResponseEntity<Problem> response(HttpStatus status, String code) {
        return ResponseEntity.status(status)
                .contentType(MediaType.APPLICATION_PROBLEM_JSON)
                .cacheControl(CacheControl.noStore())
                .body(new Problem("about:blank", status.getReasonPhrase(), status.value(), code));
    }
}

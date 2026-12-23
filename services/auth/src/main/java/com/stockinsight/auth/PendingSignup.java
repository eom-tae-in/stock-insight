package com.stockinsight.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpSession;
import java.io.Serializable;

/** 소셜 로그인은 마쳤지만 아직 동의하지 않은 사람. 동의하기 전에는 DB에 아무것도 남기지 않는다. */
record PendingSignup(SocialIdentity identity) implements Serializable {
    private static final String ATTRIBUTE = PendingSignup.class.getName();

    void save(HttpSession session) {
        session.setAttribute(ATTRIBUTE, this);
    }

    static PendingSignup current(HttpServletRequest request) {
        HttpSession session = request.getSession(false);
        return session == null ? null : (PendingSignup) session.getAttribute(ATTRIBUTE);
    }

    static void clear(HttpSession session) {
        session.removeAttribute(ATTRIBUTE);
    }
}

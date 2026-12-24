package com.stockinsight.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.util.UUID;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Controller;
import org.springframework.ui.Model;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestParam;

/** 처음 온 사람에게 동의를 받는다. 셋 다 동의한 다음에만 계정을 만든다. */
@Controller
class SignupController {
    private final AccountService accounts;
    private final BrowserLogin login;
    private final AuthProperties properties;

    SignupController(AccountService accounts, BrowserLogin login, AuthProperties properties) {
        this.accounts = accounts;
        this.login = login;
        this.properties = properties;
    }

    @GetMapping("/signup")
    Object page(HttpServletRequest request, Model model) {
        if (PendingSignup.current(request) == null || LoginFlow.current(request) == null) {
            return Problem.response(HttpStatus.BAD_REQUEST, "SIGNUP_NOT_PENDING");
        }
        model.addAttribute("terms", properties.terms());
        return "signup";
    }

    @PostMapping("/signup")
    Object submit(
            @RequestParam(name = "terms_agreed", required = false) String termsAgreed,
            @RequestParam(name = "privacy_agreed", required = false) String privacyAgreed,
            @RequestParam(name = "over_14", required = false) String over14,
            @RequestParam(name = "terms_version", required = false) String termsVersion,
            HttpServletRequest request,
            HttpServletResponse response) {
        PendingSignup pending = PendingSignup.current(request);
        LoginFlow flow = LoginFlow.current(request);
        if (pending == null || flow == null) {
            return Problem.response(HttpStatus.BAD_REQUEST, "SIGNUP_NOT_PENDING");
        }
        boolean agreed = "true".equals(termsAgreed) && "true".equals(privacyAgreed) && "true".equals(over14);
        // 화면을 띄운 사이 약관이 바뀌었으면 새 약관을 다시 보여 주고 동의를 받아야 한다.
        if (!agreed || !properties.terms().version().equals(termsVersion)) {
            return Problem.response(HttpStatus.BAD_REQUEST, "INVALID_REQUEST");
        }
        UUID userId = accounts.signUp(pending.identity(), termsVersion);
        PendingSignup.clear(request.getSession());
        login.signIn(userId, request, response);
        return ResponseEntity.status(HttpStatus.FOUND)
                .header(HttpHeaders.LOCATION, flow.authorizeUrl(properties))
                .build();
    }
}

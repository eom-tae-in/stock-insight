package com.stockinsight.analysis;

import jakarta.servlet.RequestDispatcher;
import jakarta.servlet.http.HttpServletRequest;
import java.time.Duration;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.authentication.AuthenticationServiceException;
import org.springframework.security.core.AuthenticationException;
import org.springframework.web.ErrorResponse;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;

/** 모든 오류를 약속서의 모양으로 바꾼다. 자세한 원인은 로그에만 남긴다. */
@RestControllerAdvice
class ProblemHandler {
    private static final Logger log = LoggerFactory.getLogger(ProblemHandler.class);

    @ExceptionHandler
    ResponseEntity<Problem> known(ProblemException exception) {
        if (exception.getCause() != null) {
            log.warn("다른 서비스를 쓰지 못했다", exception.getCause());
        }
        return response(exception.problem(), exception.retryAfter());
    }

    @ExceptionHandler({HttpMessageNotReadableException.class, MethodArgumentTypeMismatchException.class})
    ResponseEntity<Problem> unreadable(Exception exception) {
        return response(Problem.of(HttpStatus.BAD_REQUEST, "INVALID_REQUEST"), null);
    }

    @ExceptionHandler
    ResponseEntity<Problem> other(Exception exception) throws Exception {
        if (exception instanceof AccessDeniedException || exception instanceof AuthenticationException) {
            throw exception; // Spring Security가 답한다
        }
        if (exception instanceof ErrorResponse error && error.getStatusCode().is4xxClientError()) {
            return response(
                    Problem.of(HttpStatus.valueOf(error.getStatusCode().value()), "INVALID_REQUEST"), null);
        }
        log.error("요청을 처리하지 못했다", exception);
        return response(Problem.of(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR"), null);
    }

    static ResponseEntity<Problem> response(Problem problem, Duration retryAfter) {
        ResponseEntity.BodyBuilder response =
                ResponseEntity.status(problem.status()).contentType(MediaType.APPLICATION_PROBLEM_JSON);
        if (retryAfter != null) {
            response.header(HttpHeaders.RETRY_AFTER, Long.toString(retryAfter.toSeconds() + 1));
        }
        return response.body(problem);
    }

    /** 컨트롤러에 닿기 전에 난 오류. */
    @RestController
    static class BeforeController implements ErrorController {
        @RequestMapping("/error")
        ResponseEntity<Problem> error(HttpServletRequest request) {
            if (request.getAttribute(RequestDispatcher.ERROR_EXCEPTION) instanceof AuthenticationServiceException) {
                // auth의 서명 열쇠를 받지 못한 것이다. 401로 답하면 멀쩡한 로그인이 끊긴다.
                return response(
                        Problem.of(HttpStatus.SERVICE_UNAVAILABLE, "UPSTREAM_UNAVAILABLE"), Duration.ofSeconds(1));
            }
            HttpStatus status = request.getAttribute(RequestDispatcher.ERROR_STATUS_CODE) instanceof Integer code
                    ? HttpStatus.valueOf(code)
                    : HttpStatus.NOT_FOUND;
            return response(
                    Problem.of(status, status.is5xxServerError() ? "INTERNAL_ERROR" : "INVALID_REQUEST"), null);
        }
    }
}

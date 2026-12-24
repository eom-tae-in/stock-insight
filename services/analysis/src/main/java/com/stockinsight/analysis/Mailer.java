package com.stockinsight.analysis;

import jakarta.mail.Message;
import jakarta.mail.internet.InternetAddress;
import jakarta.mail.internet.MimeMessage;
import java.nio.charset.StandardCharsets;
import java.time.LocalDate;
import java.util.Map;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.mail.MailAuthenticationException;
import org.springframework.mail.MailException;
import org.springframework.mail.MailSendException;
import org.springframework.mail.javamail.JavaMailSender;
import org.springframework.mail.javamail.MimeMessageHelper;
import org.springframework.stereotype.Component;

/** SMTP로 메일을 보낸다. 메일 업체의 하루 한도를 넘기지 않는다. */
@Component
class Mailer {
    /** html과 text는 같은 내용이다. headers는 메일에 더 넣을 머리글이다. */
    record Mail(String subject, String text, String html, Map<String, String> headers) {}

    enum Result {
        SENT,
        /** 오늘의 한도를 다 썼다. 보내지 않았다. */
        LIMIT_REACHED,
        /** 메일 서버를 쓸 수 없다. 보내지 않은 것이 분명하다. */
        UNAVAILABLE,
        /** 이 메일을 거절당했거나, 보냈는지 알 수 없다. */
        FAILED
    }

    private final JavaMailSender smtp;
    private final JdbcTemplate jdbc;
    private final DailyUsage days;
    private final AnalysisProperties.Mail properties;

    Mailer(JavaMailSender smtp, JdbcTemplate jdbc, DailyUsage days, AnalysisProperties properties) {
        this.smtp = smtp;
        this.jdbc = jdbc;
        this.days = days;
        this.properties = properties.mail();
    }

    Result send(String address, Mail mail) {
        return send(address, mail, 0);
    }

    /** 확인 메일은 하루 한도의 일부만 쓴다. 누가 많이 보내도 주간 요약이 갈 자리는 남는다. */
    Result sendConfirmation(String address, Mail mail) {
        return send(address, mail, 1);
    }

    private Result send(String address, Mail mail, int confirmations) {
        LocalDate today = days.today();
        if (jdbc.update("""
                insert into mail_counts as c (day, sent, confirmations) values (?, 1, ?)
                on conflict (day) do update set sent = c.sent + 1, confirmations = c.confirmations + excluded.confirmations
                where c.sent < ? and (excluded.confirmations = 0 or c.confirmations < ?)
                """, today, confirmations, properties.dailyLimit(), properties.dailyConfirmations()) == 0) {
            return Result.LIMIT_REACHED;
        }
        try {
            smtp.send(message -> write(message, address, mail));
            return Result.SENT;
        } catch (MailException exception) {
            if (!neverSent(exception)) {
                return Result.FAILED;
            }
            jdbc.update("update mail_counts set sent = sent - 1, confirmations = confirmations - ? where day = ?",
                    confirmations, today);
            return Result.UNAVAILABLE;
        }
    }

    /** 연결이나 로그인에서 실패하면 원인이 붙고, 메일을 넘기다 실패하면 메일마다 따로 적힌다. */
    private static boolean neverSent(MailException exception) {
        return exception instanceof MailAuthenticationException
                || (exception instanceof MailSendException && exception.getCause() != null);
    }

    private void write(MimeMessage message, String address, Mail mail) throws Exception {
        MimeMessageHelper helper = new MimeMessageHelper(message, true, StandardCharsets.UTF_8.name());
        helper.setFrom(properties.from(), "StockInsight");
        message.setRecipient(Message.RecipientType.TO, new InternetAddress(address, true));
        helper.setSubject(mail.subject());
        helper.setText(mail.text(), mail.html());
        for (Map.Entry<String, String> header : mail.headers().entrySet()) {
            message.setHeader(header.getKey(), header.getValue());
        }
    }
}

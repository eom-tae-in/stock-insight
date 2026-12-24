package com.stockinsight.analysis;

import java.time.LocalDate;
import java.time.format.DateTimeFormatter;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.stereotype.Component;
import org.springframework.web.util.HtmlUtils;

/** 메일의 글과 모양. 메일 앱은 style 태그와 그림을 자주 빼므로 모양을 태그마다 적고 그림은 쓰지 않는다. */
@Component
class MailTemplates {
    private static final DateTimeFormatter DAY = DateTimeFormatter.ofPattern("M.d");
    private static final String NOT_A_FORECAST = "지난 기간의 기록이며 예측이 아니에요.";

    private static final String PAGE = """
            <!doctype html>
            <html lang="ko"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
            <title>%s</title></head>
            <body style="margin:0;background:#ffffff">
            <div style="max-width:480px;margin:0 auto;padding:24px 20px;color:#16181d;\
            font-family:-apple-system,BlinkMacSystemFont,'Apple SD Gothic Neo','Malgun Gothic',sans-serif">
            <p style="margin:0 0 20px;font-size:15px;font-weight:700;color:#6b3ee8">StockInsight</p>
            <h1 style="margin:0 0 12px;font-size:20px;line-height:28px">%s</h1>
            %s
            <a href="%s" style="display:block;margin:20px 0;padding:13px;border-radius:8px;background:#6b3ee8;\
            color:#ffffff;font-size:14px;font-weight:600;text-align:center;text-decoration:none">%s</a>
            %s
            </div></body></html>
            """;
    private static final String CARD = """
            <div style="margin:12px 0;padding:14px 16px;border:1px solid #e4e5e9;border-radius:10px">
            <span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:12px;font-weight:600;%s">%s</span>
            <p style="margin:8px 0 4px;font-size:15px;font-weight:600">%s</p>
            <p style="margin:0;font-size:13px;line-height:20px;color:#5a5f6b">%s</p>
            </div>
            """;

    private final String web;

    MailTemplates(AnalysisProperties properties) {
        this.web = properties.mail().webUrl().toString().replaceAll("/$", "");
    }

    Mailer.Mail confirmation(String token) {
        String title = "주간 요약 메일을 받을까요?";
        String link = web + "/mail/confirm?token=" + token;
        String body = "달라진 카드가 있는 주의 월요일 저녁에 이 주소로 요약을 보내 드려요. 아래 버튼을 누르면 켜져요.";
        String ignore = "24시간 안에 눌러 주세요. 요청한 적이 없으면 이 메일을 무시해 주세요. 아무것도 보내지 않아요.";
        return new Mailer.Mail(
                "[StockInsight] " + title,
                String.join("\n\n", title, body, "켜기: " + link, ignore),
                PAGE.formatted(title, title, paragraph(body), link, "메일 받기", small(ignore)),
                Map.of());
    }

    Mailer.Mail summary(List<WeeklyChanges.Change> changes, LocalDate week, String token) {
        String title = "이번 주에 달라진 카드 " + changes.size() + "개";
        String period = DAY.format(week) + " ~ " + DAY.format(week.plusDays(6)) + " 주 기준";
        String note = NOT_A_FORECAST + " " + sources(changes);
        String stop = web + "/mail/unsubscribe?token=" + token;

        StringBuilder text = new StringBuilder(title + "\n" + period + "\n");
        StringBuilder html = new StringBuilder(small(period));
        for (WeeklyChanges.Change change : changes) {
            String name = (change.stock() == null ? "" : change.stock().name() + " × ") + change.keyword().label();
            text.append("\n[%s] %s\n%s\n".formatted(tag(change.kind()), name, change.text()));
            html.append(CARD.formatted(
                    color(change.kind()), tag(change.kind()), escape(name), escape(change.text())));
        }
        text.append("\n카드 보러 가기: %s/\n\n%s\n메일 그만 받기: %s\n".formatted(web, note, stop));
        String end = small(note)
                + "<p style=\"margin:16px 0 0;font-size:12px\"><a href=\"%s\" style=\"color:#5a5f6b\">메일 그만 받기</a></p>"
                        .formatted(stop);
        return new Mailer.Mail(
                "[StockInsight] " + title,
                text.toString(),
                PAGE.formatted(title, title, html, web + "/", "카드 보러 가기", end),
                Map.of(
                        // 메일 앱의 "수신 거부" 버튼(RFC 8058). 로그인하지 않아도 바로 꺼진다.
                        "List-Unsubscribe", "<" + web + "/api/mail/unsubscribe?token=" + token + ">",
                        "List-Unsubscribe-Post", "List-Unsubscribe=One-Click"));
    }

    private static String escape(String text) {
        return HtmlUtils.htmlEscape(text, "UTF-8");
    }

    private static String paragraph(String text) {
        return "<p style=\"margin:0;font-size:14px;line-height:22px\">" + text + "</p>";
    }

    private static String small(String text) {
        return "<p style=\"margin:0;font-size:12px;line-height:18px;color:#5a5f6b\">" + text + "</p>";
    }

    private static String tag(WeeklyChanges.Kind kind) {
        return switch (kind) {
            case DIVERGENCE -> "관심↑ 주가↓";
            case SURGE -> "관심 급등";
            case SLOWDOWN -> "관심 둔화";
        };
    }

    private static String color(WeeklyChanges.Kind kind) {
        return switch (kind) {
            case DIVERGENCE -> "background:#fff1cc;color:#7a4b00";
            case SURGE -> "background:#efe9ff;color:#5a2fd4";
            case SLOWDOWN -> "background:#eeeff2;color:#4a4f5a";
        };
    }

    /** 메일에 값을 적은 시계열의 출처만 적는다. */
    private static String sources(List<WeeklyChanges.Change> changes) {
        Set<String> sources = new LinkedHashSet<>();
        for (WeeklyChanges.Change change : changes) {
            sources.add(change.keyword().seriesKey().startsWith("naver|") ? "관심도 네이버 데이터랩" : "관심도 Google Trends");
        }
        for (WeeklyChanges.Change change : changes) {
            if (change.gap() != null) {
                sources.add(change.stock().seriesKey().startsWith("KR|") ? "주가 금융위원회" : "주가 Yahoo Finance");
            }
        }
        return String.join(" · ", sources);
    }
}

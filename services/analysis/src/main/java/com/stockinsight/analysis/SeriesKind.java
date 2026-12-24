package com.stockinsight.analysis;

/** 시계열 키의 첫 '|' 앞에 적힌 종류. 키에서 읽어도 되는 것은 이것뿐이다. */
enum SeriesKind {
    KR("KR"),
    US("US"),
    INDEX("INDEX"),
    NAVER("naver"),
    GOOGLE("google");

    private static final int MAX_KEY_LENGTH = 300;

    private final String prefix;

    SeriesKind(String prefix) {
        this.prefix = prefix;
    }

    /** 모양이 틀리거나 모르는 종류면 400이다. */
    static SeriesKind of(String key) {
        if (key != null && key.codePointCount(0, key.length()) <= MAX_KEY_LENGTH && key.indexOf('\0') < 0) {
            for (SeriesKind kind : values()) {
                if (key.startsWith(kind.prefix + "|")) {
                    return kind;
                }
            }
        }
        throw ProblemException.invalid("시계열 키가 잘못됐다");
    }

    boolean isStock() {
        return this == KR || this == US;
    }

    boolean isInterest() {
        return this == NAVER || this == GOOGLE;
    }
}

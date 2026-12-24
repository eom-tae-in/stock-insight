package com.stockinsight.analysis;

import java.time.DateTimeException;
import java.time.Instant;
import java.util.UUID;

/** 앞 쪽의 마지막 카드. 그 카드를 지워도 다음 쪽을 이어서 볼 수 있다. */
record CardCursor(Instant createdAt, UUID id) {
    private static final CardCursor FIRST = new CardCursor(Instant.parse("9999-01-01T00:00:00Z"), new UUID(0, 0));

    static CardCursor of(Card card) {
        return new CardCursor(card.createdAt(), card.id());
    }

    static CardCursor parse(String text) {
        if (text == null) {
            return FIRST;
        }
        String[] parts = text.split("_", 2);
        try {
            CardCursor cursor = new CardCursor(Instant.parse(parts[0]), UUID.fromString(parts[1]));
            if (cursor.createdAt.isAfter(Instant.EPOCH) && cursor.createdAt.isBefore(FIRST.createdAt)) {
                return cursor;
            }
        } catch (DateTimeException | IllegalArgumentException | ArrayIndexOutOfBoundsException exception) {
            // 아래에서 400으로 답한다
        }
        throw ProblemException.invalid("cursor가 잘못됐다");
    }

    @Override
    public String toString() {
        return createdAt + "_" + id;
    }
}

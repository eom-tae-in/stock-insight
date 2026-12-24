package com.stockinsight.analysis;

import java.time.Clock;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.UUID;
import java.util.function.Consumer;
import org.springframework.data.domain.Limit;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/** 카드와 구독 이벤트를 한 트랜잭션에 저장한다. */
@Service
class CardStore {
    private final CardRepository cards;
    private final SavedLimits limits;
    private final Outbox outbox;
    private final Clock clock;

    CardStore(CardRepository cards, SavedLimits limits, Outbox outbox, Clock clock) {
        this.cards = cards;
        this.limits = limits;
        this.outbox = outbox;
        this.clock = clock;
    }

    @Transactional(readOnly = true)
    Card find(UUID userId, UUID cardId) {
        return cards.findByIdAndUserId(cardId, userId).orElseThrow(ProblemException::cardNotFound);
    }

    @Transactional(readOnly = true)
    List<Card> findBefore(UUID userId, Collection collection, CardCursor cursor, int limit) {
        return cards.findBefore(userId, collection, cursor.createdAt(), cursor.id(), Limit.of(limit));
    }

    @Transactional
    Card create(UUID userId, Collection collection, Card.Keyword keyword, Card.Stock stock) {
        cards.lock(userId);
        // DB가 기억하는 자리까지만 쓴다. 더 있으면 저장한 값과 다음 쪽의 기준이 어긋난다.
        Instant now = clock.instant().truncatedTo(ChronoUnit.MICROS);
        Card card = new Card(userId, collection, keyword, stock, now);
        rejectSame(
                userId,
                collection,
                keyword == null ? null : keyword.seriesKey(),
                stock == null ? null : stock.seriesKey());
        limits.check(userId, card.seriesKeys());
        cards.save(card);
        announce(card, card.seriesKeys(), true);
        return card;
    }

    @Transactional
    Card attach(UUID userId, UUID cardId, Card.Keyword keyword) {
        return attach(userId, cardId, keyword.seriesKey(), card -> card.attach(keyword));
    }

    @Transactional
    Card attach(UUID userId, UUID cardId, Card.Stock stock) {
        return attach(userId, cardId, stock.seriesKey(), card -> card.attach(stock));
    }

    private Card attach(UUID userId, UUID cardId, String counterpart, Consumer<Card> change) {
        cards.lock(userId);
        Card card = find(userId, cardId);
        requireSingle(card);
        // 카드를 바꾸기 전에 본다. 바꾼 뒤에 조회하면 그 카드가 먼저 저장된다.
        rejectSame(
                userId,
                card.collection(),
                card.keyword() == null ? counterpart : card.keyword().seriesKey(),
                card.stock() == null ? counterpart : card.stock().seriesKey());
        limits.check(userId, List.of(counterpart));
        change.accept(card);
        announce(card, List.of(counterpart), true);
        return card;
    }

    static void requireSingle(Card card) {
        if (card.keyword() != null && card.stock() != null) {
            throw ProblemException.conflict("COUNTERPART_ALREADY_SET");
        }
    }

    @Transactional
    void delete(UUID userId, UUID cardId) {
        cards.lock(userId);
        Card card = find(userId, cardId);
        cards.delete(card);
        announce(card, card.seriesKeys(), false);
    }

    /** 탈퇴한 사용자의 카드를 모두 지운다. */
    @Transactional
    void deleteAll(UUID userId) {
        cards.lock(userId);
        List<Card> all = cards.findByUserId(userId);
        cards.deleteAll(all);
        all.forEach(card -> announce(card, card.seriesKeys(), false));
    }

    private void rejectSame(UUID userId, Collection collection, String interestKey, String stockKey) {
        cards.findSame(userId, collection.name(), interestKey, stockKey).ifPresent(same -> {
            throw ProblemException.cardAlreadyExists(same);
        });
    }

    private void announce(Card card, List<String> keys, boolean active) {
        long version = active ? card.version() : card.version() + 1;
        for (String key : keys) {
            outbox.add(new Outbox.SubscriptionChanged(card.id(), key, active ? "ACTIVE" : "INACTIVE", version));
        }
    }
}

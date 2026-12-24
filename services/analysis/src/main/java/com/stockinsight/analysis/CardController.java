package com.stockinsight.analysis;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** 내 키워드와 내 종목. */
@RestController
@RequestMapping("/api/v1/cards")
class CardController {
    private static final int MAX_LABEL_LENGTH = 100;

    record NewCard(Collection collection, String interestSeriesKey, String stockSeriesKey, String keywordLabel) {}

    record Counterpart(String counterpartSeriesKey, String keywordLabel) {}

    record KeywordView(String seriesKey, String label, String provider) {}

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record CardView(UUID cardId, Collection collection, KeywordView keyword, Card.Stock stock, Instant createdAt) {
        static CardView of(Card card) {
            Card.Keyword keyword = card.keyword();
            return new CardView(
                    card.id(),
                    card.collection(),
                    keyword == null
                            ? null
                            : new KeywordView(
                                    keyword.seriesKey(),
                                    keyword.label(),
                                    SeriesKind.of(keyword.seriesKey()).name()),
                    card.stock(),
                    card.createdAt());
        }
    }

    record CardPage(List<CardView> items, String nextCursor) {}

    private final CardStore cards;
    private final MarketData marketData;
    private final TrendData trendData;

    CardController(CardStore cards, MarketData marketData, TrendData trendData) {
        this.cards = cards;
        this.marketData = marketData;
        this.trendData = trendData;
    }

    @GetMapping
    CardPage list(
            @AuthenticationPrincipal Jwt token,
            @RequestParam Collection collection,
            @RequestParam(required = false) String cursor,
            @RequestParam(defaultValue = "200") int limit) {
        if (limit < 1 || limit > 500) {
            throw ProblemException.invalid("limit은 1에서 500까지다");
        }
        List<Card> found = cards.findBefore(Users.id(token), collection, CardCursor.parse(cursor), limit + 1);
        List<Card> page = found.subList(0, Math.min(limit, found.size()));
        return new CardPage(
                page.stream().map(CardView::of).toList(),
                found.size() > limit ? CardCursor.of(page.getLast()).toString() : null);
    }

    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    CardView create(@AuthenticationPrincipal Jwt token, @RequestBody NewCard card) {
        UUID userId = Users.id(token);
        String interestKey = card.interestSeriesKey();
        String stockKey = card.stockSeriesKey();
        if (card.collection() == null || (card.collection() == Collection.KEYWORDS ? interestKey : stockKey) == null) {
            throw ProblemException.invalid("보관함과 그 보관함의 주인공 키가 있어야 한다");
        }
        // 다른 서비스를 부르기 전에 요청의 모양을 모두 본다.
        requireLabelOnlyWithKeyword(interestKey, card.keywordLabel());
        String label = interestKey == null ? null : label(interestKey, card.keywordLabel());
        if (stockKey != null) {
            requireStock(stockKey);
        }
        Card.Keyword keyword = interestKey == null ? null : keyword(interestKey, label);
        Card.Stock stock = stockKey == null ? null : stock(stockKey);
        return CardView.of(cards.create(userId, card.collection(), keyword, stock));
    }

    @GetMapping("/{cardId}")
    CardView get(@AuthenticationPrincipal Jwt token, @PathVariable String cardId) {
        return CardView.of(cards.find(Users.id(token), cardId(cardId)));
    }

    @PatchMapping("/{cardId}")
    CardView attach(
            @AuthenticationPrincipal Jwt token, @PathVariable String cardId, @RequestBody Counterpart counterpart) {
        UUID userId = Users.id(token);
        Card card = cards.find(userId, cardId(cardId));
        String key = counterpart.counterpartSeriesKey();
        CardStore.requireSingle(card);
        if (card.keyword() == null) {
            return CardView.of(cards.attach(userId, card.id(), keyword(key, label(key, counterpart.keywordLabel()))));
        }
        requireLabelOnlyWithKeyword(null, counterpart.keywordLabel());
        requireStock(key);
        return CardView.of(cards.attach(userId, card.id(), stock(key)));
    }

    @DeleteMapping("/{cardId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void delete(@AuthenticationPrincipal Jwt token, @PathVariable String cardId) {
        cards.delete(Users.id(token), cardId(cardId));
    }

    private Card.Keyword keyword(String key, String label) {
        trendData.isStarted(key); // 없는 키면 404다
        return new Card.Keyword(key, label);
    }

    private Card.Stock stock(String key) {
        MarketData.Stock stock = marketData.stock(key);
        return new Card.Stock(key, stock.name(), stock.ticker(), stock.market());
    }

    private static String label(String key, String label) {
        String stripped = label == null ? "" : label.strip();
        if (!SeriesKind.of(key).isInterest()
                || stripped.isEmpty()
                || stripped.codePointCount(0, stripped.length()) > MAX_LABEL_LENGTH
                || stripped.indexOf('\0') >= 0) {
            throw ProblemException.invalid("관심도 키와 100자까지의 keyword_label을 함께 보내야 한다");
        }
        return stripped;
    }

    private static void requireLabelOnlyWithKeyword(String interestKey, String label) {
        if (interestKey == null && label != null) {
            throw ProblemException.invalid("keyword_label은 관심도 키와 함께 보낸다");
        }
    }

    private static void requireStock(String key) {
        if (!SeriesKind.of(key).isStock()) {
            throw ProblemException.invalid("카드에는 종목만 넣을 수 있다");
        }
    }

    /** 번호의 모양이 틀려도 없는 카드다. */
    private static UUID cardId(String text) {
        try {
            return UUID.fromString(text);
        } catch (IllegalArgumentException exception) {
            throw ProblemException.cardNotFound();
        }
    }
}

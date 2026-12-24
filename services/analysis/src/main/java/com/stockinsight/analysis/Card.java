package com.stockinsight.analysis;

import jakarta.persistence.Column;
import jakarta.persistence.Embeddable;
import jakarta.persistence.Embedded;
import jakarta.persistence.Entity;
import jakarta.persistence.EnumType;
import jakarta.persistence.Enumerated;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import java.util.stream.Stream;
import org.hibernate.annotations.UuidGenerator;

@Entity
@Table(name = "cards")
class Card {
    @Embeddable
    record Keyword(@Column(name = "interest_key") String seriesKey, @Column(name = "keyword_label") String label) {}

    /** 이름은 저장할 때 market-data가 준 것이다. */
    @Embeddable
    record Stock(
            @Column(name = "stock_key") String seriesKey,
            @Column(name = "stock_name") String name,
            @Column(name = "stock_ticker") String ticker,
            @Column(name = "stock_market") String market) {}

    @Id
    @UuidGenerator(style = UuidGenerator.Style.VERSION_7)
    private UUID id;

    private UUID userId;

    @Enumerated(EnumType.STRING)
    private Collection collection;

    @Embedded
    private Keyword keyword;

    @Embedded
    private Stock stock;

    /** 구독 이벤트의 버전. 카드가 바뀔 때마다 는다. */
    private long version;

    private Instant createdAt;

    protected Card() {}

    Card(UUID userId, Collection collection, Keyword keyword, Stock stock, Instant createdAt) {
        this.userId = userId;
        this.collection = collection;
        this.keyword = keyword;
        this.stock = stock;
        this.version = 1;
        this.createdAt = createdAt;
    }

    UUID id() {
        return id;
    }

    Collection collection() {
        return collection;
    }

    /** 없으면 null이다. */
    Keyword keyword() {
        return keyword;
    }

    /** 없으면 null이다. */
    Stock stock() {
        return stock;
    }

    long version() {
        return version;
    }

    Instant createdAt() {
        return createdAt;
    }

    List<String> seriesKeys() {
        return Stream.concat(
                        Stream.ofNullable(keyword).map(Keyword::seriesKey),
                        Stream.ofNullable(stock).map(Stock::seriesKey))
                .toList();
    }

    void attach(Keyword counterpart) {
        keyword = counterpart;
        version++;
    }

    void attach(Stock counterpart) {
        stock = counterpart;
        version++;
    }
}

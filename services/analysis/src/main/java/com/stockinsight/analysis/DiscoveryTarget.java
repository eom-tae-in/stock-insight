package com.stockinsight.analysis;

enum DiscoveryTarget {
    KEYWORD(DailyUsage.Kind.KEYWORD_DISCOVERY),
    KR_STOCK(DailyUsage.Kind.KR_STOCK_DISCOVERY),
    US_STOCK(DailyUsage.Kind.US_STOCK_DISCOVERY);

    private final DailyUsage.Kind usage;

    DiscoveryTarget(DailyUsage.Kind usage) {
        this.usage = usage;
    }

    DailyUsage.Kind usage() {
        return usage;
    }

    /** 종목에서는 키워드만, 키워드에서는 종목만 찾는다. */
    boolean fits(SeriesKind base) {
        return this == KEYWORD ? base.isStock() : base.isInterest();
    }
}

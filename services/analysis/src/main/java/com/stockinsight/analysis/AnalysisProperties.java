package com.stockinsight.analysis;

import java.net.URI;
import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties("analysis")
record AnalysisProperties(Services services, Saved saved, Daily daily) {
    record Services(URI marketData, URI trendData, URI insight, Duration connectTimeout, Duration readTimeout) {}

    record Saved(int krStocks, int usStocks, int naverKeywords, int googleKeywords) {
        int limit(SeriesKind kind) {
            return switch (kind) {
                case KR -> krStocks;
                case US -> usStocks;
                case NAVER -> naverKeywords;
                case GOOGLE -> googleKeywords;
                case INDEX -> 0;
            };
        }
    }

    record Daily(int collections, int keywordDiscoveries, int krStockDiscoveries, int usStockDiscoveries) {
        int limit(DailyUsage.Kind kind) {
            return switch (kind) {
                case COLLECTION -> collections;
                case KEYWORD_DISCOVERY -> keywordDiscoveries;
                case KR_STOCK_DISCOVERY -> krStockDiscoveries;
                case US_STOCK_DISCOVERY -> usStockDiscoveries;
            };
        }
    }
}

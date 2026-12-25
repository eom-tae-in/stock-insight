package com.stockinsight.analysis;

import java.net.URI;
import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties("analysis")
record AnalysisProperties(Services services, Saved saved, Daily daily, Mail mail, Duration popularKeep) {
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

    record Daily(int collections, int keywordDiscoveries, int krStockDiscoveries, int usStockDiscoveries, int confirmationMails) {
        int limit(DailyUsage.Kind kind) {
            return switch (kind) {
                case COLLECTION -> collections;
                case KEYWORD_DISCOVERY -> keywordDiscoveries;
                case KR_STOCK_DISCOVERY -> krStockDiscoveries;
                case US_STOCK_DISCOVERY -> usStockDiscoveries;
                case CONFIRMATION_MAIL -> confirmationMails;
            };
        }
    }

    /**
     * webUrl은 메일에 넣는 링크의 앞부분, dailyLimit은 메일 업체가 하루에 받아 주는 통 수다.
     * dailyConfirmations는 그중 확인 메일에 쓸 수 있는 통 수다.
     */
    record Mail(String from, URI webUrl, int dailyLimit, int dailyConfirmations, int confirmationsPerAddress) {}
}

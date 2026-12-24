package com.stockinsight.analysis;

import java.time.LocalDate;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.function.Predicate;
import java.util.function.Supplier;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

/** 사용자의 횟수를 센 뒤 맡은 서비스에 넘긴다. */
@RestController
@RequestMapping("/api/v1")
class RequestController {
    private static final int MAX_VIEWS = 20;

    enum Purpose {
        /** 저장 전 조회 */
        SAVE,
        /** 함께 보기 */
        COMPARE
    }

    record CollectionRequest(String seriesKey, Purpose purpose) {}

    record CollectionResponse(String seriesKey, boolean charged, DailyQuota quota) {}

    record DiscoveryRequest(String baseSeriesKey, DiscoveryTarget target) {}

    record DiscoveryResponse(UUID discoveryId, boolean charged, DailyQuota quota) {}

    record SeriesViews(List<String> seriesKeys) {}

    record Saved(
            SavedLimits.SaveLimit krStocks,
            SavedLimits.SaveLimit usStocks,
            SavedLimits.SaveLimit naverKeywords,
            SavedLimits.SaveLimit googleKeywords) {}

    record Daily(
            DailyQuota collections,
            DailyQuota keywordDiscoveries,
            DailyQuota krStockDiscoveries,
            DailyQuota usStockDiscoveries) {}

    record Usage(Saved saved, Daily daily) {}

    private final SavedLimits savedLimits;
    private final DailyUsage daily;
    private final Outbox outbox;
    private final MarketData marketData;
    private final TrendData trendData;
    private final Insight insight;

    RequestController(
            SavedLimits savedLimits,
            DailyUsage daily,
            Outbox outbox,
            MarketData marketData,
            TrendData trendData,
            Insight insight) {
        this.savedLimits = savedLimits;
        this.daily = daily;
        this.outbox = outbox;
        this.marketData = marketData;
        this.trendData = trendData;
        this.insight = insight;
    }

    @GetMapping("/usage")
    Usage usage(@AuthenticationPrincipal Jwt token) {
        UUID userId = Users.id(token);
        Map<SeriesKind, SavedLimits.SaveLimit> saved = savedLimits.usage(userId);
        return new Usage(
                new Saved(
                        saved.get(SeriesKind.KR),
                        saved.get(SeriesKind.US),
                        saved.get(SeriesKind.NAVER),
                        saved.get(SeriesKind.GOOGLE)),
                new Daily(
                        daily.quota(userId, DailyUsage.Kind.COLLECTION),
                        daily.quota(userId, DailyUsage.Kind.KEYWORD_DISCOVERY),
                        daily.quota(userId, DailyUsage.Kind.KR_STOCK_DISCOVERY),
                        daily.quota(userId, DailyUsage.Kind.US_STOCK_DISCOVERY)));
    }

    @PostMapping("/collection-requests")
    @ResponseStatus(HttpStatus.ACCEPTED)
    CollectionResponse collect(@AuthenticationPrincipal Jwt token, @RequestBody CollectionRequest request) {
        UUID userId = Users.id(token);
        String key = request.seriesKey();
        SeriesKind kind = SeriesKind.of(key);
        if (request.purpose() == null) {
            throw ProblemException.invalid("purpose는 SAVE나 COMPARE다");
        }
        if (request.purpose() == Purpose.SAVE) {
            if (kind == SeriesKind.INDEX) {
                throw ProblemException.invalid("지수는 저장할 수 없다");
            }
            savedLimits.check(userId, List.of(key));
        }
        boolean charged = kind.isInterest()
                ? collectInterest(userId, key, kind, request.purpose())
                : collectPrices(userId, key, kind);
        return new CollectionResponse(key, charged, daily.quota(userId, DailyUsage.Kind.COLLECTION));
    }

    private boolean collectInterest(UUID userId, String key, SeriesKind kind, Purpose purpose) {
        if (trendData.isStarted(key)) {
            // 찾기의 후보로 뒤에서 기다리던 것이면 이 요청으로 앞당겨진다.
            trendData.startCollection(key);
            return false;
        }
        if (kind == SeriesKind.GOOGLE && purpose == Purpose.COMPARE) {
            throw ProblemException.conflict("OVERSEAS_KEYWORD_NOT_COLLECTED");
        }
        return charge(
                        userId,
                        DailyUsage.Kind.COLLECTION,
                        () -> trendData.startCollection(key),
                        created -> created,
                        Optional::empty)
                .charged();
    }

    private boolean collectPrices(UUID userId, String key, SeriesKind kind) {
        if (kind != SeriesKind.US) {
            marketData.startCollection(key); // 국내 종목과 지수는 늘 전부 받는다. 없는 키면 404다
            return false;
        }
        return charge(
                        userId,
                        DailyUsage.Kind.COLLECTION,
                        () -> marketData.startCollection(key),
                        created -> created,
                        () -> marketData.isStarted(key) ? Optional.of(false) : Optional.empty())
                .charged();
    }

    @PostMapping("/discovery-requests")
    @ResponseStatus(HttpStatus.ACCEPTED)
    DiscoveryResponse discover(@AuthenticationPrincipal Jwt token, @RequestBody DiscoveryRequest request) {
        UUID userId = Users.id(token);
        String key = request.baseSeriesKey();
        DiscoveryTarget target = request.target();
        SeriesKind base = SeriesKind.of(key);
        if (target == null || !target.fits(base)) {
            throw ProblemException.invalid("종목에서는 키워드만, 키워드에서는 종목만 찾는다");
        }
        Charged<Insight.Started> started = charge(
                userId,
                target.usage(),
                () -> insight.start(key, target),
                Insight.Started::created,
                () -> insight.find(key, target).map(id -> new Insight.Started(id, false)));
        return new DiscoveryResponse(
                started.result().discoveryId(), started.charged(), daily.quota(userId, target.usage()));
    }

    /** 누가 봤는지는 남기지 않는다. */
    @PostMapping("/series-views")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void view(@RequestBody SeriesViews views) {
        List<String> keys = views.seriesKeys();
        if (keys == null || keys.isEmpty() || keys.size() > MAX_VIEWS) {
            throw ProblemException.invalid("키는 1개에서 " + MAX_VIEWS + "개까지다");
        }
        keys.forEach(SeriesKind::of);
        outbox.add(new Outbox.SeriesViewed(List.copyOf(new LinkedHashSet<>(keys)), daily.today()));
    }

    private record Charged<T>(T result, boolean charged) {}

    /**
     * 부르기 전에 횟수를 쓰고, 새로 시작하지 않았거나 실패했으면 되돌린다. 먼저 써야 동시에 눌러도 한도를 넘지 않는다.
     * 횟수가 없어도 이미 있는 것(existing)은 준다.
     */
    private <T> Charged<T> charge(
            UUID userId,
            DailyUsage.Kind kind,
            Supplier<T> start,
            Predicate<T> created,
            Supplier<Optional<T>> existing) {
        LocalDate day = daily.today();
        if (!daily.use(userId, day, kind)) {
            return new Charged<>(existing.get().orElseThrow(() -> daily.exceeded(userId, kind)), false);
        }
        boolean charged = false;
        try {
            T result = start.get();
            charged = created.test(result);
            return new Charged<>(result, charged);
        } finally {
            if (!charged) {
                daily.giveBack(userId, day, kind);
            }
        }
    }
}

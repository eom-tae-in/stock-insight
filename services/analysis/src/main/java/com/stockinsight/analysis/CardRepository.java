package com.stockinsight.analysis;

import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.springframework.data.domain.Limit;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;

/** 모든 조회에 사용자 번호가 들어간다. 번호만으로 카드를 찾지 않는다. */
interface CardRepository extends JpaRepository<Card, UUID> {
    Optional<Card> findByIdAndUserId(UUID id, UUID userId);

    List<Card> findByUserId(UUID userId);

    @Query("""
            select c from Card c
            where c.userId = :userId and c.collection = :collection
              and (c.createdAt < :createdAt or (c.createdAt = :createdAt and c.id < :id))
            order by c.createdAt desc, c.id desc
            """)
    List<Card> findBefore(UUID userId, Collection collection, Instant createdAt, UUID id, Limit limit);

    @Query(nativeQuery = true, value = """
            select id from cards
            where user_id = :userId and collection = :collection
              and interest_key is not distinct from cast(:interestKey as text)
              and stock_key is not distinct from cast(:stockKey as text)
            """)
    Optional<UUID> findSame(UUID userId, String collection, String interestKey, String stockKey);

    /** 두 보관함을 합쳐 서로 다른 시계열. */
    @Query(nativeQuery = true, value = """
            select interest_key from cards where user_id = :userId and interest_key is not null
            union
            select stock_key from cards where user_id = :userId and stock_key is not null
            """)
    Set<String> findSeriesKeys(UUID userId);

    /** 한 사용자의 저장을 차례로 처리한다. 동시에 저장해도 한도를 넘거나 같은 카드가 생기지 않는다. */
    @Query(nativeQuery = true, value = """
            select cast(pg_advisory_xact_lock(hashtextextended(cast(:userId as text), 0)) as text)
            """)
    String lock(UUID userId);
}

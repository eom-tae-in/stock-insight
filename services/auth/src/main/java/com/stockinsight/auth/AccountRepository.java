package com.stockinsight.auth;

import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;

interface AccountRepository extends JpaRepository<Account, UUID> {
    Optional<Account> findByProviderAndProviderUserId(String provider, String providerUserId);

    /** 가입 버튼을 두 번 눌러도 계정은 하나다. */
    @Modifying
    @Query(nativeQuery = true, value = """
            insert into accounts (provider, provider_user_id, email, terms_version)
            values (:provider, :userId, :email, :termsVersion)
            on conflict (provider, provider_user_id) do nothing
            """)
    void insertIfAbsent(String provider, String userId, String email, String termsVersion);
}

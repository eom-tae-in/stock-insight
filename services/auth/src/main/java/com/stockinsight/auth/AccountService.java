package com.stockinsight.auth;

import java.util.Optional;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
class AccountService {
    private final AccountRepository accounts;

    AccountService(AccountRepository accounts) {
        this.accounts = accounts;
    }

    /** 가입한 사람이면 사용자 번호를 준다. 공급자에서 바꾼 이메일은 이때 따라간다. */
    @Transactional
    Optional<UUID> signIn(SocialIdentity identity) {
        return accounts.findByProviderAndProviderUserId(identity.provider(), identity.userId()).map(account -> {
            account.updateEmail(identity.email());
            return account.id();
        });
    }

    @Transactional
    UUID signUp(SocialIdentity identity, String termsVersion) {
        accounts.insertIfAbsent(identity.provider(), identity.userId(), identity.email(), termsVersion);
        return accounts.findByProviderAndProviderUserId(identity.provider(), identity.userId())
                .orElseThrow()
                .id();
    }

    @Transactional(readOnly = true)
    Optional<Account> find(UUID id) {
        return accounts.findById(id);
    }
}

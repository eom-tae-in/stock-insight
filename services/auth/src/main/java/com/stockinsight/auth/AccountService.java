package com.stockinsight.auth;

import java.util.Optional;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
class AccountService {
    private final AccountRepository accounts;
    private final JdbcTemplate jdbc;

    AccountService(AccountRepository accounts, JdbcTemplate jdbc) {
        this.accounts = accounts;
        this.jdbc = jdbc;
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

    /** 계정과 모든 로그인을 바로 지우고, 다른 서비스에서 지울 일을 같은 거래에 남긴다. 계정이 없으면 false다. */
    @Transactional
    boolean withdraw(UUID id) {
        if (jdbc.update("delete from accounts where id = ?", id) == 0) {
            return false;
        }
        jdbc.update("delete from oauth2_authorization where principal_name = ?", id.toString());
        jdbc.update("insert into withdrawals (user_id) values (?)", id);
        return true;
    }
}

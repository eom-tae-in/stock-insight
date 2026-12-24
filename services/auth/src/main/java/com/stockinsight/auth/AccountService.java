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

    /** 쓸 수 있는 계정. 지워졌거나 정지된 계정은 없는 것과 같다. */
    @Transactional(readOnly = true)
    Optional<Account> active(UUID id) {
        return accounts.findById(id).filter(account -> !account.suspended());
    }

    /** 토큰을 줄 때마다 적는다. */
    @Transactional
    void seen(UUID id) {
        jdbc.update("update accounts set last_seen_at = now() where id = ?", id);
    }

    enum Suspension {
        DONE,
        NOT_FOUND,
        ADMIN
    }

    /** 정지하고 모든 로그인을 끊는다. 관리자끼리 정지해 아무도 못 들어오는 일이 없게 관리자는 정지하지 않는다. */
    @Transactional
    Suspension suspend(UUID id) {
        if (jdbc.update("update accounts set suspended_at = coalesce(suspended_at, now()) where id = ? and not admin", id) == 0) {
            return accounts.existsById(id) ? Suspension.ADMIN : Suspension.NOT_FOUND;
        }
        endLogins(id);
        return Suspension.DONE;
    }

    @Transactional
    boolean resume(UUID id) {
        return jdbc.update("update accounts set suspended_at = null where id = ?", id) > 0;
    }

    private void endLogins(UUID id) {
        jdbc.update("delete from oauth2_authorization where principal_name = ?", id.toString());
    }

    /** 계정과 모든 로그인을 바로 지우고, 다른 서비스에서 지울 일을 같은 거래에 남긴다. 쓸 수 있는 계정이 아니면 false다. */
    @Transactional
    boolean withdraw(UUID id) {
        if (jdbc.update("delete from accounts where id = ? and suspended_at is null", id) == 0) {
            return false;
        }
        endLogins(id);
        jdbc.update("insert into withdrawals (user_id) values (?)", id);
        return true;
    }
}

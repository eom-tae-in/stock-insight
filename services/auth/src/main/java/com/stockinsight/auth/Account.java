package com.stockinsight.auth;

import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import java.time.Instant;
import java.util.UUID;

@Entity
@Table(name = "accounts")
class Account {
    @Id
    private UUID id;

    private String provider;
    private String providerUserId;
    private String email;
    private String termsVersion;
    private Instant termsAgreedAt;
    private Instant createdAt;
    private boolean admin;
    private Instant suspendedAt;

    protected Account() {}

    UUID id() {
        return id;
    }

    String provider() {
        return provider;
    }

    String email() {
        return email;
    }

    Instant createdAt() {
        return createdAt;
    }

    boolean admin() {
        return admin;
    }

    boolean suspended() {
        return suspendedAt != null;
    }

    void updateEmail(String latest) {
        if (latest != null) {
            email = latest;
        }
    }
}

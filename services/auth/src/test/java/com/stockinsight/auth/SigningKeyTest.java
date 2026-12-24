package com.stockinsight.auth;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.net.URI;
import java.security.KeyPairGenerator;
import java.util.Base64;
import org.junit.jupiter.api.Test;

class SigningKeyTest {
    @Test
    void readsPemWithOrWithoutHeader() throws Exception {
        String body = Base64.getMimeEncoder().encodeToString(privateKey(2048));
        String pem = "-----BEGIN PRIVATE KEY-----\n" + body + "\n-----END PRIVATE KEY-----\n";
        String kid = SigningKey.parse(pem).getKeyID();
        assertThat(SigningKey.parse(body.replaceAll("\\s", "")).getKeyID()).isEqualTo(kid);
        assertThat(SigningKey.parse(pem.replace("\n", "\\n")).getKeyID()).isEqualTo(kid);
    }

    @Test
    void refusesWeakAndMissingKeys() throws Exception {
        String weak = Base64.getEncoder().encodeToString(privateKey(1024));
        assertThatThrownBy(() -> SigningKey.parse(weak)).isInstanceOf(IllegalStateException.class);
        assertThatThrownBy(() -> SigningKey.load(new AuthProperties(
                URI.create(LoginTest.ISSUER), null, "", false, null, null, null, null, null, null)))
                .hasMessageContaining("AUTH_SIGNING_KEY");
    }

    private static byte[] privateKey(int bits) throws Exception {
        KeyPairGenerator generator = KeyPairGenerator.getInstance("RSA");
        generator.initialize(bits);
        return generator.generateKeyPair().getPrivate().getEncoded();
    }
}

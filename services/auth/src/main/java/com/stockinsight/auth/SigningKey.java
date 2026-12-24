package com.stockinsight.auth;

import com.nimbusds.jose.JOSEException;
import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.jwk.KeyUse;
import com.nimbusds.jose.jwk.RSAKey;
import java.security.GeneralSecurityException;
import java.security.KeyFactory;
import java.security.KeyPairGenerator;
import java.security.interfaces.RSAPrivateCrtKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.PKCS8EncodedKeySpec;
import java.security.spec.RSAPublicKeySpec;
import java.util.Base64;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

/** 토큰에 서명하는 열쇠. 비밀 열쇠는 이 서비스만 갖고, 공개 열쇠는 /oauth2/jwks로 나눠 준다. */
final class SigningKey {
    private static final Logger log = LoggerFactory.getLogger(SigningKey.class);

    private SigningKey() {}

    static RSAKey load(AuthProperties properties) throws GeneralSecurityException, JOSEException {
        String pem = properties.signingKey();
        if (pem != null && !pem.isBlank()) {
            return parse(pem);
        }
        if (!properties.allowTemporarySigningKey()) {
            throw new IllegalStateException("AUTH_SIGNING_KEY가 없다");
        }
        log.warn("임시 서명 열쇠를 만들었다. 다시 켜면 이미 준 토큰은 쓸 수 없다");
        KeyPairGenerator generator = KeyPairGenerator.getInstance("RSA");
        generator.initialize(2048);
        return toJwk((RSAPrivateCrtKey) generator.generateKeyPair().getPrivate());
    }

    /** PKCS#8 PEM을 읽는다. 환경 변수에 넣기 쉽게 머리글과 줄바꿈이 없어도 된다. */
    static RSAKey parse(String pem) throws GeneralSecurityException, JOSEException {
        String body = pem.replaceAll("-----[A-Z ]+-----", "").replaceAll("\\s|\\\\n", "");
        PKCS8EncodedKeySpec spec = new PKCS8EncodedKeySpec(Base64.getDecoder().decode(body));
        return toJwk((RSAPrivateCrtKey) KeyFactory.getInstance("RSA").generatePrivate(spec));
    }

    private static RSAKey toJwk(RSAPrivateCrtKey key) throws GeneralSecurityException, JOSEException {
        if (key.getModulus().bitLength() < 2048) {
            throw new IllegalStateException("서명 열쇠는 2048비트 이상이어야 한다");
        }
        RSAPublicKey publicKey = (RSAPublicKey) KeyFactory.getInstance("RSA")
                .generatePublic(new RSAPublicKeySpec(key.getModulus(), key.getPublicExponent()));
        return new RSAKey.Builder(publicKey)
                .privateKey(key)
                .keyUse(KeyUse.SIGNATURE)
                .algorithm(JWSAlgorithm.RS256)
                .keyIDFromThumbprint()
                .build();
    }
}

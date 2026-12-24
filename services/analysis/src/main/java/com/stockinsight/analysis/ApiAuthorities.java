package com.stockinsight.analysis;

import java.util.ArrayList;
import java.util.Collection;
import org.springframework.core.convert.converter.Converter;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.security.oauth2.server.resource.authentication.JwtGrantedAuthoritiesConverter;

/** 토큰의 scope에, 관리자이면 ADMIN을 더한다. */
final class ApiAuthorities implements Converter<Jwt, Collection<GrantedAuthority>> {
    static final String ADMIN = "ADMIN";

    private final JwtGrantedAuthoritiesConverter scopes = new JwtGrantedAuthoritiesConverter();

    @Override
    public Collection<GrantedAuthority> convert(Jwt token) {
        Collection<GrantedAuthority> authorities = new ArrayList<>(scopes.convert(token));
        if (Boolean.TRUE.equals(token.getClaim("admin"))) {
            authorities.add(new SimpleGrantedAuthority(ADMIN));
        }
        return authorities;
    }
}

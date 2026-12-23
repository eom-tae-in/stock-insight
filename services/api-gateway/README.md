# api-gateway

하나뿐인 API 입구다. 토큰을 검증하고 요청 번호(`X-Correlation-Id`)를 붙여 뒤의 서비스로 넘긴다.

**지금 되는 것:** 토큰이 없는 요청을 401로 막고, 밖에서 넣은 사용자 헤더(`X-User-Id` 등)를 지운다. 서비스로 넘기는 경로는 아직 없다. 옛 전환 코드에서 이어 왔고 Eureka를 뺐다. 로그인 연결과 속도 제한은 3-A에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`
- 부르는 대상: `analysis`, `market-data`, `trend-data`, `insight`. 공개키는 `auth`에서 받는다
- 이벤트: 없음

## 실행과 검사

Java 21이 필요하다.

```bash
./gradlew --no-daemon build
OIDC_ISSUER=<발급자 주소> OIDC_JWKS_URI=<공개키 주소> java -jar build/libs/app.jar
```

## 기술

Java 21, Spring Cloud Gateway. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)과 [ADR-0003](../../docs/adr/0003-login.md)에 있다.

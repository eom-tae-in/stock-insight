# api-gateway

하나뿐인 API 입구다. 토큰을 검증하고 뒤의 서비스로 넘긴다.

- 토큰의 서명, 만료, 발급자, 대상을 확인하고 사용자 토큰만 통과시킨다. 실패하면 401이나 403이다.
- `/api/v1/admin/`은 `admin` 표시가 있는 토큰만 통과시킨다. 뒤의 서비스도 다시 확인한다.
- 약속서의 공개 주소를 맡은 서비스로 넘긴다. `/api/v1/internal/`과 적지 않은 주소는 404다.
- 사용자마다 모든 서비스를 합쳐 1분에 120번까지 받고, 넘으면 429다. Redis가 멈추면 제한 없이 통과시킨다.
- 로그인하지 않은 요청(메일의 링크)은 `web`이 `X-Client-Ip`에 적은 IP마다 센다. 그래서 이 서비스를 밖에 열지 않는다([ADR-0036](../../docs/adr/0036-security-review.md)).
- 밖에서 넣은 사용자 헤더(`X-User-Id` 등)를 지운다. 서비스가 멈춰 있으면 503이다.

새 공개 주소를 약속서에 더하면 `application.yml`의 `routes`에도 더한다. 빠뜨리면 검사가 실패한다.

## 다른 서비스와의 관계

- 부르는 곳: `web`
- 부르는 대상: `auth`(내 계정, 사용자 관리), `analysis`, `market-data`, `trend-data`, `insight`. 공개키는 `auth`에서 받는다
- 이벤트: 없음

## 실행과 검사

Java 21이 필요하다.

```bash
./gradlew --no-daemon build             # 컴파일, 토큰과 경로 검사
./gradlew --no-daemon integrationTest   # Redis로 요청 수 제한 확인. Docker 필요
```

| 환경 변수                                                                      | 내용                                                                                            |
| ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------- |
| `OIDC_ISSUER`                                                                  | 토큰의 발급자. `auth`의 `AUTH_ISSUER`와 같아야 한다                                             |
| `OIDC_JWKS_URI`                                                                | 공개키 주소. `auth`의 `/oauth2/jwks`                                                            |
| `REDIS_URL`                                                                    | 요청 수를 세는 Redis                                                                            |
| `AUTH_URL`, `ANALYSIS_URL`, `MARKET_DATA_URL`, `TREND_DATA_URL`, `INSIGHT_URL` | 서비스 주소                                                                                     |
| `REQUESTS_PER_MINUTE`                                                          | 사용자나 IP마다 1분에 받을 요청 수. 기본 120                                                    |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`                                           | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |

## 기술

Java 21, Spring Cloud Gateway. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)과 [ADR-0003](../../docs/adr/0003-login.md)에 있다.

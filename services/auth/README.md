# auth

소셜 로그인, 토큰 발급, 계정을 맡는다. Google, 카카오, 네이버로 로그인한 사람에게 우리 서비스의 토큰을 준다. 원리와 순서는 [로그인 길라잡이](../../docs/LOGIN_GUIDE.md)에 있다.

**지금 되는 것:** 가입 동의, 토큰 발급과 갱신, 로그아웃, 내 계정 API, 탈퇴, 관리자의 사용자 찾기와 정지, 서비스끼리 쓰는 토큰. 가짜 소셜 로그인으로 확인했고 **실제 공급자로는 아직 확인하지 않았다.** 약관 본문은 `web`에 있고 아직 초안이다.

## 다른 서비스와의 관계

- 부르는 곳: 브라우저(로그인 화면), `web`(토큰), `api-gateway`(공개키, 내 계정), 다른 서비스(서비스 토큰)
- 부르는 대상: Google, 카카오, 네이버, `analysis`(탈퇴한 사람의 카드와 설정 지우기)
- 이벤트: 없음

## 실행과 검사

Java 21이 필요하다.

```bash
./gradlew --no-daemon build             # 컴파일, 단위 검사
./gradlew --no-daemon integrationTest   # 가짜 소셜 로그인으로 전체 흐름을 확인. Docker 필요
```

| 환경 변수                                         | 내용                                                                                            |
| ------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `DB_URL`                                          | `jdbc:postgresql://<주소>:<포트>/auth`                                                          |
| `DB_USERNAME`, `DB_PASSWORD`                      | 이 서비스의 DB 계정                                                                             |
| `AUTH_ISSUER`                                     | 브라우저가 이 서비스를 여는 주소. 토큰의 발급자다                                               |
| `AUTH_SIGNING_KEY`                                | 토큰에 서명하는 RSA 비밀 열쇠(PKCS#8 PEM, 2048비트 이상). 줄바꿈이 없어도 된다                  |
| `AUTH_ALLOW_TEMPORARY_SIGNING_KEY`                | `true`면 열쇠가 없을 때 임시로 만든다. 로컬과 검사에서만 쓴다                                   |
| `AUTH_WEB_CLIENT_SECRET`                          | `web`의 비밀값                                                                                  |
| `AUTH_WEB_REDIRECT_URI`, `AUTH_WEB_HOME_URI`      | 로그인 뒤, 로그아웃 뒤 돌아갈 `web`의 주소. 약관 주소도 이것으로 만든다                         |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`        | 공급자의 앱 키. `KAKAO_`, `NAVER_`도 같다                                                       |
| `AUTH_<서비스>_CLIENT_SECRET`                     | 서비스 토큰을 받을 서비스의 비밀값. 없으면 그 서비스는 받지 못한다                              |
| `AUTH_ACCESS_TOKEN_TTL`, `AUTH_REFRESH_TOKEN_TTL` | 토큰의 시간. 기본 10분, 8시간                                                                   |
| `ANALYSIS_URL`                                    | 탈퇴한 사람의 데이터를 지울 `analysis`의 주소                                                   |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`              | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |

서명 열쇠는 `openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048`로 만든다.

- 상태 확인: `/actuator/health/liveness`(살아 있음), `/actuator/health/readiness`(DB까지 준비됨)
- 로그인하는 동안의 세션이 메모리에 있어 한 대만 띄운다([ADR-0026](../../docs/adr/0026-login-details.md)).
- DB 변경 파일은 `src/main/resources/db/migration/`에 둔다. 켜질 때 Flyway가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 관리자 정하기

관리자는 화면에서 정할 수 없다. 운영자가 `auth` DB에서 켠다. 그 사람이 다시 로그인하면 관리자 메뉴가 보인다. 되돌리려면 `false`로 바꾼다.

```sql
update accounts set admin = true where id = '사용자 번호';
```

## 기술

Java 21, Spring Boot, Spring Authorization Server. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/auth/`](../../contracts/auth/)에 있다.

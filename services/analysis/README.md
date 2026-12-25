# analysis

보관함 카드, 사용자별 한도와 하루 횟수, 구독 알림을 맡는다. 카드 저장과 삭제, 한도, 수집 요청, 구독 알림이 된다. 관계 찾기 요청도 `insight`에 넘긴다. 여러 사람이 많이 저장한 것(`PopularController`)과 근거 보기의 기본 조건(`EvidenceDefaultController`)도 준다. 탈퇴한 사람의 데이터는 `UserEraser`가 지운다. 공지와 배너는 `NoticeController`가 맡는다. 주간 요약 메일은 `WeeklyMailController`가 켜고 끄고, `WeeklyMailJob`이 보낸다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `market-data`와 `trend-data`(하루 한 번 구독 비교), `auth`(탈퇴)
- 부르는 대상: `market-data`, `trend-data`, `insight`(키 확인, 횟수를 센 뒤 요청을 넘김, 메일에 넣을 값), 메일 서버(SMTP), `auth`(서명 열쇠, 서비스 토큰), RabbitMQ
- 보내는 이벤트: `subscription.changed`, `series.viewed`

사용자 번호는 어디에도 보내지 않는다.

## 주간 요약 메일이 가는 길

1. 사용자가 주소를 적으면 확인 메일을 보내고, 그 메일의 버튼을 눌러야 켜진다.
2. `WeeklyMailJob`이 월요일 저녁에 지난주 국내 주가가 들어왔는지 보고, 카드마다 관심도와 주가를 받아 `WeeklyChanges`로 달라진 것을 고른다. 홈(`web`)과 같은 규칙이고 같은 정답 데이터로 검사한다.
3. 그 주를 처리했다고 먼저 적고 `Mailer`로 보낸다. 하루 한도를 넘긴 것은 화요일에 보낸다.

규칙과 이유는 [ADR-0033](../../docs/adr/0033-service-operation-details.md)에 있다.

## 카드가 저장되는 길

1. `CardController`가 요청의 모양을 보고, `TrendData`와 `MarketData`로 키가 있는지 확인하고 종목 이름을 받는다.
2. `CardStore`가 그 사용자를 잠그고 같은 카드와 한도(`SavedLimits`)를 확인한 뒤, 카드와 이벤트(`Outbox`)를 한 트랜잭션에 저장한다.
3. `OutboxRelay`가 1초마다 이벤트를 보내고, RabbitMQ가 받았다고 답하면 보냈다고 적는다. 7일 뒤 지운다.
4. `SubscriptionController`가 수집 서비스에 지금의 구독을 알려 준다. 놓친 이벤트는 이것으로 맞춘다.

새 시계열 수집과 관계 찾기는 `RequestController`가 받아 하루 횟수(`DailyUsage`)를 쓰고 넘긴다. 새로 시작하지 않았거나 실패하면 되돌린다. 규칙과 이유는 [ADR-0010](../../docs/adr/0010-limits-and-budgets.md)과 [ADR-0029](../../docs/adr/0029-collection-details.md)에 있다.

## 실행과 검사

Java 21이 필요하다.

```bash
./gradlew --no-daemon build             # 컴파일, 단위 검사
./gradlew --no-daemon integrationTest   # PostgreSQL과 RabbitMQ를 띄우고 확인. Docker 필요
```

| 환경 변수                                                                                                                            | 내용                                                                                            |
| ------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------- |
| `DB_URL`                                                                                                                             | `jdbc:postgresql://<주소>:<포트>/analysis`                                                      |
| `DB_USERNAME`, `DB_PASSWORD`                                                                                                         | 이 서비스의 DB 계정                                                                             |
| `RABBITMQ_URL`                                                                                                                       | `amqp://<계정>:<비밀번호>@<주소>:5672`. 멈춰 있어도 서비스는 뜨고 이벤트는 DB에 쌓인다          |
| `OIDC_ISSUER`, `OIDC_JWKS_URI`                                                                                                       | 토큰을 발급한 곳과 서명 열쇠의 주소                                                             |
| `OIDC_TOKEN_URI`, `OIDC_CLIENT_SECRET`                                                                                               | 다른 서비스를 부를 토큰을 받는 주소와 비밀값                                                    |
| `MARKET_DATA_URL`, `TREND_DATA_URL`, `INSIGHT_URL`                                                                                   | 부르는 서비스의 주소                                                                            |
| `SAVED_KR_STOCKS_LIMIT`, `SAVED_US_STOCKS_LIMIT`, `SAVED_NAVER_KEYWORDS_LIMIT`, `SAVED_GOOGLE_KEYWORDS_LIMIT`                        | 사용자별 저장 한도. 기본은 100, 30, 100, 3                                                      |
| `DAILY_COLLECTIONS_LIMIT`, `DAILY_KEYWORD_DISCOVERIES_LIMIT`, `DAILY_KR_STOCK_DISCOVERIES_LIMIT`, `DAILY_US_STOCK_DISCOVERIES_LIMIT` | 사용자별 하루 횟수. 기본은 10, 3, 10, 1                                                         |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`                                                                           | 메일 서버. 포트의 기본은 587이고, 계정이 비어 있으면 로그인하지 않는다                          |
| `SMTP_STARTTLS`                                                                                                                      | 기본은 `true`이고 암호화하지 못하면 보내지 않는다. 로컬의 가짜 우편함에서만 끈다                |
| `MAIL_FROM`, `WEB_URL`                                                                                                               | 보내는 주소, 메일의 링크가 여는 `web`의 주소                                                    |
| `MAIL_DAILY_LIMIT`                                                                                                                   | 메일 업체가 하루에 받아 주는 통 수. 기본은 300                                                  |
| `MAIL_DAILY_CONFIRMATIONS`                                                                                                           | 그중 확인 메일에 쓸 수 있는 통 수. 기본은 100                                                   |
| `POPULAR_KEEP`                                                                                                                       | "요즘 많이 보는 것"을 다시 세는 간격. 기본은 `5m`                                               |
| `WEEKLY_MAIL_SCHEDULE`                                                                                                               | 보낼 사람을 찾는 때. 기본은 월, 화요일 18~21시에 5분마다                                        |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`                                                                                                 | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |

- 상태 확인: `/actuator/health/liveness`(살아 있음), `/actuator/health/readiness`(DB까지 준비됨)
- DB 변경 파일은 `src/main/resources/db/migration/`에 둔다. 켜질 때 Flyway가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Java 21, Spring Boot, JPA, Spring AMQP. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/analysis/`](../../contracts/analysis/)에 있다.

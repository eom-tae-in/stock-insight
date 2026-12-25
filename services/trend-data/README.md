# trend-data

네이버와 Google 관심도 수집, 관심도 지표, 공급자 한도 관리를 맡는다. 수집과 조회가 되고, 바뀌면 이벤트로 알린다. **공급원의 문서를 따라 만든 예시 응답으로만 검사했고 실제 응답은 아직 받지 못했다.** 구독 이벤트를 받아 저장된 시계열만 갱신한다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`, `insight`
- 부르는 대상: NAVER API HUB, SerpApi, `auth`(서명 열쇠, 서비스 토큰), `analysis`(구독 비교), RabbitMQ
- 받는 이벤트: `subscription.changed`, `series.viewed`
- 보내는 이벤트: `interest.updated`

## 관심도가 만들어지는 길

1. `internal/interest`가 검색어와 조건을 정리해 시계열 키를 만든다. 키를 만드는 곳은 여기뿐이다.
2. `internal/collect`가 받을 것을 고르고, `internal/quota`의 몫 안에서 한 건을 적은 뒤 `internal/naver`나 `internal/serpapi`로 부른다. 실패하면 다시 시도하고, 공급원이 멈추면 쉰다. 여러 대가 떠도 한 대만 수집한다.
3. `internal/store`가 5년치를 한 판으로 저장하고 지금 판을 바꾼다. 바로 앞의 판만 남긴다.
4. `internal/messaging`이 이벤트를 주고받고, `internal/analysis`가 하루 한 번 구독을 원본과 맞춘다. 구독 없이 90일 동안 쓰지 않은 데이터는 지운다.
5. `internal/api`가 지금 판을 읽고 `internal/metrics`가 주·월 값과 지표를 계산해 준다.

| 공급원                      | 받는 것     | 때                                                       | 한도                                         |
| --------------------------- | ----------- | -------------------------------------------------------- | -------------------------------------------- |
| NAVER API HUB 검색어 트렌드 | 일 단위 5년 | 구독이 있으면 날마다, 나머지는 부탁받은 때               | 월 50,000건: 신규와 갱신 40,000, 찾기 10,000 |
| SerpApi Google Trends       | 주 단위 5년 | 구독이 있으면 1주, 2주, 4주마다. 본 지 오래될수록 드물게 | 월 250건: 신규 50, 갱신 190, 여유 10         |

규칙과 이유는 [ADR-0008](../../docs/adr/0008-search-interest-data.md)과 [ADR-0028](../../docs/adr/0028-interest-collection-details.md)에 있다.

## 실행과 검사

Go 버전은 `go.mod`에 있다.

```bash
go test ./...                     # 단위 검사
go test -tags integration ./...   # 빈 PostgreSQL에 Flyway를 적용하고 확인. Docker 필요
```

| 환경 변수                                                    | 내용                                                                                            |
| ------------------------------------------------------------ | ----------------------------------------------------------------------------------------------- |
| `DATABASE_URL`                                               | `postgres://<계정>:<비밀번호>@<주소>:<포트>/trend_data`                                         |
| `OIDC_ISSUER`, `OIDC_JWKS_URI`                               | 토큰을 발급한 곳과 서명 열쇠의 주소                                                             |
| `RABBITMQ_URL`                                               | `amqp://<계정>:<비밀번호>@<주소>:5672`. 멈춰 있어도 서비스는 뜨고 이벤트는 DB에 쌓인다          |
| `ANALYSIS_URL`, `OIDC_TOKEN_URI`, `OIDC_CLIENT_SECRET`       | 켤 때와 하루 한 번 구독을 맞출 때 쓴다. `ANALYSIS_URL`이 없으면 맞추지 않는다                   |
| `NAVER_API_KEY_ID`, `NAVER_API_KEY`                          | NAVER API HUB Application의 Client ID와 Client Secret. 없으면 네이버를 받지 않는다              |
| `SERPAPI_KEY`                                                | SerpApi의 키. 없으면 Google을 받지 않는다                                                       |
| `NAVER_GENERAL_LIMIT`, `NAVER_DISCOVERY_LIMIT`               | 네이버의 한 달 몫. 기본은 40000, 10000                                                          |
| `GOOGLE_NEW_LIMIT`, `GOOGLE_REFRESH_LIMIT`, `GOOGLE_RESERVE` | SerpApi의 한 달 몫. 기본은 50, 190, 10                                                          |
| `NAVER_BASE_URL`, `SERPAPI_BASE_URL`                         | 가짜 공급원을 쓸 때만 바꾼다                                                                    |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`                         | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |

| 이벤트                                  | 방향                                      | 때                                                 |
| --------------------------------------- | ----------------------------------------- | -------------------------------------------------- |
| `interest.updated`                      | 보냄 (`trend-data.events`)                | 시계열 하나가 새 판으로 바뀌었을 때                |
| `subscription.changed`, `series.viewed` | 받음 (`analysis.events`, 큐 `trend-data`) | 처리하지 못한 것은 `trend-data.dead`에 30일 남는다 |

- 상태 확인: `/livez`(살아 있음), `/readyz`(DB까지 준비됨)
- DB 변경 파일은 `migrations/`에 둔다. 서비스가 켜지기 전에 Flyway 이미지가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/trend-data/`](../../contracts/trend-data/)에 있다.

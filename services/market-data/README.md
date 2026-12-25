# market-data

종목 목록과 검색, 주가와 지수 수집, 주가 지표를 맡는다. 수집과 조회가 된다. 미국은 2026-12-24에 실제 Nasdaq Trader 목록과 Yahoo 가격으로 한 번 받아 분할까지 확인했다. **국내는 예시 응답으로만 검사했다.** 가격과 분할이 바뀌면 이벤트로 알리고, 구독 이벤트를 받아 저장된 미국 종목만 날마다 갱신한다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`, `insight`
- 부르는 대상: 금융위원회 공공데이터, Yahoo, Nasdaq Trader, `auth`(서명 열쇠, 서비스 토큰), `analysis`(구독 비교), RabbitMQ
- 받는 이벤트: `subscription.changed`, `series.viewed`
- 보내는 이벤트: `prices.updated`, `split.detected`

## 가격이 만들어지는 길

1. `internal/fsc`, `internal/yahoo`, `internal/nasdaq`이 공급원의 응답을 `internal/market`의 모양으로 바꾼다.
2. `internal/collect`가 받을 때를 정하고, 실패하면 다시 시도하고, 막히면 쉰다. 여러 대가 떠도 한 대만 수집한다.
3. `internal/store`가 ① 원본(`raw_prices`)을 저장하고 ② 분할(`splits`)을 찾아 ③ 화면용 가격(`prices`)을 만든다. 규칙은 [ADR-0007](../../docs/adr/0007-stock-price-data.md)과 [ADR-0027](../../docs/adr/0027-price-collection-details.md)에 있다.
4. `internal/messaging`이 이벤트를 주고받고, `internal/analysis`가 하루 한 번 구독을 원본과 맞춘다. 구독 없이 90일 동안 쓰지 않은 미국 종목의 데이터는 지운다.
5. `internal/api`가 ③을 읽고 `internal/metrics`가 주·월 값과 지표를 계산해 준다.

| 공급원                | 받는 것                                                 | 때                                                     |
| --------------------- | ------------------------------------------------------- | ------------------------------------------------------ |
| 금융위원회 공공데이터 | 국내 주식, ETF, ETN, 코스피, 코스닥. 2020년 1월 2일부터 | 다음 영업일 13시부터 들어올 때까지 20분마다            |
| Yahoo                 | 부탁받은 미국 종목 6.5년, S&P 500, 나스닥               | 지수와 구독이 있는 종목은 날마다, 나머지는 부탁받은 때 |
| Nasdaq Trader         | 미국 종목 목록                                          | 하루 한 번                                             |

국내 데이터는 공공데이터포털에서 [주식시세정보](https://www.data.go.kr/data/15094808/openapi.do), [증권상품시세정보](https://www.data.go.kr/data/15094806/openapi.do), [지수시세정보](https://www.data.go.kr/data/15094807/openapi.do)를 신청해야 받는다. 인증키 하나를 같이 쓴다.

## 실행과 검사

Go 버전은 `go.mod`에 있다.

```bash
go test ./...                     # 단위 검사
go test -tags integration ./...   # 빈 PostgreSQL에 Flyway를 적용하고 확인. Docker 필요
```

| 환경 변수                                                  | 내용                                                                                            |
| ---------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `DATABASE_URL`                                             | `postgres://<계정>:<비밀번호>@<주소>:<포트>/market_data`                                        |
| `OIDC_ISSUER`, `OIDC_JWKS_URI`                             | 토큰을 발급한 곳과 서명 열쇠의 주소                                                             |
| `RABBITMQ_URL`                                             | `amqp://<계정>:<비밀번호>@<주소>:5672`. 멈춰 있어도 서비스는 뜨고 이벤트는 DB에 쌓인다          |
| `ANALYSIS_URL`, `OIDC_TOKEN_URI`, `OIDC_CLIENT_SECRET`     | 켤 때와 하루 한 번 구독을 맞출 때 쓴다. `ANALYSIS_URL`이 없으면 맞추지 않는다                   |
| `FSC_SERVICE_KEY`                                          | 공공데이터포털의 일반 인증키(Decoding). 없으면 국내를 받지 않는다                               |
| `US_COLLECTION`                                            | `on`이면 미국을 받는다                                                                          |
| `FSC_BASE_URL`, `YAHOO_BASE_URL`, `NASDAQ_TRADER_BASE_URL` | 가짜 공급원을 쓸 때만 바꾼다                                                                    |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`                       | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |

| 이벤트                                  | 방향                                       | 때                                                  |
| --------------------------------------- | ------------------------------------------ | --------------------------------------------------- |
| `prices.updated`                        | 보냄 (`market-data.events`)                | 수집이 한 번 끝나고 가격이 바뀌었을 때              |
| `split.detected`                        | 보냄                                       | 분할을 가격에 반영하거나 취소했을 때                |
| `subscription.changed`, `series.viewed` | 받음 (`analysis.events`, 큐 `market-data`) | 처리하지 못한 것은 `market-data.dead`에 30일 남는다 |

- RabbitMQ는 받는 큐가 없는 이벤트를 버린다. 받는 서비스를 처음 켤 때는 내부 API로 전체를 한 번 받는다.
- 상태 확인: `/livez`(살아 있음), `/readyz`(DB까지 준비됨)
- DB 변경 파일은 `migrations/`에 둔다. 서비스가 켜지기 전에 Flyway 이미지가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/market-data/`](../../contracts/market-data/)에 있다.

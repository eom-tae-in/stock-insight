# insight

관계 계산과 관계 찾기를 맡는다. 한 쌍의 판정과 근거 보기, 관계 높은 키워드와 종목 찾기가 되고, 데이터가 바뀌면 다시 계산한다. **실제 검색량과 실제 Claude로는 확인하지 못했고** 예시 데이터와 가짜 응답으로만 검사했다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`(찾기 시작)
- 부르는 대상: `market-data`(주가, 지수, 종목 정보), `trend-data`(관심도), `auth`(서명 열쇠, 서비스 토큰), RabbitMQ, Anthropic API(찾기의 후보)
- 받는 이벤트: `prices.updated`, `split.detected`, `interest.updated`

## 판정이 만들어지는 길

1. `internal/api`가 물어본 쌍을 `internal/store`의 줄에 넣는다. 결과가 있으면 바로 준다.
2. `internal/calculate`가 줄에서 쌍을 집어 `internal/source`로 관심도, 주가, 지수를 받고 `internal/relation`으로 계산한다. 여러 대가 떠도 같은 쌍을 함께 집지 않는다.
3. `internal/messaging`이 이벤트를 받으면 그 시계열이 든 쌍을 다시 줄에 넣는다.
4. 근거 보기는 저장하지 않고 그 자리에서 계산한다.

계산 규칙과 이유는 [ADR-0011](../../docs/adr/0011-relation-analysis.md)과 [ADR-0030](../../docs/adr/0030-relation-details.md)에 있다.

## 찾기가 끝나는 길

1. `analysis`가 횟수를 세고 부르면 `internal/api`가 찾기를 DB에 적는다. 이미 있으면 그것을 준다.
2. `internal/discover`가 한 단계씩 나아가게 한다. `internal/llm`으로 후보를 고르고, `trend-data`나 `market-data`에 모아 달라고 한 뒤, 모두 오면 계산한다. 국내 종목은 후보를 고르지 않고 전 종목을 계산한다.
3. 끝난 찾기는 관심도가 갱신되면 다시 계산하고 30일 뒤 지운다.

이유와 전 종목 계산 시간은 [ADR-0031](../../docs/adr/0031-discovery-details.md)에 있다.

## 실행과 검사

Go 버전은 `go.mod`에 있다.

```bash
go test ./...                     # 단위 검사
go test -tags integration ./...   # 빈 PostgreSQL에 Flyway를 적용하고 확인. Docker 필요
```

| 환경 변수                              | 내용                                                                                            |
| -------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `DATABASE_URL`                         | `postgres://<계정>:<비밀번호>@<주소>:<포트>/insight`                                            |
| `OIDC_ISSUER`, `OIDC_JWKS_URI`         | 토큰을 발급한 곳과 서명 열쇠의 주소                                                             |
| `OIDC_TOKEN_URI`, `OIDC_CLIENT_SECRET` | 다른 서비스를 부를 토큰을 받는 주소와 비밀값                                                    |
| `RABBITMQ_URL`                         | `amqp://<계정>:<비밀번호>@<주소>:5672`. 멈춰 있어도 서비스는 뜨고 이벤트는 보낸 쪽에 남는다     |
| `MARKET_DATA_URL`, `TREND_DATA_URL`    | 시계열을 받을 주소                                                                              |
| `ANTHROPIC_API_KEY`                    | 없어도 된다. 없으면 국내 종목만 찾는다. 있으면 쓴 만큼 돈을 낸다                                |
| `ANTHROPIC_MONTHLY_BUDGET_USD`         | 한 달에 Claude에 쓸 수 있는 가장 큰 돈. 기본 1                                                  |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`   | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |

처리하지 못한 이벤트는 큐 `insight.dead`에 30일 남는다.

- 상태 확인: `/livez`(살아 있음), `/readyz`(DB까지 준비됨)
- DB 변경 파일은 `migrations/`에 둔다. 서비스가 켜지기 전에 Flyway 이미지가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/insight/`](../../contracts/insight/)에 있다.

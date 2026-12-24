# insight

관계 계산과 관계 찾기를 맡는다. 한 쌍의 판정과 근거 보기가 되고, 데이터가 바뀌면 다시 계산한다. **찾기는 아직 없다.** 실제 검색량으로는 확인하지 못했고 예시 데이터로만 검사했다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침)
- 부르는 대상: `market-data`(주가, 지수, 종목 정보), `trend-data`(관심도), `auth`(서명 열쇠, 서비스 토큰), RabbitMQ
- 받는 이벤트: `prices.updated`, `split.detected`, `interest.updated`

## 판정이 만들어지는 길

1. `internal/api`가 물어본 쌍을 `internal/store`의 줄에 넣는다. 결과가 있으면 바로 준다.
2. `internal/calculate`가 줄에서 쌍을 집어 `internal/source`로 관심도, 주가, 지수를 받고 `internal/relation`으로 계산한다. 여러 대가 떠도 같은 쌍을 함께 집지 않는다.
3. `internal/messaging`이 이벤트를 받으면 그 시계열이 든 쌍을 다시 줄에 넣는다.
4. 근거 보기는 저장하지 않고 그 자리에서 계산한다.

계산 규칙과 이유는 [ADR-0011](../../docs/adr/0011-relation-analysis.md)과 [ADR-0030](../../docs/adr/0030-relation-details.md)에 있다.

## 실행과 검사

Go 버전은 `go.mod`에 있다.

```bash
go test ./...                     # 단위 검사
go test -tags integration ./...   # 빈 PostgreSQL에 Flyway를 적용하고 확인. Docker 필요
```

| 환경 변수                              | 내용                                                                                        |
| -------------------------------------- | ------------------------------------------------------------------------------------------- |
| `DATABASE_URL`                         | `postgres://<계정>:<비밀번호>@<주소>:<포트>/insight`                                        |
| `OIDC_ISSUER`, `OIDC_JWKS_URI`         | 토큰을 발급한 곳과 서명 열쇠의 주소                                                         |
| `OIDC_TOKEN_URI`, `OIDC_CLIENT_SECRET` | 다른 서비스를 부를 토큰을 받는 주소와 비밀값                                                |
| `RABBITMQ_URL`                         | `amqp://<계정>:<비밀번호>@<주소>:5672`. 멈춰 있어도 서비스는 뜨고 이벤트는 보낸 쪽에 남는다 |
| `MARKET_DATA_URL`, `TREND_DATA_URL`    | 시계열을 받을 주소                                                                          |

처리하지 못한 이벤트는 큐 `insight.dead`에 30일 남는다.

- 상태 확인: `/livez`(살아 있음), `/readyz`(DB까지 준비됨)
- DB 변경 파일은 `migrations/`에 둔다. 서비스가 켜지기 전에 Flyway 이미지가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/insight/`](../../contracts/insight/)에 있다.

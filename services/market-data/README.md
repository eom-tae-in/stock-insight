# market-data

종목 목록과 검색, 주가와 지수 수집, 주가 지표를 맡는다. **지금은 켜지고 상태 확인만 되는 뼈대다.** 기능은 로드맵 3-B에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`, `insight`
- 부르는 대상: 금융위원회 공공데이터, Yahoo
- 받는 이벤트: `subscription.changed`, `series.viewed`
- 보내는 이벤트: `prices.updated`, `split.detected`

## 실행과 검사

Go 버전은 `go.mod`에 있다.

```bash
go test ./...                     # 단위 검사
go test -tags integration ./...   # 빈 PostgreSQL에 Flyway를 적용하고 확인. Docker 필요
```

| 환경 변수      | 내용                                                     |
| -------------- | -------------------------------------------------------- |
| `DATABASE_URL` | `postgres://<계정>:<비밀번호>@<주소>:<포트>/market_data` |

- 상태 확인: `/livez`(살아 있음), `/readyz`(DB까지 준비됨)
- DB 변경 파일은 `migrations/`에 둔다. 서비스가 켜지기 전에 Flyway 이미지가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/market-data/`](../../contracts/market-data/)에 있다.

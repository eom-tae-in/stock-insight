# trend-data 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 네이버와 Google 관심도 수집, 관심도 지표, 공급자 한도 관리
- 맡지 않는 일: 주가는 `market-data`, 관계 계산은 `insight`, 사용자 데이터는 `analysis`
- 약속서: [`contracts/trend-data/`](../../contracts/trend-data/)

## 먼저 읽을 것

- ADR: [0005](../../docs/adr/0005-messaging.md), [0006](../../docs/adr/0006-subscriptions-and-lifecycle.md), [0008](../../docs/adr/0008-search-interest-data.md), [0009](../../docs/adr/0009-time-units-and-metrics.md), [0010](../../docs/adr/0010-limits-and-budgets.md), [0016](../../docs/adr/0016-database-access-and-migrations.md), [0028](../../docs/adr/0028-interest-collection-details.md), [Flyway 길라잡이](../../docs/FLYWAY_GUIDE.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
go vet -tags integration ./...
go test ./...                     # 단위 검사
go test -tags integration ./...   # DB 통합 검사. Docker 필요
```

## 이 서비스에서 지킬 것

- 사용자 ID를 저장하지 않는다.
- 공급자 한도를 넘기지 않는다. 공급원을 부르는 코드는 모두 `store.Reserve`를 먼저 지난다.
- 인증키가 든 주소를 기록이나 오류에 남기지 않는다.
- 새 판을 검증해 저장하기 전에 전의 판을 지우지 않는다.
- 지표는 `contracts/trend-data/testdata/`의 정답 데이터와 비교한다.

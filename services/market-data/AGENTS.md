# market-data 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 종목 목록과 검색, 주가와 지수 수집, 주가 지표
- 맡지 않는 일: 관심도는 `trend-data`, 관계 계산은 `insight`, 사용자 데이터는 `analysis`
- 약속서: [`contracts/market-data/`](../../contracts/market-data/)

## 먼저 읽을 것

- ADR: [0005](../../docs/adr/0005-messaging.md), [0006](../../docs/adr/0006-subscriptions-and-lifecycle.md), [0007](../../docs/adr/0007-stock-price-data.md), [0009](../../docs/adr/0009-time-units-and-metrics.md), [0016](../../docs/adr/0016-database-access-and-migrations.md), [Flyway 길라잡이](../../docs/FLYWAY_GUIDE.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
go vet -tags integration ./...
go test ./...                     # 단위 검사
go test -tags integration ./...   # DB 통합 검사. Docker 필요
```

## 이 서비스에서 지킬 것

- 사용자 ID를 저장하지 않는다.
- 지표는 `contracts/market-data/testdata/`의 정답 데이터와 비교한다.

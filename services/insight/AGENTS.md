# insight 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 관계 계산과 관계 찾기
- 맡지 않는 일: 시계열 수집은 `market-data`와 `trend-data`, 사용자와 횟수는 `analysis`
- 약속서: [`contracts/insight/`](../../contracts/insight/)

## 먼저 읽을 것

- ADR: [0005](../../docs/adr/0005-messaging.md), [0009](../../docs/adr/0009-time-units-and-metrics.md), [0011](../../docs/adr/0011-relation-analysis.md), [0014](../../docs/adr/0014-llm.md), [0016](../../docs/adr/0016-database-access-and-migrations.md), [0030](../../docs/adr/0030-relation-details.md), [Flyway 길라잡이](../../docs/FLYWAY_GUIDE.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
go vet -tags integration ./...
go test ./...                     # 단위 검사
go test -tags integration ./...   # DB 통합 검사. Docker 필요
```

## 이 서비스에서 지킬 것

- 사용자 ID를 저장하지 않는다.
- 관계 계산은 이 서비스에만 둔다. 계산식을 바꾸면 거짓 관계의 비율을 보는 검사(`internal/relation`)도 함께 본다.
- 이벤트의 값으로 계산하지 않는다. 계산할 때 지금 데이터를 받는다.
- LLM은 후보를 고르는 데만 쓴다.

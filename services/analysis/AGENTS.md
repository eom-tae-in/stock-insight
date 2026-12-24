# analysis 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 보관함 카드, 사용자 설정과 한도, 공지, 주간 요약 메일
- 맡지 않는 일: 시계열은 `market-data`와 `trend-data`, 관계 결과는 `insight`
- 약속서: [`contracts/analysis/`](../../contracts/analysis/)

## 먼저 읽을 것

- ADR: [0005](../../docs/adr/0005-messaging.md), [0006](../../docs/adr/0006-subscriptions-and-lifecycle.md), [0010](../../docs/adr/0010-limits-and-budgets.md), [0012](../../docs/adr/0012-collections-and-comparison.md), [0015](../../docs/adr/0015-email.md), [0016](../../docs/adr/0016-database-access-and-migrations.md), [0029](../../docs/adr/0029-collection-details.md), [0033](../../docs/adr/0033-service-operation-details.md), [Flyway 길라잡이](../../docs/FLYWAY_GUIDE.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
./gradlew --no-daemon build             # 컴파일, 단위 검사. Java 21
./gradlew --no-daemon integrationTest   # DB, RabbitMQ 통합 검사. Docker 필요
```

## 이 서비스에서 지킬 것

- 다른 사용자의 카드를 볼 수 없어야 한다. 카드를 찾는 조회에는 늘 사용자 번호를 넣는다.
- 사용자 번호를 다른 서비스와 이벤트에 보내지 않는다.
- 카드를 바꾸면 같은 트랜잭션에서 이벤트를 outbox에 적는다.
- 시계열은 저장하지 않고 키로만 가리킨다.

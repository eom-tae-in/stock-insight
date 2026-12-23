# api-gateway 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 하나뿐인 API 입구. 토큰 검증과 사용자별 요청 속도 제한
- 맡지 않는 일: 로그인과 토큰 발급은 `auth`, 업무 규칙은 각 서비스
- 약속서: 없음. 부르는 서비스의 약속서는 [`contracts/`](../../contracts/README.md)에 있다

## 먼저 읽을 것

- ADR: [0003](../../docs/adr/0003-login.md), [0010](../../docs/adr/0010-limits-and-budgets.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
./gradlew --no-daemon build             # 컴파일과 테스트. Java 21
./gradlew --no-daemon integrationTest   # Docker 필요
```

## 이 서비스에서 지킬 것

- 토큰 검증과 속도 제한만 맡고 업무 규칙을 두지 않는다.
- `/api/v1/internal/` 주소는 밖에 열지 않는다.
- 약속서에 공개 주소를 더하면 `application.yml`의 `routes`에도 더한다.
- 서비스 주소는 설정으로 받는다. Eureka를 쓰지 않는다.

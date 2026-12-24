# auth 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 소셜 로그인, 토큰 발급, 계정
- 맡지 않는 일: 토큰 검증은 `api-gateway`, 보관함과 설정은 `analysis`
- 약속서: [`contracts/auth/`](../../contracts/auth/)

## 먼저 읽을 것

- ADR: [0003](../../docs/adr/0003-login.md), [0016](../../docs/adr/0016-database-access-and-migrations.md), [0026](../../docs/adr/0026-login-details.md), [로그인 길라잡이](../../docs/LOGIN_GUIDE.md), [Flyway 길라잡이](../../docs/FLYWAY_GUIDE.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
./gradlew --no-daemon build             # 컴파일, 단위 검사. Java 21
./gradlew --no-daemon integrationTest   # DB 통합 검사. Docker 필요
```

## 이 서비스에서 지킬 것

- 이메일이 같아도 계정을 자동으로 합치지 않는다.
- 로그인 원리를 단계마다 설명하며 만든다. 흐름을 바꾸면 로그인 길라잡이도 고친다.
- 이메일, 토큰, 비밀값을 로그에 남기지 않는다.
- DB에 저장하는 토큰 값에 `List.of()` 같은 형식을 쓰지 않는다. Spring이 다시 읽지 못한다.

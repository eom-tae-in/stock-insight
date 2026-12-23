# analysis

보관함 카드, 사용자 설정과 한도, 공지를 맡는다. **지금은 켜지고 상태 확인만 되는 뼈대다.** 기능은 로드맵 4-A에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), 수집 서비스(하루 한 번 구독 비교)
- 부르는 대상: `market-data`, `trend-data`, `insight`(횟수를 센 뒤 요청을 넘김)
- 보내는 이벤트: `subscription.changed`, `series.viewed`
- 참고: 옛 `analysis-service`의 outbox와 중복 방지 코드는 커밋 `2af5be3`에 남아 있다. 관심도 수집 작업 전용이라 옮기지 않았다.

## 실행과 검사

Java 21이 필요하다.

```bash
./gradlew --no-daemon build             # 컴파일, 단위 검사
./gradlew --no-daemon integrationTest   # 빈 PostgreSQL에 Flyway를 적용하고 띄워 확인. Docker 필요
```

| 환경 변수                    | 내용                                       |
| ---------------------------- | ------------------------------------------ |
| `DB_URL`                     | `jdbc:postgresql://<주소>:<포트>/analysis` |
| `DB_USERNAME`, `DB_PASSWORD` | 이 서비스의 DB 계정                        |

- 상태 확인: `/actuator/health/liveness`(살아 있음), `/actuator/health/readiness`(DB까지 준비됨)
- DB 변경 파일은 `src/main/resources/db/migration/`에 둔다. 켜질 때 Flyway가 적용한다.

전체를 띄우는 방법은 [로컬 실행](../../infra/local/README.md)에 있다.

## 기술

Java 21, Spring Boot, JPA. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/analysis/`](../../contracts/analysis/)에 있다.

# ADR-0016. Java는 JPA를 쓰고 DB 변경은 모두 Flyway로 한다

- 상태: 확정
- 결정: 2026-10-14, 사용자 확정

## 배경

언어가 달라도 DB 구조를 바꾸는 방법은 하나여야 혼자 관리할 수 있다.

## 결정

- `auth`와 `analysis`는 Spring Data JPA를 기본으로 쓰고, outbox와 inbox처럼 SQL이 중요한 곳은 JdbcTemplate을 쓴다. 맞지 않는 곳이 나오면 다른 도구를 함께 쓴다.
- Java 서비스는 켜질 때, Go 서비스는 init container에서 Flyway를 실행한다.
- 파일 이름은 `V<번호>__<설명>.sql`이다. 기본 브랜치에 들어간 파일은 고치지 않고 새 번호로 추가한다.
- 삭제처럼 되돌리기 어려운 변경은 배포 두 번으로 나눈다. 운영에서 `clean`을 쓰지 않는다.
- JPA가 구조를 바꾸지 못하게 하고, readiness 확인을 반드시 연결한다.

## 이유

JPA는 국내 Java 실무에서 널리 쓰고, 자동 적용은 DBA 없는 1인 운영에 안전하다.

## 고르지 않은 것

- jOOQ, Spring Data JDBC: 더 단순하거나 SQL에 강하지만 우선순위가 낮았다
- 손으로 SQL 실행: 기록과 실제 구조가 어긋난다

## 결과와 주의할 점

- 따라 할 순서는 [Flyway 길라잡이](../FLYWAY_GUIDE.md)에 있다.

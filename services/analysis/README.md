# analysis

보관함 카드, 사용자 설정과 한도, 공지을 맡는다. **아직 코드가 없다.** 뼈대는 로드맵 2-B, 기능은 4-A에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), 수집 서비스(하루 한 번 구독 비교)
- 부르는 대상: `market-data`, `trend-data`, `insight`(횟수를 센 뒤 요청을 넘김)
- 보내는 이벤트: `subscription.changed`, `series.viewed`
- 참고: 옛 `analysis-service`의 outbox와 중복 방지 코드는 커밋 `2af5be3`에 남아 있다. 관심도 수집 작업 전용이라 옮기지 않았다.

## 기술

Java 21, Spring Boot, JPA. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/analysis/`](../../contracts/analysis/)에 있다.

# auth

소셜 로그인, 토큰 발급, 계정을 맡는다. **아직 코드가 없다.** 뼈대는 로드맵 2-B, 기능은 3-A에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: 브라우저(로그인 화면), `web`(토큰), `api-gateway`(공개키)
- 부르는 대상: Google, 카카오, 네이버
- 이벤트: 없음

## 기술

Java 21, Spring Boot, Spring Authorization Server. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/auth/`](../../contracts/auth/)에 있다.

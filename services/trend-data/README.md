# trend-data

네이버와 Google 관심도 수집, 관심도 지표, 공급자 한도 관리을 맡는다. **아직 코드가 없다.** 뼈대는 로드맵 2-B, 기능은 3-C에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`, `insight`
- 부르는 대상: NAVER API HUB, SerpApi
- 받는 이벤트: `subscription.changed`, `series.viewed`
- 보내는 이벤트: `interest.updated`

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/trend-data/`](../../contracts/trend-data/)에 있다.

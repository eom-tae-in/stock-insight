# market-data

종목 목록과 검색, 주가와 지수 수집, 주가 지표을 맡는다. **아직 코드가 없다.** 뼈대는 로드맵 2-B, 기능은 3-B에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`, `insight`
- 부르는 대상: 금융위원회 공공데이터, Yahoo
- 받는 이벤트: `subscription.changed`, `series.viewed`
- 보내는 이벤트: `prices.updated`, `split.detected`

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/market-data/`](../../contracts/market-data/)에 있다.

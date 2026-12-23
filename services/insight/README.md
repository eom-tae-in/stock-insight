# insight

관계 계산과 관계 찾기을 맡는다. **아직 코드가 없다.** 뼈대는 로드맵 2-B, 기능은 4-B에서 만든다.

## 다른 서비스와의 관계

- 부르는 곳: `web`(`api-gateway`를 거침), `analysis`(찾기 요청)
- 부르는 대상: `market-data`, `trend-data`, Claude API(후보 고르기)
- 받는 이벤트: `prices.updated`, `split.detected`, `interest.updated`

## 기술

Go. 고른 이유는 [ADR-0001](../../docs/adr/0001-services-and-languages.md)에 있다.

작업 규칙은 [AGENTS.md](./AGENTS.md), API와 이벤트의 모양은 [`contracts/insight/`](../../contracts/insight/)에 있다.

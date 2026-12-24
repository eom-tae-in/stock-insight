# web 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 화면과 브라우저 세션(BFF)
- 맡지 않는 일: 토큰 발급은 `auth`, 지표와 관계 계산은 데이터를 가진 서비스
- 약속서: 없음. 부르는 서비스의 약속서는 [`contracts/`](../../contracts/README.md)에 있다

## 먼저 읽을 것

- ADR: [0003](../../docs/adr/0003-login.md), [0012](../../docs/adr/0012-collections-and-comparison.md), [0013](../../docs/adr/0013-web-and-charts.md), [0022](../../docs/adr/0022-export-and-legal.md), [0032](../../docs/adr/0032-web-screen-details.md), [화면 명세](../../docs/UI_SPEC.md), [페르소나](../../docs/PERSONAS.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
npm ci
npm run check   # 타입, 린트, 단위 검사. redis-server가 필요하다
npm run build
```

화면을 바꾸면 전체를 띄우고 [E2E](../../e2e/README.md)도 돌린다.

## 이 서비스에서 지킬 것

- 브라우저에는 토큰 대신 쿠키만 준다. 브라우저는 `web`의 `/api/v1`만 부른다.
- 브라우저에 새 API를 열려면 `src/server/gateway.ts`의 목록에 더한다. 서비스끼리 쓰는 `internal`은 열지 않는다.
- 값을 바꾸는 요청에는 CSRF 토큰을 보낸다. `src/lib/api/client.ts`를 쓰면 저절로 붙는다.
- API 타입은 약속서로 생성하고 손으로 고치지 않는다(`npm run gen:api`).
- 지표와 관계를 화면에서 다시 계산하지 않는다. 기간 첫날을 100으로 맞추는 것만 예외다.
- 시계열 키는 뜻을 읽지 않는다. 앞의 `KR|`, `US|`, `NAVER|`, `GOOGLE|`만 구분에 쓴다.
- 색은 `globals.css`의 변수로만 쓴다.

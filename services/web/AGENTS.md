# web 작업 규칙

공통 규칙은 저장소 맨 위의 [AGENTS.md](../../AGENTS.md)를 따른다.

- 맡는 일: 화면과 브라우저 세션(BFF)
- 맡지 않는 일: 토큰 발급은 `auth`, 지표와 관계 계산은 데이터를 가진 서비스
- 약속서: 없음. 부르는 서비스의 약속서는 [`contracts/`](../../contracts/README.md)에 있다

## 먼저 읽을 것

- ADR: [0003](../../docs/adr/0003-login.md), [0012](../../docs/adr/0012-collections-and-comparison.md), [0013](../../docs/adr/0013-web-and-charts.md), [0022](../../docs/adr/0022-export-and-legal.md), [화면 명세](../../docs/UI_SPEC.md), [페르소나](../../docs/PERSONAS.md)
- 모든 서비스가 읽는 ADR: [0001](../../docs/adr/0001-services-and-languages.md), [0004](../../docs/adr/0004-api-contracts.md), [0021](../../docs/adr/0021-testing.md), [0023](../../docs/adr/0023-contract-details.md), [0024](../../docs/adr/0024-monorepo.md)

## 검증

```bash
npm ci
npm run check   # 타입, 린트, 단위 검사
npm run build   # 환경 변수는 README 참고
```

## 이 서비스에서 지킬 것

- 브라우저에는 토큰 대신 쿠키만 준다.
- API 코드는 약속서로 생성하고 손으로 고치지 않는다.
- **지금 `src/`는 옛 앱이다.** 5-A 전에는 새 기능을 넣지 않고, 새 서비스 때문에 고치지도 않는다. 3-A의 로그인 연결만 예외다.
- 옛 앱의 보호 API는 401 JSON, 보호 페이지는 로그인 리다이렉트를 유지한다.
- `migrations/`는 옛 Supabase의 기록이다. 새 파일을 추가하지 않는다.

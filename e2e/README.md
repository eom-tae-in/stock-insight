# 전체 E2E

핵심 흐름 5개를 브라우저로 끝까지 확인하는 곳이다([ADR-0021](../docs/adr/0021-testing.md)). 소셜 로그인과 데이터 공급원은 가짜를 쓴다. 흐름의 기능을 완성하는 PR에서 함께 추가했다. 관계 찾기는 Claude를 부르지 않는 국내 종목 찾기로 확인한다.

| 흐름                                             | 추가할 작업 | 상태                                             |
| ------------------------------------------------ | ----------- | ------------------------------------------------ |
| [로그인](../contracts/flows/1-login.yaml)        | 3-A         | [`login.spec.ts`](./tests/login.spec.ts)         |
| [카드 저장](../contracts/flows/2-save-card.yaml) | 5-A         | [`save-card.spec.ts`](./tests/save-card.spec.ts) |
| [함께 보기](../contracts/flows/3-compare.yaml)   | 5-A         | [`compare.spec.ts`](./tests/compare.spec.ts)     |
| [기간 입력](../contracts/flows/4-period.yaml)    | 5-A         | [`period.spec.ts`](./tests/period.spec.ts)       |
| [관계 찾기](../contracts/flows/5-discovery.yaml) | 5-A         | [`discovery.spec.ts`](./tests/discovery.spec.ts) |

핵심 흐름 밖에서는 [`home.spec.ts`](./tests/home.spec.ts)가 소개와 예시, 이번 주 변화, 많이 저장한 것, 근거 보기의 기본 설정을, [`withdrawal.spec.ts`](./tests/withdrawal.spec.ts)가 약관과 탈퇴를, [`admin.spec.ts`](./tests/admin.spec.ts)가 공지와 관리자를, [`weekly-mail.spec.ts`](./tests/weekly-mail.spec.ts)가 메일을 켜고 받고 끄는 것을 본다. 메일은 가짜 우편함(Mailpit)이 받는다. [`app.spec.ts`](./tests/app.spec.ts)는 홈 화면에 추가할 수 있는지와 연결이 끊겼을 때의 화면을 본다. [`security.spec.ts`](./tests/security.spec.ts)는 끼워 넣은 스크립트가 실행되지 않는지와 큰 요청을 거절하는지 본다. 탈퇴 검사는 `analysis`를 껐다 켠다.

화면 없이 API로 확인하는 것도 있다. [`collections.spec.ts`](./tests/collections.spec.ts)는 카드를 저장하고 지운 것이 RabbitMQ가 멈추거나 이벤트가 겹쳐도 수집 서비스에 맞게 가는지 본다. RabbitMQ와 `trend-data`를 껐다 켜고 DB를 직접 읽는다. [`discoveries.spec.ts`](./tests/discoveries.spec.ts)는 지어낸 가격과 관심도를 DB에 넣고, 찾기 요청이 `analysis`를 거쳐 `insight`에서 계산되는지 본다. Claude는 부르지 않는다.

## 실행

저장소 맨 위에서 전체를 띄우고 이 폴더에서 검사한다. 토큰이 끝난 뒤에도 로그인이 이어지는지 보려고 access 토큰을 40초로 줄여 띄운다.

```bash
AUTH_ACCESS_TOKEN_TTL=40s docker compose -f infra/local/compose.yaml up --build --wait
cd e2e && npm ci && npx playwright install chromium && npm test
```

`fake-social/`은 Google, 카카오, 네이버 로그인을 흉내 내는 서버다. Compose와 k3d가 함께 띄운다.

자동 검사는 PR마다 배포 설정 그대로 k3d에 띄워 실행한다. 이 컴퓨터에서도 [k3d로 띄운 뒤](../deploy/README.md) `E2E_TARGET=k3d npm test`로 같은 검사를 할 수 있다.

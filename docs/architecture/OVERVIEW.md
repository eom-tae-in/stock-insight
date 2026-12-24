# 아키텍처 개요

- 작성: 2026-12-23. 새 구조의 전체 그림이다. 결정 이유는 [ADR](../adr/README.md)에 있다.
- 서비스 7개는 저장소 하나의 `services/`에 두고 따로 빌드하고 배포한다. 폴더와 경계 검사는 [ADR-0024](../adr/0024-monorepo.md)에 있다.
- **로그인과 주가까지 만들었다.** `auth`와 `api-gateway`는 동작하고 `web`의 로그인이 연결됐다([로그인 길라잡이](../LOGIN_GUIDE.md)). `market-data`는 가격을 받아 지표와 함께 주지만 실제 공급원으로는 아직 확인하지 않았고, 이벤트는 주고받지 않는다. `services/web`의 나머지는 옛 앱이고, `analysis`, `trend-data`, `insight`는 상태 확인만 되는 뼈대다. 옛 앱의 설명은 [옛 문서](../legacy/README.md)에 있다.

## 1. 요청이 지나가는 길

```mermaid
flowchart LR
  U[브라우저] --> CF[Cloudflare]
  CF --> W[web<br/>화면, 세션]
  CF --> AU[auth<br/>소셜 로그인, 토큰]
  W -- 토큰 받기 --> AU
  W --> G[api-gateway<br/>토큰 검증, 속도 제한]
  G -- 내 계정 --> AU
  G --> AN[analysis<br/>보관함]
  G --> M[market-data<br/>주가]
  G --> T[trend-data<br/>관심도]
  G --> I[insight<br/>관계 계산]
  AU --> S[Google, 카카오, 네이버]
  M --> KR[금융위원회, Yahoo]
  T --> TR[네이버, SerpApi]
  I --> C[Claude]
```

- `web`은 세션을 Redis에 두고 브라우저에는 쿠키만 준다. 차트 데이터는 `market-data`와 `trend-data`에서 받아 화면에서 겹친다.
- PostgreSQL은 한 대이고 `auth`, `analysis`, `market-data`, `trend-data`, `insight`가 각자 DB와 계정을 쓴다. 서로의 DB를 읽지 않는다.
- Redis는 세션, 요청 속도 제한, 짧은 조회 캐시에 쓴다. 없어지면 다시 만들 수 있는 것만 둔다.

## 2. 알림이 지나가는 길

```mermaid
flowchart LR
  AN[analysis] -- 구독 변경, 조회됨 --> M[market-data]
  AN -- 구독 변경, 조회됨 --> T[trend-data]
  M -- 주가 갱신 완료, 분할 감지 --> I[insight]
  T -- 관심도 갱신 완료 --> I
```

- 모두 RabbitMQ를 거치고 outbox와 inbox로 유실과 중복을 막는다. [ADR-0005](../adr/0005-messaging.md)
- `insight`는 알림을 받으면 필요한 시계열을 REST로 받아 와 다시 계산한다.
- 하루 한 번 `analysis`와 수집 서비스의 구독 목록을 비교해 어긋난 것을 고친다.

## 3. 누가 무엇을 가지나

| 데이터                                | 주인          | 다른 서비스가 쓰는 방법     |
| ------------------------------------- | ------------- | --------------------------- |
| 계정, 소셜 연결, 토큰                 | `auth`        | 토큰의 사용자 번호만 믿는다 |
| 보관함 카드, 사용자 설정, 한도, 공지  | `analysis`    | REST                        |
| 종목 목록, 주가 ①②③, 지수, 주가 지표  | `market-data` | REST                        |
| 관심도 버전, 관심도 지표, 공급자 예산 | `trend-data`  | REST                        |
| 관계 결과, 찾기 후보와 결과           | `insight`     | REST                        |

- 사용자 ID는 `auth`와 `analysis`에만 저장한다. 탈퇴하면 두 서비스와 세션에서 지운다.

## 4. 하루 일정 (한국 시간)

| 때                 | 하는 일                                                       |
| ------------------ | ------------------------------------------------------------- |
| 아침               | 미국 주가와 지수, 네이버 관심도 수집. 도착할 때까지 다시 시도 |
| 영업일 오후        | 국내 전 거래일 주가와 지수 수집, 분할 확인                    |
| 갱신이 끝날 때마다 | 관계 다시 계산, 캐시 비우기                                   |
| 매주               | Google 관심도 수집, 미국 주가 5년 재확인                      |
| 월요일 저녁        | 국내 지난주 데이터 도착을 확인하고 주간 요약 메일 발송        |
| 매일               | 구독 비교, 전체 백업                                          |

정확한 시각은 공급원의 실제 반영 시각을 확인한 뒤 설정값으로 정한다.

## 5. 약속서

서비스 5곳의 약속서와 이벤트 형식, 핵심 흐름 5개, 지표 정답 데이터는 [contracts](../../contracts/README.md)에 있다. 약속서를 쓰며 정한 것은 [ADR-0023](../adr/0023-contract-details.md)에 적었다.

- 하루 횟수는 `analysis`가 세고 `insight`와 수집 서비스에 넘긴다. 사용자 번호는 넘기지 않는다.
- 원래 값과 지표는 한 응답에 함께 준다.
- 주간 요약과 홈의 변화는 `analysis`가 맡는다.

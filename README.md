# StockInsight

**검색 관심도와 주가를 같은 시간축에서 비교하고, 저장한 분석을 다시 이어 보는 서비스.**

기존 앱을 바탕으로, 누구나 가입하는 공개 서비스로 **새로 만드는 중**입니다.

[기존 서비스 열기](https://stock-insight-xi.vercel.app/) · [Figma 디자인](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o) · [새 요구사항](./docs/PRD.md) · [결정 기록](./docs/adr/README.md)

> **버전 안내** — 데모는 `prod`의 기존 Next.js·Supabase·Vercel 버전입니다(로그인 필요).
> 이 저장소의 코드도 아직 옛 구조입니다. 아래 새 기능과 새 구조는 설계를 마친 상태이며 구현 전입니다.

[기존 구현](#기존-요구사항으로-구현한-것) · [사용자](#누구를-위해-새로-만드나요) · [새 제품](#무엇이-달라지나요) · [새 구조](#구조는-왜-어떻게-바꾸나요) · [진행 상태](#어디까지-진행했나요) · [실행 방법](#로컬-실행과-검증)

## 어떤 문제에서 출발했나요?

테마나 브랜드의 검색 관심도와 종목 가격을 비교하려면 Google Trends와 주가 사이트를 번갈아 열고,
날짜와 분석 조건을 직접 맞춰야 합니다. 다음 주에 같은 분석을 이어 보려면 무엇을 비교했는지도 다시 찾아야 합니다.

StockInsight는 **조회 → 비교 → 저장 → 같은 조건으로 다시 확인**하는 흐름을 한곳에 모았습니다.
검색 관심도는 상대 지표이며, 함께 움직인 과거 흐름이 미래 수익이나 인과관계를 보장하지 않습니다.
투자 추천·자동 매매·실시간 시세 서비스는 제품 범위에 포함하지 않습니다.

## 기존 요구사항으로 구현한 것

| 사용자 흐름        | 기존 구현                                                | 지켜야 할 조건                        |
| ------------------ | -------------------------------------------------------- | ------------------------------------- |
| 종목 검색·분석     | 티커/회사명 검색, 5년 주간 OHLCV, 13주 이동평균·52주 YoY | 저장 전 조회와 저장 후 상세를 구분    |
| 키워드 분석        | Google Trends 조회, 지역·검색 유형별 분석 저장           | 이름이 같아도 조건이 다르면 별도 분석 |
| 키워드 × 종목 비교 | 분석별 종목 오버레이, 정규화 가격 비교, 정렬·삭제·최신화 | 비교 종목은 해당 분석에만 속함        |
| 반복 사용          | 저장 목록, 상세·표·커스텀 차트, Excel·PNG 내보내기       | 화면별 내보내기 범위와 기준을 명시    |
| 접근 제어·운영     | Supabase Auth, 사용자별 RLS, 읽기 전용 관리자 화면       | 사용자 데이터 격리와 관리자 접근 제한 |

기존 기술은 **Next.js 15 · React 19 · TypeScript · Tailwind CSS v4 · shadcn/ui · Recharts**,
**Supabase Auth/PostgreSQL**, **Upstash Redis REST**, **Yahoo Finance · pytrends**입니다.
기존 API와 데이터 흐름은 [TRD](./docs/TRD.md)에 정리했습니다.
위 표는 구현 기능 설명이며 현재 배포의 모든 기능을 재검증했다는 의미는 아닙니다.

## 누구를 위해 새로 만드나요?

[페르소나](./docs/PERSONAS.md)는 설계 가정이며 실제 사용자 조사 결과가 아닙니다.

| 사용자                          | 묻는 것                                            | 서비스의 답                                             |
| ------------------------------- | -------------------------------------------------- | ------------------------------------------------------- |
| **정민서 · 직장인 테마 투자자** | "요즘 뜨는 테마, 어떤 종목이 진짜 같이 움직였지?"  | 카드로 저장하면 매일 갱신되고, 관계를 한 문장으로 알림  |
| **박준호 · 리서치 실무자**      | "검색량이 먼저 움직였나? 보고서에 쓸 근거가 되나?" | 기간 직접 입력, 시차·표본·판정 기준 공개, PNG 내보내기  |
| **김소연 · 입문 투자자**        | "무엇부터 봐야 하지?"                              | 요즘 많이 보는 키워드, 관계 높은 키워드 찾기, 쉬운 문장 |
| **엄태인 · 1인 개발·운영자**    | "새벽에 안 일어나도 버티나? 다시 만들 수 있나?"    | 자동 복구, 휴대폰 알림, 코드로 만드는 인프라            |

## 무엇이 달라지나요?

| 지금                     | 새 제품                                                   |
| ------------------------ | --------------------------------------------------------- |
| 주 단위, 눌러서 최신화   | 일 단위로 매일 자동 갱신 (Google 관심도만 주 1회)         |
| 미국 종목, Google Trends | 국내 전 종목과 미국 종목, ETF·ETN, 네이버와 Google 관심도 |
| 겹쳐 보고 눈으로 판단    | 시장 영향을 뺀 관계 판정과 근거                           |
| 비교 대상을 직접 찾기    | 관계 높은 키워드/종목 찾기                                |
| 이메일 가입              | Google·카카오·네이버 로그인                               |

관계 문장은 지난 기간의 요약이며 예측이나 투자 조언이 아닙니다. 전체 요구사항은 [PRD](./docs/PRD.md), 화면 규칙은 [화면 명세](./docs/UI_SPEC.md)에 있습니다.

<img src="./docs/assets/readme/renewal-home-desktop.png" alt="Figma 홈 초안. 주간 브리핑, 관심 종목, 관심도 시그널을 배치한 데스크톱 화면" width="76%"> <img src="./docs/assets/readme/renewal-home-mobile.png" alt="Figma 모바일 홈 초안. 이번 주 변화를 세로로 확인하는 화면" width="22%">

_화면 결정 전에 그린 Figma 초안입니다. 수치는 예시이고 새 화면 명세에 맞춰 고칠 예정입니다._

## 구조는 왜, 어떻게 바꾸나요?

### 기존 구조 — 웹에서 조회·계산·저장까지 연결

![기존 구조. 사용자 요청을 Next.js가 처리하고 Supabase 인증·DB, Redis 캐시, Yahoo Finance와 Python Trends 함수에 연결](./docs/assets/readme/architecture-legacy.svg)

빠르게 기능을 구현할 수 있는 구조로 시작했습니다. 다만 외부 수집의 지연·요청 제한을 웹 요청 안에서 다루고,
인증·저장·분석·공급자 연결이 웹 런타임에 모여 있습니다. 고도화에서는 이 책임을 명시적으로 나눕니다.
대규모 트래픽을 이미 해결했다는 주장이나 측정하지 않은 성능 향상을 근거로 삼지는 않습니다.

### 새 구조 — 서비스마다 책임과 데이터를 나눔

```mermaid
flowchart LR
  U[브라우저] --> W[web<br/>Next.js]
  U --> AU[auth<br/>Java]
  W --> G[api-gateway<br/>Java]
  G --> AN[analysis<br/>Java]
  G --> M[market-data<br/>Go]
  G --> T[trend-data<br/>Go]
  G --> I[insight<br/>Go]
  AN -. 구독 알림 .-> Q[(RabbitMQ)]
  Q -.-> M
  Q -.-> T
  M -. 갱신 알림 .-> Q
  T -. 갱신 알림 .-> Q
  Q -.-> I
```

| 서비스                      | 맡는 일                                               |
| --------------------------- | ----------------------------------------------------- |
| `web`, `api-gateway`        | 화면과 세션, 토큰 검증과 요청 속도 제한               |
| `auth`                      | 소셜 로그인과 토큰 발급                               |
| `analysis`                  | 사용자의 보관함                                       |
| `market-data`, `trend-data` | 주가와 관심도 수집. 같은 데이터는 한 번만 받아서 공유 |
| `insight`                   | 관계 계산과 찾기                                      |

운영은 Oracle Cloud 서울의 k3s 두 노드에서 하고 Argo CD로 배포할 계획입니다.
MSA와 인프라를 실제로 운영해 보는 것도 이 프로젝트의 목적입니다. 그만큼 운영할 것이 늘어난다는 점을 알고 골랐습니다.
자세한 그림은 [아키텍처 개요](./docs/architecture/OVERVIEW.md), 이유와 고르지 않은 대안은 [결정 기록](./docs/adr/README.md)에 있습니다.

## 이 저장소에 지금 있는 것

```text
stock-insight/
├── src/            # Next.js 화면과 옛 서버 기능 (services/web으로 옮길 예정)
├── api/            # 옛 Google Trends 수집 함수 (지울 예정)
├── contracts/      # 새 서비스의 API·이벤트 약속서와 지표 정답 데이터
├── services/       # 옛 구조의 Java 서비스와 Python 수집기 (쓸 부분만 옮기고 지울 예정)
├── infra/local/    # 옛 구조의 로컬 실행 환경
├── migrations/     # 옛 Supabase DB 변경 이력
└── docs/           # 새 제품의 기준 문서와, "대체됨"이라고 표시한 옛 기록
```

새 서비스 7개는 모두 이 저장소의 `services/` 아래에 만들고, 빌드와 배포는 서비스마다 따로 합니다. 폴더 구조와 이유는 [ADR-0024](./docs/adr/0024-monorepo.md)에 있습니다.
기존 계정과 데이터는 옮기지 않습니다. 지표 계산식은 옛 TypeScript 결과로 만든 정답 데이터와 비교해 확인합니다.

## 어디까지 진행했나요?

| 구분        | 상태                                                                                                                   |
| ----------- | ---------------------------------------------------------------------------------------------------------------------- |
| 기존 서비스 | 종목·키워드·비교·저장·인증 구현, `prod` 데모 제공                                                                      |
| 새 제품     | 요구사항, 화면 규칙, 구조, API 약속서를 확정. 구현 전                                                                  |
| 다음 할 일  | 폴더 재구성 → 자동 검사와 로컬 실행 → 로그인과 데이터 수집. 진행 상태와 전체 순서는 [로드맵](./docs/ROADMAP.md)에 있음 |

## 로컬 실행과 검증

Node.js **24 이상**을 사용합니다. 실행할 브랜치와 인증 모드를 먼저 선택합니다.

<details>
<summary><strong>기존 Supabase 방식 · prod 데모와 같은 계열</strong></summary>

기존 방식의 코드 경로가 남아 있습니다. 프로젝트 루트에서 실행합니다.

```bash
npm ci
cp .env.example .env.local
# .env.local에 실제 프로젝트 값 입력
npm run dev
```

필수 환경변수는 `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY`,
운영의 `PYTRENDS_INTERNAL_SECRET`입니다. 관리자·캐시 설정은 [환경변수 예시](./.env.example)를 참고합니다.
실제 키·비밀번호는 커밋하지 않습니다.

`next dev`만으로 `api/pytrends.py`는 실행되지 않습니다.
Python 수집 함수까지 동작시키려면 Vercel 함수 런타임이 별도로 필요합니다.
Python 의존성은 루트의 `requirements.txt`를 사용합니다.

Vercel 자동 배포는 `develop`과 `prod`에서만 켜져 있습니다(`vercel.json`).
작업 브랜치의 미리보기는 Preview 환경의 Supabase 값을 채울 때까지 꺼 둡니다.

</details>

<details>
<summary><strong>옛 전환용 OIDC·MSA 경로 · 별도 설정과 런타임 필요</strong></summary>

[로컬 인프라 안내](./infra/local/README.md), [웹 OIDC 설정](./docs/architecture/WEB_OIDC_TRENDS.md)을 따릅니다.
설정 예시는 `infra/local/.env.example`, `infra/local/web.env.example`입니다.

`WEB_AUTH_MODE=oidc`는 기존 Supabase 경로와 다른 모드입니다. 현재는 신규 인증·작업 경로를 제공하고
기존 저장 API는 501로 차단합니다. 기존 서비스의 완전한 대체 모드가 아닙니다.
현재 PC의 Docker 복구·통합 실행은 보류되어 있습니다.

</details>

| 수동 명령                                    | 확인 범위                                               |
| -------------------------------------------- | ------------------------------------------------------- |
| `npm run check`                              | 웹 타입·린트·포맷·단위 검사                             |
| `npm run build`                              | 선택한 모드·환경변수로 Next.js 빌드                     |
| `npm run test:integration`                   | DB 통합 검사 — 실행 가능한 Docker 환경 필요             |
| `npm run test:e2e`                           | 기존 경로 브라우저 검사 — 계정·런타임 필요              |
| `npm run test:web-oidc`                      | Redis와 OIDC/Gateway fixture를 이용한 신규 웹 경로 검사 |
| `cd services && ./gradlew --no-daemon build` | Java 서비스 빌드·단위 검사 — Java 21 필요               |
| `cd services/trends-worker && uv run pytest` | Python worker 단위·계약 검사                            |

위 표는 **실행 방법**이며 이번 README 변경에서 명령 전체를 실행했다는 의미는 아닙니다.
GitHub Actions는 비활성화 상태를 유지하며 자동 워크플로를 추가하지 않습니다.

## 더 살펴보기

| 문서                                                                                                                                        | 읽을 내용                      |
| ------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| [PRD](./docs/PRD.md) / [페르소나](./docs/PERSONAS.md) / [화면 명세](./docs/UI_SPEC.md)                                                      | 무엇을 누구를 위해 만드는지    |
| [결정 기록](./docs/adr/README.md) / [아키텍처 개요](./docs/architecture/OVERVIEW.md)                                                        | 왜 그렇게 만드는지             |
| [로드맵](./docs/ROADMAP.md) / [GitHub 작업 규칙](./docs/GITHUB_WORKFLOW.md) / [Flyway 길라잡이](./docs/FLYWAY_GUIDE.md)                     | 어떤 순서와 방법으로 만드는지  |
| [디자인 시스템](./DESIGN.md)                                                                                                                | 색, 글꼴, 표시 규칙            |
| [TRD](./docs/TRD.md) / [API 규칙](./docs/API_CONVENTIONS.md) / [전환 기록](./docs/architecture/MIGRATION_STATUS.md) / [UI 기록](./docs/ui/) | 옛 코드의 설명과 기록 (대체됨) |

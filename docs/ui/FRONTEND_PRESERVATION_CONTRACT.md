# 화면과 기능 보존 계약

이슈 #61 · 최초 조사 2026-10-11(`716b9f9`) · 갱신 2026-12-23(`517f080`).

기존 제품이 제공하는 화면·흐름·데이터 규칙을 소스 기준으로 정리한 목록이다.
화면이나 서버 구조를 바꿀 때 빠진 기능이 없는지 확인하는 기준으로 쓴다.
계산·결측·기간 규칙을 의도적으로 바꾸기로 결정했다면 그 결정을 따르고 이 문서를 함께 고친다.
현재 확정된 차이는 결측 처리다. 아래 표는 종목 요약 YoY를 0으로 채우는 현재 코드를 적은 것이고,
새 구조에서는 계산할 수 없는 값을 모두 null로 통일한다(2026-10-14 결정).
소스 조사 문서이며 실제 저장 데이터나 전체 스택에서 동작을 검증했다는 뜻이 아니다.

## 1. 제품 경로 전체 목록

로그인 이후 제품 경로와 인증 경로는 18개다. 공개 안내 3개와 개발 미리보기 6개는 표 아래에 따로 적는다. 경로 변경을 구현할 때는 기존 URL,
검색 조건, 저장 ID와 복귀 목적지를 보존하거나 명시적인 호환 이동을 제공해야 한다.

| 경로                                         | 현재 역할과 핵심 행동                                    | 보존할 연결                                    |
| -------------------------------------------- | -------------------------------------------------------- | ---------------------------------------------- |
| `/`                                          | 종목·키워드 분석 진입                                    | 두 저장 목록으로 이동                          |
| `/login`                                     | 레거시 이메일/OAuth 또는 OIDC 로그인                     | 안전한 내부 next, 실패 안내                    |
| `/signup`                                    | 레거시 가입; OIDC에서는 로그인으로 이동                  | 가입·인증 공급자별 처리                        |
| `/set-password`                              | 레거시 비밀번호 설정; OIDC에서는 로그인으로 이동         | 인증 후 설정, 공급자별 처리                    |
| `/search`                                    | 티커·회사명 검색과 후보 선택                             | 주가 조회 결과로 이동                          |
| `/stock-analysis`                            | 관심 종목 목록, 검색·등락 필터, 편집·삭제·순서 변경      | 추가, 저장 상세, 사용자 순서                   |
| `/stock-analysis/search`                     | 저장 전5년 주간 주가 조회, 지표·차트·저장                | ticker/period/interval, 조회 표                |
| `/stock-analysis/search/table`               | 저장 전 주간 표, 정렬·더 보기·Excel                      | 조회 차트로 복귀, 같은 조건                    |
| `/stock-analysis/[id]`                       | 소유한 저장 종목 상세, 지표·차트·연결 키워드·주간 데이터 | 저장 ID, 목록 복귀, 비교 preview               |
| `/stock-analysis/[id]/table`                 | 소유한 저장 종목 전체 주간 표·Excel                      | 같은 저장 상세로 복귀                          |
| `/keyword-analysis`                          | 저장 키워드·조건·연동 종목 목록, 편집·정렬·갱신·삭제     | 키워드와 분석별 상세, 새 조회                  |
| `/keyword-analysis/new`                      | 키워드·지역·검색 유형 입력                               | 조건을 조회 URL로 전달                         |
| `/keyword-analysis/search`                   | 관심도 조회·차트·기간 필터·저장과 저장 결과 복원         | keyword/geo/timeframe/gprop, 저장 조건         |
| `/keywords/search`                           | 호환 진입 경로                                           | `/keyword-analysis/new`로 redirect             |
| `/keywords/[keywordId]`                      | 소유 키워드의 조건 분석·주가 비교                        | region/searchType, 임시 preview, 저장 오버레이 |
| `/keywords/[keywordId]/overlays/[overlayId]` | 소유 키워드에 속한 저장 주가 연동 상세                   | 부모 키워드와 오버레이 ID                      |
| `/admin`                                     | 관리자 운영 요약                                         | 미인증 로그인 이동, 비관리자404                |
| `/trends-jobs`                               | OIDC 작업 요청·조회·재분석·삭제, 결과 차트·표            | CSRF, 작업 ID·세대, 폴링 중단                  |

근거는 `src/app/(app)`, `src/app/(auth)`, `src/app/(msa)`의 각 `page.tsx`다.
목록 설명의 오래된 주석 대신 실제 렌더링 컴포넌트와 링크를 기준으로 조사했다.
공개 안내 경로는 `src/app/(public)`의 3개이며 두 인증 모드 모두 로그인 없이 열린다.
`/guide`는 서비스 사용법, `/renewal`은 리뉴얼 안내이고 `/explore`는 `/`로 이동한다.
미들웨어는 `src/lib/guides/public-paths.ts`에 적힌 이 세 경로만 통과시키며 하위 경로와 API는 계속 보호한다.

개발 전용 경로는 `/design-preview/components`, `/design-preview/shell`,
`/design-preview/custom-charts`, `/design-preview/stock-list`,
`/design-preview/stock-edit`, `/design-preview/stock-detail`이다.
이는 고정 presentation 데이터의 검증 도구이며 제품 기능이나 실제 저장 데이터가 아니다.
`src/middleware.ts`는 해당 경로를 개발 모드에서만 허용하고 운영 모드에서는404로 차단한다.

## 2. 핵심 사용자 흐름

| 흐름             | 현재 연결                                                                    | 새 설계에서 유지할 결과                                      |
| ---------------- | ---------------------------------------------------------------------------- | ------------------------------------------------------------ |
| 종목 탐색        | 검색 → 후보 선택 → 조회 차트 ↔ 조회 표 → 명시적 저장 → 관심 목록 → 저장 상세 | 조회와 저장을 구분하고 중복 저장·실패를 설명                 |
| 저장 종목 확인   | 관심 목록 → 저장 상세 → 기간/시리즈·PNG → 최근 주간/전체 표·Excel            | 같은 소유 데이터와 계산 결과를 차트·표·파일에 사용           |
| 관심도 탐색      | 새 키워드 입력 → 조건 조회 → 기간 필터 → 저장 → 키워드 목록                  | 조회 조건과 화면 표시 기간을 혼동하지 않음                   |
| 조건별 비교      | 키워드 목록 → 조건 상세 → 임시 주가 비교 또는 오버레이 저장 → 연동 상세      | 오버레이를 해당 분석에만 연결, 임시 비교는 저장하지 않음     |
| 데이터 관리      | 목록 편집 → 대상 선택 → 삭제 확인 또는 순서 변경; 조건/연동별 갱신           | 취소 시 데이터 유지, 성공/부분 실패를 구분, 부모·소유권 유지 |
| OIDC 비동기 수집 | 로그인 → 작업 생성 → 대기/실행 → 완료 또는 실패 → 재분석/삭제                | 늦은 결과·이전 세대가 최신 화면을 덮지 않음                  |

근거: `src/components/stock/dashboard-client.tsx`,
`src/components/keyword/keyword-search-page/keyword-search-page-client.tsx`,
`src/components/keyword/keyword-trends/keyword-trends-client.tsx`,
`src/components/keyword/keyword-trends/my-keywords-client.tsx`,
`src/components/trends-jobs/trends-jobs-client.tsx`.

## 3. 인증과 데이터 보존 경계

현재 인증 모드의 기능 차이는 새 화면 설계에서 반드시 드러내야 한다.
레거시 모드의 제품 페이지는 로그인 필요 상태이며 서버 셸도 사용자를 검증한다.
공개 조회처럼 보이는 주가 조회 페이지를 비로그인 사용 가능 기능으로 분류하지 않는다.
보호 API의 미인증 응답은401이고 관리자 화면은 권한이 없으면404다.
근거: `src/middleware.ts`, `src/server/app-shell-data.ts`, `src/app/(app)/admin/page.tsx`.

OIDC 모드는 로그인 후 `/trends-jobs`와 허용 작업/로그아웃 API를 제공한다.
기존 저장 API는501 `LEGACY_PATH_NOT_MIGRATED`, 기존 제품 페이지는 작업 화면으로
이동한다. 이 모드에서 저장 종목·키워드·관리자 화면을 제공한다고 표시하면 안 된다.
`/signup`과 `/set-password`는 로그인으로 이동한다. 공급자 가입·비밀번호 관리와
레거시 계정 매핑은 새 인증 이전 설계에서 명시적으로 해결해야 한다.
Supabase·Vercel은 대상 의존성이 아니지만 현재 남은 레거시 동작은 보존 대상이다.

| 계약        | 보존 기준                                                                                              | 근거                                                                                                                     |
| ----------- | ------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| 소유권      | 검증된 사용자 범위 조회·저장·갱신·삭제, 부모 분석/키워드 관계 검증; 숨긴 버튼만으로 접근 제한하지 않음 | `docs/architecture/DOMAIN_BOUNDARIES.md`, `src/server/stock-search-service.ts`, `src/server/keyword-analyses-service.ts` |
| 저장        | 소유자/티커, 정규화 키워드와 분석 조건의 중복 규칙, UUID·갱신 시각·순서·연결 유지                      | `docs/architecture/DOMAIN_BOUNDARIES.md`                                                                                 |
| 기간        | 주가는5Y/1wk 조회, 표시 기간과 저장 원본을 구분; ISO 주·완료 주 유지                                   | `src/server/cached-stock-service.ts`, `src/lib/calculations.ts`                                                          |
| 계산        | 기존 TypeScript 결과가 호환 기준; MA13 최소13주, MA13 기반52주 YoY 최소65주                            | `src/lib/calculations.ts`, `src/lib/indicators.ts`                                                                       |
| 결측        | 0과 결측을 구분하고 이유 제공; 기존 종목 요약의0 fallback과 주간 null을 임의 통합하지 않음             | `src/lib/calculations.ts`, `src/lib/stock/detail-summary.ts`                                                             |
| 내보내기    | 차트 PNG, 전체 원본의 Excel4열·파일명 유지; 화면6주/필터가 원본 파일을 축소하지 않음                   | `src/lib/export/excel.ts`, `src/lib/export/image.ts`, `src/components/stock/stock-weekly-card.tsx`                       |
| 세션        | token을 클라이언트 props/응답으로 전달하지 않음, 서버 세션·로그아웃·CSRF·만료 유지                     | `docs/architecture/WEB_OIDC_TRENDS.md`, `src/server/oidc/session.ts`                                                     |
| 데이터 이전 | 디자인 변경으로 저장 데이터 삭제·초기화하지 않음; 실제 이전은 비교·cutover·rollback 별도 검증          | `docs/architecture/MIGRATION_STATUS.md`                                                                                  |

## 4. 화면 상태의 인수 기준

화면을 새로 만들거나 옮길 때 아래 상태를 빠짐없이 구분한다.

| 화면군         | 반드시 구분할 상태와 행동                                                                                                  |
| -------------- | -------------------------------------------------------------------------------------------------------------------------- |
| 검색·저장 목록 | 초기 빈 목록, 검색 결과 없음, 필터 결과 없음, 로딩, 오류, 저장 중·중복 저장, 오래된 데이터; 필터 초기화와 최초 추가를 구분 |
| 상세·차트·표   | 데이터 없음, 최소 주수 부족, null/0/양수/음수, 시리즈 비활성 이유, 기간 전환, 가로 표 스크롤, 전체 파일 내려받기 중/실패   |
| 편집·삭제      | 선택 없음/전체/일부, 취소, 확인, 처리 중, 실패·부분 성공, 완료; 중복 요청 방지와 초점 복귀                                 |
| 비교·분석      | 연결 없음, 임시 비교, 저장 연동, 조건 전환, 갱신 중·실패, 부모/소유 데이터 없음                                            |
| 인증·운영      | 로그인 실패, 만료·재인증, 가입/설정 모드 차이,401/404/501/503; 실제 미이관 기능을 성공처럼 표시하지 않음                   |
| 수집 작업      | 대기/실행/완료/실패/만료·삭제, 결과 없음, 재분석 새 세대, 폴링 취소·이탈, CSRF 거부                                        |

모바일은 주요 행동의44px 터치 영역, 자연스러운 한글 줄바꿈, 차트 축·표 데이터
잘림 방지와 명확한 스크롤 소유권을 확인한다. 키보드 초점·label·alert/status·
reduced-motion·light/dark도 공통 상태에 포함한다. 색·글꼴·수치 토큰은 `DESIGN.md`를 따른다.

# StockInsight 디자인 시스템

> 토큰과 글꼴은 새 화면에서도 쓴다. 화면 구성과 차트 규칙이 이 문서와 다르면 [화면 명세](./docs/UI_SPEC.md)를 따른다. 새 화면의 Figma 링크도 화면 명세 10장에 있고, 이 문서에 적힌 화면 노드는 Figma의 "이전 화면"이다.

## 1. 구현 계약과 범위

확정된 StockInsight UI 리디자인 명세 §1을 토큰 원본으로 사용한다.
Figma [Foundations](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o?node-id=2-2),
[상태·공유·계정 패턴](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o?node-id=15-2366)이 대응 참조다.
UI-1은 기존 화면의 토큰·글꼴과 D2를 적용했다. UI-2는 명세 §2·§3의 공통 컴포넌트와
숫자 표시 도우미·개발 미리보기를 추가한다. 제품 화면 구조는 후속 단계다.
Pretendard는 Figma의 대체 표시 글꼴보다 우선한다.

## 2. 색상

원본은 `src/app/globals.css`다. `:root, .light`는 라이트, `.dark`는 다크다.
하위 `.light`는 다크 안에서도 라이트 토큰을 사용한다. 차트·SVG도 CSS 변수를 참조한다.

| CSS 변수             | Dark    | Light   |
| -------------------- | ------- | ------- |
| --background         | #0B0D12 | #F3F4F6 |
| --card               | #12151C | #FFFFFF |
| --surface-raised     | #1A1E27 | #F1F3F5 |
| --surface-sunken     | #0E1116 | #F8F9FA |
| --overlay            | #05070A | #0B0D12 |
| --border-subtle      | #1D222C | #EBEDF0 |
| --border             | #272D39 | #DFE2E7 |
| --border-strong      | #3A4252 | #C4C9D2 |
| --foreground         | #E9ECF1 | #12151C |
| --text-secondary     | #A7B0BF | #4A5261 |
| --text-tertiary      | #8590A3 | #656D7B |
| --primary-foreground | #FFFFFF | #FFFFFF |
| --primary            | #7A45F0 | #6B3FE8 |
| --brand-hover        | #8B5CF6 | #5A30D6 |
| --brand-subtle       | #221A40 | #F1EDFF |
| --brand-text         | #C0A8FF | #5A30D6 |
| --up                 | #FF5B67 | #CF2238 |
| --up-subtle          | #361B21 | #FDEDEF |
| --down               | #5A97FF | #1F63D6 |
| --down-subtle        | #16243F | #E8F0FD |
| --warning            | #F2B33D | #9A6100 |
| --warning-subtle     | #33280F | #FFF3D6 |
| --success            | #34D399 | #0E7C4F |
| --success-subtle     | #11291D | #E1F5EA |
| --danger             | #FF7A45 | #B93C0B |
| --danger-subtle      | #3A1F14 | #FFEEE6 |
| --chart-interest     | #B38AFA | #7A45F0 |
| --chart-price        | #E9ECF1 | #1A1E27 |
| --chart-ma13         | #F2B33D | #C78100 |
| --chart-series-a     | #2DD4BF | #0D9488 |
| --chart-series-b     | #FB923C | #EA6A0A |
| --chart-series-c     | #F472B6 | #DB2777 |
| --chart-grid         | #1B2029 | #ECEEF2 |

새 화면에서 더 쓰는 변수다. Figma에는 있고 코드에는 5-A에서 넣는다.

| CSS 변수                   | Dark    | Light   | 쓰임              |
| -------------------------- | ------- | ------- | ----------------- |
| --chart-keyword-2          | #C94FE0 | #A93BC9 | 두 번째 키워드 선 |
| --chart-keyword-3          | #F9A8D4 | #C2418F | 세 번째 키워드 선 |
| --relation-opposite        | #2DD4BF | #0F766E | 반대 방향 관계    |
| --relation-opposite-subtle | #11302D | #E3F5F2 | 반대 방향의 배경  |

첫 번째 키워드는 --chart-interest를 쓴다. 종목이 여러 개면 색 대신 실선·점선·짧은 점선으로 나누므로
--chart-series-a/b/c는 새 화면에서 쓰지 않는다.

shadcn 매핑: background=canvas, foreground=text/primary, card/popover=surface,
primary=brand/primary, primary-foreground=흰색, secondary/muted/accent=surface-raised,
muted-foreground=text/secondary, destructive=danger, border/input=border/default,
ring=brand/primary. chart-1~5는 interest/series-a/series-b/series-c/ma13이다.
sidebar=surface, sidebar-accent=brand/subtle, sidebar-accent-foreground=brand/text,
sidebar-border=border/subtle이다. 추가 변수도 Tailwind color 유틸리티에 등록한다.

상승은 up(빨강), 하락은 down(파랑), 관심도는 보라다. 오류·삭제는 danger(주홍)다.
0·결측은 사용자가 정정한 D7에 따라 text/secondary다(Figma Flat 상태).
등락 표시의 색은 ChangeBadge/ChangeText에서만 정한다. 화면별 연결과 YoY 막대는 후속 단계다.
UI-1의 기존 YoY 단색은 up, open/high/low는 series-a/b/c를 사용한다.
기존 계산·차트 구조를 유지한다. 밝은 PNG 프레임과 워터마크는 UI-9 범위다.

## 3. 글꼴과 타이포그래피

Pretendard Variable 1.3.9의 패키지 dynamic subset CSS를 import해 자체 호스팅한다.
스택: "Pretendard Variable", Pretendard, -apple-system, BlinkMacSystemFont, system-ui, Roboto, "Helvetica Neue", "Segoe UI", "Apple SD Gothic Neo", "Noto Sans KR", "Malgun Gothic", "Apple Color Emoji", "Segoe UI Emoji", "Segoe UI Symbol", sans-serif.
mono는 ui-monospace, SFMono-Regular, Menlo, monospace다.
숫자 셀·KPI·배지·축에는 tabular-nums를 사용한다.

| 스타일      | 크기/행간 px | 굵기        | 자간     |
| ----------- | ------------ | ----------- | -------- |
| Display     | 32/42        | 700         | -2%      |
| Heading     | 24/32        | 700         | -1.5%    |
| Heading     | 20/28        | 600         | -1%      |
| Title       | 16/24        | 600         | -0.5%    |
| Title       | 14/20        | 600         | -0.3%    |
| Body        | 14/22        | 400/500     | -0.3%    |
| Body        | 13/20        | 400/500     | -0.2%    |
| Caption     | 12/16        | 400/500     | 0        |
| Overline    | 11/14        | 600         | +3%      |
| Num Display | 40/48        | 600         | -2.5%    |
| Num         | 28/36, 20/28 | 600         | -2%, -1% |
| Num         | 16/24, 14/20 | 500         | 0        |
| Num         | 13/20, 12/16 | 400/500/600 | 0        |

모바일 축과 본문은 12px 이상이다. 화면별 타이포와 숫자 표시는 후속 단계다.

## 4. 간격과 레이아웃

간격은 2/4/6/8/12/16/20/24/32/40/48px, 기본 단위4px다.
반경 sm/md/lg/xl/full은 6/10/14/20/999px, --radius는 10px다.
버튼·입력은 md, 카드 lg, 모달 xl, 배지·토글 full이다.
Card 그림자는 0 1px 2px rgba(0,0,0,.06), 대부분 카드에는 테두리만 쓴다.
Popover·모달·드롭다운은 0 16px 40px -8px rgba(0,0,0,.24), 0 2px 6px rgba(0,0,0,.12)다.

후속 셸: ≥1024px 사이드바240, 상단바64, 패딩 좌우32/위28/아래48, 섹션 간격24.
<1024px 헤더52, 탭86(safe-area 포함), 본문 좌우16, 주요 행동 줄64.
터치 영역44×44 이상, 세그먼트·토글 높이36 이상이다. UI-1은 기존 레이아웃을 유지한다.

UI-3는 명세 §6.1·§6.12와 Figma Sidebar 8:3, Topbar 8:146, 모바일 16:2795,
계정 메뉴 39:4928을 적용한다. 로고32px·내비38px/반경10/아이콘20,
관심 종목 사용자 순서 앞5개·데이터 기준 카드·미갱신 배지·프로필을 구성한다.
메뉴 폭300px, 모바일 계정은 아래 시트와 포커스 복귀를 제공한다.
상단바 검색·새 분석·모바일 검색은 UI-8 전까지 기존 조회 경로를 사용한다.
OIDC 축소 셸은 서버 displayName과 POST/hidden csrf 로그아웃을 유지하고 저장 링크는 표시하지 않는다.
종목 순서는 기존 stock-sort-order 키와 id→index 형식을 공유하며 같은 탭과 다른 탭 변경을 반영한다.
원본 시계열을 셸 클라이언트에 전달하지 않고 서버에서 요약한다.

## 5. 컴포넌트와 상태

UI-5a 커스텀 차트 모달은560px·반경20·패딩24, 최대 화면 높이90dvh다.
헤더·본문·푸터를 분리하고 본문이 스크롤을 소유한다. 모바일은 화면 좌우16px를 남기고
기간 입력과 시리즈 설명·푸터를 줄바꿈한다. 기간 축소로 선택 해제된 시리즈는
동일 위치의 상태 문구로 이유를 알린다. 저장 키와 customChartUpdated 이벤트를 유지한다.

기존 shadcn/Radix Button/Input/Card/DropdownMenu를 재사용한다.
hover·focus·disabled·오류·빈 상태를 구분한다.
비활성은 40% 불투명도와 cursor-not-allowed, 포커스는 배경색 간격2px + 브랜드 링2px다.
UI-2는 명세 §2의 공통 primitive와 개발 전용 미리보기를 구현한다.
Button md=36/14/10px, sm=30/10/8px, 모바일=44px. 아이콘16px·간격6px.
Primary는 brand/primary-hover, Secondary는 raised/default border, Ghost는 raised hover,
Danger는 danger-subtle/danger이며 hover 테두리를 사용한다. 기존 variant 이름은 호환 별칭으로 유지한다.
Segmented는 raised 트랙(반경10·패딩3), 항목28px(모바일36)·반경8·좌우12,
선택 brand-subtle/brand-text/600. Tabs는44px·활성밑줄2px. SelectChip은32px·반경8.
SearchField는38px·raised·검색 아이콘·데스크톱 Kbd, TextField는44px·연결 라벨/설명/오류.
Checkbox는18px·반경5·brand 선택. StatusBadge는22px·full·좌우8·선택적6px점.
ChangeBadge는22px·반경6·좌우6·13px/500, ChangeText는배경없음. null은—와사유툴팁.
SeriesToggle은28px(모바일36)·full·10×3막대·aria-pressed. AlertBanner는반경12·패딩16/14.
MetricTile은반경14·패딩16·값20/28px. Sparkline은목록96×32/카드폭×48·선1.5px·면14%,
최대52점이며 결측 구간을 잇지 않는다. TickerLogo는36/28px·2글자·해시색16%배경.
Kbd는20px·반경6·11px. Dialog는420px·반경20·패딩24·popover그림자·overlay60%.
Menu는반경12·패딩6·항목최소36px/반경8. 표헤더40·목록행64·데이터행44·subtle구분선.
컴포넌트별 명세 반경8/12/5는 공통 CSS 토큰으로 정의한다. 브랜드 테두리는 입력 focus·SelectChip 열림만,
danger 테두리는 Danger hover·오류 입력만 허용하는 명세 예외다. 키보드 링은2px/offset2px.
모션은 색·opacity 전환이며 reduced-motion에서 전환/진입을 끈다. 라디오·탭은 Radix의 키보드 규칙을 따른다.
숫자는 §3 기준: 등락2자리/U+2212/항상부호, 비율1자리, 관심도정수와/100,
차이p, 가격통화기호와2자리, 거래량K/M/B최대2자리, 주차ISO, null은대시.
기존 통화 유틸의 통화 판정과 계산은 유지하고 새 표시 도우미만 별도로 제공한다.

ThemeToggle은 해석된 모드의 반대 라이트/다크를 선택한다.
계정 메뉴의 화면 모드는 시스템/라이트/다크이며 기본값은 라이트다.
시스템은 prefers-color-scheme을 따르고 고정 선택은 브라우저에 저장한다.
이전 제거된 테마 저장값은 system으로 한 번 이전한다. 기존 OIDC 헤더의 사용자 이름에서도
화면 모드 메뉴를 제공한다. 새 셸의 계정 메뉴 배치는 UI-3에서 조립한다.

ChangeBadge/ChangeText, StatusBadge, MetricTile, Sparkline, Segmented,
SelectChip, AlertBanner, Kbd, TickerLogo, EmptyState, 표 행 variant는 UI-2 범위다.
작업 상태는 대기·실행·완료·실패를 글자로 표시하며 색상만으로 구분하지 않는다.

## 6. 상호작용과 보안

OIDC access/refresh token은 props나 브라우저 응답으로 전달하지 않는다.
서버의 displayName/csrf, 로그아웃 POST 폼과 CSRF 경계를 유지한다.
요청 시작 즉시 관련 컨트롤을 비활성화한다. 완료·실패 시 폴링을 중지한다.
새 요청·갱신·삭제·페이지 이탈 시 이전 요청을 취소하고 늦은 응답을 무시한다.
진행률을 추정 숫자로 표시하지 않는다. 오류는 관련 작업 가까이에 표시한다.
role="alert"와 aria-live를 유지한다. 테마 변경 중 전환은 끈다.

## 7. 접근성과 검증

키보드 조작, 연결된 label, 보이는 포커스, 읽을 수 있는 데이터 표를 유지한다.
테마 선택은 native radio group이며 화살표 키로 선택한다.
390/1440/1920px × light/dark와 지시서의 1280px를 확인한다.
토큰 값은 그대로 쓰되 실제 조합 대비는 확인한다. 명세의 대비 주장과 다르면
임의로 색을 바꾸지 않고 검증 부채로 기록한다.
UI-2 실측에서 다크 Primary hover의 #8B5CF6와 흰 글자는 약4.23:1이다.
지정 토큰과 지시서의4.5:1 기준이 충돌해 디자인 검토가 필요하다.

## 8. 검증 부채와 후속 단계

UI-4는 `src/lib/insights/`의 순수 표시 규칙을 추가한다. 기존 TypeScript 계산 함수는
이전 호환 기준으로 유지한다. 대표 분석은 5Y 조건의 표시 순서·갱신일·생성일 기준,
관심 급등은 YoY ≥20%, 둔화는 ≤−15%, MA13은13주·YoY는65주 미만이면 결측이다.
브리핑은 관심↑ 주가↓·급등·둔화 순 최대3개이며 새 데이터 수집을 하지 않는다.
완료 주는 기존 로컬 ISO 주 경계를 따르고 ISO 주차 연도를 사용한다.
이는 화면 표현을 위한 규칙이며 Spring 서비스나 클라우드 연동 완료를 뜻하지 않는다.

레거시 Supabase 없는 빌드·E2E는 기존 실패로 면제됐다. Docker 실제 서비스는
사용자 지시대로 보류하며 #24에 남긴다. fixture는 실제 Keycloak·Java·RabbitMQ
연동 통과가 아니다. 전체 화면 재구성과 하드코딩 유틸리티 교체는 UI-2~UI-10 범위다.
UI-1은 구조·문구·API·계산·인증 권한을 바꾸지 않는다.

## UI-5c 관심 종목 목록 계약

Figma Stock List Header 33:425·Row 33:505·Mobile Stock Row 11:172를 기준으로 한다.
표 헤더40px·행64px·좌우16px·간격12px·subtle 구분선, 숫자 우측 정렬이다.
종목36px 로고·14px 티커·12px 회사명, 종가96·전주88·괴리88·YoY80·
연결 관심도140·추이104·갱신56·메뉴44px다. 메뉴는 터치44px를 우선한다.
1280px에서는 추이 열을 숨기고 1440px 이상에서 표시한다. 1280px 미만은
로고·이름·56×24 추이·가격/등락·44px 메뉴의 모바일 행으로 전환한다.
모바일은 간격8px이며 추가 지표와 연결 키워드는 행의 메뉴에서 확인할 수 있다.
기준 주차는 서버 완료 주를 사용한다. 추가·편집은 목록 상단, 빈 상태는 공통 EmptyState다.
상승 빨강·하락 파랑·0/결측 secondary, 13주/65주 미만 지표는 결측 사유를 제공한다.
연결 키워드는 동일 사용자 저장 분석의 해당 ticker 오버레이에서만 찾으며 대표 조건 규칙을 따른다.
데이터가 없으면 ‘연결 없음’이고 고정 관심도를 제품에서 만들지 않는다.
새 동작과 색·가격 표시는 공통 컴포넌트·표시 함수를 재사용한다. 선택 상태는 배경과 체크로,
순서 변경은 손잡이와 키보드 링으로 표현한다. 링크 안에 버튼을 중첩하지 않는다.

## UI-5d 관심 종목 필터 계약

명세 §6.3·Figma Toolbar34:3344·Stale note34:3375·Mobile Segmented67:7290을 따른다.
검색은 티커·회사명 대소문자 무시, 전체/상승/하락은 전주 대비 부호 기준이다.
0·결측은 상승/하락에 넣지 않는다. 검색 중 개수는 검색에 맞는 종목 기준이고 사용자 순서를 유지한다.
검색38px·데스크톱280px, Segmented는 기존36/28px·모바일 폭 채움이다.
로컬 필터 입력에는 전역 검색의 ⌘K 안내를 표시하지 않는다. 편집 메뉴는 도구 줄 오른쪽이다.
검색/필터 결과가 비면 새 종목 추가 대신 ‘필터 초기화’를 제공한다. 편집 진입 시 검색과
등락 필터를 초기화하고 모든 종목을 표시해 전체 선택·정렬의 범위를 명확히 한다.
미갱신은14일 경과 기준, 저장된 갱신일 또는 조회일과 서버 기준 시각을 비교한다.
warning 점·문구·날짜를 함께 표시한다. 목록 원본이 비면 기존 빈 상태를 사용한다.
전체 최신화 실행은 UI-9 §6.10에서 연결하며 목록 정렬 선택·목록 Excel은 추가하지 않는다.

## UI-5e 종목 상세 요약

저장된 종목 상세는 공통 TickerLogo48px·통화/관심 종목 Badge·가격40px
(모바일32px)·ChangeText와 MetricTile5개를 사용한다.
MA13/YoY는13/65주 부족 시 결측, 거래량의 비교 기준0도 결측이다.
최고 종가·고점 대비·주간 고저 변동폭은 저장된 데이터에서 표시용으로 계산하며
기존 calculateMetrics 반환값은 변경하지 않는다. 모바일2열·xl5열이며
차트·레일·표·헤더 행동과 전체 모바일 배치는 후속 상세 단계에 남긴다.

## UI-5f 가격 차트 도구

가격 차트 제목·설명과1Y–5Y·직접 입력 팝오버, 시리즈 토글·PNG 아이콘을
공통 Segmented·Button·Popover·Tooltip으로 구성한다. 직접 입력은1–260 정수 주다.
기간 변경 시 종가만 유지하며13/65주 제한은 표시 기간과 실제 저장된 데이터에
함께 적용한다. 시리즈는 짧은 화면 문구와 기존 전체 접근성 이름을 사용한다.
상하 가격/YoY 플롯 구성과 모바일 축 공간은 후속 플롯 단계다.

## UI-5g 가격과 YoY 플롯

가격 영역은 모바일230px·데스크톱300px, YoY는110px이며 우측 가격 축64px을 사용한다.
종가는2px 선·6% 면 그라데이션, MA13은2px·5/3 점선이며 공통 chart 토큰을 따른다.
YoY는 양수 up·음수 down·결측 투명 막대이며 축 범위에0을 포함한다.
가격 축 상하12px 여백과 플롯 안쪽 최근 가격 라벨로 잘림·축 숫자 겹침을 막는다.
날짜로 두 플롯의 십자선을 동기화하고 하나의 주간 상세 툴팁에 ISO 주차·월~금과
선택된 시리즈의 소유 데이터를 표시한다. 차트 축·최근 가격은11px, 툴팁은12px이다.
기존13/65주 제한·기간 변경·시리즈·PNG 계약과 계산 함수를 유지한다.

## UI-5h 주간 데이터 카드

명세 §6.4와 Figma15:2663을 따른다. 카드 반경14·머리 패딩20/16·제목16/24,
보조12/16·표 헤더40·데이터행44·셀 좌우16이며 숫자는 우측 정렬한다.
최근6주를 최신순으로 보여주며 전체 보기와 Excel은 저장된 전체 데이터를 사용한다.
주차·시가·고가·저가·종가·등락률·거래량·MA13·52주 YoY의9열을 유지한다.
표 최소폭1040px·주차176px로 날짜와 숫자의 잘림을 막고 작은 화면에서는 표 영역만
가로 스크롤한다. 모바일 머리는 제목/설명과44px 행동을 두 줄로 나눈다.
결측 OHLC/거래량·첫 주/전주 종가0 등락률·13/65주 미만 지표는 대시다.
주간 등락은 원본의 직전 주로 계산하며6주를 자르기 전에 기존 MA13/YoY를 계산한다.
Excel은 기존 generateTableExcelFile의4열·파일명·전체 주간 데이터 계약을 유지한다.
전체 표의 기존 정렬/무한 스크롤과 상세 인증·소유자 조회는 유지한다.

## UI-5i 종목 상세 레일

Figma15:2604와 명세 §6.4를 따른다. 데스크톱 레일320px·본문 간격24px,
카드 간격16px·반경14·머리 패딩20/16·제목16/24·설명12/16이다.
연결 행은32px 해시 타일·키워드14px·조건12px·관심도13px·YoY12px을 사용한다.
좁은 화면에서는 차트 아래에 배치하며 행동 높이는44px이다.
비교 선택기는 데스크톱 popover·모바일 modal이며 소유 키워드 전체를 제공한다.
연결 유무와 무관하게 비교할 수 있고 선택 링크의 preview는 저장 없는 임시 비교다.
데이터 정보는 실제 저장 시각·통화와 서버 캐시 설정 요약만 표시한다.

## UI-5j 종목 상세 이동

상세 요약 앞의 내비게이션은 관심 종목 목록 복귀·가격 차트·주간 데이터 링크다.
공통 Ghost Button·Lucide16px·44px 터치 영역과8px 간격을 재사용한다.
좁은 화면에서는 줄바꿈하며 목록 복귀와 섹션 이동 그룹을 구분한다.
네이티브 fragment 링크를 사용해 주소·뒤로가기·키보드 동작을 유지한다.
목적지에는 tabIndex=-1과 scroll-margin-top96px(상단바64px+여유32px)을 적용한다.
새 스크롤 애니메이션이나 클라이언트 상태를 추가하지 않는다.
헤더 갱신·삭제 행동은 후속 단계다.

## 공개 안내 페이지 계약 · 이슈 #66

Figma 안내 페이지82:27의 서비스 사용법7장·리뉴얼6장과 로그인85:5747/85:5826을 따른다.
공개 목차 `/explore`, 사용법 `/guide`, 계획 `/renewal`은 인증 제공자 없이 읽는다.
본문 최대1200px·좌우24px/데스크톱48px, 카드 반경20·패딩20/32px, 간격24px다.
데스크톱 설명372px와 설명 그림을 나란히 두고1024px 미만은 세로로 쌓는다.
로그인은 데스크톱 소개와 인증 영역의2열, 작은 화면은 인증을 먼저 읽는1열이다.
Brand·Button·ThemeToggle과 기존 인증 폼을 재사용하며 색·글꼴은 기존 토큰이다.
안내 그림은 Figma SVG와 텍스트 패널로 구성하고 실제 데이터가 아님을 표시한다.
그림 속 저장·내보내기는 설명용 텍스트이며 실제 버튼처럼 포커스를 받지 않는다.
이전·다음·목차는 네이티브 링크, 주소의step으로 재방문·새로고침·뒤로가기를 지원한다.
자동 넘김·새 모션은 없다.44px 조작 영역·본문14/22·모바일 제목24/32를 유지한다.
키보드 포커스·라이트/다크·화면 폭별 검증과 부채는 docs/legacy/ui/PUBLIC_GUIDES.md에 기록한다.
기존 primary hover 대비 부채는 유지한다. 개인정보와 실제 계정 화면은 공개하지 않는다.

## 로그인·안내 경험 개편 · 이슈 #69

사용자 피드백으로 기존 Figma의2열 로그인 소개보다 간결한 로그인 중심 구성을 우선한다.
로그인은 white(card) 바탕·중앙420px·좌우24px·폼 아래 안내2개로 구성한다.
큰 홍보 제목·예시 그래프·중복 안내 제목은 제거한다. 안내 문구는 ~해요체다.
신규 방문 기본 테마는 light이며 명시적으로 저장한 사용자 테마는 보존한다.
안내 카드는 client state로 즉시 전환하며 카드·종류 이동에 history나 URL을 갱신하지 않는다.
최초 deep link는 호환하며 자동 재생하지 않는다. 이전/다음·목차·좌우 키·스와이프를 제공한다.
내비는 카드 밖 하단에 고정되는 sticky 구조로 긴 모바일 카드에서도 접근 가능하다.
beui expandable-tabs의 방향성 있는 패널 교체와 reduced motion 원칙을 참고한다.
기존 CSS/WAAPI로180ms translateX12px+opacity를 사용하고 새 모션 패키지는 추가하지 않는다.
전환 중 다음 입력은 기존 애니메이션을 취소하고 즉시 새 상태에 반응한다.
reduced-motion은 위치 이동 없이 즉시 표시한다. aria-live로 장수·제목을 읽는다.
제목·설명·도식은 공통 토큰과 기존 자산을 유지하며 검증 결과는 docs/legacy/ui/LOGIN_GUIDE_EXPERIENCE.md에 기록한다.

### 안내 프레임과 조작 위치 고정

이슈 #69 사용자 검토로 안내 종류·장수와 관계없이 같은 viewport 높이를 사용한다.
공개 헤더는 모바일76px·sm 이상92px이며 안내 본문은 남은100dvh 높이의 grid다.
종류 선택·스크롤 카드·80px 조작 줄·40px 안내 문구의4행으로 구성한다.
목차와 설명 카드 모두 min-height:0·overflow-y:auto로 내부에서만 스크롤한다.
이전·다음 버튼은 모바일96px·sm 이상112px 고정 폭,44px 높이로 끝 장 문구도 위치를 유지한다.
카드 변경 시 내부 스크롤을0으로 초기화하며 조작 영역은 애니메이션·스크롤에 포함하지 않는다.
대형 화면에서는 안내 프레임 최대 높이를860px로 제한해 내용 아래 과도한 빈 공간을 막는다.

### 안내 그래프의 주간 샘플과 상호작용

사용자 요청으로 반복되는 정적 SVG를 주간 정적 샘플을 렌더링하는 Recharts로 교체한다.
실제 시세·Google Trends 관측치가 아닌 명시적인 설명용 합성 데이터이며 API를 호출하지 않는다.
소개/키워드/가격지표/비교/내차트/주간변화/근거/모바일에 맞는 기간·대상·시리즈를 구성한다.
가격은 USD·관심도는0~100으로 축과 툴팁 단위를 분리한다. MA13은 기존 계산 함수를 쓴다.
차트 영역은260px 고정, SVG 토큰 chart-price/interest/ma13과 기존 grid·축 색을 재사용한다.
툴팁에 ISO 주차·날짜 범위·시리즈 값을 보여주고 선 토글·주차 range·접근 가능한 수치 표를 제공한다.
마우스·터치·키보드로 값을 확인하며 차트 조작이 카드 스와이프/좌우 키로 전파되지 않게 한다.
차트 애니메이션은 끄고 카드 프레임·하단 버튼 위치는 유지한다.

### 로그인 우선순위와 검증된 조작 안내

사용자 검토로 로그인은 중앙440px 카드·중립1px 테두리·패딩24/32·기존 shadow-card로 강조한다.
제목은32/42 bold의 «로그인», 주 행동은48px 높이와16px 글자로 계층을 명확히 한다.
서비스 안내는 기존 아이콘·제목·설명 행을 유지하고 강조한 로그인 카드 아래에 배치한다.
주차 range 라벨은 «주차 선택»으로 줄이고 검증하지 않은 터치 동작을 안내하지 않는다.

### 기존 이메일·Google 로그인 형식 복원

로컬 OIDC fixture와 기존 Supabase 인증을 혼동하지 않도록, 실제 공개 Supabase 설정으로
legacy 개발 서버를 띄워 기존 이메일·비밀번호·Google OAuth 폼을 검토한다.
폼은 연결된 이메일/비밀번호 라벨·44px 입력·48px 로그인 버튼·자동완성을 제공한다.
Google 버튼은 기존 OAuth callback/next를 유지하고 검색 이모지 대신 공식 Google SVG를 사용한다.
OIDC 전용 모드는 그대로 유지하며 인증 제공자 변경이나 접근 제어 제거는 하지 않는다.

## 공개 안내 탐색 간소화 · 이슈 #71

이전 계약의 목차 화면과 목차 진입을 제거한다. 중앙 장수 표시는 읽기 전용이다.
하단80px 조작 줄은 좌측·우측96px(sm112px) 슬롯과 중앙 장수로 유지한다.
첫 장은 이전 버튼, 마지막 장은 다음 버튼을 렌더링하지 않으며 빈 슬롯은 유지한다.
숨긴 버튼은 탭 순서와 접근성 트리에 남기지 않는다. 키보드·스와이프의 범위 제한은 유지한다.
공개 안내 헤더는 로고·테마·로그인만 제공하고 로고는 메인 /로 연결한다.
비로그인 사용자의 / 접근은 기존 인증 미들웨어가 /login으로 리다이렉트한다.

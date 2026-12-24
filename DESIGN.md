# StockInsight 디자인 시스템

색, 글꼴, 크기의 기준이다. 화면 구성과 차트 규칙은 [화면 명세](./docs/UI_SPEC.md)에 있고, 다르면 화면 명세를 따른다.

- Figma: [Foundations](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o?node-id=2-2), [Components](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o?node-id=2-3). 글꼴은 Figma의 대체 글꼴 대신 Pretendard를 쓴다.
- 코드: `services/web/src/app/globals.css`(토큰), `services/web/src/components/ui/`(부품)

## 1. 색

`:root, .light`가 라이트, `.dark`가 다크다. 차트와 SVG도 이 변수를 쓴다.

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
| --chart-grid         | #1B2029 | #ECEEF2 |

관계와 여러 키워드에 쓰는 색이다.

| CSS 변수                   | Dark    | Light   | 쓰임              |
| -------------------------- | ------- | ------- | ----------------- |
| --chart-keyword-2          | #C94FE0 | #A93BC9 | 두 번째 키워드 선 |
| --chart-keyword-3          | #F9A8D4 | #C2418F | 세 번째 키워드 선 |
| --relation-opposite        | #2DD4BF | #0F766E | 반대 방향 관계    |
| --relation-opposite-subtle | #11302D | #E3F5F2 | 반대 방향의 배경  |

- 첫 번째 키워드는 `--chart-interest`다. 종목이 여러 개면 색 대신 실선, 점선, 짧은 점선으로 나눈다.
- 상승은 빨강(`up`), 하락은 파랑(`down`), 관심도는 보라다. 오류와 삭제는 주홍(`danger`)이다.
- 관계의 방향에는 빨강과 파랑을 쓰지 않는다. 상승과 하락으로 읽힌다.
- 0과 빈 값은 `text-secondary`다.
- shadcn 이름은 background=canvas, card·popover=surface, secondary·muted·accent=surface-raised, destructive=danger, ring=primary다.

## 2. 글꼴

Pretendard Variable 1.3.9를 직접 제공한다. 나눠 둔 CSS를 써서 필요한 글자만 받는다.
스택: "Pretendard Variable", Pretendard, -apple-system, BlinkMacSystemFont, system-ui, Roboto, "Helvetica Neue", "Segoe UI", "Apple SD Gothic Neo", "Noto Sans KR", "Malgun Gothic", "Apple Color Emoji", "Segoe UI Emoji", "Segoe UI Symbol", sans-serif.
숫자에는 `tabular-nums`를 쓴다.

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

모바일의 축과 본문은 12px 이상이다.

## 3. 간격과 모양

- 간격은 2/4/6/8/12/16/20/24/32/40/48px이다.
- 둥글기 sm/md/lg/xl/full은 6/10/14/20/999px이다. 버튼과 입력은 md, 카드는 lg, 모달은 xl이다.
- 카드에는 테두리만 쓴다. 팝오버와 모달에는 `0 16px 40px -8px rgba(0,0,0,.24), 0 2px 6px rgba(0,0,0,.12)` 그림자를 쓴다.
- 1024px 이상은 옆 메뉴 240px과 상단바 64px, 그보다 좁으면 상단바 52px과 아래 탭을 쓴다.
- 손으로 누르는 곳은 44×44px 이상이다.

## 4. 부품

- 버튼은 36px, 작은 버튼은 30px, 모바일은 44px이다.
- 비활성은 불투명도 40%, 포커스는 배경색 간격 2px과 브랜드 링 2px이다.
- 모달은 반경 20, 안쪽 여백 24, 뒤 배경은 `overlay` 60%다.
- 화면 모드는 시스템, 라이트, 다크이고 처음에는 시스템을 따른다. 고른 값은 브라우저에 저장한다.
- 움직임은 `prefers-reduced-motion`이면 끈다.

## 5. 접근성

- 키보드로 모두 쓸 수 있고 포커스가 보인다. 입력에는 라벨을 연결한다.
- 색만으로 뜻을 전하지 않는다. 방향은 아이콘과 문장으로, 상태는 글자로도 보여 준다.
- 차트에는 이름을 붙이고, 값은 마우스 없이도 볼 수 있게 한다.
- 남은 문제: 다크에서 주 버튼에 마우스를 올린 색(`#8B5CF6`)과 흰 글자의 대비는 약 4.23:1로 4.5:1보다 낮다.

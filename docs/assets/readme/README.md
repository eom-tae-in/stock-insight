# README 시각 자료

## 구조도

| 파일                                                 | 설명                |
| ---------------------------------------------------- | ------------------- |
| [architecture-legacy.svg](./architecture-legacy.svg) | 기존 `prod` 구조    |
| [architecture.drawio](./architecture.drawio)         | 위 그림의 편집 원본 |

새 구조의 그림은 README와 [아키텍처 개요](../../architecture/OVERVIEW.md)에 Mermaid로 넣었다.

[diagrams.net](https://app.diagrams.net/)에서 **File → Open From → Device**로 `.drawio` 파일을 연다.
도형과 텍스트·연결선을 개별 편집할 수 있다. 그림을 바꿀 때 SVG도 함께 갱신한다.
GitHub에서 읽기 쉽도록 정적 SVG를 사용하고, 외부 폰트·스크립트·애니메이션에 의존하지 않는다.
색·글꼴은 저장소 `DESIGN.md`의 라이트 토큰과 Pretendard/시스템 대체 글꼴을 따른다.

## Figma 화면

2026-10-26에 아래 파일에서 읽기 전용으로 내보냈다. 디자인 원본은 수정하지 않았다.

파일: [StockInsight](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o)

| 이미지                                                 | 원본 노드                                                                      | 의미                        |
| ------------------------------------------------------ | ------------------------------------------------------------------------------ | --------------------------- |
| [renewal-home-desktop.png](./renewal-home-desktop.png) | [8:2](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o?node-id=8-2)         | 홈 주간 루틴 · Desktop Dark |
| [renewal-home-mobile.png](./renewal-home-mobile.png)   | [16:2795](https://www.figma.com/design/WEmeHbbzBqEfBxez9dMk9o?node-id=16-2795) | 짧은 확인 · Mobile          |

이미지의 수치·날짜·프로필은 Figma의 예시 데이터다. 실제 계정·서비스 데이터나 배포 화면을 캡처한 것이 아니다.
화면 결정(2026-10-14) 전에 그린 초안이다. 새 화면의 기준은 [화면 명세](../../UI_SPEC.md)다.

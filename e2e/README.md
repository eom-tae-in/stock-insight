# 전체 E2E

핵심 흐름 5개를 브라우저로 끝까지 확인하는 곳이다([ADR-0021](../docs/adr/0021-testing.md)). **아직 하나도 만들지 않았다.** 흐름의 기능을 완성하는 PR에서 함께 추가한다.

| 흐름                                             | 추가할 작업 | 상태 |
| ------------------------------------------------ | ----------- | ---- |
| [로그인](../contracts/flows/1-login.yaml)        | 3-A         | 없음 |
| [카드 저장](../contracts/flows/2-save-card.yaml) | 5-A         | 없음 |
| [함께 보기](../contracts/flows/3-compare.yaml)   | 5-A         | 없음 |
| [기간 입력](../contracts/flows/4-period.yaml)    | 5-A         | 없음 |
| [관계 찾기](../contracts/flows/5-discovery.yaml) | 5-A         | 없음 |

지금은 자동 검사가 전체를 Compose로 띄워 켜지는지와 DB 경계만 본다([로컬 실행](../infra/local/README.md)). 5-C에서 배포 설정을 만들면 k3d로 옮긴다.

# 부하 시험

여러 사람이 함께 쓸 때 어디가 먼저 느려지는지 재는 곳이다. 결과와 그때 고친 것은 [ADR-0039](../docs/adr/0039-load-test.md)에 있다.

**새로 띄운 로컬 k3d에만 쓴다.** 지어낸 데이터를 DB에 바로 넣고 요청을 많이 보내므로, 운영 서버와 공급원에는 쓰지 않는다. PR마다 도는 검사는 아니다.

| 파일        | 내용                                                                                                 |
| ----------- | ---------------------------------------------------------------------------------------------------- |
| `users.mjs` | 가짜 소셜 로그인으로 가입하고 로그인해 세션 쿠키를 `users.json`에 적는다                             |
| `seed.sh`   | 지어낸 종목 15,000개, 관심도 1,500개, 카드 약 46,000장을 넣는다                                      |
| `visit.js`  | 홈, 내 키워드, 상세, 일 보기, 검색, 근거 보기를 차례로 여는 사람들을 [k6](https://k6.io)로 흉내 낸다 |

## 실행

Docker, k3d, kubectl, Node.js가 필요하다. 저장소 맨 위에서 실행한다.

```bash
docker compose -f infra/local/compose.yaml build && deploy/k3d.sh up
docker update --cpus 1 k3d-stock-insight-server-0 k3d-stock-insight-agent-0   # 운영 서버처럼 CPU를 하나씩만 준다
kubectl -n stock-insight set env deployment/analysis POPULAR_KEEP=5m WEEKLY_MAIL_SCHEDULE=-   # 검사용 설정을 운영에 맞춘다
kubectl -n stock-insight rollout status deployment/analysis

node load/users.mjs 300
load/seed.sh
docker run --rm --network host --cpus 2 -v "$PWD/load:/load:ro" grafana/k6:2.4.0 \
  run -e PEOPLE=60 -e SECONDS=60 /load/visit.js
```

- `PEOPLE`은 함께 쓰는 사람 수다. 화면을 하나 열고 3~9초 쉰 뒤 다음 화면을 연다.
- 기준은 `visit.js`의 `thresholds`에 있다. 넘으면 k6가 실패로 끝난다.
- 전후를 비교하려면 파드가 같은 서버에 놓였는지 먼저 본다. `web`과 `market-data`가 한 서버에 모이는지에 따라 결과가 크게 달라진다. 다시 띄운 직후에는 더 느리다.
- 실패가 나오면 먼저 401인지 본다. 세션이 끝난 사람이 섞인 것이면 `users.mjs`를 다시 실행한다.

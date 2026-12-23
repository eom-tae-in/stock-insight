# 로컬 실행

서비스 7개와 PostgreSQL, RabbitMQ, Redis를 명령 하나로 띄운다. Docker가 필요하다. 저장소 맨 위에서 실행한다.

```bash
docker compose -f infra/local/compose.yaml up --build --wait   # 모두 준비될 때까지 기다린다
infra/local/check.sh                                           # 서비스 상태와 DB 경계 확인
docker compose -f infra/local/compose.yaml down                # 끄기. -v를 붙이면 데이터도 지운다
```

**지금 되는 것:** 모든 서비스가 켜지고 상태 확인에 답한다. `auth`, `analysis`, `market-data`, `trend-data`, `insight`는 기능이 없는 뼈대다. 로그인은 3-A에서 만들므로 `web`에서 로그인할 수 없고, 옛 화면의 저장 기능도 동작하지 않는다.

| 주소                     | 무엇                                                              |
| ------------------------ | ----------------------------------------------------------------- |
| <http://localhost:3000>  | `web`                                                             |
| <http://localhost:8080>  | `api-gateway`                                                     |
| <http://localhost:8081>  | `auth`                                                            |
| <http://localhost:15672> | RabbitMQ 관리 화면. 계정 `stock-insight`, 비밀번호 `local-only`   |
| `localhost:15432`        | PostgreSQL. DB와 계정 이름은 서비스 이름과 같다(`-`는 `_`로 바꿈) |
| `localhost:16379`        | Redis                                                             |

다른 서비스는 컨테이너끼리만 연결된다. 모든 포트는 이 컴퓨터에서만 열린다.

- 비밀번호는 로컬에서만 쓰는 기본값이 있다. 바꾸려면 `.env.example`을 `.env`로 복사한다.
- DB와 계정은 [`infra/postgres/init.sh`](../postgres/init.sh)가 처음 한 번 만든다. 이 파일을 고치면 `down -v`로 지우고 다시 띄운다. E2E와 운영도 같은 파일을 쓸 예정이다.
- 자동 검사가 PR마다 같은 구성을 ARM 러너에서 띄우고 `check.sh`를 실행한다.

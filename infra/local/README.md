# 로컬 실행

서비스 7개와 PostgreSQL, RabbitMQ, Redis를 명령 하나로 띄운다. Docker가 필요하다. 저장소 맨 위에서 실행한다.

```bash
docker compose -f infra/local/compose.yaml up --build --wait   # 모두 준비될 때까지 기다린다
infra/local/check.sh                                           # 서비스 상태와 DB 경계 확인
docker compose -f infra/local/compose.yaml down                # 끄기. -v를 붙이면 데이터도 지운다
```

**지금 되는 것:** <http://localhost:3000>에서 가입하고 로그인할 수 있다. Google, 카카오, 네이버는 개발용 가짜 화면이다. `market-data`는 종목 검색과 가격 조회가 되지만, 공급원을 켜기 전에는 데이터가 없다. `trend-data`의 관심도 조회도 마찬가지다. `analysis`의 보관함은 API로만 쓸 수 있고 화면은 5-A에서 만든다. `insight`는 관계를 계산하고 국내 종목을 찾는다. 이것도 API로만 쓸 수 있다. 로그인한 뒤에 보이는 옛 화면의 분석 요청과 저장은 동작하지 않는다.

실제 소셜 로그인을 확인하려면 `.env`에 앱 키를 적고 `compose.real-social.yaml`을 함께 쓴다. 등록할 주소는 [로그인 길라잡이](../../docs/LOGIN_GUIDE.md) 8절에 있다.

```bash
docker compose -f infra/local/compose.yaml -f infra/local/compose.real-social.yaml up --build --wait
```

실제 주가를 받으려면 `.env`에 `FSC_SERVICE_KEY`(국내)와 `US_COLLECTION=on`(미국)을 적는다. 처음에는 국내 6년 치를 오래된 날부터 받는다. 자세한 것은 [market-data](../../services/market-data/README.md)에 있다.

실제 관심도를 받으려면 `NAVER_API_KEY_ID`와 `NAVER_API_KEY`(네이버), `SERPAPI_KEY`(Google)를 적는다. **무료 한도를 실제로 쓴다.** 쓴 수는 이 컴퓨터의 DB에만 적히므로, 같은 키를 다른 곳에서 함께 쓰면 네이버의 한도를 맞게 세지 못한다. 자세한 것은 [trend-data](../../services/trend-data/README.md)에 있다.

관계 높은 키워드와 해외 종목을 찾으려면 `ANTHROPIC_API_KEY`를 적는다. **쓴 만큼 돈을 낸다.** 한 달에 쓸 돈은 `ANTHROPIC_MONTHLY_BUDGET_USD`(기본 1달러)로 막는다. 자세한 것은 [insight](../../services/insight/README.md)에 있다.

| 주소                     | 무엇                                                              |
| ------------------------ | ----------------------------------------------------------------- |
| <http://localhost:3000>  | `web`                                                             |
| <http://localhost:8080>  | `api-gateway`                                                     |
| <http://localhost:8081>  | `auth`                                                            |
| <http://localhost:8090>  | 가짜 소셜 로그인                                                  |
| <http://localhost:15672> | RabbitMQ 관리 화면. 계정 `stock-insight`, 비밀번호 `local-only`   |
| `localhost:15432`        | PostgreSQL. DB와 계정 이름은 서비스 이름과 같다(`-`는 `_`로 바꿈) |
| `localhost:16379`        | Redis                                                             |

다른 서비스는 컨테이너끼리만 연결된다. 모든 포트는 이 컴퓨터에서만 열린다.

- 비밀번호는 로컬에서만 쓰는 기본값이 있다. 바꾸려면 `.env.example`을 `.env`로 복사한다.
- DB와 계정은 [`infra/postgres/init.sh`](../postgres/init.sh)가 처음 한 번 만든다. 이 파일을 고치면 `down -v`로 지우고 다시 띄운다. E2E와 운영도 같은 파일을 쓸 예정이다.
- 자동 검사가 PR마다 같은 구성을 ARM 러너에서 띄우고 `check.sh`를 실행한다.

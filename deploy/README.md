# 배포 설정

서비스 7개와 PostgreSQL, RabbitMQ, Redis를 k3s에 올리는 설정이다. 정한 이유는 [ADR-0034](../docs/adr/0034-deployment-details.md)에 있다.

**지금 되는 것:** k3d로 이 컴퓨터에 전체를 띄우고 핵심 흐름을 확인한다. 운영 서버는 아직 없다([로드맵](../docs/ROADMAP.md) 6-A).

| 위치             | 내용                                                                     |
| ---------------- | ------------------------------------------------------------------------ |
| `base/`          | 로컬 k3d와 운영이 함께 쓰는 설정                                         |
| `overlays/e2e/`  | k3d용. 가짜 소셜 로그인과 우편함, 시험용 비밀값                          |
| `overlays/prod/` | 운영용. 주소는 도메인을 산 뒤 채운다. 이미지 버전은 `images/`에만 적는다 |
| `k3d.yaml`       | 운영과 같은 k3s 두 대(메모리 6GB씩). k3s 버전도 여기에 적는다            |
| `k3d.sh`         | 클러스터를 만들고 전체를 올린다                                          |

DB와 계정을 만드는 파일은 로컬 Compose와 같은 [`infra/postgres/init.sh`](../infra/postgres/init.sh), 가짜 소셜 로그인은 [`e2e/fake-social`](../e2e/fake-social/)을 쓴다.

## k3d로 띄우기

Docker, [k3d](https://k3d.io) 5.9, kubectl이 필요하다. 로컬 Compose와 같은 포트를 쓰므로 Compose를 먼저 끈다. 저장소 맨 위에서 실행한다.

```bash
docker compose -f infra/local/compose.yaml build   # 이미지 만들기
deploy/k3d.sh up                                   # 모두 준비될 때까지 기다린다
E2E_TARGET=k3d infra/local/check.sh                # 서비스 상태와 DB 경계 확인
(cd e2e && npm ci && E2E_TARGET=k3d npm test)      # 핵심 흐름
deploy/k3d.sh down                                 # 끄고 지운다
```

주소는 [로컬 실행](../infra/local/README.md)과 같다. 이미지를 다시 만들었으면 `deploy/k3d.sh up`을 다시 실행하고 `kubectl -n stock-insight rollout restart deployment/<서비스>`로 새 이미지를 쓰게 한다.

## 설정을 고칠 때

- 서비스에 환경 변수를 더하면 `base/<서비스>.yaml`과 `infra/local/compose.yaml`에 함께 더한다.
- 주소처럼 곳마다 다른 값은 ConfigMap `site`에, 비밀값은 서비스와 이름이 같은 Secret에 둔다. 다른 서비스의 Secret은 읽지 않는다.
- 모든 컨테이너에 메모리 요청과 제한을 적는다. 이미지에 버전을 적고 `latest`는 쓰지 않는다.
- 이 규칙은 PR마다 검사한다.

```bash
kubectl kustomize deploy/overlays/prod | node .github/checks/manifests.mjs prod
```

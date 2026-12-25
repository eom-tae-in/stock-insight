# 배포 설정

서비스 7개와 PostgreSQL, RabbitMQ, Redis를 k3s에 올리는 설정이다. 정한 이유는 [ADR-0034](../docs/adr/0034-deployment-details.md)에 있다.

**지금 되는 것:** k3d로 이 컴퓨터에 전체를 띄우고 핵심 흐름을 확인한다. Argo CD로 맞추는 것과 비밀값을 잠그는 것도 k3d에서 확인했다. 운영 서버를 만드는 코드는 [`infra/tofu`](../infra/tofu/README.md)에 있다. **운영 서버는 아직 없고, 이미지를 올리고 버전 PR을 여는 워크플로는 실제로 돌려 보지 않았다**([로드맵](../docs/ROADMAP.md) 6-A).

| 위치                | 내용                                                                     |
| ------------------- | ------------------------------------------------------------------------ |
| `base/`             | 로컬 k3d와 운영이 함께 쓰는 설정                                         |
| `overlays/e2e/`     | k3d용. 가짜 소셜 로그인과 우편함, 시험용 비밀값                          |
| `overlays/prod/`    | 운영용. 주소는 도메인을 산 뒤 채운다. 이미지 버전은 `images/`에만 적는다 |
| `edge/`             | 밖에서 들어오는 길. Cloudflare 터널과 Traefik                            |
| `monitoring/`       | 로그, 지표, 추적을 모아 Grafana Cloud로 보낸다                           |
| `monitoring-check/` | k3d에서 장애를 내 알림이 오는지, 추적이 이어지는지 본다                  |
| `argocd/`           | Argo CD와 배포 알림, Argo CD가 읽을 폴더 목록                            |
| `backup-check.sh`   | k3d에서 백업과 복구를 끝까지 해 본다                                     |
| `sealed-secrets/`   | 잠근 비밀값을 클러스터 안에서만 푸는 프로그램                            |
| `k3d.yaml`          | 운영과 같은 k3s 두 대(메모리 6GB씩). k3s 버전도 여기에 적는다            |
| `k3d.sh`            | 클러스터를 만들고 전체를 올린다                                          |

DB와 계정을 만드는 파일은 로컬 Compose와 같은 [`infra/postgres/init.sh`](../infra/postgres/init.sh), 가짜 소셜 로그인은 [`e2e/fake-social`](../e2e/fake-social/)을 쓴다.

## k3d로 띄우기

Docker, [k3d](https://k3d.io) 5.9, kubectl이 필요하다. 로컬 Compose와 같은 포트를 쓰므로 Compose를 먼저 끈다. 저장소 맨 위에서 실행한다.

```bash
docker compose -f infra/local/compose.yaml build   # 이미지 만들기
deploy/k3d.sh up                                   # 모두 준비될 때까지 기다린다
E2E_TARGET=k3d infra/local/check.sh                # 서비스 상태와 DB 경계 확인
(cd e2e && npm ci && E2E_TARGET=k3d npm test)      # 핵심 흐름
deploy/backup-check.sh                             # 백업과 복구. DB를 지웠다가 되살린다
deploy/monitoring-check/run.sh                     # 추적과 알림 확인. OpenTofu도 필요하다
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

## 배포되는 순서

1. `dev` → `prod` PR이 병합되면 [`deploy.yml`](../.github/workflows/deploy.yml)이 배포된 커밋 뒤로 바뀐 서비스만 이미지를 만들어 GHCR에 올린다.
2. `overlays/prod/images/`의 버전만 바꾼 PR이 `prod`로 열리고, 검사를 통과하면 자동으로 병합된다.
3. 운영 서버의 Argo CD가 `prod` 브랜치를 읽어 새 버전을 적용한다.

- 되돌리려면 2의 PR을 revert한다. 되돌린 것은 다음 `dev` → `prod` 병합 때 다시 배포되므로, 원인을 먼저 고친다.
- `overlays/prod/images/`의 버전은 `dev`에서 고치지 않는다. 검사가 막는다. 새 이미지는 버전을 `none`으로 적어 더한다.
- 배포할 때 고를 것은 `node .github/checks/images.mjs changed`로 볼 수 있다.

워크플로가 PR을 열려면 GitHub App이 필요하다. 만드는 순서는 [GitHub 작업 규칙 5-2절](../docs/GITHUB_WORKFLOW.md)에 있다.

## 운영 비밀값

공개 저장소이므로 잠근 파일(SealedSecret)만 올린다. 서비스마다 `overlays/prod/secrets/<이름>.yaml`을 만들고 `overlays/prod/kustomization.yaml`의 `resources`에 더한다. 터널 토큰만 `edge/secret.yaml`에 둔다. 아래 이름의 Secret이 모두 있어야 켜진다.

| Secret        | 값                                                                                                                                                                                                                                                                                            |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `postgres`    | `POSTGRES_PASSWORD`, `AUTH_DB_PASSWORD`, `ANALYSIS_DB_PASSWORD`, `MARKET_DATA_DB_PASSWORD`, `TREND_DATA_DB_PASSWORD`, `INSIGHT_DB_PASSWORD`, `PGBACKREST_REPO1_S3_KEY`, `PGBACKREST_REPO1_S3_KEY_SECRET`, `PGBACKREST_REPO1_CIPHER_PASS`                                                      |
| `rabbitmq`    | `PASSWORD`                                                                                                                                                                                                                                                                                    |
| `auth`        | `DB_PASSWORD`, `SIGNING_KEY`, `WEB_CLIENT_SECRET`, `ANALYSIS_CLIENT_SECRET`, `MARKET_DATA_CLIENT_SECRET`, `TREND_DATA_CLIENT_SECRET`, `INSIGHT_CLIENT_SECRET`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `KAKAO_CLIENT_ID`, `KAKAO_CLIENT_SECRET`, `NAVER_CLIENT_ID`, `NAVER_CLIENT_SECRET` |
| `analysis`    | `DB_PASSWORD`, `RABBITMQ_PASSWORD`, `OIDC_CLIENT_SECRET`, `SMTP_USERNAME`, `SMTP_PASSWORD`                                                                                                                                                                                                    |
| `market-data` | `DB_PASSWORD`, `RABBITMQ_PASSWORD`, `OIDC_CLIENT_SECRET`, `FSC_SERVICE_KEY`                                                                                                                                                                                                                   |
| `trend-data`  | `DB_PASSWORD`, `RABBITMQ_PASSWORD`, `OIDC_CLIENT_SECRET`, `NAVER_API_KEY_ID`, `NAVER_API_KEY`, `SERPAPI_KEY`                                                                                                                                                                                  |
| `insight`     | `DB_PASSWORD`, `RABBITMQ_PASSWORD`, `OIDC_CLIENT_SECRET`, `ANTHROPIC_API_KEY`                                                                                                                                                                                                                 |
| `web`         | `OIDC_CLIENT_SECRET`, `SESSION_ENCRYPTION_KEY`(64자리 16진수)                                                                                                                                                                                                                                 |

- 짝이 되는 값은 같아야 한다. `postgres`의 `AUTH_DB_PASSWORD`와 `auth`의 `DB_PASSWORD`, `rabbitmq`의 `PASSWORD`와 각 서비스의 `RABBITMQ_PASSWORD`, `auth`의 `<서비스>_CLIENT_SECRET`과 그 서비스의 `OIDC_CLIENT_SECRET`이다.
- `PGBACKREST_REPO1_S3_KEY`와 `_SECRET`은 R2의 `stock-insight-backup` 버킷만 읽고 쓰는 API 토큰이다. `PGBACKREST_REPO1_CIPHER_PASS`는 백업을 잠그는 암호다. **잃으면 백업을 열 수 없으므로 비밀번호 관리자에도 둔다.** 저장소 주소는 `overlays/prod/kustomization.yaml`의 `BACKUP_S3_ENDPOINT`에 적는다.
- 비밀번호는 `openssl rand -hex 24`로 만든다. 접속 주소에 그대로 들어가므로 특수 문자를 쓰지 않는다. `SIGNING_KEY`를 만드는 방법은 [auth](../services/auth/README.md)에 있다.
- 값은 커밋하지 않는 `.env` 파일에 `이름=값`으로 적고 아래처럼 잠근다. 잠근 뒤에는 `.env`를 지운다.

```bash
kubectl create secret generic auth -n stock-insight --from-env-file=auth.env --dry-run=client -o yaml \
  | kubeseal --controller-name sealed-secrets-controller -o yaml > deploy/overlays/prod/secrets/auth.yaml
```

- 터널 토큰은 이름공간이 다르다. `tofu output -raw tunnel_token`을 `edge` 이름공간의 Secret `cloudflared`에 `TUNNEL_TOKEN`으로 넣어 잠근다.
- 관측에 쓰는 Secret 두 개도 이름공간이 다르다. 파일은 각 폴더의 `secret.yaml`에 두고 그 폴더의 `kustomization.yaml`에 더한다.
  - `monitoring`의 `alloy`: `METRICS_URL`, `METRICS_USER`, `LOGS_URL`, `LOGS_USER`, `TRACES_URL`, `TRACES_USER`, `TOKEN`. 어디서 얻는지는 [Grafana 설정](../infra/tofu/README.md#알림과-화면)에 있다.
  - `argocd`의 `argocd-notifications-secret`: `discord-url`(Discord 웹훅 주소).
- 여는 열쇠는 클러스터에만 있다. 자동으로 새로 만들지 않으므로([ADR-0035](../docs/adr/0035-server-details.md)) 설치한 뒤 한 번 Git 밖에 백업한다. 잃으면 비밀값을 모두 다시 만들어야 한다.

```bash
kubectl -n kube-system get secret -l sealedsecrets.bitnami.com/sealed-secrets-key -o yaml > <저장소 밖의 안전한 곳>
```

## 운영 서버에 처음 올리기 (6-A에서 한 번)

1. [서버를 만든다](../infra/tofu/README.md). 두 대가 `Ready`인지 본다.
2. `kubectl apply --server-side -k deploy/sealed-secrets`로 비밀값을 푸는 프로그램을 먼저 올리고, 여는 열쇠를 백업한다.
3. 위의 "운영 비밀값"을 모두 잠가 올리고, `overlays/prod`와 `monitoring/alloy.yaml`의 `example.com`을 산 도메인으로 바꾼다. `dev`에 병합한다.
4. `prod` 보호 규칙과 GitHub App을 준비하고 `dev` → `prod`를 병합한다([GitHub 작업 규칙](../docs/GITHUB_WORKFLOW.md) 5절). 이미지가 올라가고 버전 PR이 병합된다.
5. GHCR의 이미지 패키지를 공개로 바꾼다. 처음 올린 이미지는 비공개라 서버가 받지 못한다.
6. 아래처럼 Argo CD를 설치한다. 나머지는 Argo CD가 올린다.
7. 첫 백업을 바로 만든다(아래 "백업과 복구"). 그 전까지는 되살릴 것이 없다.
8. `https://<도메인>`이 열리고, `http://`는 `https://`로 바뀌고, `https://auth.<도메인>/actuator/health`가 404인지 본다.
9. 버전 PR 하나를 revert해 이전 버전으로 돌아가는지 본다.
10. [알림 규칙과 화면을 넣고](../infra/tofu/README.md#알림과-화면), `kubectl -n stock-insight scale deployment/insight --replicas 0`으로 잠깐 꺼서 Discord로 알림이 오는지 본다. 4분쯤 걸린다. 받으면 `--replicas 1`로 다시 켠다.

## 백업과 복구

매일 새벽 3시에 전체 백업을 R2에 올리고, 일요일에는 그 백업을 빈 DB에 복구해 본다. 바뀐 내용은 5분 안에 따로 올라간다. 정한 이유는 [ADR-0037](../docs/adr/0037-backup-details.md)에 있다.

```bash
kubectl -n stock-insight create job backup-now --from cronjob/postgres    # 바로 백업
kubectl -n stock-insight logs job/backup-now --all-containers             # 결과. 본 뒤 job을 지운다
kubectl -n stock-insight exec postgres-0 -c postgres -- pgbackrest info   # 남아 있는 백업
```

**서버를 잃었을 때:** 새 서버에 처음부터 다시 올리면 된다. DB가 비어 있으면 가장 최근 백업으로 복구한 뒤 켜진다. Sealed Secrets의 열쇠를 먼저 되살려야 잠근 비밀값이 풀린다.

**실수로 지운 것을 되돌릴 때:** 7일 안의 시각을 적고 DB를 다시 켠다. 그 시각 뒤에 바뀐 것은 모두 사라지고, 되돌리는 동안 사이트가 멈춘다.

```bash
kubectl -n stock-insight create configmap postgres-restore --from-literal target='2026-12-25 04:00:00+09'
kubectl -n stock-insight delete pod postgres-0
kubectl -n stock-insight logs postgres-0 -c restore -f
```

- 확인이 끝나면 `kubectl -n stock-insight delete configmap postgres-restore`로 지운다. 지우지 않아도 같은 시각으로 두 번 되돌리지는 않는다.
- 되돌리기 전의 DB는 볼륨의 `before-restore-<시각>` 폴더에 남는다. 디스크를 그만큼 더 쓰므로 필요 없으면 지운다.
- 되돌린 뒤에는 바로 백업을 한 번 한다.

## 관측과 알림

- 서버마다 뜨는 Alloy가 모든 컨테이너의 로그와 [고른 지표](./monitoring/config.alloy)를 Grafana Cloud로 보낸다. 정한 이유는 [ADR-0038](../docs/adr/0038-observability-details.md)에 있다.
- 알림 규칙은 [`infra/tofu/grafana/alerts.yaml`](../infra/tofu/grafana/alerts.yaml)에 있다. 새 지표를 쓰는 규칙을 더하면 `monitoring/config.alloy`에서 그 지표를 보내는지 본다.
- 수집과 메일 알림은 서비스가 남기는 로그의 문장으로 찾는다. 그 문장을 바꾸면 규칙도 고친다.
- 느리거나 실패한 요청은 Grafana의 Explore에서 추적으로 찾는다([ADR-0040](../docs/adr/0040-request-tracing.md)). 로그에 있는 번호(`traceId`나 `trace_id`)를 붙여 넣거나, 아래처럼 찾는다. 남기는 비율은 `overlays/prod/kustomization.yaml`의 `OTEL_TRACES_SAMPLER_ARG`에 적고, 원인을 찾는 동안만 `1`로 올린다.

  ```
  { resource.service.name = "web" && duration > 2s }
  { resource.service.name = "analysis" && status = error }
  ```

- `deploy/monitoring-check/run.sh keep`은 Grafana를 남겨 둔다. `http://localhost:3300`(admin / local-only)에서 화면과 규칙을 볼 수 있다.

## Argo CD 설치

```bash
kubectl apply --server-side -k deploy/argocd   # 처음에는 Application을 모른다는 오류가 난다
kubectl apply --server-side -k deploy/argocd   # 한 번 더 실행한다
```

- 두 번째부터는 Argo CD가 자신과 Sealed Secrets까지 `prod` 브랜치에 맞춘다. **`prod`에 새 구조가 병합되고 비밀값을 올린 뒤에 설치한다.** 지금 `prod`에는 옛 데모가 있다.
- 화면은 밖에 열지 않는다. `kubectl -n argocd port-forward svc/argocd-server 8443:443`으로 보고, 첫 비밀번호는 `argocd-initial-admin-secret`에 있다.

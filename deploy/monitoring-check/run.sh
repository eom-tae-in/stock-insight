#!/bin/sh
# 장애를 일부러 내고 Discord로 알림이 오는지 끝까지 확인한다. 먼저 deploy/k3d.sh up을 실행한다.
# 수집 설정과 알림 규칙은 운영의 것을 그대로 쓰고, Grafana Cloud와 Discord만 이 컴퓨터에 띄운 것으로 바꾼다.
#   deploy/monitoring-check/run.sh        확인하고 정리한다
#   deploy/monitoring-check/run.sh keep   Grafana를 남겨 둔다. http://localhost:3300 (admin / local-only)
set -eu
cd "$(dirname "$0")"
export COMPOSE_FILE=compose.yaml # 밖에서 다른 파일을 정해 두었어도 이것을 쓴다

kube() { kubectl --context k3d-stock-insight "$@"; }
work=$(mktemp -d)
finish() {
  code=$?
  if [ "$code" -ne 0 ]; then
    echo "받은 알림:" >&2
    curl -s http://localhost:3380 >&2 || true
    kube -n monitoring logs daemonset/alloy --all-pods --tail 30 >&2 || true
    docker compose logs grafana --tail 30 >&2 || true
  fi
  kube -n stock-insight scale deployment/insight --replicas 1 >/dev/null 2>&1 || true
  rm -rf "$work"
  if [ "${1:-}" != keep ]; then
    docker compose down --volumes >/dev/null 2>&1 || true
    kube delete -k . --ignore-not-found >/dev/null 2>&1 || true
  fi
}
trap 'finish "${1:-}"' EXIT

# 받은 알림에 두 말이 함께 든 줄이 있을 때까지 기다린다.
wait_for() { # 설명, 말 1, 말 2
  tries=0
  until curl -s http://localhost:3380 | grep -F "$2" | grep -qF "$3"; do
    tries=$((tries + 1))
    if [ "$tries" -ge 120 ]; then
      echo "실패 $1" >&2
      exit 1
    fi
    sleep 2
  done
  echo "통과 $1"
}
query() { curl -fsS -G http://localhost:9190/api/v1/query --data-urlencode "query=$1"; }

docker compose down --volumes >/dev/null 2>&1 # 앞서 keep으로 남긴 것
docker compose up --detach --quiet-pull
kube apply -k . >/dev/null
kube -n monitoring rollout status daemonset/alloy --timeout 120s >/dev/null
kube -n monitoring rollout status deployment/kube-state-metrics --timeout 120s >/dev/null

# 알림에 쓰는 지표가 실제로 들어오는지 본다. 이름이 틀리면 알림은 조용히 오지 않는다.
# 남은 메모리와 디스크는 k3d가 가려 여기서 볼 수 없다.
for metric in 'up{job="integrations/unix"} == 1' 'up{job="kubelet"} == 1' 'up{job="kube-state-metrics"} == 1' \
  'up{job="traefik"} == 1' 'up{job="rabbitmq"} == 1' 'probe_success{job="integrations/blackbox/site"} == 1' \
  'kube_deployment_status_replicas_available{deployment="insight"} == 1' \
  'kube_statefulset_status_replicas_ready{statefulset="postgres"} == 1' \
  'kube_cronjob_created{cronjob="postgres"}' 'kube_pod_container_status_restarts_total' \
  'node_cpu_seconds_total{node!=""}' \
  'rabbitmq_detailed_queue_messages_ready{queue="insight"}' \
  'rabbitmq_detailed_queue_messages_ready{queue="insight.dead"}' \
  'container_memory_working_set_bytes{namespace="stock-insight"}'; do
  tries=0
  until query "$metric" 2>/dev/null | grep -q '"value"'; do
    tries=$((tries + 1))
    if [ "$tries" -ge 60 ]; then
      echo "실패 지표가 없음: $metric" >&2
      exit 1
    fi
    sleep 2
  done
done
echo "통과 알림에 쓰는 지표가 모두 들어옴"

# 한 요청이 거친 서비스가 추적 하나로 이어지는지 본다. 운영과 달리 모두 남긴다.
# auth는 켤 때마다 k3d용 서명 열쇠를 새로 만든다. 먼저 바꾸고 옛 파드가 사라진 뒤 나머지를 켜야 로그인이 된다.
trace_on() { # 서비스들
  for service in "$@"; do
    kube -n stock-insight set env "deployment/$service" OTEL_TRACES_SAMPLER_ARG=1 \
      OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://alloy.monitoring:4318/v1/traces >/dev/null
  done
  for service in "$@"; do
    kube -n stock-insight rollout status "deployment/$service" --timeout 300s >/dev/null
  done
  while kube -n stock-insight get pods --no-headers | grep -q Terminating; do sleep 1; done
}
trace_on auth
trace_on web api-gateway analysis market-data trend-data insight
node ../../load/users.mjs 1 >/dev/null
node traces.mjs

# 상태 파일을 이 컴퓨터에 두는 것만 바꿔 운영의 알림 규칙을 넣는다.
cp ../../infra/tofu/grafana/*.tf ../../infra/tofu/grafana/alerts.yaml ../../infra/tofu/grafana/.terraform.lock.hcl "$work"
printf 'terraform {\n  backend "local" {}\n}\n' > "$work/backend_override.tf"
export GRAFANA_URL=http://localhost:3300 GRAFANA_AUTH=admin:local-only
export TF_VAR_state_passphrase=only-for-this-test-0000 TF_VAR_cloudflare_account_id=local
export TF_VAR_discord_webhook_url=http://discord:8080/webhook TF_VAR_quick=true
until curl -fsS http://localhost:3300/api/health >/dev/null 2>&1; do sleep 1; done
(cd "$work" && tofu init -input=false >/dev/null && tofu apply -auto-approve -input=false >/dev/null)
echo "통과 알림 규칙과 화면을 Grafana에 넣음"

kube -n stock-insight scale deployment/insight --replicas 0 >/dev/null
wait_for "서비스를 끄면 알림이 옴" '[장애] 서비스 중단' 'insight이(가) 꺼져 있다'
kube -n stock-insight scale deployment/insight --replicas 1 >/dev/null
wait_for "다시 켜면 해결됐다고 옴" '[해결] 서비스 중단' '해결됨: insight'

# 로그로 만드는 알림. 서비스가 실제로 쓰는 말을 로그에 남긴다.
kube -n stock-insight run alert-check --image rancher/mirrored-library-busybox:1.38.0 --restart Never \
  --labels app.kubernetes.io/name=trend-data --command -- echo '{"msg":"provider rests","provider":"check"}' >/dev/null
wait_for "공급원 실패 로그가 알림으로 옴" '[장애] 공급원 실패나 한도' 'trend-data'
kube -n stock-insight delete pod alert-check >/dev/null

# 규칙의 문법이 틀리면 Grafana가 오류로 알린다.
errors=$(curl -fsS -u admin:local-only http://localhost:3300/api/prometheus/grafana/api/v1/rules |
  node -e 'let s="";process.stdin.on("data",d=>s+=d).on("end",()=>{const r=JSON.parse(s).data.groups.flatMap(g=>g.rules);if(!r.length)throw new Error("규칙이 없다");console.log(r.filter(x=>x.health!=="ok"&&x.health!=="nodata").map(x=>x.name+": "+x.lastError).join("\n"))})')
if [ -n "$errors" ]; then
  echo "실패 계산하지 못하는 규칙: $errors" >&2
  exit 1
fi
echo "통과 모든 규칙이 오류 없이 계산됨"

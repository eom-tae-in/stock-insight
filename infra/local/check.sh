#!/bin/sh
# 띄운 환경에서 서비스 상태와 DB 경계를 확인한다. 먼저 compose를 up --wait로 띄운다.
# k3d에 띄웠으면(deploy/k3d.sh) E2E_TARGET=k3d로 실행한다.
set -eu
cd "$(dirname "$0")"

failed=0
report() { # 결과, 설명
  echo "$1 $2"
  [ "$1" = 통과 ] || failed=1
}

if [ "${E2E_TARGET:-}" = k3d ]; then
  kube() { kubectl --context k3d-stock-insight -n stock-insight "$@"; }
  running=$(kube get pods -o jsonpath='{range .items[?(@.status.containerStatuses[0].ready==true)]}{.metadata.labels.app\.kubernetes\.io/name} healthy{"\n"}{end}')
  inside() { name=$1; shift; kube exec "statefulset/$name" -c "$name" -- "$@"; }
else
  running=$(docker compose -f compose.yaml ps --status running --format '{{.Service}} {{.Health}}')
  inside() { docker compose -f compose.yaml exec -T "$@"; }
fi

for service in web api-gateway auth analysis market-data trend-data insight fake-social mailpit postgres rabbitmq redis; do
  if echo "$running" | grep -qx "$service healthy"; then
    report 통과 "$service 준비됨"
  else
    report 실패 "$service 준비 안 됨"
  fi
done

code=$(curl -s -o /dev/null -w '%{http_code}' http://localhost:8080/api/v1/cards || true)
if [ "$code" = 401 ]; then report 통과 "토큰 없는 요청은 401"; else report 실패 "토큰 없는 요청이 $code"; fi

# RabbitMQ보다 먼저 켜진 서비스는 조금 뒤에 다시 연결하므로 1분까지 기다린다.
consumers() {
  inside rabbitmq rabbitmqctl -q list_queues name consumers | awk -v name="$1" '$1 == name { print $2 }'
}
for service in market-data trend-data insight; do
  tries=0
  while [ "$(consumers "$service")" != 1 ] && [ "$tries" -lt 20 ]; do
    tries=$((tries + 1))
    sleep 3
  done
  count=$(consumers "$service")
  if [ "$count" = 1 ]; then report 통과 "$service가 이벤트를 받는 중"; else report 실패 "$service 큐의 소비자가 ${count:-없음}"; fi
done

# 서비스 계정마다 모든 DB에 접속해 본다. 자기 DB만 열려야 한다.
accounts="auth analysis market_data trend_data insight"
for account in $accounts; do
  for database in $accounts postgres template1; do
    # 비밀번호는 postgres 컨테이너가 받은 값을 쓴다. -h postgres로 붙어야 비밀번호를 확인한다.
    # shellcheck disable=SC2016
    output=$(inside postgres sh -c '
      variable=$(echo "$1" | tr a-z A-Z)_DB_PASSWORD
      PGPASSWORD=$(printenv "$variable") psql -h postgres -U "$1" -d "$2" -Atc "select current_user"
    ' sh "$account" "$database" 2>&1) || true
    if [ "$account" = "$database" ]; then
      if [ "$output" = "$account" ]; then report 통과 "$account → 자기 DB 접속"; else report 실패 "$account → 자기 DB: $output"; fi
    else
      case $output in
        *"permission denied for database"*) report 통과 "$account → $database 거부" ;;
        *) report 실패 "$account → $database 거부되지 않음: $output" ;;
      esac
    fi
  done
done

exit $failed

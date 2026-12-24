#!/bin/sh
# k3d에 띄운 DB로 백업과 복구를 끝까지 해 본다. 먼저 deploy/k3d.sh up을 실행한다.
# DB의 볼륨을 지우고 시각을 되돌리므로 운영에서는 쓰지 않는다. 그래서 k3d만 보게 되어 있다.
set -eu

kube() { kubectl --context k3d-stock-insight -n stock-insight "$@"; }
sql() { kube exec postgres-0 -c postgres -- psql -U postgres -v ON_ERROR_STOP=1 -Atc "$1"; }
fail() {
  echo "실패 $1" >&2
  kube logs postgres-0 -c restore --tail 50 >&2 || true
  kube logs postgres-0 -c postgres --tail 50 >&2 || true
  exit 1
}
expect() { # 설명, 있어야 하는 값
  actual=$(sql "select string_agg(note, ',' order by note) from backup_check")
  [ "$actual" = "$2" ] || fail "$1: '$2'여야 하는데 '$actual'"
  echo "통과 $1"
}
# 지금까지의 변경 기록이 백업 저장소에 올라갈 때까지 기다린다. 앞서 실패한 것은 1분 뒤에 다시 올린다.
archive() {
  wal=$(sql 'select pg_walfile_name(pg_switch_wal())')
  tries=0
  until [ "$(sql "select last_archived_wal >= '$wal' from pg_stat_archiver")" = t ]; do
    tries=$((tries + 1))
    [ "$tries" -lt 60 ] || fail "변경 기록 $wal이 올라가지 않음"
    sleep 2
  done
}
restart() {
  kube delete pod postgres-0 --wait >/dev/null
  kube rollout status statefulset/postgres --timeout 180s >/dev/null || fail "복구한 DB가 켜지지 않음"
}

if kube exec postgres-0 -c postgres -- env PGDATA=/tmp/empty PGBACKREST_REPO1_S3_ENDPOINT=nowhere \
  restore.sh >/dev/null 2>&1; then
  fail "백업 저장소에 닿지 않는데 새 DB로 시작함"
fi
echo "통과 백업 저장소에 닿지 않으면 빈 DB로 시작하지 않음"

sql 'drop table if exists backup_check; create table backup_check (note text)' >/dev/null
sql "insert into backup_check values ('1 백업 전')" >/dev/null

kube delete job backup-check --ignore-not-found >/dev/null
# 요일과 상관없이 복구까지 확인한다.
kube create job backup-check --from cronjob/postgres --dry-run=client -o json |
  sed 's/"verify.sh"/"verify.sh", "now"/' | kube apply -f - >/dev/null
tries=0
until [ "$(kube get job backup-check -o jsonpath='{.status.succeeded}')" = 1 ]; do
  tries=$((tries + 1))
  if [ "$tries" -ge 100 ] || [ "$(kube get job backup-check -o jsonpath='{.status.failed}')" ]; then
    kube logs job/backup-check --all-containers --tail 100 >&2 || true
    fail "백업하거나 빈 DB에 복구하지 못함"
  fi
  sleep 3
done
kube logs job/backup-check -c verify | grep '복구'
kube delete job backup-check >/dev/null # 끝난 파드가 남아 있으면 볼륨이 지워지지 않는다
echo "통과 전체 백업을 만들고 빈 DB에 복구해 모두 읽음"

sql "insert into backup_check values ('2 백업 뒤')" >/dev/null
archive

# 서버를 잃은 것처럼 DB의 볼륨을 지운다.
kube delete pvc data-postgres-0 --wait=false >/dev/null
restart
expect "볼륨을 잃으면 백업 뒤의 변경까지 스스로 복구" '1 백업 전,2 백업 뒤'

time=$(sql 'select now()')
sleep 1
sql 'delete from backup_check' >/dev/null
archive
kube create configmap postgres-restore --from-literal "target=$time" >/dev/null
restart
expect "실수로 지우기 전 시각으로 되돌림" '1 백업 전,2 백업 뒤'

sql "insert into backup_check values ('3 되돌린 뒤')" >/dev/null
restart
expect "되돌린 뒤 다시 켜도 새 데이터가 남음" '1 백업 전,2 백업 뒤,3 되돌린 뒤'
archive
kube delete configmap postgres-restore >/dev/null
sql 'drop table backup_check' >/dev/null
echo "통과 되돌린 뒤에도 백업이 이어짐"

# 서비스는 DB가 다시 켜지면 스스로 붙는다. 주소를 다시 찾는 데 몇 초 걸린다.
tries=0
until kube exec postgres-0 -c postgres -- pg_isready -q -h postgres 2>/dev/null; do
  tries=$((tries + 1))
  [ "$tries" -lt 60 ] || fail "DB 주소를 찾지 못함"
  sleep 2
done
kube wait --for=condition=Available deployment --all --timeout 120s >/dev/null || fail "서비스가 DB에 다시 붙지 못함"
echo "통과 서비스가 복구한 DB에 다시 붙음"

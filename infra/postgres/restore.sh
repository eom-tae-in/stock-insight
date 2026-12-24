#!/bin/sh
# PostgreSQL이 켜지기 전에 실행된다. 평소에는 아무것도 하지 않는다.
#   DB가 비어 있고 백업이 있으면   가장 최근 상태로 복구한다. 서버를 잃고 새로 만들었을 때다
#   DB가 비어 있고 백업도 없으면   그대로 둔다. PostgreSQL이 새로 만든다
#   /restore/target에 시각이 있으면 지금 DB를 옆으로 옮기고 그 시각으로 복구한다(deploy/README.md)
# 백업 저장소에 닿지 않으면 실패한다. 빈 DB로 시작해 데이터가 사라진 것처럼 보이지 않게 한다.
set -eu

volume=/var/lib/postgresql
done=$volume/restored-target
mkdir -p "$volume/run" "$PGDATA"
chmod 0700 "$PGDATA"

target=$(cat /restore/target 2>/dev/null || true)
if [ -n "$target" ] && [ "$target" != "$(cat "$done" 2>/dev/null || true)" ]; then
  if [ -s "$PGDATA/global/pg_control" ]; then
    mv "$PGDATA" "$volume/before-restore-$(date -u +%Y%m%dT%H%M%SZ)"
    mkdir -m 0700 "$PGDATA"
  fi
  echo "$target 시각으로 복구한다"
  pgbackrest --stanza=main --delta --type=time "--target=$target" --target-action=promote restore
  echo "$target" > "$done"
  exit
fi

# pg_control은 복구할 때 마지막에 쓰인다. 없으면 비었거나 복구하다 멈춘 것이다.
if [ -s "$PGDATA/global/pg_control" ]; then exit; fi

info=$(pgbackrest --stanza=main --output=json --log-level-console=warn info)
case $info in
  *'"label":'*)
    echo "DB가 비어 있어 가장 최근 백업으로 복구한다"
    pgbackrest --stanza=main --delta restore
    ;;
  # 1은 저장소가 비어 있는 것, 2는 아직 백업을 한 번도 하지 않은 것이다.
  *'"code":1,'* | *'"code":2,'*) echo "백업이 없다. 새 DB로 시작한다" ;;
  # 저장소에 닿지 않아도 info는 성공으로 끝나고 이유만 적는다.
  *)
    echo "백업이 있는지 확인하지 못했다: $info" >&2
    exit 1
    ;;
esac

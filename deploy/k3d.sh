#!/bin/sh
# 이 컴퓨터의 Docker에 k3s 두 대를 띄우고 전체를 올린다. 먼저 이미지를 만든다(deploy/README.md).
#   deploy/k3d.sh up     만들고 모두 준비될 때까지 기다린다. 다시 실행하면 바뀐 것만 반영한다
#   deploy/k3d.sh down   지운다. 데이터도 사라진다
set -eu
cd "$(dirname "$0")"
kube="kubectl --context k3d-stock-insight -n stock-insight"

case ${1:-} in
  up)
    # 다른 k3s 설정이 필요한 컴퓨터는 K3D_ARGS에 더 적는다.
    # shellcheck disable=SC2086
    k3d cluster list stock-insight >/dev/null 2>&1 || k3d cluster create --config k3d.yaml ${K3D_ARGS:-}
    images=
    for service in web api-gateway auth analysis market-data trend-data insight postgres; do
      images="$images stock-insight/$service:local"
    done
    # shellcheck disable=SC2086
    k3d image import --cluster stock-insight $images
    kubectl --context k3d-stock-insight apply -k overlays/e2e
    for workload in $($kube get statefulsets,deployments -o name); do
      $kube rollout status "$workload" --timeout 300s
    done
    ;;
  down) k3d cluster delete stock-insight ;;
  *)
    echo "사용법: deploy/k3d.sh up|down" >&2
    exit 1
    ;;
esac

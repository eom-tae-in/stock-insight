# 한눈에 보는 화면 하나. 자세한 것은 Grafana의 Explore에서 찾는다.
locals {
  panels = [
    { title = "꺼진 서비스", unit = "short", legend = "{{deployment}}{{statefulset}}", expr = "kube_deployment_status_replicas_available{namespace=~\"stock-insight|edge\"} < 1 or kube_statefulset_status_replicas_ready{namespace=\"stock-insight\"} < 1" },
    { title = "마지막 백업 뒤 지난 시간", unit = "s", legend = "백업", expr = "time() - kube_cronjob_status_last_successful_time{cronjob=\"postgres\"}" },
    { title = "서버 메모리 사용", unit = "percentunit", legend = "{{node}}", expr = "1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes" },
    { title = "서버 CPU 사용", unit = "percentunit", legend = "{{node}}", expr = "1 - avg by (node) (rate(node_cpu_seconds_total{mode=\"idle\"}[5m]))" },
    { title = "컨테이너 메모리", unit = "bytes", legend = "{{container}}", expr = "sum by (container) (container_memory_working_set_bytes{namespace=\"stock-insight\"})" },
    { title = "디스크 사용", unit = "percentunit", legend = "{{node}}", expr = "1 - node_filesystem_avail_bytes{mountpoint=\"/\"} / node_filesystem_size_bytes{mountpoint=\"/\"}" },
    { title = "초당 요청", unit = "reqps", legend = "{{service}} {{code}}", expr = "sum by (service, code) (rate(traefik_service_requests_total[5m]))" },
    { title = "평균 응답 시간", unit = "s", legend = "{{service}}", expr = "sum by (service) (rate(traefik_service_request_duration_seconds_sum[5m])) / sum by (service) (rate(traefik_service_request_duration_seconds_count[5m]))" },
    { title = "큐에 쌓인 이벤트", unit = "short", legend = "{{queue}}", expr = "rabbitmq_detailed_queue_messages_ready" },
  ]
}

resource "grafana_dashboard" "main" {
  folder = grafana_folder.main.uid
  config_json = jsonencode({
    uid     = "stock-insight"
    title   = "StockInsight 운영"
    refresh = "1m"
    time    = { from = "now-24h", to = "now" }
    panels = [
      for index, panel in local.panels : {
        id          = index + 1
        type        = "timeseries"
        title       = panel.title
        datasource  = { type = "prometheus", uid = var.metrics_datasource }
        gridPos     = { x = index % 3 * 8, y = floor(index / 3) * 8, w = 8, h = 8 }
        fieldConfig = { defaults = { unit = panel.unit, min = 0 }, overrides = [] }
        targets     = [{ refId = "A", expr = panel.expr, legendFormat = panel.legend }]
      }
    ]
  })
}

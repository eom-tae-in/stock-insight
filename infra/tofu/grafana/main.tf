locals {
  alerts = yamldecode(file("${path.module}/alerts.yaml"))
  sources = {
    metrics = var.metrics_datasource
    logs    = var.logs_datasource
  }
}

resource "grafana_folder" "main" {
  title = "StockInsight"
}

resource "grafana_apps_notifications_receiver_v1beta1" "discord" {
  metadata {
    uid = "stock-insight-discord"
  }
  spec {
    title = "StockInsight Discord"
    discord_v1 {
      uid     = "stock-insight-discord"
      url     = var.discord_webhook_url
      title   = "{{ if .Alerts.Firing }}[장애]{{ else }}[해결]{{ end }} {{ .CommonLabels.alertname }}"
      message = <<-EOT
        {{ range .Alerts.Firing }}{{ .Annotations.summary }}
        {{ end }}{{ range .Alerts.Resolved }}해결됨: {{ .Annotations.summary }}
        {{ end }}
      EOT
    }
  }
}

resource "grafana_rule_group" "main" {
  name             = "StockInsight"
  folder_uid       = grafana_folder.main.uid
  interval_seconds = var.quick ? 10 : 60

  dynamic "rule" {
    for_each = local.alerts
    content {
      name        = rule.value.name
      condition   = "B"
      for         = var.quick ? "0s" : rule.value.for
      annotations = { summary = rule.value.summary }

      # 결과가 없는 것이 평소다. 수집이 끊긴 것은 "서버 중단"이 따로 알린다.
      no_data_state  = "OK"
      exec_err_state = "Error"

      data {
        ref_id         = "A"
        datasource_uid = local.sources[rule.value.source]
        relative_time_range {
          from = 600
          to   = 0
        }
        model = jsonencode({
          refId     = "A"
          expr      = rule.value.expr
          instant   = true
          range     = false
          queryType = "instant"
        })
      }

      # 조건은 expr에 이미 들어 있다. 여기서는 결과가 있는지만 본다.
      data {
        ref_id         = "B"
        datasource_uid = "__expr__"
        relative_time_range {
          from = 0
          to   = 0
        }
        model = jsonencode({
          refId      = "B"
          type       = "math"
          expression = "is_number($A)"
        })
      }

      # Grafana에 이미 있는 알림 설정을 건드리지 않게 규칙마다 보낼 곳을 적는다.
      notification_settings {
        contact_point   = grafana_apps_notifications_receiver_v1beta1.discord.spec.title
        group_by        = ["grafana_folder", "alertname"]
        group_wait      = var.quick ? "1s" : "30s"
        group_interval  = var.quick ? "10s" : "5m"
        repeat_interval = "12h"
      }
    }
  }
}

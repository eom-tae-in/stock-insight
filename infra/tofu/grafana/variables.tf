variable "state_passphrase" {
  description = "상태 파일을 잠그는 암호. 16자 이상. 서버의 것과 같아도 된다"
  type        = string
  sensitive   = true
}

variable "cloudflare_account_id" {
  description = "Cloudflare 계정 ID. 상태 파일을 두는 R2의 주소에 쓴다"
  type        = string
}

variable "discord_webhook_url" {
  description = "알림을 받을 Discord 채널의 웹훅 주소"
  type        = string
  sensitive   = true
}

variable "metrics_datasource" {
  description = "지표가 있는 데이터 소스의 UID. Grafana Cloud의 기본값"
  type        = string
  default     = "grafanacloud-prom"
}

variable "logs_datasource" {
  description = "로그가 있는 데이터 소스의 UID. Grafana Cloud의 기본값"
  type        = string
  default     = "grafanacloud-logs"
}

variable "quick" {
  description = "기다리지 않고 바로 알린다. 알림이 오는지 확인하는 자동 검사에서만 켠다"
  type        = bool
  default     = false
}

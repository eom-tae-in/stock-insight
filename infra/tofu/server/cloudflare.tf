# 브라우저 → Cloudflare(HTTPS) → 터널 → Traefik. 인증서는 Cloudflare가 만들고 갱신한다.
data "cloudflare_zone" "main" {
  filter = { name = var.domain }
}

resource "cloudflare_zero_trust_tunnel_cloudflared" "main" {
  account_id = var.cloudflare_account_id
  name       = "stock-insight"
  config_src = "cloudflare"
}

data "cloudflare_zero_trust_tunnel_cloudflared_token" "main" {
  account_id = var.cloudflare_account_id
  tunnel_id  = cloudflare_zero_trust_tunnel_cloudflared.main.id
}

# 어떤 주소를 어디로 보낼지는 deploy/overlays/prod/ingress.yaml이 정한다. 여기서는 두 주소만 넘긴다.
resource "cloudflare_zero_trust_tunnel_cloudflared_config" "main" {
  account_id = var.cloudflare_account_id
  tunnel_id  = cloudflare_zero_trust_tunnel_cloudflared.main.id
  config = {
    ingress = concat(
      [for host in local.hosts : { hostname = host, service = "http://traefik.kube-system:80" }],
      [{ service = "http_status:404" }],
    )
  }
}

locals {
  hosts = [var.domain, "auth.${var.domain}"]
}

resource "cloudflare_dns_record" "main" {
  for_each = toset(local.hosts)

  zone_id = data.cloudflare_zone.main.id
  name    = each.value
  type    = "CNAME"
  content = "${cloudflare_zero_trust_tunnel_cloudflared.main.id}.cfargotunnel.com"
  proxied = true
  ttl     = 1 # 자동
}

resource "cloudflare_zone_setting" "main" {
  for_each = {
    always_use_https = "on"
    min_tls_version  = "1.2"
  }

  zone_id    = data.cloudflare_zone.main.id
  setting_id = each.key
  value      = each.value
}

# DB 백업을 두는 곳(ADR-0020)
resource "cloudflare_r2_bucket" "backup" {
  account_id = var.cloudflare_account_id
  name       = "stock-insight-backup"
  location   = "apac"

  lifecycle {
    prevent_destroy = var.protect
  }
}

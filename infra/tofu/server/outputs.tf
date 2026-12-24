output "public_ips" {
  description = "서버의 공인 주소. SSH로 들어갈 때 쓴다"
  value       = { for name, server in oci_core_instance.server : name => server.public_ip }
}

output "tunnel_token" {
  description = "cloudflared Secret의 TUNNEL_TOKEN"
  value       = data.cloudflare_zero_trust_tunnel_cloudflared_token.main.token
  sensitive   = true
}

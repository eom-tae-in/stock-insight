variable "state_passphrase" {
  description = "상태 파일을 잠그는 암호. 16자 이상. 잃으면 상태 파일을 열 수 없다"
  type        = string
  sensitive   = true
}

variable "compartment_id" {
  description = "서버를 만들 OCI 구획의 OCID. 따로 만들지 않았으면 테넌시 OCID"
  type        = string
}

variable "ssh_public_key" {
  description = "서버에 넣을 SSH 공개 열쇠"
  type        = string
}

variable "admin_cidr" {
  description = "SSH로 들어올 수 있는 주소. 예: 203.0.113.7/32"
  type        = string

  validation {
    condition     = can(cidrhost(var.admin_cidr, 0)) && try(tonumber(split("/", var.admin_cidr)[1]) >= 24, false)
    error_message = "SSH는 좁은 주소에만 연다. /24보다 넓게 열 수 없다."
  }
}

variable "cloudflare_account_id" {
  description = "Cloudflare 계정 ID"
  type        = string
}

variable "domain" {
  description = "산 도메인. 예: example.com"
  type        = string
}

variable "protect" {
  description = "서버와 백업 버킷을 지우지 못하게 한다. 자동 검사에서만 끈다"
  type        = bool
  default     = true
}

terraform {
  required_version = "~> 1.13"

  required_providers {
    oci = {
      source  = "oracle/oci"
      version = "~> 10.1"
    }
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.30"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.9"
    }
  }

  # 상태 파일에는 k3s 접속 토큰과 터널 토큰이 들어 있다. 암호화하지 않으면 저장하지 못하게 한다(ADR-0017).
  encryption {
    key_provider "pbkdf2" "passphrase" {
      passphrase = var.state_passphrase
    }
    method "aes_gcm" "main" {
      keys = key_provider.pbkdf2.passphrase
    }
    state {
      method   = method.aes_gcm.main
      enforced = true
    }
    plan {
      method   = method.aes_gcm.main
      enforced = true
    }
  }

  # 버킷은 먼저 손으로 만든다. 열쇠는 AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY로 받는다(README).
  backend "s3" {
    bucket                      = "stock-insight-tofu"
    key                         = "server.tfstate"
    region                      = "auto"
    endpoints                   = { s3 = "https://${var.cloudflare_account_id}.r2.cloudflarestorage.com" }
    use_path_style              = true
    use_lockfile                = true
    skip_credentials_validation = true
    skip_metadata_api_check     = true
    skip_region_validation      = true
    skip_requesting_account_id  = true
    skip_s3_checksum            = true
  }
}

# 로그인은 ~/.oci/config의 DEFAULT를 쓴다.
provider "oci" {
  region = "ap-seoul-1"
}

# 토큰은 CLOUDFLARE_API_TOKEN으로 받는다.
provider "cloudflare" {}

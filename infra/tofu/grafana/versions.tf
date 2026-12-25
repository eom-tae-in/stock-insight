terraform {
  required_version = "~> 1.13"

  required_providers {
    grafana = {
      source  = "grafana/grafana"
      version = "~> 5.3"
    }
  }

  # 상태 파일에는 Discord 웹훅 주소가 들어 있다. 암호화하지 않으면 저장하지 못하게 한다(ADR-0017).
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

  # 서버와 같은 버킷과 열쇠를 쓴다.
  backend "s3" {
    bucket                      = "stock-insight-tofu"
    key                         = "grafana.tfstate"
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

# 주소와 토큰은 GRAFANA_URL, GRAFANA_AUTH, GRAFANA_STACK_ID로 받는다.
provider "grafana" {}

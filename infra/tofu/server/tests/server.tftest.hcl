# 계정 없이 가짜 공급자로 계획을 만들어 본다. 실제로 만들어지는지는 확인하지 못한다.
mock_provider "oci" {
  mock_data "oci_identity_availability_domains" {
    defaults = {
      availability_domains = [{ name = "ad-1", id = null, compartment_id = null }]
    }
  }
  mock_data "oci_core_images" {
    defaults = {
      images = [{
        id                       = "ocid1.image.test"
        agent_features           = null
        base_image_id            = null
        billable_size_in_gbs     = null
        compartment_id           = null
        create_image_allowed     = null
        defined_tags             = null
        display_name             = null
        freeform_tags            = null
        image_source_details     = null
        instance_id              = null
        launch_mode              = null
        launch_options           = null
        listing_type             = null
        operating_system         = null
        operating_system_version = null
        size_in_mbs              = null
        state                    = null
        time_created             = null
      }]
    }
  }
}
mock_provider "cloudflare" {}

variables {
  protect               = false
  compartment_id        = "ocid1.tenancy.test"
  ssh_public_key        = "ssh-ed25519 test"
  admin_cidr            = "203.0.113.7/32"
  cloudflare_account_id = "test"
  domain                = "example.com"
}

run "free_tier" {
  assert {
    condition     = sum([for server in oci_core_instance.server : tonumber(server.shape_config[0].ocpus)]) <= 2
    error_message = "무료 한도는 2 OCPU다"
  }
  assert {
    condition     = sum([for server in oci_core_instance.server : tonumber(server.shape_config[0].memory_in_gbs)]) <= 12
    error_message = "무료 한도는 메모리 12GB다"
  }
  assert {
    condition     = sum([for server in oci_core_instance.server : tonumber(server.source_details[0].boot_volume_size_in_gbs)]) <= 200
    error_message = "무료 한도는 디스크 200GB다"
  }
  assert {
    condition     = alltrue([for server in oci_core_instance.server : server.shape == "VM.Standard.A1.Flex"])
    error_message = "무료인 서버 종류가 아니다"
  }
}

run "k3s" {
  assert {
    condition = alltrue([
      for server in oci_core_instance.server :
      can(regex("INSTALL_K3S_VERSION='v[0-9.]+\\+k3s[0-9]+'", base64decode(server.metadata.user_data)))
    ])
    error_message = "deploy/k3d.yaml에서 k3s 버전을 읽지 못했다"
  }
  assert {
    condition = alltrue([
      for server in oci_core_instance.server :
      can(yamldecode(yamldecode(base64decode(server.metadata.user_data)).write_files[0].content)["node-ip"])
    ])
    error_message = "cloud-init 안의 k3s 설정이 YAML이 아니다"
  }
  assert {
    condition     = !strcontains(base64decode(oci_core_instance.server["worker"].metadata.user_data), random_password.server_token.result)
    error_message = "두 번째 서버에는 서버용 토큰을 주지 않는다"
  }
}

run "network" {
  assert {
    condition = alltrue([
      for rule in oci_core_security_list.main.ingress_security_rules :
      rule.source != "0.0.0.0/0" || rule.protocol == "1"
    ])
    error_message = "누구나 들어올 수 있는 포트가 있다"
  }
  assert {
    condition     = alltrue([for record in cloudflare_dns_record.main : record.proxied])
    error_message = "Cloudflare를 거치지 않는 주소가 있다"
  }
}

run "wide_ssh" {
  command = plan
  variables {
    admin_cidr = "0.0.0.0/0"
  }
  expect_failures = [var.admin_cidr]
}
